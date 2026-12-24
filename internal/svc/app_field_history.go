package svc

import (
	"context"

	"roadoccupy.local/server/internal/core"
	"roadoccupy.local/server/internal/data"
)

// FieldHistory 当前用户历史单据里填过的申请单位 / 联系人 / 联系电话，
// 作为移动端申请表单的模糊匹配候选项（仅辅助提示）。
func (s *ApplicationService) FieldHistory(ctx context.Context, user *core.Principal) (*core.ApplicationFieldHistoryVO, error) {
	var history *data.ApplicationFieldHistory
	err := s.store.Read(ctx, func(ex data.Ex) error {
		found, err := data.ListApplicationFieldHistory(ctx, ex, user.ID, data.ApplicationFieldHistoryLimit)
		if err != nil {
			return err
		}
		history = found
		return nil
	})
	if err != nil {
		return nil, err
	}
	if history == nil {
		history = &data.ApplicationFieldHistory{}
	}
	out := &core.ApplicationFieldHistoryVO{
		UnitShorts:     nonNilStrings(history.UnitShorts),
		ApplicantUnits: nonNilStrings(history.ApplicantUnits),
		Contacts:       nonNilStrings(history.Contacts),
		Phones:         nonNilStrings(history.Phones),
	}
	return out, nil
}

func nonNilStrings(items []string) []string {
	if items == nil {
		return []string{}
	}
	return items
}
