package mysql

import (
	"context"
	"testing"

	"github.com/superwhys/rent-manager/internal/domain/roomtype"
)

func TestRepositoryByteLengthLimits(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	owner := testAccountID("owner")

	roomTypes := NewRoomTypeRepository(db)
	roomType, err := roomTypes.Create(ctx, &roomtype.RoomType{AccountID: owner, Name: "一室一厅"})
	if err != nil {
		t.Fatal(err)
	}
	roomType.Name = "豪华双人房"
	if _, err := roomTypes.Create(ctx, roomType); err == nil {
		t.Fatal("房型名称超过 12 字节不应创建成功")
	}
	if _, err := roomTypes.Update(ctx, roomType); err == nil {
		t.Fatal("房型名称超过 12 字节不应更新成功")
	}
	saved, err := roomTypes.Get(ctx, owner, roomType.ID)
	if err != nil || saved.Name != "一室一厅" {
		t.Fatalf("校验失败不应修改房型: %+v, %v", saved, err)
	}
}
