package data

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"roadoccupy.local/server/internal/core"
)

type SnapshotRow struct {
	ID              int64
	SystemCode      string
	ProjectID       string
	VersionID       int64
	VersionName     *string
	VersionDesc     *string
	SourceUpdatedAt *core.Timestamp
	FetchedAt       core.Timestamp
	ViewW           int
	ViewH           int
	BaseSvg         string
	PolygonCount    int
	LineCount       int
	PointCount      int
	RoadCount       int
	Current         bool
	CreatedAt       core.Timestamp
}

const snapshotColumns = `id, system_code, project_id, version_id, version_name, version_desc, source_updated_at,
	fetched_at, view_w, view_h, base_svg, polygon_count, line_count, point_count, road_count, is_current, created_at`

func scanSnapshot(row interface{ Scan(...any) error }) (*SnapshotRow, error) {
	var snapshot SnapshotRow
	var versionName, versionDesc sql.NullString
	var sourceUpdatedAt, fetchedAt, createdAt sql.NullTime
	err := row.Scan(&snapshot.ID, &snapshot.SystemCode, &snapshot.ProjectID, &snapshot.VersionID, &versionName,
		&versionDesc, &sourceUpdatedAt, &fetchedAt, &snapshot.ViewW, &snapshot.ViewH, &snapshot.BaseSvg,
		&snapshot.PolygonCount, &snapshot.LineCount, &snapshot.PointCount, &snapshot.RoadCount,
		&snapshot.Current, &createdAt)
	if err != nil {
		return nil, err
	}
	snapshot.VersionName = strPtr(versionName)
	snapshot.VersionDesc = strPtr(versionDesc)
	snapshot.SourceUpdatedAt = stampOf(sourceUpdatedAt)
	if fetchedAt.Valid {
		snapshot.FetchedAt = core.Timestamp{Time: fetchedAt.Time}
	}
	if createdAt.Valid {
		snapshot.CreatedAt = core.Timestamp{Time: createdAt.Time}
	}
	return &snapshot, nil
}

