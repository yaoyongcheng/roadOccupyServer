package svc

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"

	"roadoccupy.local/server/internal/core"
	"roadoccupy.local/server/internal/data"
)

// endOfDay 与 core 内部的 24:00 口径一致（core 未导出该常量）
const endOfDay = "24:00"

/*
实时地图（此刻正在占道）。

与总图 Overview 的分工：

  - Overview 回答「某天某时段哪些路被占」，粒度是路段，不含车辆里程点位；
  - Live 只回答「现在」，粒度是点位（一台车一个点），带 atM 供地图定位与贴气泡。

候选池直接用 FindApplicationsByDateAndStatuses(今天)：它的 WHERE 是
`apply_date = ? or apply_end_date = ?`，昨天 18:00 起跨到今天 06:00 的单据
也会被捞进来，再由 coversAt 按真实时刻二次判定 —— 只靠日期会漏掉跨日时段。

接口只要求登录（见 router 的 mapLive），不做 owner 归属收口：现场任何账号
都要能看到别人正在占的路，否则劳务端看到的是一张空图（列表接口对劳务
默认只返回自己的单据，这也是不能复用 /applications 的原因）。

只取「已通过」的单据（liveStatuses）：场保审批（APPROVED）是最后一道关，
待片区经理（PENDING）、待场保部（SITE_PENDING）都还没定，不能当占道事实
摆到地图上 —— 现场按图施工，未终审的单据一旦亮起来就可能占错路。
注意这里不能用 OpenStatuses()：那个集合是给冲突判定用的（未终审也要查重），
比实时地图宽两档。
*/

// Live 实时地图快照：now 由调用方传入（服务器时间，避免客户端改表造成误判）。
func (s *MapService) Live(ctx context.Context, now time.Time) (*core.LiveMapVO, error) {
	var apps []*core.Application
	if err := s.store.Read(ctx, func(ex data.Ex) error {
		loaded, err := data.FindApplicationsByDateAndStatuses(ctx, ex, core.DateOf(now), liveStatuses())
		apps = loaded
		return err
	}); err != nil {
		return nil, err
	}

	roads := s.roads.All(ctx)
	names := make(map[string]string, len(roads))
	for _, road := range roads {
		names[road.FeatureID] = road.Name
	}

	points := make([]core.LivePointVO, 0, 16)
	for _, app := range apps {
		points = append(points, livePointsOf(app, names, now)...)
	}
	// 同一路段上的点位按里程排，气泡左右顺序稳定，不会每次刷新换位
	sort.SliceStable(points, func(i, j int) bool {
		if points[i].FeatureID != points[j].FeatureID {
			return points[i].FeatureID < points[j].FeatureID
		}
		return points[i].AtM < points[j].AtM
	})

	// 路段着色：此刻有全幅占道就是 full，只有半幅就是 half。
	// 只回有占道的路段，前端把没出现的路段按 free 处理，省一半传输。
	busy := make(map[string]bool, len(points))
	full := make(map[string]bool, len(points))
	for _, point := range points {
		busy[point.FeatureID] = true
		if point.OccupyType == string(core.OccupyFull) {
			full[point.FeatureID] = true
		}
	}
	states := make([]core.LiveRoadVO, 0, len(busy))
	result := &core.LiveMapVO{
		Now:    core.Timestamp{Time: now},
		Date:   core.DateOf(now),
		Points: points,
	}
	for _, road := range roads {
		if !busy[road.FeatureID] {
			continue
		}
		tone := "half"
		if full[road.FeatureID] {
			tone = "full"
			result.FullCount++
		} else {
			result.HalfCount++
		}
		states = append(states, core.LiveRoadVO{
			FeatureID: road.FeatureID,
			Name:      road.Name,
			Tone:      tone,
		})
	}
	sort.SliceStable(states, func(i, j int) bool { return states[i].FeatureID < states[j].FeatureID })
	result.Roads = states
	result.RoadCount = len(states)
	return result, nil
}

// livePointsOf 把一张单据展开成「此刻正在占道」的点位。
//
// 时段来源与前端 viewSegments 完全一致：优先用车辆自己的时段，没填就沿用申请级时段；
// 车辆按 segment_id 归到路段，旧单据没有 segment_id 时整批挂到第一条路段上。
func livePointsOf(app *core.Application, names map[string]string, now time.Time) []core.LivePointVO {
	out := make([]core.LivePointVO, 0, len(app.Segments))
	for segIndex, seg := range app.Segments {
		vehicles := segmentVehicles(app, seg, segIndex)
		if len(vehicles) == 0 {
			// 没登记车辆的路段：段级时段覆盖此刻时，仍要在地图上高亮与出点，
			// 否则「申请了占道却没填车辆」的路会看起来完全没被占。
			start, end := app.StartTime, app.EndTime
			if !coversAt(app, start, end, now) {
				continue
			}
			out = append(out, core.LivePointVO{
				Key:           keyOf(app.ID, seg.FeatureID, 0),
				AppID:         app.ID,
				Code:          app.Code,
				FeatureID:     seg.FeatureID,
				RoadName:      roadName(names, seg.FeatureID),
				AtM:           (seg.StartM + seg.EndM) / 2,
				OccupyType:    string(seg.OccupyType),
				StartTime:     start,
				EndTime:       end,
				Date:          app.ApplyDate,
				EndDate:       app.ApplyEndDate,
				ApplicantUnit: app.ApplicantUnit,
				UnitShort:     app.UnitShort,
				Status:        string(app.Status),
				StatusLabel:   liveStatusLabel(app.Status),
			})
			continue
		}
		span := seg.EndM - seg.StartM
		if span < 1 {
			span = 1
		}
		for index, vehicle := range vehicles {
			start, end := app.StartTime, app.EndTime
			if vehicle.StartTime != nil && strings.TrimSpace(*vehicle.StartTime) != "" {
				start = *vehicle.StartTime
			}
			if vehicle.EndTime != nil && strings.TrimSpace(*vehicle.EndTime) != "" {
				end = *vehicle.EndTime
			}
			if !coversAt(app, start, end, now) {
				continue
			}
			occupy := seg.OccupyType
			if vehicle.OccupyType != nil && *vehicle.OccupyType != "" {
				occupy = *vehicle.OccupyType
			}
			atM := seg.StartM + span*(index+1)/(len(vehicles)+1)
			if vehicle.AtM != nil {
				atM = *vehicle.AtM
			}
			out = append(out, core.LivePointVO{
				Key:           keyOf(app.ID, seg.FeatureID, index),
				AppID:         app.ID,
				Code:          app.Code,
				FeatureID:     seg.FeatureID,
				RoadName:      roadName(names, seg.FeatureID),
				AtM:           atM,
				VehicleType:   vehicle.VehicleType,
				Quantity:      maxInt(1, vehicle.Quantity),
				OccupyType:    string(occupy),
				StartTime:     start,
				EndTime:       end,
				Date:          app.ApplyDate,
				EndDate:       app.ApplyEndDate,
				ApplicantUnit: app.ApplicantUnit,
				UnitShort:     app.UnitShort,
				Status:        string(app.Status),
				StatusLabel:   liveStatusLabel(app.Status),
			})
		}
	}
	return out
}

