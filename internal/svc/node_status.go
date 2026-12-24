package svc

import (
	"context"

	"roadoccupy.local/server/internal/core"
	"roadoccupy.local/server/internal/data"
)

// processNodeStatusConfig 单个流程节点绑定的单据状态配置：审批前 / 审批通过后 / 驳回后。
type processNodeStatusConfig struct {
	Before  core.AppStatus
	Approve core.AppStatus
	Reject  core.AppStatus
}

// processNodeStatusSet 三个系统内置节点（提交 / 片区经理审批 / 场保部审批）的状态配置。
// 审批流转按节点配置读取目标状态，实现「管理台保存后与节点及审批结果绑定生效」。
type processNodeStatusSet struct {
	Submit       processNodeStatusConfig
	AreaApproval processNodeStatusConfig
	SiteApproval processNodeStatusConfig
}

func defaultProcessNodeStatusConfig(nodeKey string) processNodeStatusConfig {
	switch nodeKey {
	case core.NodeKeySubmit:
		return processNodeStatusConfig{Before: core.StatusDraft, Approve: core.StatusPending, Reject: core.StatusRejected}
	case core.NodeKeySiteApproval:
		return processNodeStatusConfig{Before: core.StatusSitePending, Approve: core.StatusApproved, Reject: core.StatusRejected}
	default:
		// 片区经理审批（以及其它审批节点默认）：待审批 → 预审批
		return processNodeStatusConfig{Before: core.StatusPending, Approve: core.StatusSitePending, Reject: core.StatusRejected}
	}
}

func defaultProcessNodeStatusSet() processNodeStatusSet {
	return processNodeStatusSet{
		Submit:       defaultProcessNodeStatusConfig(core.NodeKeySubmit),
		AreaApproval: defaultProcessNodeStatusConfig(core.NodeKeyAreaApproval),
		SiteApproval: defaultProcessNodeStatusConfig(core.NodeKeySiteApproval),
	}
}

// statusConfigFromNode 用节点行上的状态配置覆盖默认值；缺失或脏值保留默认，避免审批卡死。
func statusConfigFromNode(node *core.ProcessNodeVO, fallback processNodeStatusConfig) processNodeStatusConfig {
	if node == nil {
		return fallback
	}
	cfg := fallback
	if core.IsValidAppStatus(node.BeforeStatus) {
		cfg.Before = core.AppStatus(normalizeNodeStatus(node.BeforeStatus))
	}
	if core.IsValidAppStatus(node.ApproveStatus) {
		cfg.Approve = core.AppStatus(normalizeNodeStatus(node.ApproveStatus))
	}
	if core.IsValidAppStatus(node.RejectStatus) {
		cfg.Reject = core.AppStatus(normalizeNodeStatus(node.RejectStatus))
	}
	return cfg
}

// loadProcessNodeStatusSet 在给定事务内读取流程节点状态配置。
func loadProcessNodeStatusSet(ctx context.Context, ex data.Ex) (processNodeStatusSet, error) {
	set := defaultProcessNodeStatusSet()
	nodes, err := data.ListProcessNodes(ctx, ex)
	if err != nil {
		return set, err
	}
	for _, node := range nodes {
		switch node.NodeKey {
		case core.NodeKeySubmit:
			set.Submit = statusConfigFromNode(node, set.Submit)
		case core.NodeKeyAreaApproval:
			set.AreaApproval = statusConfigFromNode(node, set.AreaApproval)
		case core.NodeKeySiteApproval:
			set.SiteApproval = statusConfigFromNode(node, set.SiteApproval)
		}
	}
	return set, nil
}

// nodeStatusSet 在独立只读事务中读取状态配置，供 simpleTransition 之外的审批动作使用。
func (s *ApplicationService) nodeStatusSet(ctx context.Context) (processNodeStatusSet, error) {
	var set processNodeStatusSet
	err := s.store.Read(ctx, func(ex data.Ex) error {
		loaded, err := loadProcessNodeStatusSet(ctx, ex)
		if err != nil {
			return err
		}
		set = loaded
		return nil
	})
	return set, err
}

// stageConfigForUser 返回当前审批账号所在节点的状态配置。
func stageConfigForUser(user *core.Principal, stages processNodeStatusSet) (processNodeStatusConfig, bool) {
	if user == nil {
		return processNodeStatusConfig{}, false
	}
	if user.IsAreaManager() {
		return stages.AreaApproval, true
	}
	if user.IsManager() {
		return stages.SiteApproval, true
	}
	return processNodeStatusConfig{}, false
}
