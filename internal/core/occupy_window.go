package core

import (
	"strings"
	"time"
)

/*
 * 占道时间 vs 申请时段
 *
 * 申请时段：单据的周期（「某日 18:00 → 次日 18:00」），只由 ApplyDate / ApplyEndDate 决定，
 * 说明这单属于哪个 24 小时周期。
 *
 * 占道时间：单据上真正占用的起止钟点，存在 StartTime / EndTime 里，页面「占道时间」那一行
 * 显示的就是它，必然落在申请时段窗口内。
 *
 * 冲突判定用占道时间（StartTime/EndTime），不是申请时段（18:00 → 次日 18:00）：
 * 同一周期里两张单的占道时间可以完全错开，用周期判会把它们误判成冲突。
 */

// OccupyWindow 一段占道时间，左闭右开。
type OccupyWindow struct {
	Start time.Time
	End   time.Time
}

// ShiftWindowStart 申请时段的起点钟点。
//
// 产品口径里申请时段恒为「某日 18:00 → 次日 18:00」（前端 utils/form.ts 的 SHIFT_START/SHIFT_END），
// 单据上只存了日期，钟点存的是占道时间的起止。所以把占道时间的钟点折算到具体哪一天时，
// 必须按 18:00 这个周期起点判断：早于 18:00 的时刻属于结束日 —— 这也是详情页
// 「占道时间」那一行的显示口径（前端 occupySpanText 用 shiftCycleWindow）。
const ShiftWindowStart = "18:00"

// SlotInstant 把 yyyy-MM-dd + HH:mm 合成绝对时刻；"24:00" 落在次日零点。
func SlotInstant(date, hm string) time.Time {
	return instantAt(date, hm)
}

// VehicleInstant 把钟点落到跨日窗口的正确一天上。
//
// 窗口可能是「当日 18:00 → 次日 18:00」：早于窗口起点的时刻属于次日；
// 终点侧用 asEnd，钟点恰好等于起点也算次日（否则次日 18:00 会被算回当日 18:00）。
func VehicleInstant(date, endDate, windowStart, hm string, asEnd bool) time.Time {
	if strings.TrimSpace(endDate) == "" {
		return instantAt(date, hm)
	}
	minutes, startMinutes := ToMinutes(hm), ToMinutes(windowStart)
	if minutes < startMinutes || (asEnd && minutes == startMinutes) {
		return instantAt(endDate, hm)
	}
	return instantAt(date, hm)
}

// OccupyWindow 单据的占道时间窗口：占道时间的起止钟点，按申请时段的周期折算到具体日期。
//
// 跨日单据（ApplyEndDate 非空）的窗口是「某日 18:00 → 次日 18:00」，因此 09:08–18:00
// 落在结束日的 09:08–18:00；同日单据直接落在申请日。
func (a *Application) OccupyWindow() (OccupyWindow, bool) {
	endDate := ""
	if a.ApplyEndDate != nil && !a.ApplyEndDate.IsZero() {
		endDate = string(*a.ApplyEndDate)
	}
	// 同日单据的结束日期就是申请日
	if endDate == "" {
		endDate = string(a.ApplyDate)
	}
	startHM := strings.TrimSpace(a.StartTime)
	endHM := strings.TrimSpace(a.EndTime)
	if a.ApplyDate.IsZero() || startHM == "" || endHM == "" {
		return OccupyWindow{}, false
	}
	start := VehicleInstant(string(a.ApplyDate), endDate, ShiftWindowStart, startHM, false)
	end := VehicleInstant(string(a.ApplyDate), endDate, ShiftWindowStart, endHM, true)
	if start.IsZero() || end.IsZero() || !end.After(start) {
		return OccupyWindow{}, false
	}
	return OccupyWindow{Start: start, End: end}, true
}

