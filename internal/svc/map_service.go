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
	if core.ToMinutes(end) <= core.ToMinutes(start) {
		return nil, core.Invalid("结束时间要晚于开始时间")
	}

	var all []*core.Application
	if err := s.store.Read(ctx, func(ex data.Ex) error {
		loaded, err := data.FindApplicationsByDateAndStatuses(ctx, ex, *date, OpenStatuses())
		all = loaded
		return err
	}); err != nil {
		return nil, err
	}
	viewApps := make([]*core.Application, 0, len(all))
	for _, app := range all {
		if core.OverlapMinutes(start, end, app.StartTime, app.EndTime) > 0 {
			viewApps = append(viewApps, app)
		}
	}

	summary := core.OverviewSummaryVO{}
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
			statusLabel := "已通过"
			if app.Status == core.StatusPending || app.Status == core.StatusSitePending {
				statusLabel = "待审批"
			}
			appVOs = append(appVOs, core.RoadApplicationVO{
				ID:            app.ID,
				Code:          app.Code,
				ApplicantUnit: app.ApplicantUnit,
				Contact:       app.Contact,
				Phone:         app.Phone,
				Purpose:       app.Purpose,
				OccupyType:    string(occupyType),
				OccupyText:    occupyType.Label(),
				Time:          app.StartTime + "-" + app.EndTime,
				Vehicles:      vehicles,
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
		PeriodLabel: core.PeriodLabel(start, end),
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
	return start + "–" + end
}