// segmentVehicles 属于该路段的车辆；旧单据（segment_id 为空）全部归第一条路段。
func segmentVehicles(app *core.Application, seg core.ApplicationSegment, segIndex int) []*core.ApplicationVehicle {
	linked := make([]*core.ApplicationVehicle, 0, len(app.Vehicles))
	for i := range app.Vehicles {
		vehicle := &app.Vehicles[i]
		if strings.TrimSpace(vehicle.VehicleType) == "" {
			continue
		}
		if vehicle.SegmentID != nil && *vehicle.SegmentID == seg.ID {
			linked = append(linked, vehicle)
		}
	}
	if len(linked) > 0 {
		return linked
	}
	if segIndex != 0 {
		return nil
	}
	legacy := make([]*core.ApplicationVehicle, 0, len(app.Vehicles))
	for i := range app.Vehicles {
		vehicle := &app.Vehicles[i]
		if strings.TrimSpace(vehicle.VehicleType) == "" {
			continue
		}
		if vehicle.SegmentID == nil {
			legacy = append(legacy, vehicle)
		}
	}
	return legacy
}

/*
coversAt 某个钟点时段的绝对区间是否含 now。

跨日规则与前端 liveRoads.ts 完全一致（改一处必须改另一处，否则地图和 PDF
两张嘴）：窗口是「当日 18:00 → 次日 18:00」，
  - 起点 18:00 及以后算起始日，18:00 之前算结束日；
  - 终点 24:00 算起始日（当天零点收官），18:00 之前算结束日，正好 18:00 算起始日。
*/
func coversAt(app *core.Application, start, end string, now time.Time) bool {
	startDay, endDay := app.ApplyDate, app.ApplyDate
	if app.ApplyEndDate != nil && !app.ApplyEndDate.IsZero() {
		if !onFirstDay(start, false) {
			startDay = *app.ApplyEndDate
		}
		if !onFirstDay(end, true) {
			endDay = *app.ApplyEndDate
		}
	}
	from := instantOn(startDay, start)
	to := instantOn(endDay, end)
	if from.IsZero() || to.IsZero() {
		return false
	}
	return !now.Before(from) && now.Before(to)
}

func onFirstDay(hm string, asEnd bool) bool {
	if strings.TrimSpace(hm) == endOfDay {
		return true
	}
	minutes := core.ToMinutes(hm)
	if asEnd && minutes == 18*60 {
		return false
	}
	return minutes >= 18*60
}

// instantOn 日期 + 钟点合成绝对时刻；24:00 自动落到次日零点。
//
// 必须按本地时区解析：now 是 time.Now()（本地时间），core 内部的 instantAt
// 用 time.Parse 得到的是 UTC，两者直接比较会整体偏 8 小时 —— 表现为「边界前后
// 都不亮」或「结束之后还亮着」。
func instantOn(date core.Date, hm string) time.Time {
	base, err := time.ParseInLocation(core.DateLayout, strings.TrimSpace(string(date)), time.Local)
	if err != nil {
		return time.Time{}
	}
	return base.Add(time.Duration(core.ToMinutes(hm)) * time.Minute)
}

// liveStatuses 实时地图的候选状态：只有终审通过（场保审批）的单据才算占道。
// 待片区经理、待场保部的单据还在流程里，图上不出现（口径与冲突判定的
// OpenStatuses 不同，别互相替换）。
func liveStatuses() []core.AppStatus {
	return []core.AppStatus{core.StatusApproved}
}

// liveStatusLabel 目前候选池只有 APPROVED，标签恒为「已通过」；
// 若以后放宽状态，这里要跟着补文案。
func liveStatusLabel(status core.AppStatus) string {
	if status == core.StatusPending || status == core.StatusSitePending {
		return "待审批"
	}
	return "已通过"
}

func roadName(names map[string]string, featureID string) string {
	if name, ok := names[featureID]; ok && name != "" {
		return name
	}
	return featureID
}

func keyOf(appID int64, featureID string, index int) string {
	return strconv.FormatInt(appID, 10) + "-" + featureID + "-" + strconv.Itoa(index)
}
