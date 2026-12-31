package data

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"
)

// ReasonHistoryLimit 每个用户最多保留的申请原因条数。
const ReasonHistoryLimit = 5

// ListReasonHistory 读取用户最近使用的申请原因（最新在前）。
func ListReasonHistory(ctx context.Context, ex Ex, userID int64, limit int) ([]string, error) {
	if limit <= 0 {
		limit = ReasonHistoryLimit
	}
	rows, err := ex.QueryContext(ctx,
		`select reason from user_reason_history where project_code = ? and user_id = ? order by used_at desc, id desc limit ?`,
		projectCode(ctx), userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]string, 0, limit)
	for rows.Next() {
		var reason string
		if err := rows.Scan(&reason); err != nil {
			return nil, err
		}
		items = append(items, reason)
	}
	return items, rows.Err()
}

// RecordReasonHistory 记录一次申请原因：按用户 + 原因去重并刷新使用时间，
// 随后只保留最新 ReasonHistoryLimit 条，自动淘汰更旧的记录。
func RecordReasonHistory(ctx context.Context, ex Ex, userID int64, reason string, now time.Time) error {
	reason = strings.TrimSpace(reason)
	if userID <= 0 || reason == "" {
		return nil
	}
	// 与 occupy_application.reason 字段宽度保持一致
	if utf8.RuneCountInString(reason) > 500 {
		reason = string([]rune(reason)[:500])
	}
	if _, err := ex.ExecContext(ctx,
		`insert into user_reason_history (project_code, user_id, reason, used_at, created_at)
		 values (?, ?, ?, ?, ?)
		 on duplicate key update used_at = values(used_at)`,
		projectCode(ctx), userID, reason, now, now); err != nil {
		return err
	}
	_, err := ex.ExecContext(ctx,
		`delete from user_reason_history
		 where project_code = ? and user_id = ?
		   and id not in (
		     select id from (
		       select id from user_reason_history
		       where project_code = ? and user_id = ?
		       order by used_at desc, id desc
		       limit ?
		     ) keep_rows
		   )`,
		projectCode(ctx), userID, projectCode(ctx), userID, ReasonHistoryLimit)
	return err
}
