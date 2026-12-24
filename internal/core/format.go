package core

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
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

// 已知单位的四字别名表：保留「地域/品牌 + 业务特征」这一类最能区分彼此的信息。
// 匹配顺序从具体到笼统：先命中的优先（如「中建三局钢构」先于「中建三局」）。
var unitAliasTable = [][2]string{
	{"中建三局钢构", "三局钢构"},
	{"中建三局安装", "三局安装"},
	{"中建三局劳务", "三局劳务"},
	{"中建三局", "中建三局"},
	{"浙江建工混凝土", "浙江建工"},
	{"浙江建工", "浙江建工"},
	{"上海宝冶构件", "上海宝冶"},
	{"上海宝冶", "上海宝冶"},
	{"江苏南通劳务", "南通劳务"},
	{"江苏南通", "南通劳务"},
	{"华西屋面", "华西屋面"},
	{"广东电白", "广东电白"},
	{"安徽送变电", "安徽送变"},
	{"场保部", "场保部门"},
}

// UnitAliasResolve 为一笔申请确定四字单位别名：
//   - 同一完整单位名此前已落库过别名时直接沿用，保证历史单据展示一致；
//   - 新单位名生成一个未被其它单位占用的四字别名（existing: 单位全称 -> 已用别名）；
//   - 完整单位名保留在原字段 applicant_unit，不会被别名覆盖。
func UnitAliasResolve(unit string, existing map[string]string) string {
	unit = strings.TrimSpace(unit)
	if unit == "" {
		unit = "申请单位"
	}
	if alias, ok := existing[unit]; ok && utf8.RuneCountInString(alias) == 4 {
		return alias
	}
	taken := make(map[string]bool, len(existing))
	for _, alias := range existing {
		if utf8.RuneCountInString(alias) == 4 {
			taken[alias] = true
		}
	}
	return UnitAlias(unit, taken)
}

// compactUnit 去掉空白与常见标点，只留下单位名称的有效字符。
func compactUnit(unit string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\n', '\v', '\f', '\r', '　', '(', ')', '（', '）', '[', ']', '【', '】',
			'<', '>', '《', '》', '·', '・', '.', ',', '，', '。', '、', '-', '_', '/', '\\', '|', '\'', '"':
			return -1
		}
		return r
	}, strings.TrimSpace(unit))
}

// fitAlias4 把任意候选裁成恰好四个字符（不足时用「单位」补齐，最后截到 4 字）。
func fitAlias4(value string) string {
	runes := []rune(value)
	if len(runes) == 4 {
		return value
	}
	if len(runes) > 4 {
		return string(runes[:4])
	}
	pad := []rune("单位单")
	for i := 0; len(runes) < 4; i += 1 {
		runes = append(runes, pad[i%len(pad)])
	}
	return string(runes)
}

// aliasCandidates 按可读性从高到低给出候选四字别名（用于去重时依次尝试）。
func aliasCandidates(unit string) []string {
	compact := compactUnit(unit)
	if compact == "" {
		return []string{"申请单位"}
	}
	candidates := make([]string, 0, 10)
	add := func(value string) {
		alias := fitAlias4(value)
		for _, existing := range candidates {
			if existing == alias {
				return
			}
		}
		candidates = append(candidates, alias)
	}
	// 1) 已知单位优先用人工整理的、语义清晰的别名
	for _, row := range unitAliasTable {
		if strings.Contains(compact, row[0]) {
			add(row[1])
		}
	}
	runes := []rune(compact)
	if len(runes) >= 4 {
		// 2) 名称首四字 / 尾四字 / 首尾各两字：尽量保留品牌或业务特征
		add(string(runes[:4]))
		add(string(runes[len(runes)-4:]))
		add(string(runes[:2]) + string(runes[len(runes)-2:]))
		add(string(runes[:1]) + string(runes[len(runes)-3:]))
		add(string(runes[:3]) + string(runes[len(runes)-1]))
		add(string(runes[len(runes)-2:]) + string(runes[:2]))
	} else {
		add(compact + "单位")
	}
	if len(candidates) == 0 {
		add(compact)
	}
	return candidates
}

// UnitAlias 生成单位四字别名：全局唯一、彼此可区分，且同一完整名称总是得到同一别名。
// taken 是其它单位已占用的别名集合；冲突时先用名称里的其它截取方式，再追加可读后缀。
// 返回的别名总是恰好四个字符；完整单位名仍保存在原字段，不被覆盖。
func UnitAlias(unit string, taken map[string]bool) string {
	candidates := aliasCandidates(unit)
	for _, candidate := range candidates {
		if !taken[candidate] {
			return candidate
		}
	}
	base := candidates[0]
	runes := []rune(base)
	prefix := string(runes[:3])
	// 前三字相同的情况下，用可读的干支/方位字做后缀区分；先常用字，再退回 CJK 区顺序查找，
	// 确保只要还有可用的四字组合就一定能得到唯一别名。
	for _, r := range "甲乙丙丁戊己庚辛壬癸子丑寅卯辰巳午未申酉戌亥一二三四五六七八九十东南西北中正新泰安顺发福源鑫" {
		candidate := prefix + string(r)
		if !taken[candidate] {
			return candidate
		}
	}
	for r := rune(0x4e00); r <= 0x9fa5; r += 1 {
		candidate := prefix + string(r)
		if !taken[candidate] {
			return candidate
		}
	}
	return base
}

// UnitShortMaxRunes 申请单位三字名/四字名的最大字符数（与移动端申请页输入限制一致）。
const UnitShortMaxRunes = 4

// UnitShortText 规范化用户在申请页填写的申请单位展示名：去掉首尾空白后必须为 1~4 个字符。
// 第二返回值为 false 表示不合法（空串或超过 4 个字）。
func UnitShortText(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" || utf8.RuneCountInString(value) > UnitShortMaxRunes {
		return "", false
	}
	return value, true
}

// GuessShort 兼容旧调用：返回四字别名（已存在唯一性需求时用 UnitAlias）。
func GuessShort(unit string) string {
	return UnitAlias(unit, nil)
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

func IsValidPurpose(purpose string) bool { return contains(Purposes, purpose) }
func IsValidVehicleType(t string) bool {
	return contains(VehicleTypes, t) || contains(legacyVehicleTypes, t)
}
func IsValidMeasure(measure string) bool { return contains(SafetyMeasures, measure) }
