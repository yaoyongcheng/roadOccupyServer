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
