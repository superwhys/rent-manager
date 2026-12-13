package home

import (
	"testing"

	"github.com/superwhys/rent-manager/internal/app"
	"github.com/superwhys/rent-manager/internal/domain/meteritem"
	"github.com/superwhys/rent-manager/internal/domain/rentbill"
	"github.com/superwhys/rent-manager/internal/domain/tenant"
	"github.com/superwhys/rent-manager/internal/domain/unit"
)

func TestHomeFixedItemsNeedBillsButNoReadings(t *testing.T) {
	b := testHomeBook()
	b.Lease.Terms[0].Items = []tenant.Fee{
		{ID: 1, Code: "固定服务费", CalcType: meteritem.CalcTypeFixed, UnitPrice: 5000},
	}
	s := newHomeTestService(
		[]*unit.Unit{{ID: 1, AccountID: testAccountID10}},
		nil,
		[]*rentbill.Book{b},
		nil,
		&fakeHomeRbacService{},
	)
	ctx := app.SetAccountIDToContext(t.Context(), testAccountID10)
	result, err := s.GetTasks(ctx, &TasksQuery{Kind: "issue"})
	if err != nil || result.Total != 3 || result.Missing != 0 || *result.Rows[0].Amount != 605000 ||
		*result.Rows[1].Amount != 5000 {
		t.Fatal(result, err)
	}
}
