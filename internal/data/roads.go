package data

import (
	"context"
	"database/sql"
	"errors"

	"roadoccupy.local/server/internal/core"
)

const roadColumns = `feature_id, name, area, road_type, points_json, length_m, width_m, allow_half, sort_no`

func scanRoad(row interface{ Scan(...any) error }) (*core.Road, error) {
	var road core.Road
	var width sql.NullFloat64
	err := row.Scan(&road.FeatureID, &road.Name, &road.Area, &road.RoadType, &road.PointsJSON,
		&road.LengthM, &width, &road.AllowHalf, &road.SortNo)
	if err != nil {
		return nil, err
	}
	road.WidthM = floatOf(width)
	return &road, nil
}

func AllRoads(ctx context.Context, ex Ex) ([]*core.Road, error) {
	rows, err := ex.QueryContext(ctx, `select `+roadColumns+` from road order by sort_no asc`)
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
	row := ex.QueryRowContext(ctx, `select `+roadColumns+` from road where feature_id = ?`, featureID)
	road, err := scanRoad(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return road, err
}

// UpsertRoad 同步源系统道路：按 feature_id 覆盖写入。
func UpsertRoad(ctx context.Context, ex Ex, road *core.Road) error {
	_, err := ex.ExecContext(ctx,
		`insert into road (feature_id, name, area, road_type, points_json, length_m, width_m, allow_half, sort_no)
		 values (?, ?, ?, ?, ?, ?, ?, ?, ?)
		 on duplicate key update name = values(name), area = values(area), road_type = values(road_type),
		   points_json = values(points_json), length_m = values(length_m), width_m = values(width_m),
		   allow_half = values(allow_half), sort_no = values(sort_no)`,
		road.FeatureID, road.Name, road.Area, road.RoadType, road.PointsJSON, road.LengthM, road.WidthM,
		road.AllowHalf, road.SortNo)
	return err
}
