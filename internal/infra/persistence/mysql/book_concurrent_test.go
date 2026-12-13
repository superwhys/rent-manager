//go:build integration

package mysql

import (
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/superwhys/rent-manager/internal/app"
	"github.com/superwhys/rent-manager/internal/app/billing"
	"github.com/superwhys/rent-manager/internal/domain/rentbill"
)

func TestConcurrentCollections(t *testing.T) {
	if os.Getenv("RENT_MANAGER_TEST_MYSQL_DSN") == "" {
		t.Skip("需要独立 MySQL 测试库")
	}
	for _, same := range []bool{false, true} {
		t.Run(fmt.Sprintf("同一请求号=%t", same), func(t *testing.T) {
			db, ctx, _, leases, cmd := tenantFixture(t)
			pool, err := db.DB()
			if err != nil {
				t.Fatal(err)
			}
			pool.SetMaxOpenConns(12)
			v, err := checkInFixture(ctx, leases, cmd)
			if err != nil {
				t.Fatal(err)
			}
			repos := NewRepositoryFactory(db).Repositories()
			svc := billing.NewService(
				repos.Books,
				repos.RentBill,
				repos.Room,
				repos.Unit,
				repos.RBAC,
			)
			uid := billing.Unit{UnitID: v.UnitID}
			q := billing.Lease{Unit: uid, TenantID: v.ID}
			rows, err := svc.Preview(ctx, &billing.BillQuery{Unit: uid})
			if err != nil || len(rows) == 0 {
				t.Fatal(rows, err)
			}
			if _, err = svc.Generate(
				ctx,
				&billing.GenerateCommand{
					Unit:      uid,
					RequestID: "first",
					Selections: []billing.Selection{
						{
							RoomID:      v.RoomID,
							TenantID:    v.ID,
							Date:        rows[0].Date,
							PreviewHash: rows[0].PreviewHash,
						},
					},
				},
			); err != nil {
				t.Fatal(err)
			}
			before, err := svc.Account(ctx, &q)
			if err != nil {
				t.Fatal(err)
			}
			bill := before.Bills[0]
			start := make(chan struct{})
			completed := make(chan error, 8)
			for n := range 8 {
				go func() {
					id := "collect"
					if !same {
						id += fmt.Sprint(n)
					}
					<-start
					_, err := svc.Pay(
						ctx,
						&billing.PaymentCommand{
							Unit:      uid,
							TenantID:  v.ID,
							RequestID: id,
							Channel:   "BANK",
							Amount:    50000,
							Revision:  before.Revision,
							Allocations: []rentbill.Allocation{
								{BillID: bill.ID, Amount: 50000, Version: bill.Version},
							},
						},
					)
					completed <- err
				}()
			}
			close(start)
			ok := 0
			for range 8 {
				if err := <-completed; err == nil {
					ok++
				} else if !errors.Is(err, rentbill.ErrBillChanged) {
					t.Error(err)
				}
			}
			after, err := svc.Account(ctx, &q)
			if err != nil || len(after.Payments) != 1 || after.Outstanding != bill.Balance-50000 ||
				same && ok != 8 ||
				!same && ok != 1 {
				t.Fatalf("accepted %d account %+v %v", ok, after, err)
			}
		})
	}
}

