package core

import "testing"

// 占道时间的日期必须按周期起点 18:00 折算，不能直接拿 ApplyDate 拼钟点。
func TestOccupySpanText(t *testing.T) {
	date := func(value string) *Date {
		parsed := Date(value)
		return &parsed
	}
	cases := []struct {
		name string
		app  Application
		want string
		slot string
	}{
		{
			// 1128：周期 12-13 18:00 → 12-14 18:00，14:25 落在结束日
			name: "跨日单据的上午钟点属于结束日",
			app: Application{
				ApplyDate: "2026-12-13", ApplyEndDate: date("2026-12-14"),
				StartTime: "14:25", EndTime: "18:00",
			},
			want: "2026-12-14 14:25–18:00",
			slot: "12-14 14:25–18:00",
		},
		{
			// 整天周期单：18:00 起点算起始日，终点 18:00 算结束日
			name: "18:00 到次日 18:00 的整周期",
			app: Application{
				ApplyDate: "2026-12-14", ApplyEndDate: date("2026-12-15"),
				StartTime: "18:00", EndTime: "18:00",
			},
			want: "2026-12-14 18:00–2026-12-15 18:00",
			slot: "12-14 18:00–12-15 18:00",
		},
		{
			// 老单据没有 ApplyEndDate：ApplyDate 就是占用日，原样落在这天
			name: "同日老单据",
			app: Application{
				ApplyDate: "2026-12-08",
				StartTime: "08:00", EndTime: "18:00",
			},
			want: "2026-12-08 08:00–18:00",
			slot: "12-08 08:00–18:00",
		},
		{
			// 22:00 → 次日 02:00：起点在起始日，终点跨到结束日
			name: "跨零点作业",
			app: Application{
				ApplyDate: "2026-12-13", ApplyEndDate: date("2026-12-14"),
				StartTime: "22:00", EndTime: "02:00",
			},
			want: "2026-12-13 22:00–2026-12-14 02:00",
			slot: "12-13 22:00–12-14 02:00",
		},
		{
			name: "缺钟点时退回原始写法",
			app: Application{
				ApplyDate: "2026-12-14",
			},
			want: "–",
			slot: "",
		},
	}
	for _, item := range cases {
		if got := item.app.OccupySpanText(); got != item.want {
			t.Errorf("%s: OccupySpanText = %q, want %q", item.name, got, item.want)
		}
		if item.slot != "" {
			if got := item.app.SlotText(); got != item.slot {
				t.Errorf("%s: SlotText = %q, want %q", item.name, got, item.slot)
			}
		}
	}
}
