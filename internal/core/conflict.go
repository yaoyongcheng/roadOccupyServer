package core

import (
	"encoding/json"
	"strings"
)

// ConflictSeverity 冲突严重度：双方在该路段均为全幅 → SEVERE，其余 → GENERAL。
type ConflictSeverity string

const (
	SeverityGeneral ConflictSeverity = "GENERAL"
	SeveritySevere  ConflictSeverity = "SEVERE"
)

func (s ConflictSeverity) Label() string {
	switch s {
	case SeveritySevere:
		return "严重"
	case SeverityGeneral:
		return "一般"
	}
	return string(s)
}

// ConflictGroup 同一日期、同一条路段上互相冲突的一组申请。
type ConflictGroup struct {
	Key          string
	Date         Date
	FeatureID    string
	Severity     ConflictSeverity
	Applications []*Application
	MaxOverlap   int
}

// Key 冲突分组键：2026-12-08__L4526。
func (g ConflictGroup) GroupKey() string { return string(g.Date) + "__" + g.FeatureID }

// OverlapText 重叠时长文本：45 -> 重叠 45 分钟；无重叠时为空串。
func (g ConflictGroup) OverlapText() string {
	if g.MaxOverlap <= 0 {
		return ""
	}
	return "重叠 " + itoaInt(g.MaxOverlap) + " 分钟"
}

// ReadChanges 解析 application_history.changes_json，异常时返回空列表（对应 Java 的容错读取）。
func ReadChanges(raw *string) []HistoryChangeVO {
	changes := make([]HistoryChangeVO, 0)
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return changes
	}
	if err := json.Unmarshal([]byte(*raw), &changes); err != nil {
		return make([]HistoryChangeVO, 0)
	}
	if changes == nil {
		return make([]HistoryChangeVO, 0)
	}
	return changes
}

func itoaInt(value int) string {
	if value == 0 {
		return "0"
	}
	negative := value < 0
	if negative {
		value = -value
	}
	buf := make([]byte, 0, 12)
	for value > 0 {
		buf = append([]byte{byte('0' + value%10)}, buf...)
		value /= 10
	}
	if negative {
		return "-" + string(buf)
	}
	return string(buf)
}
