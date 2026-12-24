package svc

import (
	"context"
	"strconv"
	"strings"
	"time"

	"roadoccupy.local/server/internal/core"
	"roadoccupy.local/server/internal/data"
)

/* ------------------------------- 流程节点 ------------------------------- */

// ProcessNodes 流程节点列表（按 sort_no 升序）。
func (s *AdminService) ProcessNodes(ctx context.Context) ([]core.ProcessNodeVO, error) {
	list := make([]core.ProcessNodeVO, 0, 8)
	err := s.store.Read(ctx, func(ex data.Ex) error {
		loaded, err := data.ListProcessNodes(ctx, ex)
		if err != nil {
			return err
		}
		for _, node := range loaded {
			list = append(list, *node)
		}
		return nil
	})
	return list, err
}

// CreateProcessNode 新增扩展流程节点（审批节点 / 提交节点），追加在流程末尾。
func (s *AdminService) CreateProcessNode(ctx context.Context, req *ProcessNodeSaveRequest) (*core.ProcessNodeVO, error) {
	name := strings.TrimSpace(req.Name)
	roleCode := strings.ToUpper(strings.TrimSpace(req.RoleCode))
	nodeType := strings.ToUpper(strings.TrimSpace(req.NodeType))
	if nodeType == "" {
		nodeType = core.NodeTypeApproval
	}
	description := strings.TrimSpace(req.Description)
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	// 单据状态配置：新增未传时按节点类型取默认值（提交节点 草稿→待审批；审批节点 待审批→预审批）。
	beforeStatus, approveStatus, rejectStatus := core.DefaultProcessNodeStatuses(nodeType)
	if req.BeforeStatus != nil {
		beforeStatus = normalizeNodeStatus(*req.BeforeStatus)
	}
	if req.ApproveStatus != nil {
		approveStatus = normalizeNodeStatus(*req.ApproveStatus)
	}
	if req.RejectStatus != nil {
		rejectStatus = normalizeNodeStatus(*req.RejectStatus)
	}
	if err := validateProcessNodeStatusConfig(nodeType, beforeStatus, approveStatus, rejectStatus); err != nil {
		return nil, err
	}
	var created *core.ProcessNodeVO
	err := s.store.Write(ctx, func(ex data.Ex) error {
		if dup, err := data.ProcessNodeNameExists(ctx, ex, name, 0); err != nil {
			return err
		} else if dup {
			return core.State("已存在同名流程节点，请更换名称")
		}
		role, err := data.FindRoleByCode(ctx, ex, roleCode)
		if err != nil {
			return err
		}
		if role == nil || !role.Enabled {
			return core.Invalid("处理角色不存在或已停用")
		}
		sortNo, err := data.NextProcessNodeSortNo(ctx, ex)
		if err != nil {
			return err
		}
		now := time.Now()
		node := &core.ProcessNodeVO{
			NodeKey:       newCustomNodeKey(now),
			Name:          name,
			NodeType:      nodeType,
			BeforeStatus:  beforeStatus,
			ApproveStatus: approveStatus,
			RejectStatus:  rejectStatus,
			RoleCode:      roleCode,
			Description:   description,
			Enabled:       enabled,
			Builtin:       false,
			SortNo:        sortNo,
		}
		id, err := data.InsertProcessNode(ctx, ex, node, now)
		if err != nil {
			if data.IsForeignKeyError(err) {
				return core.Invalid("处理角色不存在或流程节点标识冲突，请刷新后重试")
			}
			return err
		}
		saved, err := data.FindProcessNodeByID(ctx, ex, id)
		if err != nil {
			return err
		}
		if saved == nil {
			return core.NotFound("流程节点创建失败")
		}
		created = saved
		return nil
	})
	return created, err
}

