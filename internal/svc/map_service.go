package svc

import (
	"context"
	"strings"
	"time"

	"roadoccupy.local/server/internal/core"
	"roadoccupy.local/server/internal/data"
)

// MapService 场内平面图与占道总图。
type MapService struct {
	store     *data.Store
	roads     *RoadCatalog
	sourceMap *SourceMapService
	snapshots *MapSnapshotService
	conflict  *ConflictService
}

func NewMapService(store *data.Store, roads *RoadCatalog, sourceMap *SourceMapService,
	snapshots *MapSnapshotService, conflict *ConflictService) *MapService {
	return &MapService{store: store, roads: roads, sourceMap: sourceMap, snapshots: snapshots, conflict: conflict}
}

// Site 底图 + 道路要素（供前端画布渲染和选路）。
// 依次尝试：库里的地图快照 → 源系统实时拉取 → 本地设计稿底图。
func (s *MapService) Site(ctx context.Context) (*core.MapSiteVO, error) {
	if stored := s.snapshots.Current(ctx); stored != nil {
		return stored.Site, nil
	}
	if snapshot := s.sourceMap.Snapshot(ctx); snapshot != nil {
		return snapshot.Site, nil
	}

	var base *data.SiteMapRow
	if err := s.store.Read(ctx, func(ex data.Ex) error {
		loaded, err := data.FindSiteMap(ctx, ex, 1)
		base = loaded
		return err
	}); err != nil {
		return nil, err
	}

	roads := s.roads.All(ctx)
	features := make([]core.MapFeatureVO, 0, len(roads))
	for _, road := range roads {
		features = append(features, core.MapFeatureVO{
			ID:   road.FeatureID,
			Type: road.RoadType,
			Name: road.Name,
			Area: road.Area,
			Geometry: &core.MapGeometryVO{
				Kind:    "polyline",
				Points:  rawPoints(road.PointsJSON),
				LengthM: road.LengthM,
			},
			Props: &core.MapPropsVO{Width: road.WidthM, AllowHalf: road.AllowHalf},
		})
	}

	site := &core.MapSiteVO{
		Version:     "1.0",
		Generator:   "",
		ProjectName: "",
		Features:    features,
		Labels:      make([]core.MapLabelVO, 0),
		Base: &core.MapBaseVO{
			Kind:    "svg",
			ViewBox: "0 0 400 520",
			Content: "",
		},
	}
	if base != nil {
		site.Version = base.Version
		site.Generator = base.Generator
		site.ProjectName = base.ProjectName
		site.UpdatedAt = base.MapUpdatedAt
		if base.BaseKind != "" {
			site.Base.Kind = base.BaseKind
		}
		if base.BaseViewBox != "" {
			site.Base.ViewBox = base.BaseViewBox
		}
		site.Base.Content = base.BaseContent
	}
	return site, nil
}

// Overview 占道总图：按日期 + 时段返回每条道路的着色（full/half/conflict/free）与占道明细。
// showConflict=false 时（劳务视角）不展示冲突紫色，只按全幅/半幅着色。
func (s *MapService) Overview(ctx context.Context, date *core.Date, startTime, endTime string,
	showConflict bool) (*core.OverviewVO, error) {
	if date == nil || date.IsZero() {
		value := core.DateOf(time.Now())
		date = &value
	}
	start := "00:00"
	if !isBlank(startTime) {
		start = strings.TrimSpace(startTime)
	}
	end := "24:00"
	if !isBlank(endTime) {
		end = strings.TrimSpace(endTime)
	}
	if !core.IsValidTime(start) || !core.IsValidEndTime(end) {
		return nil, core.Invalid("时段格式应为 HH:mm（结束可为 24:00）")
	}
	// 结束钟点等于开始钟点 = 跨日周期（18:00 → 次日 18:00），这是总图的默认口径；
	// 只有真正倒退的钟点才算非法。
	if core.ToMinutes(end) < core.ToMinutes(start) {
		return nil, core.Invalid("结束时间要晚于开始时间")
	}
	period, _ := core.PeriodWindow(*date, start, end)
	endDate := core.DateOf(period.End)

	var all []*core.Application
	if err := s.store.Read(ctx, func(ex data.Ex) error {
		loaded, err := data.FindApplicationsByDateSpanAndStatuses(ctx, ex, *date, endDate, OpenStatuses())
		all = loaded
		return err
	}); err != nil {
		return nil, err
	}
	viewApps := make([]*core.Application, 0, len(all))
	for _, app := range all {
		// 与「占道时间」同一口径：18:00–18:00 的周期单也表示整日占道
		if app.OccupiesPeriod(*date, start, end) {
			viewApps = append(viewApps, app)
		}
	}

	// 总图只画「预审批 / 已审批」的点位：这两档才是定稿的占道结论，
	// 待审批（片区经理环节与场保环节）不上图，只计数给「一键审批」提示用。
	summary := core.OverviewSummaryVO{}
	shown := make([]*core.Application, 0, len(viewApps))
	for _, app := range viewApps {
		switch app.Status {
		case core.StatusPending:
			summary.Pending++
		case core.StatusSitePending:
			summary.SitePending++
			shown = append(shown, app)
		case core.StatusApproved:
			shown = append(shown, app)
		}
	}
	viewApps = shown

	roadStates := make([]core.RoadStateVO, 0, 128)
	for _, road := range s.roads.All(ctx) {
		related := make([]*core.Application, 0, 4)
		for _, app := range viewApps {
			if _, ok := app.TypeOn(road.FeatureID); ok {
				related = append(related, app)
			}
		}
		roadConflict := len(related) > 0 && s.conflict.HasConflictOn(road.FeatureID, related)
		tone := "free"
		if len(related) > 0 {
			conflict := showConflict && roadConflict
			switch {
			case conflict:
				tone = "conflict"
				summary.Conflict++
			case hasFull(related, road.FeatureID):
				tone = "full"
				summary.Full++
			default:
				tone = "half"
				summary.Half++
			}
			summary.Total++
		}

		appVOs := make([]core.RoadApplicationVO, 0, len(related))
		for _, app := range related {
			vehicles := make([]string, 0, len(app.Vehicles))
			seen := make(map[string]bool, len(app.Vehicles))
			for _, vehicle := range app.Vehicles {
				if seen[vehicle.VehicleType] {
					continue
				}
				seen[vehicle.VehicleType] = true
				vehicles = append(vehicles, vehicle.VehicleType)
			}
			occupyType, _ := app.TypeOn(road.FeatureID)
			// 状态文案统一走 core.AppStatus.Label()，避免这里再写一套
			statusLabel := app.Status.Label()
			segment, stops := roadSliceOf(app, road.FeatureID)
			appVOs = append(appVOs, core.RoadApplicationVO{
				ID:            app.ID,
				Code:          app.Code,
				ApplicantUnit: app.ApplicantUnit,
				Contact:       app.Contact,
				Phone:         app.Phone,
				Purpose:       app.Purpose,
				Reason:        app.Reason,
				OccupyType:    string(occupyType),
				OccupyText:    occupyType.Label(),
				Time:          app.StartTime + "-" + app.EndTime,
				Vehicles:      vehicles,
				ApplyDate:     app.ApplyDate,
				ApplyEndDate:  app.ApplyEndDate,
				RangeMode:     string(segment.RangeMode),
				StartM:        segment.StartM,
				EndM:          segment.EndM,
				Stops:         stops,
				Status:        string(app.Status),
				StatusLabel:   statusLabel,
				Conflict:      roadConflict,
			})
		}

		roadStates = append(roadStates, core.RoadStateVO{
			FeatureID:    road.FeatureID,
			Name:         road.Name,
			Area:         road.Area,
			Tone:         tone,
			ToneLabel:    toneLabel(tone),
			RoadLengthM:  road.LengthM,
			Applications: appVOs,
		})
	}

	return &core.OverviewVO{
		Date:        *date,
		StartTime:   start,
		EndTime:     end,
		PeriodLabel: periodText(start, end),
		PeriodText:  periodText(start, end),
		Summary:     summary,
		Roads:       roadStates,
	}, nil
}

