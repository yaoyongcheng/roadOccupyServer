package core

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

/* ------------------------------- 展示文本 ------------------------------- */

// Chainage 里程桩号：123 => K0+123。
func Chainage(meters int) string {
	safe := meters
	if safe < 0 {
		safe = 0
	}
	return fmt.Sprintf("K%d+%03d", safe/1000, safe%1000)
}

// SegmentText 路段文本：道路名 K0+000～K0+060 约 60m。
func SegmentText(road *Road, startM, endM int) string {
	length := endM - startM
	if length < 0 {
		length = 0
	}
	name := "未知道路"
	if road != nil {
		name = road.Name
	}
	return fmt.Sprintf("%s %s～%s 约 %dm", name, Chainage(startM), Chainage(endM), length)
}

func OccupyText(t OccupyType) string {
	if t == "" {
		return "未选"
	}
	return t.Label()
}

var shortTable = [][2]string{
	{"中建三局钢构", "钢构"},
	{"中建三局安装", "安装"},
	{"中建三局", "三局"},
	{"浙江建工", "浙建"},
	{"上海宝冶", "宝冶"},
	{"江苏南通", "南通"},
	{"华西屋面", "华西"},
	{"广东电白", "电白"},
	{"安徽送变电", "送变电"},
	{"场保部", "场保"},
}

// GuessShort 单位简称推断，与前端 guessShort 一致。
func GuessShort(unit string) string {
	if unit == "" {
		return "单位"
	}
	for _, row := range shortTable {
		if strings.Contains(unit, row[0]) {
			return row[1]
		}
	}
	compact := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\n', '\v', '\f', '\r':
			return -1
		}
		return r
	}, unit)
	if compact == "" {
		return "单位"
	}
	runes := []rune(compact)
	if len(runes) > 2 {
		runes = runes[:2]
	}
	return string(runes)
}

/* -------------------------------- 时间 -------------------------------- */

var hmPattern = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

const endOfDay = "24:00"

func IsValidTime(hm string) bool { return hmPattern.MatchString(hm) }

func IsValidEndTime(hm string) bool { return IsValidTime(hm) || hm == endOfDay }

// ToMinutes 转为当日分钟数，24:00 => 1440。
func ToMinutes(hm string) int {
	value := strings.TrimSpace(hm)
	if value == "" {
		return 0
	}
	if value == endOfDay {
		return 24 * 60
	}
	parts := strings.Split(value, ":")
	hour, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0
	}
	minute := 0
	if len(parts) > 1 {
		if parsed, err := strconv.Atoi(parts[1]); err == nil {
			minute = parsed
		}
	}
	return hour*60 + minute
}

// OverlapMinutes 两个时段在同一天的重叠分钟数。
func OverlapMinutes(startA, endA, startB, endB string) int {
	from := ToMinutes(startA)
	if other := ToMinutes(startB); other > from {
		from = other
	}
	to := ToMinutes(endA)
	if other := ToMinutes(endB); other < to {
		to = other
	}
	if to-from < 0 {
		return 0
	}
	return to - from
}

/* ------------------------------ 跨日时段 ------------------------------ */

// instantAt 把 yyyy-MM-dd + HH:mm 合成绝对时刻；"24:00" 自动落到次日零点。
func instantAt(date string, hm string) time.Time {
	base, err := time.Parse("2006-01-02", strings.TrimSpace(date))
	if err != nil {
		return time.Time{}
	}
	return base.Add(time.Duration(ToMinutes(hm)) * time.Minute)
}

// SlotStart 单据时段的起点时刻。
func (a *Application) SlotStart() time.Time {
	return instantAt(string(a.ApplyDate), a.StartTime)
}

// SlotEnd 单据时段的终点时刻；跨日单据落在 ApplyEndDate 上，未跨日则落在 ApplyDate。
func (a *Application) SlotEnd() time.Time {
	if a.ApplyEndDate != nil && !a.ApplyEndDate.IsZero() {
		return instantAt(string(*a.ApplyEndDate), a.EndTime)
	}
	return instantAt(string(a.ApplyDate), a.EndTime)
}

