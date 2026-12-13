package mysql

import (
	"context"
	"errors"
	"testing"

	appcore "github.com/superwhys/rent-manager/internal/app"
	appmeterreading "github.com/superwhys/rent-manager/internal/app/meterreading"
	apprentbill "github.com/superwhys/rent-manager/internal/app/rentbill"
	approom "github.com/superwhys/rent-manager/internal/app/room"
	domainmeterreading "github.com/superwhys/rent-manager/internal/domain/meterreading"
	domainrentbill "github.com/superwhys/rent-manager/internal/domain/rentbill"
	domainroom "github.com/superwhys/rent-manager/internal/domain/room"
	"github.com/superwhys/rent-manager/internal/infra/persistence/mysql/query"
)

// 模拟读取房间、通过原房源授权后，另一个请求刚好将空房移至其他房源。
type movedRoomRepository struct {
	domainroom.Repository
	originalUnit int
}

func (r movedRoomRepository) GetByID(ctx context.Context, id int) (*domainroom.Room, error) {
	room, err := r.Repository.GetByID(ctx, id)
	if err == nil {
		room.UnitID = r.originalUnit
	}
	return room, err
}

func TestRoomWritesStayWithinAuthorizedUnit(t *testing.T) {
	db := newTestDB(t)
	q := query.Use(db)
	owner := testAccountID("owner")
	ctx := appcore.SetAccountIDToContext(t.Context(), owner)
	before := createUnitTestUnit(t, q, owner, "before")
	water := createUnitTestMeterItem(t, q, owner, "water")
	repos := NewRepositoryFactory(db).Repositories()
	rooms := movedRoomRepository{repos.Room, before.ID}
	service := approom.NewService(rooms, repos.Unit, repos.RBAC)
	t.Run("edit", func(t *testing.T) {
		room := createBillingTestRoom(t, db, q, owner, "edit", nil)
		_, err := service.UpdateRoom(
			ctx,
			&approom.UpdateRoomCommand{RoomID: room.ID, RoomNo: "201"},
		)
		if !errors.Is(err, domainroom.ErrNotFound) {
			t.Fatalf("stale room edit: %v", err)
		}
	})
	t.Run("delete", func(t *testing.T) {
		room := createBillingTestRoom(t, db, q, owner, "delete", nil)
		if err := service.DeleteRoom(ctx, room.ID); !errors.Is(err, domainroom.ErrNotFound) {
			t.Fatalf("stale room delete: %v", err)
		}
	})
	t.Run("reading", func(t *testing.T) {
		room := createBillingTestRoom(t, db, q, owner, "reading", []int{water.ID})
		readings := appmeterreading.NewService(
			NewMeterReadingRepository(db),
			rooms,
			repos.Unit,
			repos.RBAC,
		)
		_, err := readings.SaveRoomMonthReadings(ctx, &appmeterreading.SaveRoomMonthCommand{
			RoomID: room.ID, PeriodMonth: "2026-10",
			Readings: []appmeterreading.MeterReadingInput{{
				MeterItemID: water.ID, PreviousReading: new(0.0), CurrentReading: new(10.0),
			}},
		})
		if !errors.Is(err, domainmeterreading.ErrRoomNotFound) {
			t.Fatalf("stale reading: %v", err)
		}
	})
	t.Run("bill", func(t *testing.T) {
		room := createBillingTestRoom(t, db, q, owner, "bill", nil)
		bills := apprentbill.NewService(
			repos.RentBill,
			rooms,
			repos.Unit,
			NewMeterReadingRepository(db),
			repos.RBAC,
		)
		_, err := bills.GenerateRoomRentBill(ctx, &apprentbill.GenerateRoomRentBillCommand{
			RoomID: room.ID, PeriodMonth: "2026-10",
		})
		if !errors.Is(err, domainrentbill.ErrRoomNotFound) {
			t.Fatalf("stale bill: %v", err)
		}
	})
}
