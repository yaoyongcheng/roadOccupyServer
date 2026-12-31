package data

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"roadoccupy.local/server/internal/core"
)

/* ------------------------------- 图例管理 ------------------------------- */

// MapLegendFilter 图例列表筛选：关键字（名称 / 说明）、车辆类型、图例类型、启用状态 + 分页。
type MapLegendFilter struct {
	Keyword     string
	VehicleType string
	LegendType  string
	Enabled     *bool
	Page        int
	Size        int
}

const mapLegendColumns = `id, legend_type, name, color, shape,
	coalesce(vehicle_type, ''), coalesce(road_tone, ''),
	description, sort_no, enabled, created_at, updated_at`

const mapLegendOrder = ` order by field(legend_type, 'VEHICLE', 'ROAD'), sort_no asc, id asc`

func scanMapLegend(scanner interface{ Scan(...any) error }) (*core.MapLegendVO, error) {
	var legend core.MapLegendVO
	var createdAt, updatedAt time.Time
	if err := scanner.Scan(
		&legend.ID, &legend.LegendType, &legend.Name, &legend.Color, &legend.Shape,
		&legend.VehicleType, &legend.RoadTone,
		&legend.Description, &legend.SortNo, &legend.Enabled, &createdAt, &updatedAt,
	); err != nil {
		return nil, err
	}
	legend.LegendTypeLabel = core.LegendTypeLabel(legend.LegendType)
	legend.ShapeLabel = core.LegendShapeLabel(legend.Shape)
	legend.RoadToneLabel = core.RoadToneLabel(legend.RoadTone)
	legend.CreatedAt = core.Stamp(createdAt)
	legend.UpdatedAt = core.Stamp(updatedAt)
	return &legend, nil
}

func buildMapLegendWhere(ctx context.Context, filter MapLegendFilter) (string, []any) {
	clauses := make([]string, 0, 5)
	args := make([]any, 0, 9)
	clauses = append(clauses, "project_code = ?")
	args = append(args, projectCode(ctx))
	if keyword := strings.ToLower(strings.TrimSpace(filter.Keyword)); keyword != "" {
		like := "%" + keyword + "%"
		clauses = append(clauses,
			"(lower(name) like ? or lower(description) like ? or lower(coalesce(vehicle_type, '')) like ?)")
		args = append(args, like, like, like)
	}
	if legendType := strings.ToUpper(strings.TrimSpace(filter.LegendType)); legendType != "" {
		clauses = append(clauses, "legend_type = ?")
		args = append(args, legendType)
	}
	if vehicleType := strings.TrimSpace(filter.VehicleType); vehicleType != "" {
		clauses = append(clauses, "legend_type = 'VEHICLE' and vehicle_type = ?")
		args = append(args, vehicleType)
	}
	if filter.Enabled != nil {
		clauses = append(clauses, "enabled = ?")
		args = append(args, *filter.Enabled)
	}
	return " where " + strings.Join(clauses, " and "), args
}