// UpdateProcessNode 编辑流程节点。
//
// 内置节点与现有审批状态机绑定：可改名称、说明与单据状态配置，处理角色 / 节点类型不可修改，且不可停用。
func (s *AdminService) UpdateProcessNode(ctx context.Context, id int64,
	req *ProcessNodeSaveRequest) (*core.ProcessNodeVO, error) {
	name := strings.TrimSpace(req.Name)
	roleCode := strings.ToUpper(strings.TrimSpace(req.RoleCode))
	nodeType := strings.ToUpper(strings.TrimSpace(req.NodeType))
	description := strings.TrimSpace(req.Description)
	var updated *core.ProcessNodeVO
	err := s.store.Write(ctx, func(ex data.Ex) error {
		node, err := data.FindProcessNodeByID(ctx, ex, id)
		if err != nil {
			return err
		}
		if node == nil {
			return core.NotFound("流程节点不存在")
		}
		if node.Builtin {
			if nodeType != "" && nodeType != node.NodeType {
				return core.State("系统内置节点的类型不可修改")
			}
			if roleCode != "" && roleCode != node.RoleCode {
				return core.State("系统内置节点的处理角色不可修改")
			}
			if req.Enabled != nil && !*req.Enabled && node.Enabled {
				return core.State("系统内置节点为审批流程必经环节，不可停用")
			}
			nodeType = node.NodeType
			roleCode = node.RoleCode
		} else {
			if nodeType == "" {
				nodeType = node.NodeType
			}
			if roleCode == "" {
				roleCode = node.RoleCode
			}
			role, err := data.FindRoleByCode(ctx, ex, roleCode)
			if err != nil {
				return err
			}
			if role == nil || !role.Enabled {
				return core.Invalid("处理角色不存在或已停用")
			}
		}
		if dup, err := data.ProcessNodeNameExists(ctx, ex, name, node.ID); err != nil {
			return err
		} else if dup {
			return core.State("已存在同名流程节点，请更换名称")
		}
		// 状态配置：未传（nil）保持原值；传入则与库中原值合并后整体校验。
		// 历史数据若缺少状态（空串）先按节点类型补默认值。
		beforeStatus, approveStatus, rejectStatus := node.BeforeStatus, node.ApproveStatus, node.RejectStatus
		defaultBefore, defaultApprove, defaultReject := core.DefaultProcessNodeStatuses(nodeType)
		if beforeStatus == "" {
			beforeStatus = defaultBefore
		}
		if approveStatus == "" {
			approveStatus = defaultApprove
		}
		if rejectStatus == "" {
			rejectStatus = defaultReject
		}
		if req.BeforeStatus != nil {
			beforeStatus = normalizeNodeStatus(*req.BeforeStatus)
		}
		if req.ApproveStatus != nil {
			approveStatus = normalizeNodeStatus(*req.ApproveStatus)
		}
		if req.RejectStatus != nil {
			rejectStatus = normalizeNodeStatus(*req.RejectStatus)
		}
		if err := validateProcessNodeStatusConfig(nodeType, beforeStatus, approveStatus, rejectStatus); err != nil {
			return err
		}
		if req.Enabled != nil {
			node.Enabled = *req.Enabled
		}
		node.Name = name
		node.NodeType = nodeType
		node.BeforeStatus = beforeStatus
		node.ApproveStatus = approveStatus
		node.RejectStatus = rejectStatus
		node.RoleCode = roleCode
		node.Description = description
		if err := data.UpdateProcessNode(ctx, ex, node, time.Now()); err != nil {
			if data.IsForeignKeyError(err) {
				return core.Invalid("处理角色不存在，请刷新后重试")
			}
			return err
		}
		saved, err := data.FindProcessNodeByID(ctx, ex, id)
		if err != nil {
			return err
		}
		if saved == nil {
			return core.NotFound("流程节点不存在")
		}
		updated = saved
		return nil
	})
	return updated, err
}

