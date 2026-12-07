package data

import (
	"context"
	"database/sql"
	"errors"

	"roadoccupy.local/server/internal/core"
)

type CredentialRow struct {
	ID             int64
	SystemCode     string
	SystemName     string
	BaseURL        string
	AccountCipher  string
	PasswordCipher string
	KeyVersion     int
	Enabled        bool
	CreatedAt      core.Timestamp
	UpdatedAt      core.Timestamp
	UpdatedBy      *string
}

func FindCredential(ctx context.Context, ex Ex, systemCode string) (*CredentialRow, error) {
	var row CredentialRow
	var updatedBy sql.NullString
	var createdAt, updatedAt sql.NullTime
	err := ex.QueryRowContext(ctx,
		`select id, system_code, system_name, base_url, account_cipher, password_cipher, key_version,
			enabled, created_at, updated_at, updated_by
		 from external_credential where system_code = ?`, systemCode).
		Scan(&row.ID, &row.SystemCode, &row.SystemName, &row.BaseURL, &row.AccountCipher, &row.PasswordCipher,
			&row.KeyVersion, &row.Enabled, &createdAt, &updatedAt, &updatedBy)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	row.UpdatedBy = strPtr(updatedBy)
	if createdAt.Valid {
		row.CreatedAt = core.Timestamp{Time: createdAt.Time}
	}
	if updatedAt.Valid {
		row.UpdatedAt = core.Timestamp{Time: updatedAt.Time}
	}
	return &row, nil
}

func InsertCredential(ctx context.Context, ex Ex, row *CredentialRow) (int64, error) {
	res, err := ex.ExecContext(ctx,
		`insert into external_credential (system_code, system_name, base_url, account_cipher, password_cipher,
			key_version, enabled, created_at, updated_at, updated_by)
		 values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		row.SystemCode, row.SystemName, row.BaseURL, row.AccountCipher, row.PasswordCipher, row.KeyVersion,
		row.Enabled, row.CreatedAt.Time, row.UpdatedAt.Time, nullableString(row.UpdatedBy))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func UpdateCredential(ctx context.Context, ex Ex, row *CredentialRow) error {
	_, err := ex.ExecContext(ctx,
		`update external_credential set system_name = ?, base_url = ?, account_cipher = ?, password_cipher = ?,
			key_version = ?, enabled = ?, updated_at = ?, updated_by = ? where id = ?`,
		row.SystemName, row.BaseURL, row.AccountCipher, row.PasswordCipher, row.KeyVersion, row.Enabled,
		row.UpdatedAt.Time, nullableString(row.UpdatedBy), row.ID)
	return err
}
