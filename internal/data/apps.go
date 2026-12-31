package data

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"roadoccupy.local/server/internal/core"
)

// applicationColumns 查询申请单：unit_short 优先取单据自身保存的四字展示名
// （移动端申请页可自定义修改，随单保存）；单据缺失时再回退读取 sys_user 中
// 同单位账号维护的别名（如管理员补录的外部单位尚无账号）。
const applicationColumns = `a.id, a.code, a.owner_id, a.applicant_unit,
	coalesce(nullif(a.unit_short, ''), (select su.unit_short from sys_user su where su.unit = a.applicant_unit and su.project_code = a.project_code and su.unit_short <> '' order by su.id limit 1), '') as unit_short,
	a.contact, a.phone,
	a.reason, a.district_id, a.purpose, a.apply_date, a.apply_end_date, a.start_time, a.end_time, a.default_occupy, a.status, a.source,
	a.remark, a.submitted_at,
	a.area_approver_id, a.area_approver_name, a.area_approver_dept, a.area_approved_at, a.area_opinion, a.area_action,
	a.approver_id, a.approver_name, a.approver_dept, a.approved_at,
	a.approval_opinion, a.approval_action, a.adjust_note, a.created_at, a.updated_at`

type AppFilter struct {
	OwnerID        *int64
	Statuses       []core.AppStatus
	ApplyDate      *core.Date
	OccupyType     string
	Keyword        string
	KeywordRoadIDs []string
	Sort           string
	Page           int
	Size           int
	// ExcludeExpiredPending 审批列表「待审批」档用：隐藏申请时段已经结束的
	// PENDING / SITE_PENDING 单据（它们仍可在「全部」档按原状态查到）。
	ExcludeExpiredPending bool
	// Now 判断申请时段是否过期的当前时刻；为零值时取 time.Now()。
	Now time.Time
	// HasRoadScope / RoadScopeIDs 片区经理的管辖范围（历史口径）：只保留「第一条占道
	// 道路」（occupy_segment 按 sort_no, id 排序的首段）落在这些道路上的申请。
	// 同一张单跨多个片区时按首段道路归属唯一片区，其余片区的经理不可见；
	// RoadScopeIDs 为空表示该账号未配置管辖道路，此时任何单据都不可见
	// （而不是退化成查看全部）。
	//
	// DistrictScopeIDs 为片区经理绑定片区的 id：单据带占道区域（district_id）时
	// 以占道区域归属为准，只有区域在 DistrictScopeIDs 内的单据才可见 / 可审批；
	// 历史单据 district_id 为空时继续按首段道路（RoadScopeIDs）兜底。
	HasRoadScope     bool
	RoadScopeIDs     []string
	DistrictScopeIDs []int64
}

// applicationPeriodEndSQL 申请时段的结束时刻（固定收盘钟点 18:00）。
//
// 申请周期是「某日 18:00 → 次日 18:00」：
//   - 新单（apply_end_date 有值）：apply_date 是周期起点日，结束日就是 apply_end_date；
//   - 旧单（apply_end_date 为空）：apply_date 存的是占道日，18:00 之前开始的占道
//     属于前一晚起的周期，结束日就是 apply_date 当天；18:00 及以后开始的结束日在次日。
//
// 与前端 cycleStartOf / shiftCycleWindow、后端 Slot/排序 occupyStartDateSQL 同口径。
func applicationPeriodEndSQL() string {
	return "timestamp(case when a.apply_end_date is not null then a.apply_end_date" +
		" when a.start_time >= '18:00' then date_add(a.apply_date, interval 1 day)" +
		" else a.apply_date end, '18:00:00')"
}

// formatFilterTime 统一把时刻格式化成 MySQL datetime 字符串（按本地时区，精确到秒）。
func formatFilterTime(value time.Time) string {
	if value.IsZero() {
		value = time.Now()
	}
	return value.Format("2006-01-02 15:04:05")
}

