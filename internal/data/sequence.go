package data

import (
	"context"
	"database/sql"
	"errors"

	"roadoccupy.local/server/internal/core"
)

// NextSequenceValue 对应 SequenceService.nextCode：按申请日期取号，行锁串行化。
func NextSequenceValue(ctx context.Context, ex Ex, date core.Date, prefix string) (int, error) {
	var current int
	err := ex.QueryRowContext(ctx,
		`select current_value from business_sequence where biz_date = ? for update`, string(date)).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) {
		if _, insertErr := ex.ExecContext(ctx,
			`insert into business_sequence (biz_date, prefix, current_value) values (?, ?, 1)`,
			string(date), prefix); insertErr != nil {
			return 0, insertErr
		}
		return 1, nil
	}
	if err != nil {
		return 0, err
	}
	current++
	if _, err := ex.ExecContext(ctx,
		`update business_sequence set current_value = ? where biz_date = ?`, current, string(date)); err != nil {
		return 0, err
	}
	return current, nil
}

type SiteMapRow struct {
	Version      string
	ProjectName  string
	Generator    string
	MapUpdatedAt *core.Timestamp
	BaseKind     string
	BaseViewBox  string
	BaseContent  string
}

func FindSiteMap(ctx context.Context, ex Ex, id int64) (*SiteMapRow, error) {
	var row SiteMapRow
	var version, projectName, generator, baseKind, baseViewBox, baseContent sql.NullString
	var updatedAt sql.NullTime
	err := ex.QueryRowContext(ctx,
		`select version, project_name, generator, map_updated_at, base_kind, base_view_box, base_content
		 from site_map where id = ? and project_code = ?`, id, projectCode(ctx)).
		Scan(&version, &projectName, &generator, &updatedAt, &baseKind, &baseViewBox, &baseContent)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	row.Version = strOf(version)
	row.ProjectName = strOf(projectName)
	row.Generator = strOf(generator)
	row.MapUpdatedAt = stampOf(updatedAt)
	row.BaseKind = strOf(baseKind)
	row.BaseViewBox = strOf(baseViewBox)
	row.BaseContent = strOf(baseContent)
	return &row, nil
}
