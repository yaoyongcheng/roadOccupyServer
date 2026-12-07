package svc

import (
	"context"
	"strconv"

	"roadoccupy.local/server/internal/core"
	"roadoccupy.local/server/internal/data"
)

// SequenceService 单号生成：ZD-yyyyMMdd-001，按申请日期每日重置。
//
// 通过 business_sequence 行级锁串行化同一天的取号，保证并发下不重号。
type SequenceService struct {
	store *data.Store
}

func NewSequenceService(store *data.Store) *SequenceService {
	return &SequenceService{store: store}
}

// NextCode 必须在外层事务内调用，否则 for update 的行锁立刻释放。
func (s *SequenceService) NextCode(ctx context.Context, ex data.Ex, applyDate core.Date) (string, error) {
	prefix := "ZD-" + compactDate(applyDate) + "-"
	value, err := data.NextSequenceValue(ctx, ex, applyDate, prefix)
	if err != nil {
		return "", err
	}
	return prefix + pad3(value), nil
}

func compactDate(date core.Date) string {
	raw := string(date)
	if len(raw) == len("2006-01-02") {
		return raw[0:4] + raw[5:7] + raw[8:10]
	}
	return raw
}

func pad3(value int) string {
	text := strconv.Itoa(value)
	for len(text) < 3 {
		text = "0" + text
	}
	return text
}