func buildAppWhere(ctx context.Context, filter AppFilter) (string, []any) {
	clauses := make([]string, 0, 8)
	args := make([]any, 0, 17)
	// 项目隔离：任何列表 / 统计都只查当前项目下的申请单。
	clauses = append(clauses, "a.project_code = ?")
	args = append(args, projectCode(ctx))
	if filter.OwnerID != nil {
		clauses = append(clauses, "a.owner_id = ?")
		args = append(args, *filter.OwnerID)
	}
	// 片区经理管辖范围：单据带占道区域（district_id）时按区域归属（只有绑定该区域的
	// 经理可见 / 可审批）；历史单据 district_id 为空时回退按「第一条占道道路」归属。
	// 与状态 / 关键字 / 日期等条件同处一条 WHERE，列表 total、分页和筛选共用。
	if filter.HasRoadScope {
		scopeClauses := make([]string, 0, 2)
		if len(filter.DistrictScopeIDs) > 0 {
			placeholders := make([]string, 0, len(filter.DistrictScopeIDs))
			for _, id := range filter.DistrictScopeIDs {
				placeholders = append(placeholders, "?")
				args = append(args, id)
			}
			scopeClauses = append(scopeClauses, "a.district_id in ("+strings.Join(placeholders, ", ")+")")
		}
		if len(filter.RoadScopeIDs) > 0 {
			placeholders := make([]string, 0, len(filter.RoadScopeIDs))
			for _, roadID := range filter.RoadScopeIDs {
				placeholders = append(placeholders, "?")
				args = append(args, roadID)
			}
			scopeClauses = append(scopeClauses,
				"(a.district_id is null and (select s_scope.feature_id from occupy_segment s_scope where s_scope.application_id = a.id order by s_scope.sort_no, s_scope.id limit 1) in ("+
					strings.Join(placeholders, ", ")+"))")
		}
		if len(scopeClauses) == 0 {
			clauses = append(clauses, "1 = 0")
		} else {
			clauses = append(clauses, "("+strings.Join(scopeClauses, " or ")+")")
		}
	}
	// 未指定状态时（列表「全部」Tab）把条件收敛到合法枚举内：
	// 「全部」的条数必须恰好等于五个状态分别查询之和，历史脏值不能混进来。
	statuses := filter.Statuses
	if len(statuses) == 0 {
		statuses = core.AppStatuses()
	}
	if len(statuses) > 0 {
		placeholders := make([]string, 0, len(statuses))
		for _, status := range statuses {
			placeholders = append(placeholders, "?")
			args = append(args, string(status))
		}
		clauses = append(clauses, "a.status in ("+strings.Join(placeholders, ", ")+")")
	}
	if filter.ApplyDate != nil {
		clauses = append(clauses, "a.apply_date = ?")
		args = append(args, string(*filter.ApplyDate))
	}
	// 审批列表「待审批」档：申请时段结束时间已过的待审批 / 预审批单不再出现在该档，
	// 只在「全部」档按原状态展示；其它状态（已审批 / 已驳回）不受影响。
	if filter.ExcludeExpiredPending {
		clauses = append(clauses,
			"not (a.status in (?, ?) and "+applicationPeriodEndSQL()+" < ?)")
		args = append(args, string(core.StatusPending), string(core.StatusSitePending), formatFilterTime(filter.Now))
	}
	if strings.TrimSpace(filter.OccupyType) != "" {
		clauses = append(clauses, "(a.default_occupy = ? or exists (select 1 from occupy_segment s where s.application_id = a.id and s.occupy_type = ?))")
		args = append(args, filter.OccupyType, filter.OccupyType)
	}
	if keyword := strings.TrimSpace(filter.Keyword); keyword != "" {
		like := "%" + strings.ToLower(keyword) + "%"
		ors := []string{
			"lower(a.code) like ?",
			"lower(a.reason) like ?",
			"lower(a.purpose) like ?",
			"lower(a.applicant_unit) like ?",
			"lower(a.contact) like ?",
			"lower(a.phone) like ?",
		}
		for i := 0; i < 6; i++ {
			args = append(args, like)
		}
		if len(filter.KeywordRoadIDs) > 0 {
			placeholders := make([]string, 0, len(filter.KeywordRoadIDs))
			for _, id := range filter.KeywordRoadIDs {
				placeholders = append(placeholders, "?")
				args = append(args, id)
			}
			ors = append(ors, "exists (select 1 from occupy_segment s3 where s3.application_id = a.id and s3.feature_id in ("+
				strings.Join(placeholders, ", ")+"))")
		}
		clauses = append(clauses, "("+strings.Join(ors, " or ")+")")
	}
	return " where " + strings.Join(clauses, " and "), args
}

// occupyStartDateSQL 返回「占道时间开始日」的 SQL 表达式，排序键的第一段。
//
// 表里 apply_date 有两种口径，必须分开折算，否则跨日的单会排错位：
//   - 新单（apply_end_date 有值）：存的是「周期起点日」，周期是当日 18:00 → 次日 18:00。
//     start_time ≥ 18:00 落在起点当天，18:00 之前（如 15:30）其实落在次日，日期要 +1；
//   - 旧单（apply_end_date 为 NULL）：存的就是占道日本身（当时还没引进周期概念），不用挪。
//
// start_time 是 varchar(5) 的零填充 "HH:mm"，与 '18:00' 直接比字符串等价于比钟点。
func occupyStartDateSQL() string {
	return "case when a.apply_end_date is not null and a.start_time < '18:00'" +
		" then date_add(a.apply_date, interval 1 day) else a.apply_date end"
}