func TestCheckoutRollsBackFinancialAndRoomChanges(t *testing.T) {
	db, ctx, _, leases, cmd := tenantFixture(t)
	v, err := checkInFixture(ctx, leases, cmd)
	if err != nil {
		t.Fatal(err)
	}
	repos := NewRepositoryFactory(db).Repositories()
	svc := billing.NewService(repos.Books, repos.RentBill, repos.Room, repos.Unit, repos.RBAC)
	q := billing.Lease{Unit: billing.Unit{UnitID: v.UnitID}, TenantID: v.ID}
	before, err := svc.Account(ctx, &q)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Pay(
		ctx,
		&billing.PaymentCommand{
			Unit:        q.Unit,
			TenantID:    v.ID,
			RequestID:   "deposit",
			Amount:      v.Deposit,
			Channel:     "BANK",
			Revision:    before.Revision,
			Allocations: []rentbill.Allocation{{Amount: v.Deposit}},
		},
	); err != nil {
		t.Fatal(err)
	}
	out := &billing.CheckoutCommand{
		Lease:     q,
		Version:   1,
		Date:      "2020-02-01",
		RequestID: "checkout",
		FollowUp:  time.Now().AddDate(0, 0, 1).Format(time.DateOnly),
		Reason:    "实测回滚",
	}
	quote, err := svc.PreviewCheckout(ctx, out)
	if err != nil || len(quote.Bills) != 1 {
		t.Fatal(quote, err)
	}
	out.Offsets = []rentbill.Allocation{{BillID: quote.Bills[0].ID, Amount: v.Deposit}}
	quote, err = svc.PreviewCheckout(ctx, out)
	if err != nil || quote.Pending {
		t.Fatal(quote, err)
	}
	out.PreviewHash = quote.Hash
	fail := errors.New("模拟结算释放房间失败")
	if err := db.Callback().
		Update().
		Before("gorm:update").
		Register("test:release", func(tx *gorm.DB) {
			if tx.Statement.Table == "rooms" {
				_ = tx.AddError(fail)
			}
		}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Checkout(ctx, out); !errors.Is(err, fail) {
		t.Fatal(err)
	}
	if err := db.Callback().Update().Remove("test:release"); err != nil {
		t.Fatal(err)
	}
	owner, _ := app.AccountIDFromContext(ctx)
	r, err := repos.Room.Get(ctx, owner, v.RoomID)
	if err != nil || r.IsActive {
		t.Fatal(r, err)
	}
	state, err := svc.Account(ctx, &q)
	if err != nil || len(state.Payments) != 1 || len(state.Bills) != 0 ||
		*state.DepositBalance != v.Deposit ||
		len(state.Settlements) != 0 {
		t.Fatal(state, err)
	}
	if _, err := svc.Checkout(ctx, out); err != nil {
		t.Fatal(err)
	}
	state, err = svc.Account(ctx, &q)
	if err != nil || len(state.Payments) != 2 || len(state.Bills) != 1 ||
		*state.DepositBalance != 0 ||
		len(state.Settlements) != 1 ||
		state.Outstanding != 0 ||
		state.Payments[1].Allocations[0].BillID != state.Bills[0].ID {
		t.Fatal(state, err)
	}
}

// Both commands start from the same account state. Whichever waits on the room
// lock must reject its stale preview rather than posting a second result.
func TestCheckoutAndCollectionRace(t *testing.T) {
	if os.Getenv("RENT_MANAGER_TEST_MYSQL_DSN") == "" {
		t.Skip("需要独立 MySQL 行锁")
	}
	db, ctx, _, leases, cmd := tenantFixture(t)
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(8)
	v, err := checkInFixture(ctx, leases, cmd)
	if err != nil {
		t.Fatal(err)
	}
	repos := NewRepositoryFactory(db).Repositories()
	service := billing.NewService(repos.Books, repos.RentBill, repos.Room, repos.Unit, repos.RBAC)
	id := billing.Lease{Unit: billing.Unit{UnitID: v.UnitID}, TenantID: v.ID}
	rows, err := service.Preview(ctx, &billing.BillQuery{Unit: id.Unit})
	if err != nil || len(rows) == 0 {
		t.Fatal(rows, err)
	}
	choice := billing.Selection{
		RoomID:      v.RoomID,
		TenantID:    v.ID,
		Date:        rows[0].Date,
		PreviewHash: rows[0].PreviewHash,
	}
	if _, err = service.Generate(
		ctx,
		&billing.GenerateCommand{
			Unit:       id.Unit,
			RequestID:  "issue",
			Selections: []billing.Selection{choice},
		},
	); err != nil {
		t.Fatal(err)
	}
	before, err := service.Account(ctx, &id)
	if err != nil {
		t.Fatal(err)
	}
	bill := before.Bills[0]
	charge := &billing.PaymentCommand{
		Unit:        id.Unit,
		RequestID:   "pay",
		TenantID:    v.ID,
		Amount:      2000,
		Channel:     "WECHAT",
		Revision:    before.Revision,
		Allocations: []rentbill.Allocation{{BillID: bill.ID, Version: bill.Version, Amount: 2000}},
	}
	out := &billing.CheckoutCommand{
		Lease:     id,
		Version:   v.Version,
		RequestID: "leave",
		Date:      "2020-02-01",
		FollowUp:  time.Now().AddDate(0, 0, 2).Format(time.DateOnly),
		Reason:    "竞态测试",
	}
	preview, err := service.PreviewCheckout(ctx, out)
	if err != nil {
		t.Fatal(err)
	}
	out.PreviewHash = preview.Hash
	begin, done := make(chan struct{}), make(chan error, 2)
	go func() { <-begin; _, err := service.Pay(ctx, charge); done <- err }()
	go func() { <-begin; _, err := service.Checkout(ctx, out); done <- err }()
	close(begin)
	first, second := <-done, <-done
	if first != nil {
		first, second = second, first
	}
	if first != nil || !errors.Is(second, rentbill.ErrBillChanged) {
		t.Fatalf("交房与收款必须恰好成功一个 %v, %v", first, second)
	}
	after, err := service.Account(ctx, &id)
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Payments)+len(after.Settlements) != 1 ||
		after.Outstanding != before.Outstanding-2000*len(after.Payments) {
		t.Fatalf("收退不一致 %+v", after)
	}
	owner, _ := app.AccountIDFromContext(ctx)
	r, err := repos.Room.Get(ctx, owner, v.RoomID)
	if err != nil || r.IsActive != (len(after.Settlements) == 1) {
		t.Fatal(r, err)
	}
}
