package svc

import (
	"testing"

	"roadoccupy.local/server/internal/core"
)

func TestValidateProcessNodeStatusConfigDefaults(t *testing.T) {
	for _, nodeType := range []string{core.NodeTypeApproval, core.NodeTypeSubmit, core.NodeTypeNotify} {
		before, approve, reject := core.DefaultProcessNodeStatuses(nodeType)
		if err := validateProcessNodeStatusConfig(nodeType, before, approve, reject); err != nil {
			t.Fatalf("%s 默认状态配置应通过校验，got %v", nodeType, err)
		}
	}
	// 提交节点：草稿 → 待审批
	if err := validateProcessNodeStatusConfig(core.NodeTypeSubmit, "DRAFT", "PENDING", "REJECTED"); err != nil {
		t.Fatalf("提交节点默认配置应通过: %v", err)
	}
	// 审批节点：审批通过可跳过后续节点直接到已审批，也可驳回退回草稿
	if err := validateProcessNodeStatusConfig(core.NodeTypeApproval, "PENDING", "APPROVED", "REJECTED"); err != nil {
		t.Fatalf("审批节点通过后置为已审批应通过: %v", err)
	}
	if err := validateProcessNodeStatusConfig(core.NodeTypeApproval, "PENDING", "SITE_PENDING", "DRAFT"); err != nil {
		t.Fatalf("审批节点驳回退回草稿应通过: %v", err)
	}
}

func TestValidateProcessNodeStatusConfigRejectsInvalid(t *testing.T) {
	cases := []struct {
		name                           string
		nodeType, before, appr, reject string
	}{
		{"提交节点审批前不是草稿", core.NodeTypeSubmit, "PENDING", "SITE_PENDING", "REJECTED"},
		{"审批节点审批前不能是草稿", core.NodeTypeApproval, "DRAFT", "SITE_PENDING", "REJECTED"},
		{"审批节点审批前不能是已通过", core.NodeTypeApproval, "APPROVED", "APPROVED", "REJECTED"},
		{"审批通过后不能与审批前相同", core.NodeTypeApproval, "PENDING", "PENDING", "REJECTED"},
		{"审批通过后不能早于审批前", core.NodeTypeApproval, "SITE_PENDING", "PENDING", "REJECTED"},
		{"驳回后状态不合法", core.NodeTypeApproval, "PENDING", "SITE_PENDING", "APPROVED"},
		{"审批通过后不能为空", core.NodeTypeApproval, "PENDING", "", "REJECTED"},
	}
	for _, tc := range cases {
		if err := validateProcessNodeStatusConfig(tc.nodeType, tc.before, tc.appr, tc.reject); err == nil {
			t.Fatalf("%s：不应通过校验", tc.name)
		}
	}
}

func TestStatusConfigFromNodeFallback(t *testing.T) {
	fallback := defaultProcessNodeStatusConfig(core.NodeKeyAreaApproval)
	cfg := statusConfigFromNode(&core.ProcessNodeVO{
		BeforeStatus: "PENDING", ApproveStatus: "APPROVED", RejectStatus: "DRAFT",
	}, fallback)
	if cfg.Before != core.StatusPending || cfg.Approve != core.StatusApproved || cfg.Reject != core.StatusDraft {
		t.Fatalf("节点配置应覆盖默认值: %+v", cfg)
	}
	// 脏值 / 空值回退默认，避免审批状态被写入非法枚举
	cfg = statusConfigFromNode(&core.ProcessNodeVO{
		BeforeStatus: "BAD", ApproveStatus: "", RejectStatus: "UNKNOWN",
	}, fallback)
	if cfg != fallback {
		t.Fatalf("非法配置应回退默认: got %+v want %+v", cfg, fallback)
	}
	if got := statusConfigFromNode(nil, fallback); got != fallback {
		t.Fatalf("节点缺失应回退默认: %+v", got)
	}
}

