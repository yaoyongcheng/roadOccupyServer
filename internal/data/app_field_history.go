package data

import (
	"context"
	"strings"
)

// ApplicationFieldHistoryLimit 申请表单历史填写候选项的最大条数（每个字段）。
const ApplicationFieldHistoryLimit = 20

// ApplicationFieldHistory 当前用户历史填写过的表单字段值（最新在前）。
type ApplicationFieldHistory struct {
	UnitShorts     []string
	ApplicantUnits []string
	Contacts       []string
	Phones         []string
}

// ListApplicationFieldHistory 按用户聚合历史单据里的申请单位、联系人、联系电话，
// 供移动端申请表单做「输入即模糊匹配历史候选项」的辅助提示（仅提示，不做校验限制）。
func ListApplicationFieldHistory(ctx context.Context, ex Ex, ownerID int64, limit int) (*ApplicationFieldHistory, error) {
	if limit <= 0 {
		limit = ApplicationFieldHistoryLimit
	}
	result := &ApplicationFieldHistory{
		UnitShorts:     make([]string, 0, limit),
		ApplicantUnits: make([]string, 0, limit),
		Contacts:       make([]string, 0, limit),
		Phones:         make([]string, 0, limit),
	}
	if ownerID <= 0 {
		return result, nil
	}
	query := func(column string) ([]string, error) {
		// column 均为本文件内部固定列名，不接受外部输入
		rows, err := ex.QueryContext(ctx,
			`select `+column+` from occupy_application
			 where project_code = ? and owner_id = ? and trim(`+column+`) <> ''
			 group by `+column+`
			 order by max(updated_at) desc, max(id) desc
			 limit ?`, projectCode(ctx), ownerID, limit)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		items := make([]string, 0, limit)
		seen := make(map[string]bool, limit)
		for rows.Next() {
			var value string
			if err := rows.Scan(&value); err != nil {
				return nil, err
			}
			value = strings.TrimSpace(value)
			if value == "" || seen[value] {
				continue
			}
			seen[value] = true
			items = append(items, value)
			if len(items) >= limit {
				break
			}
		}
		return items, rows.Err()
	}
	var err error
	if result.UnitShorts, err = query("unit_short"); err != nil {
		return nil, err
	}
	if result.ApplicantUnits, err = query("applicant_unit"); err != nil {
		return nil, err
	}
	if result.Contacts, err = query("contact"); err != nil {
		return nil, err
	}
	if result.Phones, err = query("phone"); err != nil {
		return nil, err
	}
	return result, nil
}
