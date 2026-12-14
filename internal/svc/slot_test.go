package svc

import (
	"testing"

	"roadoccupy.local/server/internal/core"
)

// 处理记录里的「时段」变更文案必须和详情页「占道时间」同口径：
// 跨日单据的 14:25 落在结束日，不能写成周期起点那天。
func TestSlotTextForHistory(t *testing.T) {
	end := core.Date("2026-12-14")
	app := &core.Application{
		ApplyDate:    "2026-12-13",
		ApplyEndDate: &end,
		StartTime:    "14:25",
		EndTime:      "18:00",
	}
	const want = "2026-12-14 14:25–18:00"
	if got := slotTextOf(app); got != want {
		t.Fatalf("slotTextOf = %q, want %q", got, want)
	}

	req := &ApplicationSaveRequest{
		ApplyDate:    "2026-12-13",
		ApplyEndDate: "2026-12-14",
		StartTime:    "14:25",
		EndTime:      "18:00",
	}
	if got := requestSlotText(req); got != want {
		t.Fatalf("requestSlotText = %q, want %q", got, want)
	}

	// 提交内容与已存单据同值时不能产生假的「时段」变更
	if requestSlotText(req) != slotTextOf(app) {
		t.Fatal("同一时段的两种文案不一致，保存会产生假的时段变更")
	}
}