// OccupySpanText 占道时间文案：把 StartTime / EndTime 按申请周期的 18:00 起点
// 折算到真实日期，与前端 utils/time.ts 的 occupySpanText 同口径。
//
// 不能直接把 ApplyDate 和 StartTime 拼在一起：跨日单据（ApplyEndDate 非空）的
// ApplyDate 是周期起点（某日 18:00），18:00 之前的钟点实际落在结束日上，
// 拼出来就会像 1128 那样显示成「2026-12-13 14:25」，比真实占道日早一天。
//
// 同日 "2026-12-14 14:25–18:00"；跨零点 "2026-12-13 22:00–2026-12-14 02:00"。
func (a *Application) OccupySpanText() string {
	window, ok := a.OccupyWindow()
	if !ok {
		// 起止钟点缺失或倒挂（老数据）时退回原始写法，至少不丢信息
		if a.ApplyEndDate != nil && !a.ApplyEndDate.IsZero() {
			return string(a.ApplyDate) + " " + strings.TrimSpace(a.StartTime) + "–" +
				string(*a.ApplyEndDate) + " " + strings.TrimSpace(a.EndTime)
		}
		return strings.TrimSpace(a.StartTime) + "–" + strings.TrimSpace(a.EndTime)
	}
	startDate := window.Start.Format(DateLayout)
	endDate := window.End.Format(DateLayout)
	startHM := window.Start.Format("15:04")
	endHM := window.End.Format("15:04")
	if startDate == endDate {
		return startDate + " " + startHM + "–" + endHM
	}
	return startDate + " " + startHM + "–" + endDate + " " + endHM
}

// OccupyWindowsOn 该单在指定路段上的占道时间段。
//
// 占道时间是单据级字段（不按路段细分），所以只要这单确实占这条路段，就返回同一个窗口；
// 不占这条路段（或占道时间缺失）时返回空切片。
func (a *Application) OccupyWindowsOn(featureID string) []OccupyWindow {
	if featureID == "" {
		return nil
	}
	if _, ok := a.TypeOn(featureID); !ok {
		return nil
	}
	window, ok := a.OccupyWindow()
	if !ok {
		return nil
	}
	return []OccupyWindow{window}
}

// OccupiesPeriod 该单在「某日 startHM–endHM」这段查询窗口内是否占道。
//
// 结束钟点不晚于开始钟点时按跨日窗口解释（当日 start → 次日 end），
// 总图、一键审批都按这个口径取单：比的是占道时间（含「18:00 → 次日 18:00」这种
// 整天周期单），不是 StartTime/EndTime 的裸钟点——裸钟点会把 18:00–18:00 的周期单
// 算成 0 分钟重叠，整张单在各时段里都查不出来。
func (a *Application) OccupiesPeriod(date Date, startHM, endHM string) bool {
	window, ok := a.OccupyWindow()
	if !ok {
		return false
	}
	period, ok := PeriodWindow(date, startHM, endHM)
	if !ok {
		return false
	}
	return WindowOverlapMinutes([]OccupyWindow{window}, []OccupyWindow{period}) > 0
}

// PeriodWindow 查询时段折算成绝对时间窗口。
//
// 结束钟点不晚于开始钟点时按跨日窗口解释（当日 start → 次日 end）：
// 总图的申请时段就是「当日 18:00 → 次日 18:00」，起止钟点相同。
func PeriodWindow(date Date, startHM, endHM string) (OccupyWindow, bool) {
	start := SlotInstant(string(date), startHM)
	end := SlotInstant(string(date), endHM)
	if start.IsZero() || end.IsZero() {
		return OccupyWindow{}, false
	}
	if !end.After(start) {
		// 同一钟点落在次日（18:00 → 次日 18:00），直接加 24 小时，不能截到次日零点
		end = start.Add(24 * time.Hour)
	}
	return OccupyWindow{Start: start, End: end}, true
}

// WindowOverlapMinutes 两组占道时间段之间最大的重叠分钟数，没有重叠返回 0。
func WindowOverlapMinutes(left, right []OccupyWindow) int {
	best := 0
	for _, a := range left {
		for _, b := range right {
			from, to := a.Start, a.End
			if b.Start.After(from) {
				from = b.Start
			}
			if b.End.Before(to) {
				to = b.End
			}
			if minutes := int(to.Sub(from).Minutes()); minutes > best {
				best = minutes
			}
		}
	}
	return best
}

// OccupyOverlapMinutes 两张单据在同一条路段上的占道时间重叠分钟数。
func OccupyOverlapMinutes(a, b *Application, featureID string) int {
	if a == nil || b == nil {
		return 0
	}
	return WindowOverlapMinutes(a.OccupyWindowsOn(featureID), b.OccupyWindowsOn(featureID))
}
