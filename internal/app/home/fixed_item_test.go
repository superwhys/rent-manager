package home

import (
	"context"
	"testing"

	appcore "github.com/superwhys/rent-manager/internal/app"
	domainmeteritem "github.com/superwhys/rent-manager/internal/domain/meteritem"
	domainmeterreading "github.com/superwhys/rent-manager/internal/domain/meterreading"
	domainroom "github.com/superwhys/rent-manager/internal/domain/room"
	domainunit "github.com/superwhys/rent-manager/internal/domain/unit"
)

func TestHomeFixedItemsNeedBillsButNoReadings(t *testing.T) {
	unit := &domainunit.Unit{ID: 1, AccountID: testAccountID10, Name: "一栋"}
	fixed := &domainmeteritem.MeterItem{ID: 2, Code: "物业费", UnitPrice: 5000, CalcType: domainmeteritem.CalcTypeFixed}
	water := &domainmeteritem.MeterItem{ID: 1, CalcType: domainmeteritem.CalcTypeDirect}
	rooms := []*domainroom.Room{
		{ID: 11, UnitID: 1, MeterItemIDs: []int{2}, MeterItems: []*domainmeteritem.MeterItem{fixed}},
		{ID: 12, UnitID: 1, MeterItemIDs: []int{1, 2}, MeterItems: []*domainmeteritem.MeterItem{water, fixed}},
		{ID: 13, UnitID: 1, MeterItemIDs: []int{1, 2}, MeterItems: []*domainmeteritem.MeterItem{water, fixed}},
	}
	usage := 2.0
	service := newHomeTestService([]*domainunit.Unit{unit}, rooms,
		[]*domainmeterreading.MeterReading{{RoomID: 12, MeterItemID: 1, PeriodMonth: "2026-06", UsageAmount: &usage}},
		nil, &fakeHomeRbacService{})
	ctx := appcore.SetAccountIDToContext(context.Background(), testAccountID10)
	summary, err := service.GetHomeSummary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assertHomeTodos(t, summary.Todos, []Todo{
		{Title: unit.Name, Description: "2026-06 月抄表已逾期，还有 1 间房未抄表", Tag: todoTagMeterReading},
		{Title: unit.Name, Description: "2026-06 月还有 2 间房待生成账单", Tag: todoTagBillGeneration},
	})
}
