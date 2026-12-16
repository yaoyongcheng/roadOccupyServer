package svc

import (
	"testing"
	"time"

	"roadoccupy.local/server/internal/core"
)

/*
coversAt 的时段判定是实时地图「亮不亮」的唯一依据，必须与前端 liveRoads.ts、
PDF 气泡的时间口径一致。这里把「当日 / 跨日 / 整段 24 小时」三类边界都钉住，
避免以后改动时只测到看得见的那一条。
*/

func mustDate(t *testing.T, value string) core.Date {
	t.Helper()
	date, err := core.ParseDate(value)
	if err != nil {
		t.Fatalf("日期不合法 %q: %v", value, err)
	}
	return date
}

func mustTime(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.ParseInLocation(core.DateTimeLayout, value, time.Local)
	if err != nil {
		t.Fatalf("时间不合法 %q: %v", value, err)
	}
	return parsed
}

func TestCoversAtSameDay(t *testing.T) {
	app := &core.Application{
		ApplyDate: mustDate(t, "2026-12-10"),
		StartTime: "08:00",
		EndTime:   "18:00",
	}
	cases := []struct {
		now  string
		want bool
	}{
		{"2026-12-10T07:59:00", false},
		{"2026-12-10T08:00:00", true}, // 起点含
		{"2026-12-10T12:00:00", true},
		{"2026-12-10T17:59:00", true},
		{"2026-12-10T18:00:00", false}, // 终点不含
	}
	for _, item := range cases {
		if got := coversAt(app, app.StartTime, app.EndTime, mustTime(t, item.now)); got != item.want {
			t.Fatalf("now=%s 期望 %v 实际 %v", item.now, item.want, got)
		}
	}
}

func TestCoversAtCrossDay(t *testing.T) {
	endDate := mustDate(t, "2026-12-11")
	app := &core.Application{
		ApplyDate:    mustDate(t, "2026-12-10"),
		ApplyEndDate: &endDate,
		StartTime:    "18:00",
		EndTime:      "06:00",
	}
	cases := []struct {
		now  string
		want bool
	}{
		{"2026-12-10T17:59:00", false},
		{"2026-12-10T18:00:00", true}, // 起始日 18:00 起
		{"2026-12-10T23:30:00", true},
		{"2026-12-11T02:00:00", true}, // 次日凌晨仍在占道
		{"2026-12-11T05:59:00", true},
		{"2026-12-11T06:00:00", false}, // 结束时刻不含
		{"2026-12-11T12:00:00", false}, // 次日下午已经不是这单了
	}
	for _, item := range cases {
		if got := coversAt(app, app.StartTime, app.EndTime, mustTime(t, item.now)); got != item.want {
			t.Fatalf("now=%s 期望 %v 实际 %v", item.now, item.want, got)
		}
	}
}

// 现场常见写法：18:00 → 次日 18:00（整整一圈），全天都在占道。
func TestCoversAtFullCircle(t *testing.T) {
	endDate := mustDate(t, "2026-12-11")
	app := &core.Application{
		ApplyDate:    mustDate(t, "2026-12-10"),
		ApplyEndDate: &endDate,
		StartTime:    "18:00",
		EndTime:      "18:00",
	}
	cases := []struct {
		now  string
		want bool
	}{
		{"2026-12-10T17:59:00", false},
		{"2026-12-10T18:00:00", true},
		{"2026-12-11T10:42:00", true}, // 次日上午仍在占道
		{"2026-12-11T17:59:00", true},
		{"2026-12-11T18:00:00", false},
	}
	for _, item := range cases {
		if got := coversAt(app, app.StartTime, app.EndTime, mustTime(t, item.now)); got != item.want {
			t.Fatalf("now=%s 期望 %v 实际 %v", item.now, item.want, got)
		}
	}
}

// 24:00 收尾属于起始日当天（次日零点），不能算成次日的 24:00。
func TestCoversAtMidnight(t *testing.T) {
	app := &core.Application{
		ApplyDate: mustDate(t, "2026-12-10"),
		StartTime: "20:00",
		EndTime:   "24:00",
	}
	if got := coversAt(app, app.StartTime, app.EndTime, mustTime(t, "2026-12-10T23:59:00")); !got {
		t.Fatal("23:59 应仍在占道")
	}
	if got := coversAt(app, app.StartTime, app.EndTime, mustTime(t, "2026-12-11T00:30:00")); got {
		t.Fatal("次日 00:30 不应再占道")
	}
}

// 实时地图新增「即将占道」窗口：距开始 ≤30 分钟为 UPCOMING，开始瞬间转 ACTIVE，
// 结束时刻即下线；超过 30 分钟的点位不进地图。
func TestLivePhaseAt(t *testing.T) {
	app := &core.Application{
		ApplyDate: mustDate(t, "2026-12-10"),
		StartTime: "10:00",
		EndTime:   "12:00",
	}
	cases := []struct {
		now   string
		phase string
		ok    bool
	}{
		{"2026-12-10T09:29:59", "", false},
		{"2026-12-10T09:30:00", livePhaseUpcoming, true}, // 正好 30 分钟含边界
		{"2026-12-10T09:45:00", livePhaseUpcoming, true},
		{"2026-12-10T09:59:59", livePhaseUpcoming, true},
		{"2026-12-10T10:00:00", livePhaseActive, true}, // 开始瞬间即正在占道
		{"2026-12-10T11:59:59", livePhaseActive, true},
		{"2026-12-10T12:00:00", "", false}, // 终点不含
	}
	for _, item := range cases {
		phase, _, _, ok := livePhaseAt(app, app.StartTime, app.EndTime, mustTime(t, item.now))
		if phase != item.phase || ok != item.ok {
			t.Fatalf("now=%s 期望 (%q,%v) 实际 (%q,%v)", item.now, item.phase, item.ok, phase, ok)
		}
	}
}

