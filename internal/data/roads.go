package data

import (
	"context"
	"database/sql"
	"errors"

	"roadoccupy.local/server/internal/core"
)

const roadColumns = `feature_id, coalesce(parent_feature_id, ''), segment_no, name, area, road_type, points_json, length_m, width_m, allow_half, sort_no`

func scanRoad(row interface{ Scan(...any) error }) (*core.Road, error) {
	var road core.Road
	var width sql.NullFloat64
	err := row.Scan(&road.FeatureID, &road.ParentFeatureID, &road.SegmentNo, &road.Name, &road.Area,
		&road.RoadType, &road.PointsJSON, &road.LengthM, &width, &road.AllowHalf, &road.SortNo)
	if err != nil {
		return nil, err
	}
	road.WidthM = floatOf(width)
	return &road, nil
}

func AllRoads(ctx context.Context, ex Ex) ([]*core.Road, error) {
	rows, err := ex.QueryContext(ctx, `select `+roadColumns+` from road where project_code = ? order by sort_no asc`, projectCode(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]*core.Road, 0, 32)
	for rows.Next() {
		road, err := scanRoad(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, road)
	}
	return list, rows.Err()
}

// DerivedRoads 查询当前项目下所有「分段道路」（跨片区道路按片区边界打断后的子段），
// 按原始道路 + 段序号排序。读取地图快照时用它把原始道路替换为分段道路。
func DerivedRoads(ctx context.Context, ex Ex) ([]*core.Road, error) {
	rows, err := ex.QueryContext(ctx,
		`select `+roadColumns+` from road
		 where project_code = ? and parent_feature_id is not null and parent_feature_id <> ''
		 order by parent_feature_id asc, segment_no asc, feature_id asc`, projectCode(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]*core.Road, 0, 32)
	for rows.Next() {
		road, err := scanRoad(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, road)
	}
	return list, rows.Err()
}

func FindRoad(ctx context.Context, ex Ex, featureID string) (*core.Road, error) {
	row := ex.QueryRowContext(ctx, `select `+roadColumns+` from road where feature_id = ? and project_code = ?`, featureID, projectCode(ctx))
	road, err := scanRoad(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return road, err
}

// UpsertRoad 同步源系统道路 / 分段道路：按 feature_id 覆盖写入。
func UpsertRoad(ctx context.Context, ex Ex, road *core.Road) error {
	_, err := ex.ExecContext(ctx,
		`insert into road (project_code, feature_id, parent_feature_id, segment_no, name, area, road_type, points_json, length_m, width_m, allow_half, sort_no)
		 values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 on duplicate key update project_code = values(project_code), parent_feature_id = values(parent_feature_id),
		   segment_no = values(segment_no), name = values(name), area = values(area),
		   road_type = values(road_type), points_json = values(points_json), length_m = values(length_m),
		   width_m = values(width_m), allow_half = values(allow_half), sort_no = values(sort_no)`,
		projectCode(ctx), road.FeatureID, road.ParentFeatureID, road.SegmentNo, road.Name, road.Area, road.RoadType,
		road.PointsJSON, road.LengthM, road.WidthM, road.AllowHalf, road.SortNo)
	return err
}

// MaxRoadSegmentNo 查询某条原始道路已有分段的段序号最大值（没有分段返回 0）。
func MaxRoadSegmentNo(ctx context.Context, ex Ex, parentFeatureID string) (int, error) {
	var maxNo int
	err := ex.QueryRowContext(ctx,
		`select coalesce(max(segment_no), 0) from road where project_code = ? and parent_feature_id = ?`,
		projectCode(ctx), parentFeatureID).Scan(&maxNo)
	return maxNo, err
}

// RemoveRoadSegmentRow 手动分段后处理被拆分的旧分段道路：
// 未被占道段引用的直接删除；已被历史占道段引用的转为普通历史道路（不再出现在最新地图）。
func RemoveRoadSegmentRow(ctx context.Context, ex Ex, featureID string) error {
	var refs int
	if err := ex.QueryRowContext(ctx,
		`select count(*) from occupy_segment where feature_id = ?`, featureID).Scan(&refs); err != nil {
		return err
	}
	if refs > 0 {
		_, err := ex.ExecContext(ctx,
			`update road set parent_feature_id = '', segment_no = 0 where project_code = ? and feature_id = ?`,
			projectCode(ctx), featureID)
		return err
	}
	_, err := ex.ExecContext(ctx,
		`delete from road where project_code = ? and feature_id = ?`,
		projectCode(ctx), featureID)
	return err
}

// CleanupRoadSegments 清理本次重算后不再使用的分段道路：
//   - 未被任何占道段引用的分段直接删除；
//   - 已被历史占道段引用的分段（occupy_segment.feature_id 外键）不能删除，
//     转为普通历史道路（parent_feature_id 置空），不再出现在最新地图上。
//
// keep 为本次重算生成的分段 feature_id 集合。
func CleanupRoadSegments(ctx context.Context, ex Ex, keep map[string]bool) error {
	rows, err := ex.QueryContext(ctx,
		`select feature_id from road where project_code = ? and parent_feature_id is not null and parent_feature_id <> ''`,
		projectCode(ctx))
	if err != nil {
		return err
	}
	stale := make([]string, 0)
	for rows.Next() {
		var featureID string
		if err := rows.Scan(&featureID); err != nil {
			rows.Close()
			return err
		}
		if !keep[featureID] {
			stale = append(stale, featureID)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, featureID := range stale {
		var refs int
		if err := ex.QueryRowContext(ctx,
			`select count(*) from occupy_segment where feature_id = ?`, featureID).Scan(&refs); err != nil {
			return err
		}
		if refs > 0 {
			if _, err := ex.ExecContext(ctx,
				`update road set parent_feature_id = '', segment_no = 0 where project_code = ? and feature_id = ?`,
				projectCode(ctx), featureID); err != nil {
				return err
			}
			continue
		}
		if _, err := ex.ExecContext(ctx,
			`delete from road where project_code = ? and feature_id = ?`,
			projectCode(ctx), featureID); err != nil {
			return err
		}
	}
	return nil
}
