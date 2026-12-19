package postgres

import (
	"os"
	"testing"

	"gorm.io/gorm"
)

func TestAlterColumnIdentity(t *testing.T) {
	dsn := os.Getenv("GORM_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set GORM_POSTGRES_DSN to run PostgreSQL integration tests")
	}
	db, err := gorm.Open(Open(dsn))
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()

	type Auto struct {
		ID int64 `gorm:"primaryKey;autoIncrement"`
	}
	type Generated struct {
		ID int64 `gorm:"primaryKey;autoIncrement:false;generated:identity"`
	}
	type Plain struct {
		ID int64 `gorm:"primaryKey;autoIncrement:false"`
	}
	type SameType struct {
		ID int32 `gorm:"primaryKey;not null;autoIncrement:false"`
	}

	for _, tc := range []struct {
		name, mode         string
		model              any
		wantType, wantMode string
	}{
		{"widen", "ALWAYS", &Auto{}, "bigint", "ALWAYS"},
		{"generated", "BY DEFAULT", &Generated{}, "bigint", "BY DEFAULT"},
		{"remove", "BY DEFAULT", &Plain{}, "bigint", ""},
		{"remove without resizing", "ALWAYS", &SameType{}, "integer", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx := db.Begin()
			if tx.Error != nil {
				t.Fatal(tx.Error)
			}
			defer tx.Rollback()
			for _, query := range []string{
				"CREATE SCHEMA gorm_identity_test",
				"SET LOCAL search_path = gorm_identity_test",
				"CREATE TABLE items (id integer GENERATED " + tc.mode + " AS IDENTITY (START 10 INCREMENT 3) PRIMARY KEY)",
				"INSERT INTO items DEFAULT VALUES",
				"CREATE TEMP TABLE items (id smallint GENERATED ALWAYS AS IDENTITY)",
			} {
				if err := tx.Exec(query).Error; err != nil {
					t.Fatal(err)
				}
			}
			if err := tx.Table("items").Migrator().AlterColumn(tc.model, "ID"); err != nil {
				t.Fatal(err)
			}

			var shadowUnchanged bool
			err := tx.Raw(`SELECT atttypid = 'smallint'::regtype AND attidentity = 'a'
				FROM pg_attribute WHERE attrelid = 'pg_temp.items'::regclass AND attname = 'id'`).Row().Scan(&shadowUnchanged)
			if err != nil || !shadowUnchanged {
				t.Fatalf("unexpected change to the temporary table, error %v", err)
			}
			var typ, mode string
			err = tx.Raw(`SELECT data_type, coalesce(identity_generation, '') FROM information_schema.columns
				WHERE table_schema = 'gorm_identity_test' AND table_name = 'items' AND column_name = 'id'`).Row().Scan(&typ, &mode)
			if err != nil || typ != tc.wantType || mode != tc.wantMode {
				t.Fatalf("got type %q, identity %q, error %v", typ, mode, err)
			}
			var id int64
			if err := tx.Raw("SELECT id::bigint FROM gorm_identity_test.items").Row().Scan(&id); err != nil || id != 10 {
				t.Fatalf("existing id = %d, error %v", id, err)
			}
			if mode != "" {
				err := tx.Raw("INSERT INTO gorm_identity_test.items DEFAULT VALUES RETURNING id").Row().Scan(&id)
				if err != nil || id != 13 {
					t.Fatalf("next id = %d, error %v", id, err)
				}
			}
			if err := tx.Table("gorm_identity_test.items").Migrator().AlterColumn(tc.model, "ID"); err != nil {
				t.Fatalf("repeating migration: %v", err)
			}
		})
	}
}