// orderBy 返回列表排序子句。
//
// 每个排序都必须带唯一键兜底（a.id）：列表是 offset 分页，若排序键存在并列
// （updated_at 精确到秒，同批提交的单据几乎同时刻），MySQL 在两次查询里给出
// 的并列行顺序并不保证一致，翻页就会「上一页的最后一条 = 下一页的第一条」，
// 前端去重后条数比 total 少一条。
func orderBy(sort string) string {
	switch strings.ToUpper(strings.TrimSpace(sort)) {
	case "SUBMIT_ASC":
		return " order by a.submitted_at asc, a.id asc"
	case "APPLY_DATE_ASC", "OCCUPY_START_ASC":
		// 占道时间开始：越早越靠前（待审批档用这个口径，先来的先处理）
		return " order by " + occupyStartDateSQL() + " asc, a.start_time asc, a.id asc"
	case "OCCUPY_START_DESC":
		// 占道时间开始：越晚越靠前（审批列表「全部 / 已驳回 / 已审批」与劳务端各档）
		return " order by " + occupyStartDateSQL() + " desc, a.start_time desc, a.id desc"
	default:
		return " order by a.updated_at desc, a.id desc"
	}
}

func scanApplication(row interface{ Scan(...any) error }) (*core.Application, error) {
	var app core.Application
	var applyDate, applyEndDate sql.NullTime
	var defaultOccupy, status, source string
	var remark, approverName, approverDept, approvalOpinion, approvalAction, adjustNote sql.NullString
	var areaApproverName, areaApproverDept, areaOpinion, areaAction sql.NullString
	var districtID, approverID, areaApproverID sql.NullInt64
	var submittedAt, approvedAt, areaApprovedAt sql.NullTime
	err := row.Scan(&app.ID, &app.Code, &app.OwnerID, &app.ApplicantUnit, &app.UnitShort, &app.Contact,
		&app.Phone, &app.Reason, &districtID, &app.Purpose, &applyDate, &applyEndDate, &app.StartTime, &app.EndTime,
		&defaultOccupy, &status, &source, &remark, &submittedAt,
		&areaApproverID, &areaApproverName, &areaApproverDept, &areaApprovedAt, &areaOpinion, &areaAction,
		&approverID, &approverName, &approverDept, &approvedAt, &approvalOpinion, &approvalAction, &adjustNote,
		&app.CreatedAt, &app.UpdatedAt)
	if err != nil {
		return nil, err
	}
	app.ApplyDate = dateOf(applyDate)
	if end := dateOf(applyEndDate); !end.IsZero() {
		app.ApplyEndDate = &end
	}
	app.DefaultOccupy = core.OccupyType(defaultOccupy)
	app.DistrictID = int64Ptr(districtID)
	app.Status = core.AppStatus(status)
	app.Source = core.OccupySource(source)
	app.Remark = strPtr(remark)
	app.SubmittedAt = stampOf(submittedAt)
	app.AreaApproverID = int64Ptr(areaApproverID)
	app.AreaApproverName = strPtr(areaApproverName)
	app.AreaApproverDept = strPtr(areaApproverDept)
	app.AreaApprovedAt = stampOf(areaApprovedAt)
	app.AreaOpinion = strPtr(areaOpinion)
	if areaAction.Valid && areaAction.String != "" {
		action := core.ApprovalAction(areaAction.String)
		app.AreaAction = &action
	}
	app.ApproverID = int64Ptr(approverID)
	app.ApproverName = strPtr(approverName)
	app.ApproverDept = strPtr(approverDept)
	app.ApprovedAt = stampOf(approvedAt)
	app.ApprovalOpinion = strPtr(approvalOpinion)
	if approvalAction.Valid && approvalAction.String != "" {
		action := core.ApprovalAction(approvalAction.String)
		app.ApprovalAction = &action
	}
	app.AdjustNote = strPtr(adjustNote)
	app.Segments = make([]core.ApplicationSegment, 0)
	app.Vehicles = make([]core.ApplicationVehicle, 0)
	app.Safety = make([]core.ApplicationSafety, 0)
	app.History = make([]core.ApplicationHistory, 0)
	return &app, nil
}

