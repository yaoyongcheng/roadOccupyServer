package svc

import (
	"fmt"
	"testing"
	"time"

	"roadoccupy.local/server/internal/core"
)

// TestShiftDateIssue 边界表：申请周期（某日 18:00 → 次日 18:00）的可申请判断
// 必须与前端 shiftDateIssue 一致 —— 16:00 前「昨日周期」仍可选，16:00 整关闭，
// 18:00 后连昨日也退出可选范围。
func TestShiftDateIssue(t *testing.T) {
	const today = "2026-12-09" // 周三
	day := func(offset int) core.Date {
		base := time.Date(2026, 12, 9, 0, 0, 0, 0, time.Local)
		return core.DateOf(base.AddDate(0, 0, offset))
	}
	cases := []struct {
		clock string
		date  core.Date
		want  string
	}{
		// ---- 今天 16:00 之前：昨天的周期（12/8 18:00 → 12/9 18:00）仍可申请 ----
		{"09:05", day(-1), ""},
		{"09:05", day(-2), "不能选择更早的周期"},
		{"09:05", day(0), ""},
		{"09:05", day(1), ""},
		{"09:05", day(2), ""},
		{"15:59", day(-1), ""},
		{"15:59", day(-2), "不能选择更早的周期"},

		// ---- 16:00 整 / 之后：昨日周期按「结束日 16:00 关闭」退出 ----
		{"16:00", day(-1), "已过 16:00，请选择下一个周期"},
		{"16:01", day(-1), "已过 16:00，请选择下一个周期"},
		{"17:59", day(-1), "已过 16:00，请选择下一个周期"},
		{"16:00", day(0), ""},
		{"17:59", day(1), ""},
		{"17:59", day(2), ""},

		// ---- 18:00 整 / 之后：昨日周期本身已结束，下界推进到今天 ----
		{"18:00", day(-1), "已过 18:00，请选择下一个周期"},
		{"18:00", day(-2), "已过 18:00，请选择下一个周期"},
		{"18:00", day(0), ""},
		{"18:00", day(1), ""},
		{"23:30", day(0), ""},
	}
	for _, c := range cases {
		var hh, mm int
		fmt.Sscanf(c.clock, "%d:%d", &hh, &mm)
		now := time.Date(2026, 12, 9, hh, mm, 0, 0, time.Local)
		if got := shiftDateIssue(c.date, now); got != c.want {
			t.Errorf("%s 申请 %s：want %q, got %q", c.clock, c.date, c.want, got)
		}
	}
	_ = today
}

// TestShiftEarliestDate 下界只受 18:00 影响，与 16:00 无关。
func TestShiftEarliestDate(t *testing.T) {
	at := func(hh, mm int) time.Time { return time.Date(2026, 12, 9, hh, mm, 0, 0, time.Local) }
	cases := []struct {
		now  time.Time
		want core.Date
	}{
		{at(0, 0), "2026-12-08"},
		{at(9, 5), "2026-12-08"},
		{at(15, 59), "2026-12-08"},
		{at(16, 0), "2026-12-08"},
		{at(17, 59), "2026-12-08"},
		{at(18, 0), "2026-12-09"},
		{at(23, 59), "2026-12-09"},
	}
	for _, c := range cases {
		if got := shiftEarliestDate(c.now); got != c.want {
			t.Errorf("%s 下界：want %s, got %s", c.now.Format("15:04"), c.want, got)
		}
	}
}
