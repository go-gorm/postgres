package postgres

import (
	"testing"

	"gorm.io/gorm"
)

func TestCreateSequenceSchema(t *testing.T) {
	type item struct {
		ID int64 `gorm:"column:ItemID"`
	}
	for _, tc := range []struct {
		table, wantTable, wantSequence, wantLiteral string
	}{
		{"items", `"items"`, `"items_ItemID_seq"`, `'"items_ItemID_seq"'`},
		{"Tenant.items", `"Tenant"."items"`, `"Tenant"."items_ItemID_seq"`, `'"Tenant"."items_ItemID_seq"'`},
		{`O\'Brien.items`, `"O\'Brien"."items"`, `"O\'Brien"."items_ItemID_seq"`, `'"O\\''Brien"."items_ItemID_seq"'`},
	} {
		t.Run(tc.table, func(t *testing.T) {
			pool := &recordingPool{}
			db := openWithPool(t, pool).Table(tc.table)
			m := db.Migrator().(Migrator)
			err := m.RunWithValue(&item{}, func(stmt *gorm.Statement) error {
				return m.CreateSequence(db, stmt, stmt.Schema.LookUpField("ID"), "bigint")
			})
			if err != nil {
				t.Fatal(err)
			}
			want := []string{
				"CREATE SEQUENCE IF NOT EXISTS " + tc.wantSequence + " AS bigint",
				"ALTER TABLE " + tc.wantTable + ` ALTER COLUMN "ItemID" SET DEFAULT nextval(E` + tc.wantLiteral + ")",
				"ALTER SEQUENCE " + tc.wantSequence + " OWNED BY " + tc.wantTable + `."ItemID"`,
			}
			got := pool.recorded()
			if len(got) != len(want) {
				t.Fatalf("expected %d statements, got %v", len(want), got)
			}
			for i := range want {
				if got[i] != want[i] {
					t.Errorf("got %s, want %s", got[i], want[i])
				}
			}
		})
	}
}