// ListMapLegends 分页查询图例（车辆图例在前、道路图例在后，同类型按 sort_no 正序）。
func ListMapLegends(ctx context.Context, ex Ex, filter MapLegendFilter) ([]*core.MapLegendVO, int64, error) {
	where, args := buildMapLegendWhere(ctx, filter)
	var total int64
	if err := ex.QueryRowContext(ctx, `select count(*) from map_legend`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	list := make([]*core.MapLegendVO, 0, filter.Size)
	if total == 0 {
		return list, total, nil
	}
	queryArgs := append(append([]any{}, args...), filter.Size, filter.Page*filter.Size)
	rows, err := ex.QueryContext(ctx,
		`select `+mapLegendColumns+` from map_legend`+where+mapLegendOrder+` limit ? offset ?`, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		legend, err := scanMapLegend(rows)
		if err != nil {
			return nil, 0, err
		}
		list = append(list, legend)
	}
	return list, total, rows.Err()
}

// ListEnabledMapLegends 查询全部启用中的图例（移动端 /api/meta 使用）。
func ListEnabledMapLegends(ctx context.Context, ex Ex) ([]core.MapLegendVO, error) {
	rows, err := ex.QueryContext(ctx,
		`select `+mapLegendColumns+` from map_legend where project_code = ? and enabled = true`+mapLegendOrder, projectCode(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]core.MapLegendVO, 0, 10)
	for rows.Next() {
		legend, err := scanMapLegend(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *legend)
	}
	return list, rows.Err()
}

// MapLegendDistinctValues 现有图例中出现过的车辆类型 / 形状 / 颜色（保持图例排序）。
// 管理台图例表单的「选择已有」选项 = 内置项 + 这里的自定义项，自定义保存后自动进入后续可选项。
type MapLegendDistinctValues struct {
	VehicleTypes []string
	Shapes       []string
	Colors       []string
}

// ListMapLegendDistinctValues 汇总全部图例（含停用）已使用过的车辆类型、形状与颜色。
func ListMapLegendDistinctValues(ctx context.Context, ex Ex) (*MapLegendDistinctValues, error) {
	rows, err := ex.QueryContext(ctx,
		`select legend_type, coalesce(vehicle_type, ''), shape, color from map_legend where project_code = ?`+mapLegendOrder, projectCode(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := &MapLegendDistinctValues{
		VehicleTypes: make([]string, 0, 8),
		Shapes:       make([]string, 0, 8),
		Colors:       make([]string, 0, 8),
	}
	seenVehicleTypes := make(map[string]bool)
	seenShapes := make(map[string]bool)
	seenColors := make(map[string]bool)
	for rows.Next() {
		var legendType, vehicleType, shape, color string
		if err := rows.Scan(&legendType, &vehicleType, &shape, &color); err != nil {
			return nil, err
		}
		vehicleType = strings.TrimSpace(vehicleType)
		if legendType == core.LegendTypeVehicle && vehicleType != "" && !seenVehicleTypes[vehicleType] {
			seenVehicleTypes[vehicleType] = true
			out.VehicleTypes = append(out.VehicleTypes, vehicleType)
		}
		shape = strings.ToLower(strings.TrimSpace(shape))
		if shape != "" && !seenShapes[shape] {
			seenShapes[shape] = true
			out.Shapes = append(out.Shapes, shape)
		}
		color = strings.ToLower(strings.TrimSpace(color))
		if color != "" && !seenColors[color] {
			seenColors[color] = true
			out.Colors = append(out.Colors, color)
		}
	}
	return out, rows.Err()
}

// FindMapLegendByID 按 id 查询图例，不存在返回 nil。
func FindMapLegendByID(ctx context.Context, ex Ex, id int64) (*core.MapLegendVO, error) {
	legend, err := scanMapLegend(ex.QueryRowContext(ctx,
		`select `+mapLegendColumns+` from map_legend where id = ? and project_code = ?`, id, projectCode(ctx)))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return legend, nil
}

// MapLegendNameExists 判断同类型下是否存在同名图例（不区分大小写），excludeID 用于编辑时排除自身。
func MapLegendNameExists(ctx context.Context, ex Ex, legendType, name string, excludeID int64) (bool, error) {
	var count int
	err := ex.QueryRowContext(ctx,
		`select count(*) from map_legend
		 where project_code = ? and legend_type = ? and lower(name) = lower(?) and id <> ?`,
		projectCode(ctx), legendType, strings.TrimSpace(name), excludeID).Scan(&count)
	return count > 0, err
}

// MapLegendBindingConflict 查询同类型、同绑定对象下另一条「启用中」图例（用于唯一生效绑定校验）。
// 车辆图例按 vehicle_type，道路图例按 road_tone；不存在返回 nil。
func MapLegendBindingConflict(ctx context.Context, ex Ex, legendType, vehicleType, roadTone string, excludeID int64) (*core.MapLegendVO, error) {
	var (
		row *sql.Row
	)
	if legendType == core.LegendTypeVehicle {
		row = ex.QueryRowContext(ctx,
			`select `+mapLegendColumns+` from map_legend
			 where project_code = ? and legend_type = 'VEHICLE' and enabled = true and vehicle_type = ? and id <> ?
			 order by sort_no asc, id asc limit 1`, projectCode(ctx), vehicleType, excludeID)
	} else {
		row = ex.QueryRowContext(ctx,
			`select `+mapLegendColumns+` from map_legend
			 where project_code = ? and legend_type = 'ROAD' and enabled = true and road_tone = ? and id <> ?
			 order by sort_no asc, id asc limit 1`, projectCode(ctx), roadTone, excludeID)
	}
	legend, err := scanMapLegend(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return legend, nil
}

// NextMapLegendSortNo 同类型下一个排序号（当前最大值 + 10，空类型从 10 开始）。
func NextMapLegendSortNo(ctx context.Context, ex Ex, legendType string) (int, error) {
	var maxSort sql.NullInt64
	if err := ex.QueryRowContext(ctx,
		`select max(sort_no) from map_legend where project_code = ? and legend_type = ?`, projectCode(ctx), legendType).Scan(&maxSort); err != nil {
		return 0, err
	}
	if !maxSort.Valid {
		return 10, nil
	}
	return int(maxSort.Int64) + 10, nil
}

func nullableLegendString(value string) any {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return value
}

func InsertMapLegend(ctx context.Context, ex Ex, legend *core.MapLegendVO, now time.Time) (int64, error) {
	res, err := ex.ExecContext(ctx,
		`insert into map_legend
		 (project_code, legend_type, name, color, shape, vehicle_type, road_tone, description, sort_no, enabled, created_at, updated_at)
		 values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		projectCode(ctx), legend.LegendType, legend.Name, legend.Color, legend.Shape,
		nullableLegendString(legend.VehicleType), nullableLegendString(legend.RoadTone),
		legend.Description, legend.SortNo, legend.Enabled, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func UpdateMapLegend(ctx context.Context, ex Ex, legend *core.MapLegendVO, now time.Time) error {
	_, err := ex.ExecContext(ctx,
		`update map_legend
		 set legend_type = ?, name = ?, color = ?, shape = ?, vehicle_type = ?, road_tone = ?,
		     description = ?, updated_at = ?
		 where id = ? and project_code = ?`,
		legend.LegendType, legend.Name, legend.Color, legend.Shape,
		nullableLegendString(legend.VehicleType), nullableLegendString(legend.RoadTone),
		legend.Description, now, legend.ID, projectCode(ctx))
	return err
}

func UpdateMapLegendEnabled(ctx context.Context, ex Ex, id int64, enabled bool, now time.Time) error {
	_, err := ex.ExecContext(ctx,
		`update map_legend set enabled = ?, updated_at = ? where id = ? and project_code = ?`, enabled, now, id, projectCode(ctx))
	return err
}

func DeleteMapLegend(ctx context.Context, ex Ex, id int64) error {
	_, err := ex.ExecContext(ctx, `delete from map_legend where id = ? and project_code = ?`, id, projectCode(ctx))
	return err
}

// VehicleTypeUsed 判断某车辆类型是否已被历史单据使用过：
// 自定义车辆类型对应的图例被删除后，历史单据仍允许保存/重提，不因选项消失而卡住。
func VehicleTypeUsed(ctx context.Context, ex Ex, vehicleType string) (bool, error) {
	var one int
	err := ex.QueryRowContext(ctx,
		`select 1 from occupy_vehicle v join occupy_application a on a.id = v.application_id
		 where a.project_code = ? and v.vehicle_type = ? limit 1`, projectCode(ctx), vehicleType).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}
