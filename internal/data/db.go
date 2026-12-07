// Package data 负责 MySQL 读写，SQL 与 Java 侧 JPA 生成的行为保持一致。
package data

import (
	"context"
	"database/sql"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"roadoccupy.local/server/internal/config"
)

// Ex 同时由 *sql.DB 与 *sql.Tx 实现，服务层据此决定是否在事务里执行。
type Ex interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type Store struct {
	db *sql.DB
}

func Open(cfg *config.Config) (*Store, error) {
	db, err := sql.Open("mysql", cfg.DSN())
	if err != nil {
		return nil, err
	}
	// 与 HikariCP 的池参数对齐：maximum-pool-size 10 / minimum-idle 2
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(2)
	db.SetConnMaxLifetime(30 * time.Minute)
	db.SetConnMaxIdleTime(10 * time.Minute)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) DB() *sql.DB { return s.db }

// InTx 在事务内执行 fn，出错回滚，成功提交。
func (s *Store) InTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			panic(p)
		}
	}()
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// Read 只读路径同样放进事务，保证子表批量加载看到一致快照
// （Java 侧这些方法都标了 @Transactional(readOnly = true)）。
func (s *Store) Read(ctx context.Context, fn func(ex Ex) error) error {
	return s.InTx(ctx, func(tx *sql.Tx) error { return fn(tx) })
}

// Write 写路径事务：fn 返回错误则整体回滚。
func (s *Store) Write(ctx context.Context, fn func(ex Ex) error) error {
	return s.InTx(ctx, func(tx *sql.Tx) error { return fn(tx) })
}
