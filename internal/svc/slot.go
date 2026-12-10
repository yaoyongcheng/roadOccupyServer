package svc

import (
	"strings"
	"time"

	"roadoccupy.local/server/internal/core"
)

// slotInstant 把 yyyy-MM-dd + HH:mm 合成绝对时刻；"24:00" 落在次日零点。
func slotInstant(date, hm string) time.Time {
	base, err := time.Parse("2006-01-02", strings.TrimSpace(date))
	if err != nil {
		return time.Time{}
	}
	return base.Add(time.Duration(core.ToMinutes(hm)) * time.Minute)
}

// vehicleInstant 把车辆时刻落到跨日窗口的正确一天上。
//
// 窗口可能是「当日 18:00 → 次日 18:00」：早于窗口起点的时刻属于次日；
// 终点侧用 asEnd，起点本身也算次日（否则次日 18:00 会被算回当日 18:00）。
func vehicleInstant(date, endDate, windowStart, hm string, asEnd bool) time.Time {
	if strings.TrimSpace(endDate) == "" {
		return slotInstant(date, hm)
	}
	minutes, startMinutes := core.ToMinutes(hm), core.ToMinutes(windowStart)
	if minutes < startMinutes || (asEnd && minutes == startMinutes) {
		return slotInstant(endDate, hm)
	}
	return slotInstant(date, hm)
}

// nextDate 返回某日期的次日，格式 yyyy-MM-dd。
func nextDate(date core.Date) core.Date {
	parsed, err := time.Parse("2006-01-02", string(date))
	if err != nil {
		return date
	}
	return core.DateOf(parsed.AddDate(0, 0, 1))
}

// prevDate 返回某日期的前一日，格式 yyyy-MM-dd。
func prevDate(date core.Date) core.Date {
	parsed, err := time.Parse("2006-01-02", string(date))
	if err != nil {
		return date
	}
	return core.DateOf(parsed.AddDate(0, 0, -1))
}

/* ------------------------- 申请周期（某日 18:00 → 次日 18:00） ------------------------- */

// shiftEarliestDate 当前时刻仍可申请的最早周期起点。
//
// 与前端 earliestShiftDate 同口径：18:00 之前「昨天的周期」还没结束（终点在今天的 18:00），
// 所以最早能选昨天；18:00 之后昨天的周期已经结束，只能从今天起选。
// 注意这里判的是「日期下界」，不能用「早于今天」一刀切 —— 那会把 16:00 前
// 本来还开放的昨日周期误判成过期。
func shiftEarliestDate(now time.Time) core.Date {
	today := core.DateOf(now)
	if now.Hour() >= 18 {
		return today
	}
	return prevDate(today)
}

// shiftClosed 周期在「结束日当天 16:00」关闭。
//
// 周期起点是 date，结束日是 date 的次日；只有当结束日正好是今天时才有这个关闭点，
// 其余周期（今天起、明天起）都还开着。与前端 isShiftClosed 同口径。
func shiftClosed(date core.Date, now time.Time) bool {
	if nextDate(date) != core.DateOf(now) {
		return false
	}
	return now.Hour() >= 16
}

// shiftDateIssue 申请周期能不能提交：空串表示可申请，否则返回给用户看的文案。
// 与前端 utils/time.ts 的 shiftDateIssue 一一对应，保证「前端可选」⊆「接口放行」。
func shiftDateIssue(date core.Date, now time.Time) string {
	if string(date) < string(shiftEarliestDate(now)) {
		if now.Hour() >= 18 {
			return "已过 18:00，请选择下一个周期"
		}
		return "不能选择更早的周期"
	}
	if shiftClosed(date, now) {
		return "已过 16:00，请选择下一个周期"
	}
	return ""
}

// slotDates 单据时段覆盖的日期：同日只有一天，跨日含次日。
// 冲突判定的候选池按天装载，跨日单据必须把两天都算上，否则「昨天起跨到今天」的单
// 与「今天的单」之间只能单向判出冲突。
func slotDates(app *core.Application) []core.Date {
	if app.ApplyEndDate == nil || app.ApplyEndDate.IsZero() || *app.ApplyEndDate == app.ApplyDate {
		return []core.Date{app.ApplyDate}
	}
	if string(*app.ApplyEndDate) < string(app.ApplyDate) {
		return []core.Date{app.ApplyDate}
	}
	dates := make([]core.Date, 0, 2)
	for date := app.ApplyDate; string(date) <= string(*app.ApplyEndDate); date = nextDate(date) {
		dates = append(dates, date)
		if len(dates) >= 8 {
			break
		}
	}
	return dates
}

// mergePools 合并多天的候选池并去重（同一张单可能同时出现在两天的池子里）。
func mergePools(groups ...[]*core.Application) []*core.Application {
	total := 0
	for _, group := range groups {
		total += len(group)
	}
	merged := make([]*core.Application, 0, total)
	seen := make(map[int64]bool, total)
	for _, group := range groups {
		for _, app := range group {
			if app == nil || seen[app.ID] {
				continue
			}
			seen[app.ID] = true
			merged = append(merged, app)
		}
	}
	return merged
}

// slotTextOf 已保存单据的时段文案，跨日时带上日期。
func slotTextOf(app *core.Application) string {
	if app.ApplyEndDate != nil && !app.ApplyEndDate.IsZero() {
		return string(app.ApplyDate) + " " + app.StartTime + "–" + string(*app.ApplyEndDate) + " " + app.EndTime
	}
	return app.StartTime + "–" + app.EndTime
}

// requestSlotText 提交内容的时段文案，与 slotTextOf 同口径，便于差异比较。
func requestSlotText(req *ApplicationSaveRequest) string {
	endDate := strings.TrimSpace(req.ApplyEndDate)
	if endDate != "" {
		return strings.TrimSpace(req.ApplyDate) + " " + req.StartTime + "–" + endDate + " " + req.EndTime
	}
	return req.StartTime + "–" + req.EndTime
}
