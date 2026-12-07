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

var VehicleTypes = []string{"汽车吊", "天泵", "随车吊", "地泵", "混凝土泵车", "其他"}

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
func IsValidVehicleType(t string) bool       { return contains(VehicleTypes, t) }
func IsValidMeasure(measure string) bool     { return contains(SafetyMeasures, measure) }