// SlotOverlapMinutes 两张单据的真实重叠分钟数，跨日也成立。
func SlotOverlapMinutes(a, b *Application) int {
	startA, endA := a.SlotStart(), a.SlotEnd()
	startB, endB := b.SlotStart(), b.SlotEnd()
	if startA.IsZero() || endA.IsZero() || startB.IsZero() || endB.IsZero() {
		return 0
	}
	from := startA
	if startB.After(from) {
		from = startB
	}
	to := endA
	if endB.Before(to) {
		to = endB
	}
	if diff := int(to.Sub(from).Minutes()); diff > 0 {
		return diff
	}
	return 0
}

// SlotText 时段文案：占道钟点折算到真实日期（与 OccupySpanText 同口径），
// 只去掉年份让列表里更紧凑：同日 "12-14 14:25–18:00"；跨零点 "12-13 22:00–12-14 02:00"。
func (a *Application) SlotText() string {
	window, ok := a.OccupyWindow()
	if !ok {
		if a.ApplyEndDate != nil && !a.ApplyEndDate.IsZero() {
			return shortDate(string(a.ApplyDate)) + " " + a.StartTime + "–" +
				shortDate(string(*a.ApplyEndDate)) + " " + a.EndTime
		}
		return PeriodLabel(a.StartTime, a.EndTime)
	}
	startDate := shortDate(window.Start.Format(DateLayout))
	endDate := shortDate(window.End.Format(DateLayout))
	startHM := window.Start.Format("15:04")
	endHM := window.End.Format("15:04")
	if startDate == endDate {
		return startDate + " " + startHM + "–" + endHM
	}
	return startDate + " " + startHM + "–" + endDate + " " + endHM
}

// shortDate 2026-12-08 -> 12-08
func shortDate(date string) string {
	trimmed := strings.TrimSpace(date)
	if len(trimmed) >= 10 {
		return trimmed[5:10]
	}
	return trimmed
}

// EndDateTime 占道实际结束时刻：24:00 视为次日 00:00。
func EndDateTime(date Date, endHM string) time.Time {
	day, err := time.Parse(DateLayout, string(date))
	if err != nil {
		day = time.Now()
	}
	if endHM == endOfDay {
		return day.AddDate(0, 0, 1)
	}
	hm, err := time.Parse("15:04", strings.TrimSpace(endHM))
	if err != nil {
		return day
	}
	return time.Date(day.Year(), day.Month(), day.Day(), hm.Hour(), hm.Minute(), 0, 0, day.Location())
}

func PeriodLabel(start, end string) string { return start + "–" + end }

/* -------------------------------- 字典 -------------------------------- */

var Purposes = []string{"钢结构吊装", "混凝土浇筑", "构件卸车", "材料堆放", "其他"}

// VehicleTypes 是可选的车辆类型，与设计稿一致（登高车）。
var VehicleTypes = []string{"汽车吊", "天泵", "随车吊", "地泵", "登高车", "其他"}

// legacyVehicleTypes 是历史单据里出现过、现已不再可选，但校验仍需放行的类型，
// 否则老单据保存/重提会被判成「车辆类型不在可选范围内」。
var legacyVehicleTypes = []string{"混凝土泵车"}

var SafetyMeasures = []string{"交通警示标志", "警戒线", "指挥人员", "夜间红灯", "围栏栏杆", "路锥", "其他"}

var RejectPresets = []string{"时段不合适", "路段已被占用", "用途与总平面冲突", "资料不全"}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func IsValidPurpose(purpose string) bool     { return contains(Purposes, purpose) }
func IsValidVehicleType(t string) bool {
	return contains(VehicleTypes, t) || contains(legacyVehicleTypes, t)
}
func IsValidMeasure(measure string) bool     { return contains(SafetyMeasures, measure) }
