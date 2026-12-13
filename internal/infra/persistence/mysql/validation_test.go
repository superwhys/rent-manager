package mysql

import (
	"errors"
	"strings"
	"testing"

	"github.com/superwhys/rent-manager/internal/domain/roomtype"
)

func TestRoomTypeNameCharacterLimit(t *testing.T) {
	for _, tc := range []struct {
		name, value string
		valid       bool
	}{
		{"中文示例", "阳光一居室", true},
		{"十二个汉字", strings.Repeat("房", 12), true},
		{"十三个汉字", strings.Repeat("房", 13), false},
		{"中英混排", strings.Repeat("A房", 6), true},
		{"中英混排超长", strings.Repeat("A房", 6) + "B", false},
		{"英文超长", strings.Repeat("a", 13), false},
		{"多字节字符", strings.Repeat("🏠", 12), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			db := newTestDB(t)
			owner := testAccountID("owner")
			repo := NewRoomTypeRepository(db)
			original, err := repo.Create(ctx, &roomtype.RoomType{AccountID: owner, Name: "一室一厅"})
			if err != nil {
				t.Fatal(err)
			}
			_, err = repo.Create(
				ctx,
				&roomtype.RoomType{AccountID: testAccountID("other"), Name: tc.value},
			)
			if tc.valid && err != nil || !tc.valid && !errors.Is(err, roomtype.ErrNameTooLong) {
				t.Fatalf("Create: %v", err)
			}
			original.Name = tc.value
			_, err = repo.Update(ctx, original)
			if tc.valid && err != nil || !tc.valid && !errors.Is(err, roomtype.ErrNameTooLong) {
				t.Fatalf("Update: %v", err)
			}
			saved, err := repo.Get(ctx, owner, original.ID)
			want := "一室一厅"
			if tc.valid {
				want = tc.value
			}
			if err != nil || saved.Name != want {
				t.Fatalf("saved=%+v, %v; want %s", saved, err, want)
			}
		})
	}
}
