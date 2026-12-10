package data

import (
	"database/sql"

	"roadoccupy.local/server/internal/core"
)

func strOf(n sql.NullString) string {
	if n.Valid {
		return n.String
	}
	return ""
}

func strPtr(n sql.NullString) *string {
	if !n.Valid {
		return nil
	}
	value := n.String
	return &value
}

func int64Ptr(n sql.NullInt64) *int64 {
	if !n.Valid {
		return nil
	}
	value := n.Int64
	return &value
}

func stampOf(n sql.NullTime) *core.Timestamp {
	if !n.Valid {
		return nil
	}
	return core.Stamp(n.Time)
}

func dateOf(n sql.NullTime) core.Date {
	if !n.Valid {
		return ""
	}
	return core.DateOf(n.Time)
}

func boolOf(n sql.NullBool) bool { return n.Valid && n.Bool }

func floatOf(n sql.NullFloat64) float64 {
	if n.Valid {
		return n.Float64
	}
	return 0
}

func nullableString(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func nullableStamp(value *core.Timestamp) any {
	if value == nil {
		return nil
	}
	return value.Time
}

func nullableID(value *int64) any {
	if value == nil {
		return nil
	}
	return *value
}

func nullableDate(value *core.Date) any {
	if value == nil || value.IsZero() {
		return nil
	}
	return string(*value)
}

func nullableOccupyType(value *core.OccupyType) any {
	if value == nil {
		return nil
	}
	return string(*value)
}

func nullableAction(value *core.ApprovalAction) any {
	if value == nil {
		return nil
	}
	return string(*value)
}

func stampValue(value core.Timestamp) any { return value.Time }

// lowerExpr 与 Java 侧 cb.lower 生成的 SQL 一致。
const lowerExpr = "lower(%s)"