func TestApproveStageUsesConfiguredStatuses(t *testing.T) {
	stages := defaultProcessNodeStatusSet()
	// 默认：片区经理只认 PENDING，通过后 SITE_PENDING
	area := &core.Principal{Role: core.RoleAreaManager}
	site := &core.Principal{Role: core.RoleManager}
	app := &core.Application{Status: core.StatusPending}
	target, err := approveStage(app, area, stages)
	if err != nil || target != core.StatusSitePending {
		t.Fatalf("默认片区经理通过应转为 SITE_PENDING: target=%s err=%v", target, err)
	}
	if _, err := approveStage(app, site, stages); err == nil {
		t.Fatal("场保部不应越过片区经理审批 PENDING 单据")
	}

	// 修改配置后：片区经理通过直接转已审批，且审批前状态不再是 PENDING 时不放行
	stages.AreaApproval.Approve = core.StatusApproved
	stages.AreaApproval.Before = core.StatusSitePending
	target, err = approveStage(&core.Application{Status: core.StatusSitePending}, area, stages)
	if err != nil || target != core.StatusApproved {
		t.Fatalf("应使用节点配置的审批后状态: target=%s err=%v", target, err)
	}
	if _, err := approveStage(&core.Application{Status: core.StatusPending}, area, stages); err == nil {
		t.Fatal("审批前状态配置变更后，原状态不应再允许审批")
	}
}

func TestActionsWithStagesCanApprove(t *testing.T) {
	stages := defaultProcessNodeStatusSet()
	area := &core.Principal{ID: 1, Role: core.RoleAreaManager}
	site := &core.Principal{ID: 2, Role: core.RoleManager}
	if !actionsWithStages(&core.Application{Status: core.StatusPending}, area, stages).CanApprove {
		t.Fatal("片区经理在 PENDING 上应可审批")
	}
	if actionsWithStages(&core.Application{Status: core.StatusSitePending}, area, stages).CanApprove {
		t.Fatal("片区经理在 SITE_PENDING 上不应可审批")
	}
	if !actionsWithStages(&core.Application{Status: core.StatusSitePending}, site, stages).CanApprove {
		t.Fatal("场保部在 SITE_PENDING 上应可审批")
	}

	// 自定义节点配置后按钮与流转保持一致
	stages.AreaApproval.Before = core.StatusDraft
	stages.AreaApproval.Approve = core.StatusApproved
	if !actionsWithStages(&core.Application{Status: core.StatusDraft}, area, stages).CanApprove {
		t.Fatal("片区经理应可在配置的审批前状态上审批")
	}
	if actionsWithStages(&core.Application{Status: core.StatusPending}, area, stages).CanApprove {
		t.Fatal("原审批前状态不再显示审批按钮")
	}
	if actionsWithStages(&core.Application{Status: core.StatusDraft}, area, stages).CanEdit {
		t.Fatal("数据权限 Actions 不应受影响")
	}
}

// 撤回按钮权限：普通劳务仅本人待审批可撤回；通用分包即使本人待审批也不可撤回。
func TestActionsWithStagesWithdrawPermission(t *testing.T) {
	stages := defaultProcessNodeStatusSet()
	app := &core.Application{OwnerID: 10, Status: core.StatusPending}
	labor := &core.Principal{ID: 10, Role: core.RoleLabor, Unit: "中建三局劳务"}
	general := &core.Principal{ID: 10, Role: core.RoleLabor, Unit: "通用分包"}
	otherLabor := &core.Principal{ID: 11, Role: core.RoleLabor, Unit: "中建三局劳务"}

	if !actionsWithStages(app, labor, stages).CanWithdraw {
		t.Fatal("普通劳务本人待审批单应可撤回")
	}
	if actionsWithStages(app, general, stages).CanWithdraw {
		t.Fatal("通用分包人员不应显示撤回按钮")
	}
	if actionsWithStages(app, otherLabor, stages).CanWithdraw {
		t.Fatal("不能撤回他人申请")
	}
}
