package postgres

import (
	"os"
	"testing"

	"gorm.io/gorm"
)

func TestAlterColumnEnableAutoIncrement(t *testing.T) {
	if os.Getenv("GORM_TEST_POSTGRES") != "1" {
		t.Skip("set GORM_TEST_POSTGRES=1 to run against a PostgreSQL test database")
	}
	db, err := gorm.Open(Open(""), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	type item struct {
		ID int64 `gorm:"primaryKey;not null;autoIncrement"`
	}
	for _, tt := range []struct {
		name  string
		setup []string
		want  int64
	}{
		{"populated", []string{"INSERT INTO items VALUES (1), (2)"}, 3},
		{"initial value taken", []string{"INSERT INTO items VALUES (1)"}, 2},
		{"empty", nil, 1},
		{"nonpositive", []string{"INSERT INTO items VALUES (-1), (0)"}, 1},
		{"integer limit", []string{"INSERT INTO items VALUES (1), (2147483647)"}, 2147483648},
		{"existing sequence ahead", []string{
			"INSERT INTO items VALUES (1), (7)",
			"CREATE SEQUENCE items_id_seq START WITH 20",
		}, 20},
		{"existing sequence already called", []string{
			"INSERT INTO items VALUES (7)",
			"CREATE SEQUENCE items_id_seq START WITH 7 INCREMENT BY 5",
			"SELECT nextval('items_id_seq')",
		}, 12},
		{"older owned sequence", []string{
			"INSERT INTO items VALUES (1), (7)",
			"CREATE SEQUENCE earlier_seq OWNED BY items.id",
		}, 8},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tx := db.Begin()
			if tx.Error != nil {
				t.Fatal(tx.Error)
			}
			defer tx.Rollback()
			setup := []string{
				"SET LOCAL search_path = pg_temp",
				"CREATE TEMP TABLE items (id integer PRIMARY KEY)",
			}
			for _, q := range append(setup, tt.setup...) {
				if err := tx.Exec(q).Error; err != nil {
					t.Fatal(err)
				}
			}
			if err := tx.Migrator().AlterColumn(&item{}, "ID"); err != nil {
				t.Fatal(err)
			}
			var typ string
			if err := tx.Raw("SELECT pg_typeof(MAX(id))::text FROM items").Row().Scan(&typ); err != nil {
				t.Fatal(err)
			}
			if typ != "bigint" {
				t.Errorf("column type = %s, want bigint", typ)
			}
			var row item
			if err := tx.Create(&row).Error; err != nil {
				t.Fatal(err)
			}
			if row.ID != tt.want {
				t.Errorf("generated ID = %d, want %d", row.ID, tt.want)
			}
		})
	}
}
