package svc

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"roadoccupy.local/server/internal/core"
	"roadoccupy.local/server/internal/data"
)

// ReasonHistoryService 当前登录用户的申请原因历史。
type ReasonHistoryService struct {
	store *data.Store
}

func NewReasonHistoryService(store *data.Store) *ReasonHistoryService {
	return &ReasonHistoryService{store: store}
}

// List 读取当前用户最近使用的申请原因（最新在前，最多 5 条）。
func (s *ReasonHistoryService) List(ctx context.Context, principal *core.Principal) (*core.ReasonHistoryVO, error) {
	var items []string
	err := s.store.Read(ctx, func(ex data.Ex) error {
		list, err := data.ListReasonHistory(ctx, ex, principal.ID, data.ReasonHistoryLimit)
		if err != nil {
			return err
		}
		items = list
		return nil
	})
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = make([]string, 0)
	}
	return &core.ReasonHistoryVO{Items: items}, nil
}

// Sync 把浏览器本地已有的历史合并到服务端（首次升级时迁移旧缓存用）。
// 入参 items 按「最新在前」排列，合并后仍只保留最近 5 条。
func (s *ReasonHistoryService) Sync(ctx context.Context, principal *core.Principal,
	req *ReasonHistorySyncRequest) (*core.ReasonHistoryVO, error) {
	items := normalizeReasonList(req.Items)
	var list []string
	err := s.store.Write(ctx, func(ex data.Ex) error {
		// 从最旧的开始写、时间依次递增，保证前端传入的最新一条排在最前
		now := time.Now()
		for index := len(items) - 1; index >= 0; index-- {
			usedAt := now.Add(time.Duration(index-len(items)+1) * time.Millisecond)
			if err := data.RecordReasonHistory(ctx, ex, principal.ID, items[index], usedAt); err != nil {
				return err
			}
		}
		current, err := data.ListReasonHistory(ctx, ex, principal.ID, data.ReasonHistoryLimit)
		if err != nil {
			return err
		}
		list = current
		return nil
	})
	if err != nil {
		return nil, err
	}
	if list == nil {
		list = make([]string, 0)
	}
	return &core.ReasonHistoryVO{Items: list}, nil
}

// normalizeReasonList 去空白、去重并截断到最多 5 条，保持原有先后顺序。
func normalizeReasonList(raw []string) []string {
	out := make([]string, 0, data.ReasonHistoryLimit)
	seen := make(map[string]bool, len(raw))
	for _, item := range raw {
		text := strings.TrimSpace(item)
		if text == "" || seen[text] {
			continue
		}
		if utf8.RuneCountInString(text) > 500 {
			text = string([]rune(text)[:500])
		}
		seen[text] = true
		out = append(out, text)
		if len(out) >= data.ReasonHistoryLimit {
			break
		}
	}
	return out
}
