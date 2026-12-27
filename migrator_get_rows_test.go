package postgres

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Record whether GetRows prepares a statement or goes directly to the pool.
type metadataPool struct {
	gorm.Tx
	args       []interface{}
	prepareErr error
}

func (p *metadataPool) PrepareContext(context.Context, string) (*sql.Stmt, error) {
	return nil, p.prepareErr
}

func (p *metadataPool) QueryContext(_ context.Context, _ string, args ...interface{}) (*sql.Rows, error) {
	p.args = args
	return nil, nil
}

func TestGetRowsDoesNotCacheResultShape(t *testing.T) {
	for _, tc := range []struct {
		name, driver string
		transaction  bool
	}{
		{"pool", "pgx", false},
		{"transaction", "pgx", true},
		{"custom driver", "other", false},
		{"unidentified connection", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prepared := errors.New("metadata query prepared")
			pool := &metadataPool{prepareErr: prepared}
			db, err := gorm.Open(New(Config{Conn: pool, DriverName: tc.driver}), &gorm.Config{
				PrepareStmt: true, DisableAutomaticPing: true, Logger: logger.Discard,
			})
			if err != nil {
				t.Fatal(err)
			}
			target := pool
			if tc.transaction {
				target = &metadataPool{prepareErr: prepared}
				db.Statement.ConnPool = &gorm.PreparedStmtTX{Tx: target, PreparedStmtDB: db.Statement.ConnPool.(*gorm.PreparedStmtDB)}
			}
			original := db.Statement.ConnPool
			_, err = db.Migrator().(Migrator).GetRows("tenant", "items")
			if db.Statement.ConnPool != original {
				t.Fatal("changed the caller's connection pool")
			}
			if tc.driver != "pgx" {
				if !errors.Is(err, prepared) {
					t.Fatalf("expected the original prepared pool, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(target.args) != 2 || target.args[0] != pgx.QueryExecModeSimpleProtocol || target.args[1] != 1 {
				t.Fatalf("unexpected metadata arguments: %v", target.args)
			}
		})
	}
}
