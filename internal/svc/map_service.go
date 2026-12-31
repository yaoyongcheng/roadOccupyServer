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
		ProjectName: projectSiteName(ctx),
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
		if strings.TrimSpace(base.ProjectName) != "" {
			site.ProjectName = base.ProjectName
		}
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
// showConflict=false 时不展示冲突紫色，只按全幅/半幅着色；劳务分包与审批角色同口径。
func (s *MapService) Overview(ctx context.Context, user *core.Principal, date *core.Date, startTime, endTime string,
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
	// 劳务视角总图包含待审批 / 预审批 / 已审批全部开放单据的点位，冲突判定与审批角色同口径
	laborView := user != nil && user.Role == core.RoleLabor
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

	// 审批视角总图只画「预审批 / 已审批」的点位：这两档才是定稿的占道结论；
	// 待审批（片区经理环节）不上图，只计数返回，且不参与「一键审批」。
	// 劳务视角可查看全部待审批 / 预审批 / 已审批单据，待审批也上图（以状态气泡色区分）。
	summary := core.OverviewSummaryVO{}
	shown := make([]*core.Application, 0, len(viewApps))
	for _, app := range viewApps {
		switch app.Status {
		case core.StatusPending:
			summary.Pending++
			if laborView {
				shown = append(shown, app)
			}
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
			if _, ok := appOccupyTypeOnRoad(app, road); ok {
				related = append(related, app)
			}
		}
		roadConflict := len(related) > 0 && hasConflictOnRoad(s.conflict, road, related)
		tone := "free"
		if len(related) > 0 {
			conflict := showConflict && roadConflict
			switch {
			case conflict:
				tone = "conflict"
				summary.Conflict++
			case hasFullOnRoad(related, road):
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
			occupyType, _ := appOccupyTypeOnRoad(app, road)
			// 状态文案统一走 core.AppStatus.Label()，避免这里再写一套
			statusLabel := app.Status.Label()
			segment, stops := roadSliceOfRoad(app, road)
			appVOs = append(appVOs, core.RoadApplicationVO{
				ID:            app.ID,
				Code:          app.Code,
				ApplicantUnit: app.ApplicantUnit,
				UnitShort:     app.UnitShort,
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

// appOccupyTypeOnRoad 单据在该道路（分段道路）上的占道类型。
// 新单据记录分段 id；历史单据记录原始道路 id，跨片区道路打断后需要按原始道路 id 回退匹配。
func appOccupyTypeOnRoad(app *core.Application, road *core.Road) (core.OccupyType, bool) {
	if app == nil || road == nil {
		return "", false
	}
	if occupyType, ok := app.TypeOn(road.FeatureID); ok {
		return occupyType, true
	}
	if road.ParentFeatureID != "" {
		if occupyType, ok := app.TypeOn(road.ParentFeatureID); ok {
			return occupyType, true
		}
	}
	return "", false
}

func hasFullOnRoad(apps []*core.Application, road *core.Road) bool {
	for _, app := range apps {
		if occupyType, ok := appOccupyTypeOnRoad(app, road); ok && occupyType == core.OccupyFull {
			return true
		}
	}
	return false
}

// hasConflictOnRoad 分段道路上这批申请之间是否存在冲突：历史单据挂在原始道路 id 上，
// 分段后按原始道路 id 回退判定。
func hasConflictOnRoad(conflict *ConflictService, road *core.Road, apps []*core.Application) bool {
	if conflict == nil || road == nil {
		return false
	}
	if conflict.HasConflictOn(road.FeatureID, apps) {
		return true
	}
	return road.ParentFeatureID != "" && conflict.HasConflictOn(road.ParentFeatureID, apps)
}

// roadSliceOfRoad 该单在这条道路上的里程段与车辆点位；历史单据挂在原始道路 id 上时回退匹配。
func roadSliceOfRoad(app *core.Application, road *core.Road) (core.ApplicationSegment, []core.RoadStopVO) {
	if road == nil {
		return core.ApplicationSegment{}, nil
	}
	if _, ok := app.TypeOn(road.FeatureID); ok || road.ParentFeatureID == "" {
		return roadSliceOf(app, road.FeatureID)
	}
	return roadSliceOf(app, road.ParentFeatureID)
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
//
// 车辆归属只看 segment_id：读取数据库时不回填 FeatureID（那只是写入前解析 segment_id 用的），
// 早先按 FeatureID 判断会一律落空，导致气泡只剩「路段占道」。
//
// 旧单据的车辆没有绑定路段（segment_id 为空）＝整单车辆：它在这条单的**每条路段**上都
// 成立，只是没有具体点位。这类车只在「本条路段没有任何已绑定车辆」时才补出来，点位取
// 该段里程中点、幅别取该段幅别，辆数照抄；这样多路段老单的气泡也是「汽车吊 · 1 辆 · 半幅」，
// 与审批详情同一套文案，不会退化成「路段占道」或少了辆数。
func roadSliceOf(app *core.Application, featureID string) (core.ApplicationSegment, []core.RoadStopVO) {
	var segment core.ApplicationSegment
	for _, item := range app.Segments {
		if item.FeatureID == featureID {
			segment = item
			break
		}
	}
	belongs := func(vehicle *core.ApplicationVehicle) bool {
		if vehicle.SegmentID != nil && segment.ID != 0 {
			return *vehicle.SegmentID == segment.ID
		}
		return vehicle.FeatureID == featureID
	}
	stops := make([]core.RoadStopVO, 0, len(app.Vehicles))
	for index := range app.Vehicles {
		vehicle := &app.Vehicles[index]
		if !belongs(vehicle) {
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
	if len(stops) > 0 {
		return segment, stops
	}
	// 本条路段没有已绑定车辆：把「整单车辆」补到这一段上
	atM := (segment.StartM + segment.EndM) / 2
	for index := range app.Vehicles {
		vehicle := &app.Vehicles[index]
		if vehicle.SegmentID != nil || vehicle.FeatureID != "" {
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
		point := atM
		stops = append(stops, core.RoadStopVO{
			Type:       vehicle.VehicleType,
			Count:      vehicle.Quantity,
			AtM:        &point,
			StartTime:  start,
			EndTime:    end,
			OccupyType: string(occupyType),
		})
	}
	return segment, stops
}

// Districts 移动端「占道区域」可选项：按 id 正序返回全部片区及其道路范围。
// 道路范围用于新建申请时按区域过滤占道位置；交界道路可同时归属多个区域。
func (s *MapService) Districts(ctx context.Context) ([]core.MapDistrictVO, error) {
	list := make([]core.MapDistrictVO, 0)
	err := s.store.Read(ctx, func(ex data.Ex) error {
		districts, _, err := data.ListDistricts(ctx, ex, data.DistrictFilter{Page: 0, Size: 100})
		if err != nil {
			return err
		}
		for _, district := range districts {
			roadIDs := district.RoadIDs
			if roadIDs == nil {
				roadIDs = make([]string, 0)
			}
			list = append(list, core.MapDistrictVO{
				ID:        district.ID,
				Name:      district.Name,
				Color:     district.Color,
				RoadIDs:   roadIDs,
				RoadCount: len(roadIDs),
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return list, nil
}