// SetProcessNodeEnabled 启用 / 停用扩展流程节点（内置节点不可停用）。
func (s *AdminService) SetProcessNodeEnabled(ctx context.Context, id int64, enabled bool) (*core.ProcessNodeVO, error) {
	var updated *core.ProcessNodeVO
	err := s.store.Write(ctx, func(ex data.Ex) error {
		node, err := data.FindProcessNodeByID(ctx, ex, id)
		if err != nil {
			return err
		}
		if node == nil {
			return core.NotFound("流程节点不存在")
		}
		if node.Builtin && !enabled {
			return core.State("系统内置节点为审批流程必经环节，不可停用")
		}
		if node.Enabled != enabled {
			if err := data.UpdateProcessNodeEnabled(ctx, ex, id, enabled, time.Now()); err != nil {
				return err
			}
		}
		saved, err := data.FindProcessNodeByID(ctx, ex, id)
		if err != nil {
			return err
		}
		if saved == nil {
			return core.NotFound("流程节点不存在")
		}
		updated = saved
		return nil
	})
	return updated, err
}

// DeleteProcessNode 删除扩展流程节点（内置节点不可删除）。
func (s *AdminService) DeleteProcessNode(ctx context.Context, id int64) error {
	return s.store.Write(ctx, func(ex data.Ex) error {
		node, err := data.FindProcessNodeByID(ctx, ex, id)
		if err != nil {
			return err
		}
		if node == nil {
			return core.NotFound("流程节点不存在")
		}
		if node.Builtin {
			return core.State("系统内置流程节点不可删除")
		}
		return data.DeleteProcessNode(ctx, ex, id)
	})
}

// ReorderProcessNodes 按前端给出的完整 id 顺序重排节点。
//
// 内置节点之间的相对顺序必须保持「提交 → 片区经理审批 → 场保部审批」，否则拒绝；
// 扩展节点可以移动到任意位置（包括内置节点之间）。
func (s *AdminService) ReorderProcessNodes(ctx context.Context,
	req *ProcessNodeReorderRequest) ([]core.ProcessNodeVO, error) {
	err := s.store.Write(ctx, func(ex data.Ex) error {
		current, err := data.ListProcessNodes(ctx, ex)
		if err != nil {
			return err
		}
		if len(current) == 0 {
			return core.State("暂无可调整的流程节点")
		}
		byID := make(map[int64]*core.ProcessNodeVO, len(current))
		builtinOrder := make([]int64, 0, 3)
		for _, node := range current {
			byID[node.ID] = node
			if node.Builtin {
				builtinOrder = append(builtinOrder, node.ID)
			}
		}
		ids := make([]int64, 0, len(req.IDs))
		seen := make(map[int64]bool, len(req.IDs))
		for _, raw := range req.IDs {
			id := int64(raw)
			if seen[id] {
				return core.Invalid("节点顺序中存在重复的节点")
			}
			if _, ok := byID[id]; !ok {
				return core.State("流程节点列表已变化，请刷新后重试")
			}
			seen[id] = true
			ids = append(ids, id)
		}
		if len(ids) != len(current) {
			return core.State("流程节点列表已变化，请刷新后重试")
		}
		nextBuiltin := make([]int64, 0, len(builtinOrder))
		for _, id := range ids {
			if byID[id].Builtin {
				nextBuiltin = append(nextBuiltin, id)
			}
		}
		for index := range builtinOrder {
			if builtinOrder[index] != nextBuiltin[index] {
				return core.State("系统内置审批节点的先后顺序不可调整")
			}
		}
		now := time.Now()
		for index, id := range ids {
			if err := data.UpdateProcessNodeSortNo(ctx, ex, id, index+1, now); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.ProcessNodes(ctx)
}

// newCustomNodeKey 生成扩展节点的唯一标识（CUSTOM_ + 36 进制时间戳）。
func newCustomNodeKey(now time.Time) string {
	return "CUSTOM_" + strings.ToUpper(strconv.FormatInt(now.UnixNano(), 36))
}