// ListApplications 对应 JPA Specification + PageRequest + Sort 的行为。
func ListApplications(ctx context.Context, ex Ex, filter AppFilter) ([]*core.Application, int64, error) {
	where, args := buildAppWhere(ctx, filter)
	var total int64
	countSQL := "select count(*) from occupy_application a" + where
	if err := ex.QueryRowContext(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	page := filter.Page
	if page < 0 {
		page = 0
	}
	size := filter.Size
	if size < 1 {
		size = 1
	}
	if size > 100 {
		size = 100
	}
	listSQL := "select " + applicationColumns + " from occupy_application a" + where + orderBy(filter.Sort) +
		" limit ? offset ?"
	listArgs := append(append([]any{}, args...), size, page*size)
	rows, err := ex.QueryContext(ctx, listSQL, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	apps := make([]*core.Application, 0, size)
	for rows.Next() {
		app, err := scanApplication(rows)
		if err != nil {
			return nil, 0, err
		}
		apps = append(apps, app)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if err := loadChildren(ctx, ex, apps); err != nil {
		return nil, 0, err
	}
	return apps, total, nil
}

// FindAllApplications 不分页取全量，对应 Java 的 repository.findAll(spec)
// （工作台统计待审批里的冲突数需要拉全量，不能按页截断）。
func FindAllApplications(ctx context.Context, ex Ex, filter AppFilter) ([]*core.Application, error) {
	where, args := buildAppWhere(ctx, filter)
	query := "select " + applicationColumns + " from occupy_application a" + where + orderBy(filter.Sort)
	rows, err := ex.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	apps := make([]*core.Application, 0, 32)
	for rows.Next() {
		app, err := scanApplication(rows)
		if err != nil {
			return nil, err
		}
		apps = append(apps, app)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := loadChildren(ctx, ex, apps); err != nil {
		return nil, err
	}
	return apps, nil
}

// FindApplicationsByDateAndStatuses 冲突判定的候选池。
func FindApplicationsByDateAndStatuses(ctx context.Context, ex Ex, date core.Date, statuses []core.AppStatus) ([]*core.Application, error) {
	return FindApplicationsByDateSpanAndStatuses(ctx, ex, date, date, statuses)
}

// FindApplicationsByDateSpanAndStatuses 跨日时段的候选池：只要单据的申请区间与 [from, to] 有交集就取。
//
// 总图的申请时段是「当日 18:00 → 次日 18:00」，只看当天会漏掉结束日落在次日的单据；
// 反过来只看次日又会漏掉申请日在当天的周期单，所以按区间取。
func FindApplicationsByDateSpanAndStatuses(ctx context.Context, ex Ex, from, to core.Date, statuses []core.AppStatus) ([]*core.Application, error) {
	if len(statuses) == 0 {
		return []*core.Application{}, nil
	}
	placeholders := make([]string, 0, len(statuses))
	args := []any{projectCode(ctx), string(to), string(from)}
	for _, status := range statuses {
		placeholders = append(placeholders, "?")
		args = append(args, string(status))
	}
	// 「这一段被占用」的单据都要进候选池：申请日期不晚于区间末、结束日期（缺省视为申请当天）不早于区间初。
	// 不能写成 apply_date = 当天 or apply_end_date = 当天 —— 跨度超过两天时，
	// 中间那几天两个字段都不等于当天，单据会整张漏出池子，冲突就判不出来。
	query := "select " + applicationColumns +
		" from occupy_application a where a.project_code = ? and a.apply_date <= ? and coalesce(a.apply_end_date, a.apply_date) >= ? and a.status in (" +
		strings.Join(placeholders, ", ") + ")"
	rows, err := ex.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	apps := make([]*core.Application, 0, 16)
	for rows.Next() {
		app, err := scanApplication(rows)
		if err != nil {
			return nil, err
		}
		apps = append(apps, app)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := loadChildren(ctx, ex, apps); err != nil {
		return nil, err
	}
	return apps, nil
}

func FindApplicationsByDateAndStatus(ctx context.Context, ex Ex, date core.Date, status core.AppStatus) ([]*core.Application, error) {
	return FindApplicationsByDateAndStatuses(ctx, ex, date, []core.AppStatus{status})
}

func FindApplicationByID(ctx context.Context, ex Ex, id int64) (*core.Application, error) {
	row := ex.QueryRowContext(ctx, "select "+applicationColumns+" from occupy_application a where a.id = ? and a.project_code = ?", id, projectCode(ctx))
	app, err := scanApplication(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := loadChildren(ctx, ex, []*core.Application{app}); err != nil {
		return nil, err
	}
	return app, nil
}

func FindApplicationsByIDs(ctx context.Context, ex Ex, ids []int64) ([]*core.Application, error) {
	if len(ids) == 0 {
		return []*core.Application{}, nil
	}
	placeholders := make([]string, 0, len(ids))
	args := make([]any, 0, len(ids)+1)
	args = append(args, projectCode(ctx))
	for _, id := range ids {
		placeholders = append(placeholders, "?")
		args = append(args, id)
	}
	query := "select " + applicationColumns + " from occupy_application a where a.project_code = ? and a.id in (" +
		strings.Join(placeholders, ", ") + ")"
	rows, err := ex.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	apps := make([]*core.Application, 0, len(ids))
	for rows.Next() {
		app, err := scanApplication(rows)
		if err != nil {
			return nil, err
		}
		apps = append(apps, app)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := loadChildren(ctx, ex, apps); err != nil {
		return nil, err
	}
	return apps, nil
}

// AreaManagerRoadIDs 读取片区经理名下「绑定片区」包含的道路 feature_id 列表（按 id 排序，结果稳定）。
//
// 数据来源为 road_district_user（片区—账号绑定）→ road_district_road（片区道路范围）；
// 未绑定任何片区或片区未配置道路时返回空集合（该账号在占道审批 / 申请列表中看不到单据）。
// 跨片区道路已按片区边界打断为多段（每段只归属一个片区），这里同时带上分段所属原始
// 道路的 feature_id：历史单据（占道区域为空）仍记录整条原始道路 id，需要按分段范围
// 反查归属；新单据直接记录分段 id，两种口径都能命中。
func AreaManagerRoadIDs(ctx context.Context, ex Ex, userID int64) ([]string, error) {
	code := projectCode(ctx)
	rows, err := ex.QueryContext(ctx,
		`select distinct rdr.feature_id
		 from road_district_user rdu
		 join road_district_road rdr on rdr.district_id = rdu.district_id
		 join road_district d on d.id = rdu.district_id
		 where rdu.user_id = ? and d.project_code = ?
		 union
		 select distinct r.parent_feature_id
		 from road_district_user rdu
		 join road_district_road rdr on rdr.district_id = rdu.district_id
		 join road_district d on d.id = rdu.district_id
		 join road r on r.feature_id = rdr.feature_id and r.project_code = d.project_code
		 where rdu.user_id = ? and d.project_code = ? and r.parent_feature_id is not null and r.parent_feature_id <> ''`,
		userID, code, userID, code)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		if strings.TrimSpace(id) != "" {
			ids = append(ids, id)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Strings(ids)
	return ids, nil
}

// AreaManagerDistrictIDs 片区经理绑定的片区 id（road_district_user）。
// 单据带占道区域时，片区经理只能查看 / 审批区域在本列表内的单据。
func AreaManagerDistrictIDs(ctx context.Context, ex Ex, userID int64) ([]int64, error) {
	rows, err := ex.QueryContext(ctx,
		`select distinct rdu.district_id from road_district_user rdu
		 join road_district d on d.id = rdu.district_id
		 where rdu.user_id = ? and d.project_code = ? order by rdu.district_id`, userID, projectCode(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// CountApplications 按与 ListApplications 相同的 WHERE 条件统计总数。
func CountApplications(ctx context.Context, ex Ex, filter AppFilter) (int64, error) {
	where, args := buildAppWhere(ctx, filter)
	var total int64
	err := ex.QueryRowContext(ctx, "select count(*) from occupy_application a"+where, args...).Scan(&total)
	return total, err
}

func CountApplicationsByStatus(ctx context.Context, ex Ex, status core.AppStatus) (int64, error) {
	var total int64
	err := ex.QueryRowContext(ctx, "select count(*) from occupy_application where project_code = ? and status = ?", projectCode(ctx), string(status)).Scan(&total)
	return total, err
}

// CountActiveApplicationsByStatus 统计某状态下「申请时段尚未结束」的单据数：
// 审批列表待审批档隐藏过期单后，Tab 文案里的待审批数量必须与列表口径一致。
func CountActiveApplicationsByStatus(ctx context.Context, ex Ex, status core.AppStatus, now time.Time) (int64, error) {
	var total int64
	query := "select count(*) from occupy_application a where a.project_code = ? and a.status = ? and " +
		applicationPeriodEndSQL() + " >= ?"
	err := ex.QueryRowContext(ctx, query, projectCode(ctx), string(status), formatFilterTime(now)).Scan(&total)
	return total, err
}

func CountApplicationsByDateAndStatus(ctx context.Context, ex Ex, date core.Date, status core.AppStatus) (int64, error) {
	var total int64
	err := ex.QueryRowContext(ctx, "select count(*) from occupy_application where project_code = ? and apply_date = ? and status = ?",
		projectCode(ctx), string(date), string(status)).Scan(&total)
	return total, err
}

/* ------------------------------- 子表加载 ------------------------------- */

func loadChildren(ctx context.Context, ex Ex, apps []*core.Application) error {
	if len(apps) == 0 {
		return nil
	}
	byID := make(map[int64]*core.Application, len(apps))
	ids := make([]any, 0, len(apps))
	for _, app := range apps {
		byID[app.ID] = app
		ids = append(ids, app.ID)
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")

	if err := loadSegments(ctx, ex, ids, placeholders, byID); err != nil {
		return err
	}
	if err := loadVehicles(ctx, ex, ids, placeholders, byID); err != nil {
		return err
	}
	if err := loadSafety(ctx, ex, ids, placeholders, byID); err != nil {
		return err
	}
	return loadHistory(ctx, ex, ids, placeholders, byID)
}

func loadSegments(ctx context.Context, ex Ex, ids []any, placeholders string, byID map[int64]*core.Application) error {
	rows, err := ex.QueryContext(ctx,
		`select id, application_id, feature_id, range_mode, start_m, end_m, occupy_type, sort_no
		 from occupy_segment where application_id in (`+placeholders+`) order by application_id, sort_no, id`, ids...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var seg core.ApplicationSegment
		var rangeMode, occupyType string
		if err := rows.Scan(&seg.ID, &seg.ApplicationID, &seg.FeatureID, &rangeMode, &seg.StartM, &seg.EndM,
			&occupyType, &seg.SortNo); err != nil {
			return err
		}
		seg.RangeMode = core.RangeMode(rangeMode)
		seg.OccupyType = core.OccupyType(occupyType)
		if app, ok := byID[seg.ApplicationID]; ok {
			app.Segments = append(app.Segments, seg)
		}
	}
	return rows.Err()
}

func loadVehicles(ctx context.Context, ex Ex, ids []any, placeholders string, byID map[int64]*core.Application) error {
	rows, err := ex.QueryContext(ctx,
		`select id, application_id, segment_id, vehicle_type, quantity, start_time, end_time, occupy_type, at_m,
		        note, sort_no
		 from occupy_vehicle where application_id in (`+placeholders+`) order by application_id, sort_no, id`, ids...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var vehicle core.ApplicationVehicle
		var segmentID sql.NullInt64
		var startTime, endTime, occupyType, note sql.NullString
		var atM sql.NullInt64
		if err := rows.Scan(&vehicle.ID, &vehicle.ApplicationID, &segmentID, &vehicle.VehicleType, &vehicle.Quantity,
			&startTime, &endTime, &occupyType, &atM, &note, &vehicle.SortNo); err != nil {
			return err
		}
		vehicle.SegmentID = int64Ptr(segmentID)
		vehicle.StartTime = strPtr(startTime)
		vehicle.EndTime = strPtr(endTime)
		if occupyType.Valid && occupyType.String != "" {
			value := core.OccupyType(occupyType.String)
			vehicle.OccupyType = &value
		}
		if atM.Valid {
			value := int(atM.Int64)
			vehicle.AtM = &value
		}
		vehicle.Note = strPtr(note)
		if app, ok := byID[vehicle.ApplicationID]; ok {
			app.Vehicles = append(app.Vehicles, vehicle)
		}
	}
	return rows.Err()
}

func loadSafety(ctx context.Context, ex Ex, ids []any, placeholders string, byID map[int64]*core.Application) error {
	rows, err := ex.QueryContext(ctx,
		`select id, application_id, measure, sort_no
		 from occupy_safety where application_id in (`+placeholders+`) order by application_id, sort_no, id`, ids...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var safety core.ApplicationSafety
		if err := rows.Scan(&safety.ID, &safety.ApplicationID, &safety.Measure, &safety.SortNo); err != nil {
			return err
		}
		if app, ok := byID[safety.ApplicationID]; ok {
			app.Safety = append(app.Safety, safety)
		}
	}
	return rows.Err()
}

func loadHistory(ctx context.Context, ex Ex, ids []any, placeholders string, byID map[int64]*core.Application) error {
	rows, err := ex.QueryContext(ctx,
		`select id, application_id, action, operator_id, operator_name, occurred_at, changes_json
		 from application_history where application_id in (`+placeholders+`)
		 order by application_id, occurred_at, id`, ids...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var entry core.ApplicationHistory
		var operatorID sql.NullInt64
		var occurredAt sql.NullTime
		var changes sql.NullString
		if err := rows.Scan(&entry.ID, &entry.ApplicationID, &entry.Action, &operatorID, &entry.OperatorName,
			&occurredAt, &changes); err != nil {
			return err
		}
		entry.OperatorID = int64Ptr(operatorID)
		if occurredAt.Valid {
			entry.OccurredAt = occurredAt.Time
		}
		entry.ChangesJSON = strPtr(changes)
		if app, ok := byID[entry.ApplicationID]; ok {
			app.History = append(app.History, entry)
		}
	}
	return rows.Err()
}

/* -------------------------------- 写入 -------------------------------- */

// UnitAliasMap 读取已落库的单位别名映射（完整单位名 -> 四字别名），供新单据沿用/去重。
// excludeID 排除当前正在修改的单据自身，避免把自身旧别名当作别人占用。
func UnitAliasMap(ctx context.Context, ex Ex, excludeID int64) (map[string]string, error) {
	rows, err := ex.QueryContext(ctx,
		`select applicant_unit, unit_short from occupy_application where project_code = ? and id <> ? and unit_short <> '' order by id`,
		projectCode(ctx), excludeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	aliases := make(map[string]string)
	for rows.Next() {
		var unit, alias string
		if err := rows.Scan(&unit, &alias); err != nil {
			return nil, err
		}
		unit = strings.TrimSpace(unit)
		alias = strings.TrimSpace(alias)
		if unit == "" || alias == "" {
			continue
		}
		if _, exists := aliases[unit]; !exists {
			aliases[unit] = alias
		}
	}
	return aliases, rows.Err()
}

func InsertApplication(ctx context.Context, ex Ex, app *core.Application) (int64, error) {
	res, err := ex.ExecContext(ctx,
		`insert into occupy_application (project_code, code, owner_id, applicant_unit, unit_short, contact, phone, reason, purpose, district_id,
			apply_date, apply_end_date, start_time, end_time, default_occupy, status, source, remark, submitted_at,
			area_approver_id, area_approver_name, area_approver_dept, area_approved_at, area_opinion, area_action,
			approver_id, approver_name, approver_dept, approved_at, approval_opinion, approval_action,
			adjust_note, created_at, updated_at)
		 values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		projectCode(ctx), app.Code, app.OwnerID, app.ApplicantUnit, app.UnitShort, app.Contact, app.Phone, app.Reason, app.Purpose,
		nullableID(app.DistrictID),
		string(app.ApplyDate), nullableDate(app.ApplyEndDate), app.StartTime, app.EndTime, string(app.DefaultOccupy),
		string(app.Status), string(app.Source), nullableString(app.Remark), nullableStamp(app.SubmittedAt),
		nullableID(app.AreaApproverID), nullableString(app.AreaApproverName), nullableString(app.AreaApproverDept),
		nullableStamp(app.AreaApprovedAt), nullableString(app.AreaOpinion), nullableAction(app.AreaAction),
		nullableID(app.ApproverID), nullableString(app.ApproverName), nullableString(app.ApproverDept),
		nullableStamp(app.ApprovedAt), nullableString(app.ApprovalOpinion), nullableAction(app.ApprovalAction),
		nullableString(app.AdjustNote), stampValue(app.CreatedAt), stampValue(app.UpdatedAt))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func UpdateApplication(ctx context.Context, ex Ex, app *core.Application) error {
	_, err := ex.ExecContext(ctx,
		`update occupy_application set applicant_unit = ?, unit_short = ?, contact = ?, phone = ?, reason = ?,
			purpose = ?, district_id = ?, apply_date = ?, apply_end_date = ?, start_time = ?, end_time = ?, default_occupy = ?,
			status = ?, source = ?, remark = ?, submitted_at = ?,
			area_approver_id = ?, area_approver_name = ?, area_approver_dept = ?, area_approved_at = ?,
			area_opinion = ?, area_action = ?,
			approver_id = ?, approver_name = ?, approver_dept = ?, approved_at = ?, approval_opinion = ?,
			approval_action = ?, adjust_note = ?, updated_at = ?
		 where id = ? and project_code = ?`,
		app.ApplicantUnit, app.UnitShort, app.Contact, app.Phone, app.Reason, app.Purpose, nullableID(app.DistrictID), string(app.ApplyDate),
		nullableDate(app.ApplyEndDate), app.StartTime, app.EndTime, string(app.DefaultOccupy), string(app.Status),
		string(app.Source), nullableString(app.Remark), nullableStamp(app.SubmittedAt),
		nullableID(app.AreaApproverID), nullableString(app.AreaApproverName), nullableString(app.AreaApproverDept),
		nullableStamp(app.AreaApprovedAt), nullableString(app.AreaOpinion), nullableAction(app.AreaAction),
		nullableID(app.ApproverID), nullableString(app.ApproverName), nullableString(app.ApproverDept),
		nullableStamp(app.ApprovedAt), nullableString(app.ApprovalOpinion), nullableAction(app.ApprovalAction),
		nullableString(app.AdjustNote), stampValue(app.UpdatedAt), app.ID, projectCode(ctx))
	return err
}

func ReplaceSegments(ctx context.Context, ex Ex, appID int64, segments []core.ApplicationSegment) error {
	if _, err := ex.ExecContext(ctx, `delete from occupy_segment where application_id = ?`, appID); err != nil {
		return err
	}
	if len(segments) == 0 {
		return nil
	}
	// 逐行插入并回填自增 id：车辆要按 segment_id 挂到路段上，需要先拿到每段的 id。
	for i := range segments {
		seg := &segments[i]
		res, err := ex.ExecContext(ctx,
			`insert into occupy_segment (application_id, feature_id, range_mode, start_m, end_m, occupy_type, sort_no)
			 values (?, ?, ?, ?, ?, ?, ?)`,
			appID, seg.FeatureID, string(seg.RangeMode), seg.StartM, seg.EndM, string(seg.OccupyType), seg.SortNo)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		seg.ID = id
		seg.ApplicationID = appID
	}
	return nil
}

func ReplaceVehicles(ctx context.Context, ex Ex, appID int64, vehicles []core.ApplicationVehicle) error {
	if _, err := ex.ExecContext(ctx, `delete from occupy_vehicle where application_id = ?`, appID); err != nil {
		return err
	}
	if len(vehicles) == 0 {
		return nil
	}
	var builder strings.Builder
	builder.WriteString(`insert into occupy_vehicle (application_id, segment_id, vehicle_type, quantity,
		start_time, end_time, occupy_type, at_m, note, sort_no) values `)
	args := make([]any, 0, len(vehicles)*10)
	for i, vehicle := range vehicles {
		if i > 0 {
			builder.WriteString(", ")
		}
		builder.WriteString("(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)")
		args = append(args, appID, nullableID(vehicle.SegmentID), vehicle.VehicleType, vehicle.Quantity,
			nullableString(vehicle.StartTime), nullableString(vehicle.EndTime),
			nullableOccupyType(vehicle.OccupyType), nullableInt(vehicle.AtM),
			nullableString(vehicle.Note), vehicle.SortNo)
	}
	_, err := ex.ExecContext(ctx, builder.String(), args...)
	return err
}

func ReplaceSafety(ctx context.Context, ex Ex, appID int64, measures []core.ApplicationSafety) error {
	if _, err := ex.ExecContext(ctx, `delete from occupy_safety where application_id = ?`, appID); err != nil {
		return err
	}
	if len(measures) == 0 {
		return nil
	}
	var builder strings.Builder
	builder.WriteString(`insert into occupy_safety (application_id, measure, sort_no) values `)
	args := make([]any, 0, len(measures)*3)
	for i, safety := range measures {
		if i > 0 {
			builder.WriteString(", ")
		}
		builder.WriteString("(?, ?, ?)")
		args = append(args, appID, safety.Measure, safety.SortNo)
	}
	_, err := ex.ExecContext(ctx, builder.String(), args...)
	return err
}

// InsertHistory 只追加，不删除（与 JPA 的 history 关联一致）。
func InsertHistory(ctx context.Context, ex Ex, appID int64, entries []core.ApplicationHistory) error {
	if len(entries) == 0 {
		return nil
	}
	var builder strings.Builder
	builder.WriteString(`insert into application_history (application_id, action, operator_id, operator_name, occurred_at, changes_json) values `)
	args := make([]any, 0, len(entries)*6)
	for i, entry := range entries {
		if i > 0 {
			builder.WriteString(", ")
		}
		builder.WriteString("(?, ?, ?, ?, ?, ?)")
		args = append(args, appID, entry.Action, nullableID(entry.OperatorID), entry.OperatorName,
			entry.OccurredAt, nullableString(entry.ChangesJSON))
	}
	_, err := ex.ExecContext(ctx, builder.String(), args...)
	return err
}

func DeleteApplication(ctx context.Context, ex Ex, id int64) error {
	_, err := ex.ExecContext(ctx, `delete from occupy_application where id = ? and project_code = ?`, id, projectCode(ctx))
	return err
}

func IsForeignKeyError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "Error 1452") || strings.Contains(msg, "Error 1062") ||
		strings.Contains(msg, "a foreign key constraint fails") || strings.Contains(msg, "Duplicate entry")
}

func describe(err error) string {
	if err == nil {
		return ""
	}
	return fmt.Sprintf("%v", err)
}
