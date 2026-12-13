package meterreading

import (
	"context"
	"errors"
	"testing"

	appcore "github.com/superwhys/rent-manager/internal/app"
	domainmeteritem "github.com/superwhys/rent-manager/internal/domain/meteritem"
	domainmeterreading "github.com/superwhys/rent-manager/internal/domain/meterreading"
	domainroom "github.com/superwhys/rent-manager/internal/domain/room"
	domainunit "github.com/superwhys/rent-manager/internal/domain/unit"
)

func TestFixedItemsAreExcludedFromReadingsAndSummaries(t *testing.T) {
	fixed := &domainmeteritem.MeterItem{ID: 2, Code: "物业费", Unit: "月", UnitPrice: 5000, CalcType: domainmeteritem.CalcTypeFixed}
	water := &domainmeteritem.MeterItem{ID: 1, Code: "水", Unit: "吨", UnitPrice: 200, CalcType: domainmeteritem.CalcTypeDirect}
	for _, mixed := range []bool{false, true} {
		name := "仅固定项"
		items := []*domainmeteritem.MeterItem{fixed}
		if mixed {
			name = "水费和固定项"
			items = append(items, water)
		}
		t.Run(name, func(t *testing.T) {
			room := &domainroom.Room{ID: 11, UnitID: 7, MeterItemIDs: []int{2}, MeterItems: items}
			service, _, _ := newRoomScopeService([]*domainroom.Room{room}, []*domainmeterreading.MeterReading{
				roomScopeReading(11, 2, "2026-10", 1),
			})
			ctx := appcore.SetAccountIDToContext(context.Background(), testAccountID20)
			result, err := service.GetUnitMonthReadings(ctx, &UnitMeterReadingsQuery{UnitID: 7, PeriodMonth: "2026-10"})
			if err != nil {
				t.Fatal(err)
			}
			wantItems := 0
			if mixed {
				wantItems = 1
			}
			if len(result.Rooms) != 1 || len(result.Rooms[0].Readings) != wantItems ||
				len(result.Summaries) != wantItems || result.MissingCount != wantItems || result.TotalFee != 0 {
				t.Fatalf("固定项不应出现在抄表和汇总中: %+v", result)
			}
			if mixed && result.Rooms[0].Readings[0].MeterItem.ID != water.ID {
				t.Fatalf("应仅保留水费: %+v", result.Rooms[0].Readings)
			}
		})
	}
}

func TestSaveRoomMonthReadingsRejectsFixedItemsWithoutSavingBatch(t *testing.T) {
	fixed := &domainmeteritem.MeterItem{ID: 2, Code: "物业费", Unit: "月", UnitPrice: 5000, CalcType: domainmeteritem.CalcTypeFixed}
	water := &domainmeteritem.MeterItem{ID: 1, Code: "水", Unit: "吨", UnitPrice: 200, CalcType: domainmeteritem.CalcTypeDirect}
	room := &domainroom.Room{ID: 11, UnitID: 7, MeterItems: []*domainmeteritem.MeterItem{water, fixed}}
	repo := &fakeMeterReadingRepo{}
	service := &Service{
		repo:        repo,
		roomRepo:    &fakeRoomRepo{byID: map[int]*domainroom.Room{11: room}},
		unitRepo:    &fakeUnitRepo{byID: map[int]*domainunit.Unit{7: {ID: 7, AccountID: testAccountID20}}},
		rbacService: &fakeRbacService{},
	}
	ctx := appcore.SetAccountIDToContext(context.Background(), testAccountID20)
	_, err := service.SaveRoomMonthReadings(ctx, &SaveRoomMonthCommand{
		RoomID:      11,
		PeriodMonth: "2026-10",
		Readings: []MeterReadingInput{
			{MeterItemID: 1, CurrentReading: new(5.0)},
			{MeterItemID: 2, CurrentReading: new(1.0)},
		},
	})
	if !errors.Is(err, domainmeterreading.ErrFixedItemNoReading) {
		t.Fatalf("error = %v, want ErrFixedItemNoReading", err)
	}
	if len(repo.saved) != 0 {
		t.Fatalf("含固定项的抄表批次不应保存: %+v", repo.saved)
	}
}
