package svc

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"roadoccupy.local/server/internal/config"
	"roadoccupy.local/server/internal/core"
	"roadoccupy.local/server/internal/data"
)

// CredentialService 外部系统凭据的存取：写入即加密，默认只回掩码，解密走 resolve 并留审计日志。
type CredentialService struct {
	store  *data.Store
	cipher *CredentialCipher
}

func NewCredentialService(store *data.Store, cfg *config.Config) (*CredentialService, error) {
	cipher, err := NewCredentialCipher(cfg.Integration.EncKey)
	if err != nil {
		return nil, err
	}
	return &CredentialService{store: store, cipher: cipher}, nil
}

func NormalizeSystemCode(systemCode string) (string, error) {
	if strings.TrimSpace(systemCode) == "" {
		return "", core.Invalid("系统标识不能为空")
	}
	return strings.ToUpper(strings.TrimSpace(systemCode)), nil
}

func (s *CredentialService) Save(ctx context.Context, systemCode string, req CredentialSaveRequest, operator string) (*core.CredentialVO, error) {
	code, err := NormalizeSystemCode(systemCode)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	var saved *data.CredentialRow
	err = s.store.Write(ctx, func(ex data.Ex) error {
		row, err := data.FindCredential(ctx, ex, code)
		if err != nil {
			return err
		}
		if row == nil {
			row = &data.CredentialRow{
				SystemCode: code,
				KeyVersion: 1,
				Enabled:    true,
				CreatedAt:  core.Timestamp{Time: now},
			}
		}
		accountCipher, err := s.cipher.Encrypt(strings.TrimSpace(req.Account))
		if err != nil {
			return core.NewErrorMsg(core.CodeInternalError, "凭据加密失败")
		}
		passwordCipher, err := s.cipher.Encrypt(req.Password)
		if err != nil {
			return core.NewErrorMsg(core.CodeInternalError, "凭据加密失败")
		}
		row.SystemName = strings.TrimSpace(req.SystemName)
		row.BaseURL = strings.TrimRight(strings.TrimSpace(req.BaseURL), "/")
		row.AccountCipher = accountCipher
		row.PasswordCipher = passwordCipher
		if req.Enabled != nil {
			row.Enabled = *req.Enabled
		}
		row.UpdatedAt = core.Timestamp{Time: now}
		updatedBy := operator
		row.UpdatedBy = &updatedBy
		if row.ID == 0 {
			id, err := data.InsertCredential(ctx, ex, row)
			if err != nil {
				return err
			}
			row.ID = id
		} else if err := data.UpdateCredential(ctx, ex, row); err != nil {
			return err
		}
		saved = row
		return nil
	})
	if err != nil {
		return nil, err
	}
	log.Printf("外部凭据已更新 systemCode=%s operator=%s baseUrl=%s", code, operator, saved.BaseURL)
	return s.toVO(saved)
}

func (s *CredentialService) Status(ctx context.Context, systemCode string) (*core.CredentialVO, error) {
	code, err := NormalizeSystemCode(systemCode)
	if err != nil {
		return nil, err
	}
	var row *data.CredentialRow
	err = s.store.Read(ctx, func(ex data.Ex) error {
		var findErr error
		row, findErr = data.FindCredential(ctx, ex, code)
		return findErr
	})
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, core.NotFound("尚未配置该系统凭据")
	}
	return s.toVO(row)
}

func (s *CredentialService) Configured(ctx context.Context, systemCode string) (bool, error) {
	code, err := NormalizeSystemCode(systemCode)
	if err != nil {
		return false, err
	}
	var row *data.CredentialRow
	if err := s.store.Read(ctx, func(ex data.Ex) error {
		var findErr error
		row, findErr = data.FindCredential(ctx, ex, code)
		return findErr
	}); err != nil {
		return false, err
	}
	return row != nil && row.Enabled, nil
}

// Resolve 解密读取凭据，调用方必须是服务端集成流程或显式 reveal 请求。
func (s *CredentialService) Resolve(ctx context.Context, systemCode, operator, scene string) (*core.CredentialSecretVO, error) {
	code, err := NormalizeSystemCode(systemCode)
	if err != nil {
		return nil, err
	}
	var row *data.CredentialRow
	if err := s.store.Read(ctx, func(ex data.Ex) error {
		var findErr error
		row, findErr = data.FindCredential(ctx, ex, code)
		return findErr
	}); err != nil {
		return nil, err
	}
	if row == nil {
		return nil, core.NotFound("尚未配置该系统凭据")
	}
	if !row.Enabled {
		return nil, core.State("该系统凭据已停用")
	}
	log.Printf("外部凭据被读取 systemCode=%s operator=%s scene=%s", row.SystemCode, operator, scene)
	account, err := s.cipher.Decrypt(row.AccountCipher)
	if err != nil {
		return nil, core.NewErrorMsg(core.CodeInternalError, err.Error())
	}
	password, err := s.cipher.Decrypt(row.PasswordCipher)
	if err != nil {
		return nil, core.NewErrorMsg(core.CodeInternalError, err.Error())
	}
	return &core.CredentialSecretVO{
		SystemCode: row.SystemCode,
		SystemName: row.SystemName,
		BaseURL:    row.BaseURL,
		Account:    account,
		Password:   password,
		UpdatedAt:  core.Stamp(row.UpdatedAt.Time),
	}, nil
}

func (s *CredentialService) toVO(row *data.CredentialRow) (*core.CredentialVO, error) {
	account, err := s.cipher.Decrypt(row.AccountCipher)
	if err != nil {
		return nil, core.NewErrorMsg(core.CodeInternalError, err.Error())
	}
	return &core.CredentialVO{
		SystemCode:    row.SystemCode,
		SystemName:    row.SystemName,
		BaseURL:       row.BaseURL,
		AccountMasked: Mask(account),
		Configured:    true,
		Enabled:       row.Enabled,
		KeyVersion:    row.KeyVersion,
		UpdatedAt:     core.Stamp(row.UpdatedAt.Time),
		UpdatedBy:     row.UpdatedBy,
	}, nil
}

func (s *CredentialService) String() string { return fmt.Sprintf("credential-service") }