func hasFull(apps []*core.Application, featureID string) bool {
	for _, app := range apps {
		if occupyType, ok := app.TypeOn(featureID); ok && occupyType == core.OccupyFull {
			return true
		}
	}
	return false
}

func toneLabel(tone string) string {
	switch tone {
	case "full":
		return "全占"
	case "half":
		return "半占"
	case "conflict":
		return "冲突"
	default:
		return "不占道"
	}
}

func periodText(start, end string) string {
	if start == "00:00" && end == "24:00" {
		return "全天"
	}
	// 起止钟点相同 = 跨日周期（18:00 → 次日 18:00），写成「18:00 至次日 18:00」才不歧义
	if core.ToMinutes(end) <= core.ToMinutes(start) {
		return start + " 至次日 " + end
	}
	return start + "–" + end
}

// roadSliceOf 该单在这条路段上的里程段与车辆点位。
//
// 占道位置在每段路上有各自的起止里程，车辆点位也挂在具体路段上；总图抽屉按路段
// 展示卡片，所以这里只切出这条路段的那一份，前端直接按「路段 + 车辆行」渲染。
// 老单据的车辆没有绑定路段（FeatureID 为空）：与列表/详情页同一套回退——落到第一段
// （SortNo=0）上，且只在这条路上没有任何车辆绑定时生效，避免同一台车在几条路上重复。
func roadSliceOf(app *core.Application, featureID string) (core.ApplicationSegment, []core.RoadStopVO) {
	var segment core.ApplicationSegment
	for _, item := range app.Segments {
		if item.FeatureID == featureID {
			segment = item
			break
		}
	}
	bound := 0
	for _, vehicle := range app.Vehicles {
		if vehicle.FeatureID == featureID {
			bound++
		}
	}
	stops := make([]core.RoadStopVO, 0, len(app.Vehicles))
	for _, vehicle := range app.Vehicles {
		target := vehicle.FeatureID == featureID
		if !target && vehicle.FeatureID == "" && bound == 0 && segment.SortNo == 0 {
			target = true
		}
		if !target {
			continue
		}
		start, end := app.StartTime, app.EndTime
		if vehicle.StartTime != nil && strings.TrimSpace(*vehicle.StartTime) != "" {
			start = *vehicle.StartTime
		}
		if vehicle.EndTime != nil && strings.TrimSpace(*vehicle.EndTime) != "" {
			end = *vehicle.EndTime
		}
		occupyType := segment.OccupyType
		if vehicle.OccupyType != nil {
			occupyType = *vehicle.OccupyType
		}
		stops = append(stops, core.RoadStopVO{
			Type:       vehicle.VehicleType,
			Count:      vehicle.Quantity,
			AtM:        vehicle.AtM,
			StartTime:  start,
			EndTime:    end,
			OccupyType: string(occupyType),
		})
	}
	return segment, stops
}