func CurrentSnapshot(ctx context.Context, ex Ex, systemCode string) (*SnapshotRow, error) {
	row := ex.QueryRowContext(ctx,
		`select `+snapshotColumns+` from map_snapshot
		 where project_code = ? and system_code = ? and is_current = true order by id desc limit 1`,
		projectCode(ctx), systemCode)
	snapshot, err := scanSnapshot(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return snapshot, err
}

// FindSnapshotByID 在当前请求项目内按主键查询快照，管理台查看历史版本预览图时用于校验归属。
func FindSnapshotByID(ctx context.Context, ex Ex, id int64) (*SnapshotRow, error) {
	row := ex.QueryRowContext(ctx,
		`select `+snapshotColumns+` from map_snapshot where id = ? and project_code = ?`, id, projectCode(ctx))
	snapshot, err := scanSnapshot(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return snapshot, err
}

func SnapshotHistory(ctx context.Context, ex Ex, systemCode string) ([]*SnapshotRow, error) {
	rows, err := ex.QueryContext(ctx,
		`select `+snapshotColumns+` from map_snapshot where project_code = ? and system_code = ? order by id desc limit 10`,
		projectCode(ctx), systemCode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]*SnapshotRow, 0, 10)
	for rows.Next() {
		snapshot, err := scanSnapshot(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, snapshot)
	}
	return list, rows.Err()
}

func ClearCurrentSnapshot(ctx context.Context, ex Ex, systemCode string) error {
	_, err := ex.ExecContext(ctx,
		`update map_snapshot set is_current = false where project_code = ? and system_code = ? and is_current = true`,
		projectCode(ctx), systemCode)
	return err
}

func InsertSnapshot(ctx context.Context, ex Ex, snapshot *SnapshotRow) (int64, error) {
	res, err := ex.ExecContext(ctx,
		`insert into map_snapshot (project_code, system_code, project_id, version_id, version_name, version_desc,
			source_updated_at, fetched_at, view_w, view_h, base_svg, polygon_count, line_count, point_count,
			road_count, is_current, created_at)
		 values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		projectCode(ctx), snapshot.SystemCode, snapshot.ProjectID, snapshot.VersionID, nullableString(snapshot.VersionName),
		nullableString(snapshot.VersionDesc), nullableStamp(snapshot.SourceUpdatedAt), snapshot.FetchedAt.Time,
		snapshot.ViewW, snapshot.ViewH, snapshot.BaseSvg, snapshot.PolygonCount, snapshot.LineCount,
		snapshot.PointCount, snapshot.RoadCount, snapshot.Current, snapshot.CreatedAt.Time)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

type FeatureRow struct {
	ID             int64
	SnapshotID     int64
	FeatureID      string
	FeatureType    string
	SourceID       *int64
	Name           *string
	GeometryJSON   string
	SourceGeometry *string
	LengthM        *float64
	WidthM         *float64
	AllowHalf      *bool
	Area           *string
	ZIndex         *int
	SortNo         *int
}

func SnapshotFeatures(ctx context.Context, ex Ex, snapshotID int64, featureType string) ([]*FeatureRow, error) {
	rows, err := ex.QueryContext(ctx,
		`select id, snapshot_id, feature_id, feature_type, source_id, name, geometry_json, source_geometry,
			length_m, width_m, allow_half, area, z_index, sort_no
		 from map_snapshot_feature where snapshot_id = ? and feature_type = ? order by sort_no asc`,
		snapshotID, featureType)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]*FeatureRow, 0, 64)
	for rows.Next() {
		var feature FeatureRow
		var sourceID sql.NullInt64
		var name, sourceGeometry, area sql.NullString
		var lengthM, widthM sql.NullFloat64
		var allowHalf sql.NullBool
		var zIndex, sortNo sql.NullInt64
		if err := rows.Scan(&feature.ID, &feature.SnapshotID, &feature.FeatureID, &feature.FeatureType,
			&sourceID, &name, &feature.GeometryJSON, &sourceGeometry, &lengthM, &widthM, &allowHalf,
			&area, &zIndex, &sortNo); err != nil {
			return nil, err
		}
		feature.SourceID = int64Ptr(sourceID)
		feature.Name = strPtr(name)
		feature.SourceGeometry = strPtr(sourceGeometry)
		if lengthM.Valid {
			value := lengthM.Float64
			feature.LengthM = &value
		}
		if widthM.Valid {
			value := widthM.Float64
			feature.WidthM = &value
		}
		if allowHalf.Valid {
			value := allowHalf.Bool
			feature.AllowHalf = &value
		}
		feature.Area = strPtr(area)
		if zIndex.Valid {
			value := int(zIndex.Int64)
			feature.ZIndex = &value
		}
		if sortNo.Valid {
			value := int(sortNo.Int64)
			feature.SortNo = &value
		}
		list = append(list, &feature)
	}
	return list, rows.Err()
}

func InsertSnapshotFeatures(ctx context.Context, ex Ex, features []FeatureRow) error {
	const batch = 200
	for start := 0; start < len(features); start += batch {
		end := start + batch
		if end > len(features) {
			end = len(features)
		}
		chunk := features[start:end]
		var builder strings.Builder
		builder.WriteString(`insert into map_snapshot_feature (snapshot_id, feature_id, feature_type, source_id,
			name, geometry_json, source_geometry, length_m, width_m, allow_half, area, z_index, sort_no) values `)
		args := make([]any, 0, len(chunk)*13)
		for i, feature := range chunk {
			if i > 0 {
				builder.WriteString(", ")
			}
			builder.WriteString("(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)")
			args = append(args, feature.SnapshotID, feature.FeatureID, feature.FeatureType,
				nullableID(feature.SourceID), nullableString(feature.Name), feature.GeometryJSON,
				nullableString(feature.SourceGeometry), nullableFloat(feature.LengthM), nullableFloat(feature.WidthM),
				nullableBool(feature.AllowHalf), nullableString(feature.Area), nullableInt(feature.ZIndex),
				nullableInt(feature.SortNo))
		}
		if _, err := ex.ExecContext(ctx, builder.String(), args...); err != nil {
			return err
		}
	}
	return nil
}

type PictureRow struct {
	ID              int64
	SnapshotID      int64
	SourcePictureID *int64
	PictureName     *string
	ContentType     string
	ByteSize        int
	Content         []byte
	FetchedAt       core.Timestamp
}

func SnapshotPicture(ctx context.Context, ex Ex, snapshotID int64) (*PictureRow, error) {
	var picture PictureRow
	var sourcePictureID sql.NullInt64
	var pictureName sql.NullString
	var fetchedAt sql.NullTime
	err := ex.QueryRowContext(ctx,
		`select id, snapshot_id, source_picture_id, picture_name, content_type, byte_size, content, fetched_at
		 from map_snapshot_picture where snapshot_id = ? order by id desc limit 1`, snapshotID).
		Scan(&picture.ID, &picture.SnapshotID, &sourcePictureID, &pictureName, &picture.ContentType,
			&picture.ByteSize, &picture.Content, &fetchedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	picture.SourcePictureID = int64Ptr(sourcePictureID)
	picture.PictureName = strPtr(pictureName)
	if fetchedAt.Valid {
		picture.FetchedAt = core.Timestamp{Time: fetchedAt.Time}
	}
	return &picture, nil
}

func InsertSnapshotPicture(ctx context.Context, ex Ex, picture *PictureRow) error {
	_, err := ex.ExecContext(ctx,
		`insert into map_snapshot_picture (snapshot_id, source_picture_id, picture_name, content_type,
			byte_size, content, fetched_at) values (?, ?, ?, ?, ?, ?, ?)`,
		picture.SnapshotID, nullableID(picture.SourcePictureID), nullableString(picture.PictureName),
		picture.ContentType, picture.ByteSize, picture.Content, picture.FetchedAt.Time)
	return err
}

func nullableFloat(value *float64) any {
	if value == nil {
		return nil
	}
	return *value
}

func nullableBool(value *bool) any {
	if value == nil {
		return nil
	}
	return *value
}

func nullableInt(value *int) any {
	if value == nil {
		return nil
	}
	return *value
}