// 跨零点：次日 00:10 开始的单据在今天 23:50 应作为 UPCOMING 被捞到（候选池要查今天+明天）。
func TestLivePhaseAtAcrossMidnight(t *testing.T) {
	endDate := mustDate(t, "2026-12-11")
	app := &core.Application{
		ApplyDate:    mustDate(t, "2026-12-10"),
		ApplyEndDate: &endDate,
		StartTime:    "00:10",
		EndTime:      "02:00",
	}
	phase, from, to, ok := livePhaseAt(app, app.StartTime, app.EndTime, mustTime(t, "2026-12-10T23:50:00"))
	if !ok || phase != livePhaseUpcoming {
		t.Fatalf("23:50 应显示即将占道，实际 phase=%q ok=%v", phase, ok)
	}
	if from.Format("2006-01-02 15:04") != "2026-12-11 00:10" || to.Format("2006-01-02 15:04") != "2026-12-11 02:00" {
		t.Fatalf("起止时刻错误: from=%s to=%s", from, to)
	}
	if phase, _, _, ok := livePhaseAt(app, app.StartTime, app.EndTime, mustTime(t, "2026-12-11T00:10:00")); !ok || phase != livePhaseActive {
		t.Fatalf("00:10 应转为正在占道，实际 phase=%q ok=%v", phase, ok)
	}
}

// livePointsOf 逐台车判阶段：同一路段上一台已在占道、另一台 20 分钟后开始，都要出点并带阶段。
func TestLivePointsOfActiveAndUpcoming(t *testing.T) {
	segID := int64(1)
	upcomingStart, upcomingEnd := "10:20", "11:00"
	app := &core.Application{
		ID:            9,
		Code:          "ZD-TEST",
		ApplyDate:     mustDate(t, "2026-12-10"),
		StartTime:     "09:00",
		EndTime:       "11:00",
		ApplicantUnit: "测试单位",
		UnitShort:     "测试",
		Segments: []core.ApplicationSegment{
			{ID: segID, FeatureID: "L1", StartM: 0, EndM: 100, OccupyType: core.OccupyHalf},
		},
		Vehicles: []core.ApplicationVehicle{
			{ID: 1, SegmentID: &segID, VehicleType: "汽车吊", Quantity: 1},
			{
				ID: 2, SegmentID: &segID, VehicleType: "天泵", Quantity: 1,
				StartTime: &upcomingStart, EndTime: &upcomingEnd,
			},
		},
	}
	points := livePointsOf(app, map[string]string{"L1": "测试路"}, mustTime(t, "2026-12-10T10:00:00"))
	if len(points) != 2 {
		t.Fatalf("期望 2 个点位，实际 %d", len(points))
	}
	if points[0].Phase != livePhaseActive || points[1].Phase != livePhaseUpcoming {
		t.Fatalf("阶段错误: %s / %s", points[0].Phase, points[1].Phase)
	}
	if got := points[1].StartAt.Time.Format("15:04"); got != "10:20" {
		t.Fatalf("即将占道起点错误: %s", got)
	}
	if got := points[0].EndAt.Time.Format("15:04"); got != "11:00" {
		t.Fatalf("正在占道终点错误: %s", got)
	}
}

// 路网合并后同一单据的两段旧路可能归到同一条新路：两段的车辆点位都要保留，
// 且 key 不能相同（地图按 key 去重点位，撞 key 会少画一个点）。
func TestLivePointKeysUniqueAcrossSegmentsOnSameRoad(t *testing.T) {
	firstSeg, secondSeg := int64(1), int64(2)
	app := &core.Application{
		ID:            9,
		ApplyDate:     mustDate(t, "2026-12-10"),
		StartTime:     "00:00",
		EndTime:       "24:00",
		ApplicantUnit: "测试单位",
		UnitShort:     "测试",
		Segments: []core.ApplicationSegment{
			{ID: firstSeg, FeatureID: "L4530", StartM: 0, EndM: 94, OccupyType: core.OccupyHalf},
			{ID: secondSeg, FeatureID: "L4530", StartM: 136, EndM: 314, OccupyType: core.OccupyHalf},
		},
		Vehicles: []core.ApplicationVehicle{
			{ID: 1, SegmentID: &firstSeg, VehicleType: "汽车吊", Quantity: 1},
			{ID: 2, SegmentID: &secondSeg, VehicleType: "汽车吊", Quantity: 1},
		},
	}
	points := livePointsOf(app, map[string]string{"L4530": "5#储能电芯车间东路2"}, mustTime(t, "2026-12-10T10:00:00"))
	if len(points) != 2 {
		t.Fatalf("期望 2 个点位，实际 %d", len(points))
	}
	if points[0].Key == points[1].Key {
		t.Fatalf("同一路两段点位的 key 撞了: %s", points[0].Key)
	}
	if points[0].AtM != 47 || points[1].AtM != 225 {
		t.Fatalf("两段点位里程应各自取段中点 47 / 225，实际 %d / %d", points[0].AtM, points[1].AtM)
	}
}
