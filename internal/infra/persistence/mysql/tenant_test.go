package mysql

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"gorm.io/gorm"

	appcore "github.com/superwhys/rent-manager/internal/app"
	"github.com/superwhys/rent-manager/internal/app/billing"
	apptenant "github.com/superwhys/rent-manager/internal/app/tenant"
	domainrbac "github.com/superwhys/rent-manager/internal/domain/rbac"
	"github.com/superwhys/rent-manager/internal/domain/rentbill"
	domainroom "github.com/superwhys/rent-manager/internal/domain/room"
	domaintenant "github.com/superwhys/rent-manager/internal/domain/tenant"
	"github.com/superwhys/rent-manager/internal/infra/persistence/models"
	"github.com/superwhys/rent-manager/internal/infra/persistence/mysql/query"
)

func tenantFixture(
	t *testing.T,
) (*gorm.DB, context.Context, string, *apptenant.Service, *apptenant.CreateCommand) {
	t.Helper()
	db := newTestDB(t)
	owner, target, unit := seedRBACUnit(t, db)
	ctx := appcore.SetAccountIDToContext(t.Context(), owner)
	roomType := &models.RoomType{AccountID: owner, Name: "单间"}
	if err := db.Create(roomType).Error; err != nil {
		t.Fatal(err)
	}
	room := &models.Room{
		UnitID:     unit.ID,
		RoomTypeID: roomType.ID,
		RoomNo:     "101",
		Price:      152345,
		Size:       32,
	}
	if err := db.Create(room).Error; err != nil {
		t.Fatal(err)
	}
	svc := apptenant.NewService(
		NewTenantRepository(db),
		NewRoomRepository(db),
		NewUnitRepository(db),
		NewRBACRepository(db),
		NewBookRepository(db),
	)
	return db, ctx, target, svc, &apptenant.CreateCommand{
		UnitQuery: apptenant.UnitQuery{UnitID: unit.ID},
		RoomID:    room.ID,
		Details: apptenant.Details{
			Name:          " 王女士 ",
			Phone:         "13800000000",
			StartDate:     "2020-01-01",
			EndDate:       "2021-01-01",
			DepositAmount: new(152345), PaymentMonths: 1,
		},
	}
}

var fixtureRequest atomic.Uint64

func checkInFixture(
	ctx context.Context,
	svc *apptenant.Service,
	cmd *apptenant.CreateCommand,
) (*domaintenant.Tenant, error) {
	quote, err := svc.Preview(ctx, &apptenant.PreviewCommand{CreateCommand: *cmd})
	if err != nil {
		return nil, err
	}
	confirm := *cmd
	confirm.RequestID = fmt.Sprint(fixtureRequest.Add(1))
	confirm.PreviewHash = quote.Hash
	return svc.Create(ctx, &confirm)
}

func renewFixture(
	ctx context.Context,
	svc *apptenant.Service,
	roomID int,
	cmd *apptenant.RenewCommand,
) (*domaintenant.Tenant, error) {
	change := *cmd
	if change.PaymentMonths == 0 {
		change.PaymentMonths = 1
	}
	quote, err := svc.Preview(ctx, &apptenant.PreviewCommand{
		CreateCommand: apptenant.CreateCommand{
			UnitQuery: cmd.UnitQuery,
			RoomID:    roomID,
			Details: apptenant.Details{
				MonthlyRent:   cmd.MonthlyRent,
				PaymentMonths: change.PaymentMonths,
				EndDate:       cmd.EndDate,
			},
		},
		ExistingID:    cmd.TenantID,
		Version:       cmd.Version,
		EffectiveFrom: cmd.EffectiveFrom,
	})
	if err != nil {
		return nil, err
	}
	change.RequestID = fmt.Sprint(fixtureRequest.Add(1))
	change.PreviewHash = quote.Hash
	return svc.Renew(ctx, &change)
}

func TestCheckInFirstBill(t *testing.T) {
	for _, tc := range []struct {
		name    string
		collect bool
		deposit int
	}{
		{"押一付三合收", true, 150000},
		{"暂未收款", false, 150000},
		{"免押", true, 0},
		{"自定义押金", true, 27500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, ctx, _, svc, cmd := tenantFixture(t)
			owner, _ := appcore.AccountIDFromContext(ctx)
			for _, m := range []*models.MeterItem{
				{Code: "管理费", Unit: "月", CalcType: "FIXED", UnitPrice: 3000, AccountID: owner},
				{Code: "水费", Unit: "吨", CalcType: "DIFFERENCE", UnitPrice: 500, AccountID: owner},
			} {
				if err := db.Create(m).Error; err != nil {
					t.Fatal(err)
				}
				if err := db.Create(&models.RoomMeterItem{RoomID: cmd.RoomID, MeterItemID: m.ID}).Error; err != nil {
					t.Fatal(err)
				}
			}
			cmd.PaymentMonths, cmd.MonthlyRent, cmd.DepositAmount = 3, new(150000), &tc.deposit
			cmd.Remark = "租约备注"
			preview, err := svc.Preview(ctx, &apptenant.PreviewCommand{CreateCommand: *cmd})
			if err != nil || preview.FirstTotal != 453000+tc.deposit {
				t.Fatal(preview, err)
			}
			cmd.RequestID, cmd.PreviewHash = "first", preview.Hash
			cmd.CollectOnCheckIn, cmd.PaymentRemark = tc.collect, " 收款备注 "
			start := time.Now().Add(-time.Second)
			v, err := svc.Create(ctx, cmd)
			if err != nil || v.Remark != "租约备注" {
				t.Fatal(v, err)
			}
			retry, err := svc.Create(ctx, cmd)
			if err != nil || retry.ID != v.ID {
				t.Fatal(retry, err)
			}
			cmd.CollectOnCheckIn = !tc.collect
			if _, err := svc.Create(ctx, cmd); !errors.Is(err, rentbill.ErrOperation) {
				t.Fatal("相同请求号切换收款意图", err)
			}
			books, err := NewBookRepository(db).List(ctx, rentbill.Scope{Owner: owner, UnitID: v.UnitID, TenantID: v.ID})
			if err != nil || len(books) != 1 || len(books[0].Bills) != 1 {
				t.Fatal(books, err)
			}
			b := books[0]
			first := b.Bills[0]
			if first.ScheduledDate != cmd.StartDate || first.TotalAmount != 453000 || first.BaseRent != 450000 ||
				first.FixedFee != 3000 || first.MeterFee != 0 || len(first.Items) != 4 || len(first.FixedItems) != 1 ||
				first.MeterReadings == nil || len(first.MeterReadings) != 0 {
				t.Fatalf("首单明细 %+v", first)
			}
			plan, err := b.Plan()
			if err != nil || len(plan.Changes) > 0 || plan.Group(cmd.StartDate) == nil ||
				plan.Group(cmd.StartDate).Missing != 1 || len(plan.Group(cmd.StartDate).Lines) != 0 ||
				plan.Group("2020-02-01") == nil || plan.Group("2020-02-01").Amount != 3000 {
				t.Fatalf("首单不重复，表底仍需补录 %+v %v", plan, err)
			}
			if !tc.collect {
				if first.Balance() != 453000 || len(b.Payments) != 0 || b.DepositBalance() != 0 {
					t.Fatal(first, b.Payments)
				}
				return
			}
			if first.Balance() != 0 || first.Status != rentbill.StatusPaid || b.DepositBalance() != tc.deposit || len(b.Payments) != 1 {
				t.Fatal(first, b.Payments)
			}
			p := b.Payments[0]
			income, deposit := p.Cash()
			if p.Amount != preview.FirstTotal || income != 453000 || deposit != tc.deposit || p.Channel != "" || p.Reason != "收款备注" ||
				p.OccurredAt.Before(start) || first.PaidAt == nil || !first.PaidAt.Equal(p.OccurredAt) {
				t.Fatal(p, first.PaidAt)
			}
			for _, a := range p.Allocations {
				if a.BillID != 0 && (a.BillID != first.ID || first.Item(a.ItemID) == nil) {
					t.Fatalf("未关联真实明细 %+v", a)
				}
			}
		})
	}
}

func TestCheckInZeroRent(t *testing.T) {
	for _, tc := range []struct {
		name              string
		deposit, payments int
	}{
		{"免租免押", 0, 0},
		{"只收押金", 10000, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, ctx, _, svc, cmd := tenantFixture(t)
			owner, _ := appcore.AccountIDFromContext(ctx)
			cmd.MonthlyRent, cmd.DepositAmount, cmd.CollectOnCheckIn = new(0), &tc.deposit, true
			v, err := checkInFixture(ctx, svc, cmd)
			if err != nil {
				t.Fatal(err)
			}
			books, err := NewBookRepository(db).List(ctx, rentbill.Scope{Owner: owner, UnitID: v.UnitID, TenantID: v.ID})
			if err != nil || len(books) != 1 {
				t.Fatal(books, err)
			}
			b := books[0]
			if len(b.Bills) != 1 || b.Bills[0].Status != rentbill.StatusPaid || b.Bills[0].TotalAmount != 0 ||
				len(b.Payments) != tc.payments || b.DepositBalance() != tc.deposit {
				t.Fatal(b)
			}
		})
	}
}

func TestCheckInBillingRollback(t *testing.T) {
	for _, table := range []string{"rent_bills", "payments", "payment_allocations", "billing_operations"} {
		t.Run(table, func(t *testing.T) {
			db, ctx, _, svc, cmd := tenantFixture(t)
			owner, _ := appcore.AccountIDFromContext(ctx)
			m := &models.MeterItem{Code: "电", Unit: "度", CalcType: "DIFFERENCE", UnitPrice: 100, AccountID: owner}
			if err := db.Create(m).Error; err != nil {
				t.Fatal(err)
			}
			if err := db.Create(&models.RoomMeterItem{RoomID: cmd.RoomID, MeterItemID: m.ID}).Error; err != nil {
				t.Fatal(err)
			}
			cmd.Openings = []domaintenant.Opening{{MeterItemID: m.ID, Reading: new(123.0)}}
			cmd.CollectOnCheckIn = true
			fail := errors.New("写入失败")
			if err := db.Callback().Create().Before("gorm:create").Register("test:fail_first", func(tx *gorm.DB) {
				if tx.Statement.Table == table {
					_ = tx.AddError(fail)
				}
			}); err != nil {
				t.Fatal(err)
			}
			if _, err := checkInFixture(ctx, svc, cmd); !errors.Is(err, fail) {
				t.Fatal(err)
			}
			for _, model := range []any{&models.Tenant{}, &models.TenantTerm{}, &models.MeterReading{}, &models.RentBill{},
				&models.BillItem{}, &models.Payment{}, &models.PaymentAllocation{}, &models.BillingOperation{}} {
				var n int64
				if err := db.Model(model).Count(&n).Error; err != nil || n != 0 {
					t.Fatalf("%T 未回滚 %d %v", model, n, err)
				}
			}
			room, err := NewRoomRepository(db).Get(ctx, owner, cmd.RoomID)
			if err != nil || !room.IsActive || room.HasTenant {
				t.Fatal(room, err)
			}
		})
	}
}

func TestTenantLifecycle(t *testing.T) {
	db, ctx, target, svc, cmd := tenantFixture(t)
	owner, _ := appcore.AccountIDFromContext(ctx)
	rooms := NewRoomRepository(db)
	v, err := checkInFixture(ctx, svc, cmd)
	if err != nil || v.Name != "王女士" || v.MonthlyRent != 152345 || v.RoomNo != "101" ||
		v.Version != 1 {
		t.Fatalf("check in = %+v, %v", v, err)
	}
	if _, err := checkInFixture(ctx, svc, cmd); !errors.Is(err, domaintenant.ErrOccupied) {
		t.Fatalf("duplicate check-in = %v", err)
	}
	room, err := rooms.Get(ctx, owner, cmd.RoomID)
	if err != nil || room.IsActive || !room.HasTenant {
		t.Fatalf("occupied room = %+v, %v", room, err)
	}
	otherUnit := createUnitTestUnit(t, query.Use(db), owner, "other")
	for _, test := range []struct {
		name   string
		change func(*domainroom.Room)
	}{
		{"空置", func(r *domainroom.Room) { r.IsActive = true }},
		{"改租", func(r *domainroom.Room) { r.Price = 1 }},
		{"调楼", func(r *domainroom.Room) { r.UnitID = otherUnit.ID }},
	} {
		t.Run(test.name, func(t *testing.T) {
			next := *room
			test.change(&next)
			if _, err := rooms.Update(ctx, owner, room.UnitID, &next); err == nil {
				t.Fatalf("bypassed lease with %+v", next)
			}
		})
	}
	if _, err := svc.List(
		appcore.SetAccountIDToContext(ctx, target),
		&cmd.UnitQuery,
	); !errors.Is(
		err,
		domainrbac.ErrForbidden,
	) {
		t.Fatal(err)
	}
	wrong := apptenant.TenantQuery{
		UnitQuery: apptenant.UnitQuery{UnitID: otherUnit.ID},
		TenantID:  v.ID,
	}
	if _, err := svc.Get(ctx, &wrong); !errors.Is(err, domaintenant.ErrNotFound) {
		t.Fatal(err)
	}
	cmd.UnitID = otherUnit.ID
	if _, err := checkInFixture(ctx, svc, cmd); !errors.Is(err, domainroom.ErrNotFound) {
		t.Fatal(err)
	}
	cmd.UnitID = v.UnitID
	change := apptenant.ChangeCommand{
		TenantQuery: apptenant.TenantQuery{UnitQuery: cmd.UnitQuery, TenantID: v.ID},
		Version:     1,
	}
	cmd.Name = "李女士"
	if _, err := svc.Update(
		ctx,
		&apptenant.UpdateCommand{
			ChangeCommand: change,
			Details:       apptenant.Details{DepositAmount: new(200000)},
		},
	); !errors.Is(
		err,
		domaintenant.ErrLockedTerms,
	) {
		t.Fatal(err)
	}
	if _, err := svc.Update(
		ctx,
		&apptenant.UpdateCommand{ChangeCommand: change, Details: apptenant.Details{Name: cmd.Name}},
	); err != nil {
		t.Fatal(err)
	}
	renew := &apptenant.RenewCommand{
		ChangeCommand: change,
		EndDate:       "2099-01-20",
		MonthlyRent:   new(160000),
	}
	if _, err := renewFixture(
		ctx,
		svc,
		cmd.RoomID,
		renew,
	); !errors.Is(
		err,
		domaintenant.ErrConflict,
	) {
		t.Fatal(err)
	}
	renew.Version = 2
	next, err := renewFixture(ctx, svc, cmd.RoomID, renew)
	if err != nil || next.Version != 3 || next.Name != "李女士" || len(next.Renewals) != 1 ||
		next.Deposit != 152345 {
		t.Fatalf("renew=%+v, %v", next, err)
	}
	room, err = rooms.Get(ctx, owner, cmd.RoomID)
	if err != nil || room.IsActive || room.Price != 152345 || room.CurrentRent == nil ||
		*room.CurrentRent != 160000 {
		t.Fatalf("room rent=%+v, %v", room, err)
	}
	repos := NewRepositoryFactory(db).Repositories()
	ledger := billing.NewService(repos.Books, repos.RentBill, repos.Room, repos.Unit, repos.RBAC)
	out := &billing.CheckoutCommand{
		Lease:   billing.Lease{Unit: billing.Unit{UnitID: v.UnitID}, TenantID: v.ID},
		Version: 3, Date: "2021-01-02", RequestID: "defer", Deferred: true,
		Reason: "抵扣", FollowUp: time.Now().AddDate(0, 0, 2).Format(time.DateOnly),
	}
	quote, err := ledger.PreviewCheckout(ctx, out)
	if err != nil {
		t.Fatal(err)
	}
	out.PreviewHash = quote.Hash
	if _, err := ledger.Checkout(ctx, out); err != nil {
		t.Fatal(err)
	}
	archived, err := svc.Get(ctx, &change.TenantQuery)
	if err != nil || archived.CheckoutDate == nil || *archived.Refund != 0 ||
		archived.CheckoutRemark != "抵扣" {
		t.Fatalf("checkout=%+v, %v", archived, err)
	}
	if _, err := renewFixture(
		ctx,
		svc,
		cmd.RoomID,
		renew,
	); !errors.Is(
		err,
		domaintenant.ErrArchived,
	) {
		t.Fatal(err)
	}
	room, err = rooms.Get(ctx, owner, cmd.RoomID)
	if err != nil || !room.IsActive || room.HasTenant {
		t.Fatalf("vacant room=%+v, %v", room, err)
	}
	if err := rooms.Delete(ctx, owner, room.UnitID, room.ID); err == nil {
		t.Fatal("deleted room with history")
	}
	if _, err := checkInFixture(ctx, svc, cmd); !errors.Is(err, domaintenant.ErrOverlap) {
		t.Fatal(err)
	}
	cmd.StartDate, cmd.EndDate = "2021-01-02", "2022-01-01"
	if _, err := checkInFixture(ctx, svc, cmd); err != nil {
		t.Fatal(err)
	}
	list, err := svc.List(ctx, &cmd.UnitQuery)
	if err != nil || len(list) != 2 || list[0].CheckoutDate != nil || list[1].ID != v.ID {
		t.Fatalf("history=%+v, %v", list, err)
	}
}

func TestTenantRollback(t *testing.T) {
	db, ctx, _, svc, cmd := tenantFixture(t)
	failure := errors.New("房态写入失败")
	if err := db.Callback().
		Update().
		Before("gorm:update").
		Register("tenant_test:fail_room", func(tx *gorm.DB) {
			if tx.Statement.Table == "rooms" {
				_ = tx.AddError(failure)
			}
		}); err != nil {
		t.Fatal(err)
	}
	if _, err := checkInFixture(ctx, svc, cmd); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	list, err := svc.List(ctx, &cmd.UnitQuery)
	if err != nil || len(list) != 0 {
		t.Fatalf("rollback=%+v,%v", list, err)
	}
}

func TestTenantGrantScopeAndRevocation(t *testing.T) {
	db, ctx, target, svc, cmd := tenantFixture(t)
	owner, _ := appcore.AccountIDFromContext(ctx)
	guest := appcore.SetAccountIDToContext(ctx, target)
	repo := NewRBACRepository(db)
	groups, err := repo.CreatePermissionGroups(
		ctx,
		[]*domainrbac.PermissionGroup{{Code: "agent", Name: "管家", IsActive: true}},
	)
	if err != nil {
		t.Fatal(err)
	}
	roles, err := repo.CreateRoles(
		ctx,
		[]*domainrbac.Role{
			{AccountID: owner, Name: "管家", IsActive: true, PermissionGroupIDs: []int{groups[0].ID}},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	params := domainrbac.UnitAccountRolesParams{
		UnitID:          cmd.UnitID,
		OwnerAccountID:  owner,
		TargetAccountID: target,
		RoleIDs:         []int{roles[0].ID},
	}
	if _, err := repo.GrantUnitRoles(ctx, params); err != nil {
		t.Fatal(err)
	}
	grant := func(code string) {
		t.Helper()
		if err := repo.AddPermissionsToPermissionGroup(
			ctx,
			groups[0].ID,
			[]string{code},
		); err != nil {
			t.Fatal(err)
		}
	}
	grant(domainrbac.PermissionRoomManage)
	if _, err := svc.List(guest, &cmd.UnitQuery); !errors.Is(err, domainrbac.ErrForbidden) {
		t.Fatal(err)
	}
	if err := repo.RemovePermissionsFromPermissionGroup(
		ctx,
		groups[0].ID,
		[]string{domainrbac.PermissionRoomManage},
	); err != nil {
		t.Fatal(err)
	}
	grant(domainrbac.PermissionTenantView)
	if _, err := svc.List(guest, &cmd.UnitQuery); err != nil {
		t.Fatal(err)
	}
	if _, err := checkInFixture(guest, svc, cmd); !errors.Is(err, domainrbac.ErrForbidden) {
		t.Fatal(err)
	}
	grant(domainrbac.PermissionTenantManage)
	cmd.MonthlyRent = new(100)
	if _, err := checkInFixture(guest, svc, cmd); !errors.Is(err, domainrbac.ErrForbidden) {
		t.Fatal(err)
	}
	cmd.MonthlyRent = nil
	cmd.CollectOnCheckIn = true
	cmd.DepositAmount = new(0)
	if _, err := checkInFixture(guest, svc, cmd); !errors.Is(err, domainrbac.ErrForbidden) {
		t.Fatal("仅入住权限不能代收", err)
	}
	cmd.CollectOnCheckIn = false
	lease, err := checkInFixture(guest, svc, cmd)
	if err != nil {
		t.Fatal(err)
	}
	repos := NewRepositoryFactory(db).Repositories()
	ledger := billing.NewService(repos.Books, repos.RentBill, repos.Room, repos.Unit, repos.RBAC)
	q := billing.Lease{Unit: billing.Unit{UnitID: cmd.UnitID}, TenantID: lease.ID}
	if _, err := ledger.Account(guest, &q); !errors.Is(err, domainrbac.ErrForbidden) {
		t.Fatal("入住不授予查账权", err)
	}
	state, err := ledger.Account(ctx, &q)
	if err != nil || len(state.Bills) != 1 || len(state.Payments) != 0 || state.Outstanding != lease.MonthlyRent {
		t.Fatal(state, err)
	}
	var room models.Room
	if err := db.First(&room, cmd.RoomID).Error; err != nil {
		t.Fatal(err)
	}
	room.ID, room.RoomNo, room.IsActive = 0, "102", new(true)
	if err := db.Create(&room).Error; err != nil {
		t.Fatal(err)
	}
	cmd.RoomID = room.ID
	cmd.CollectOnCheckIn = true
	grant(domainrbac.PermissionRentBillView)
	if _, err := checkInFixture(guest, svc, cmd); !errors.Is(err, domainrbac.ErrForbidden) {
		t.Fatal("有查看权不能代收", err)
	}
	grant(domainrbac.PermissionRentBillCollect)
	cmd.DepositAmount = new(152345)
	if _, err := checkInFixture(guest, svc, cmd); !errors.Is(err, domainrbac.ErrForbidden) {
		t.Fatal("代收权限不能收押金", err)
	}
	cmd.DepositAmount = new(0)
	v, err := checkInFixture(guest, svc, cmd)
	if err != nil {
		t.Fatal(err)
	}
	q.TenantID = v.ID
	state, err = ledger.Account(ctx, &q)
	if err != nil || len(state.Payments) != 1 || state.Payments[0].ActorID != target || state.Outstanding != 0 {
		t.Fatal(state, err)
	}
	if err := repo.RevokeUnitRoles(ctx, params); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.List(guest, &cmd.UnitQuery); !errors.Is(err, domainrbac.ErrForbidden) {
		t.Fatal(err)
	}
}

func TestConcurrentCheckInAllowsOnlyOneTenantPerRoom(t *testing.T) {
	if os.Getenv("RENT_MANAGER_TEST_MYSQL_DSN") == "" {
		t.Skip("需要 MySQL 行锁")
	}
	db, ctx, _, svc, cmd := tenantFixture(t)
	cmd.CollectOnCheckIn = true
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(8)
	start := make(chan struct{})
	results := make(chan error, 8)
	for i := range 8 {
		go func() {
			next := *cmd
			next.Name = fmt.Sprintf("租客%d", i)
			<-start
			_, err := checkInFixture(ctx, svc, &next)
			results <- err
		}()
	}
	close(start)
	success := 0
	for range 8 {
		err := <-results
		if err == nil {
			success++
		} else if !errors.Is(err, domaintenant.ErrOccupied) {
			t.Errorf("unexpected check-in: %v", err)
		}
	}
	leases, err := svc.List(ctx, &cmd.UnitQuery)
	if success != 1 || err != nil || len(leases) != 1 {
		t.Fatalf("check-ins=%d, leases=%+v, error=%v", success, leases, err)
	}
	owner, _ := appcore.AccountIDFromContext(ctx)
	books, err := NewBookRepository(db).List(ctx, rentbill.Scope{Owner: owner, UnitID: cmd.UnitID})
	if err != nil || len(books) != 1 || len(books[0].Bills) != 1 || len(books[0].Payments) != 1 || books[0].DepositBalance() != *cmd.DepositAmount {
		t.Fatalf("并发入住重复出账或收款 %+v %v", books, err)
	}
}

func TestFutureRentDoesNotChangeListedRent(t *testing.T) {
	db, ctx, _, svc, cmd := tenantFixture(t)
	owner, _ := appcore.AccountIDFromContext(ctx)
	cmd.EndDate = "2090-01-31"
	cmd.PaymentMonths = 3
	cmd.DepositMonths = new(2)
	cmd.DepositAmount = nil
	v, err := checkInFixture(ctx, svc, cmd)
	if err != nil {
		t.Fatal(err)
	}
	if v.Deposit != 304690 || len(v.Terms) != 1 || v.Terms[0].PaymentMonths != 3 {
		t.Fatalf("%+v", v)
	}
	next, err := renewFixture(
		ctx,
		svc,
		cmd.RoomID,
		&apptenant.RenewCommand{
			ChangeCommand: apptenant.ChangeCommand{
				TenantQuery: apptenant.TenantQuery{UnitQuery: cmd.UnitQuery, TenantID: v.ID},
				Version:     v.Version,
			},
			EndDate:     "2091-01-31",
			MonthlyRent: new(220000),
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if next.TermAt("2090-01-31").MonthlyRent != 152345 ||
		next.TermAt("2090-02-01").MonthlyRent != 220000 ||
		next.Deposit != v.Deposit {
		t.Fatal(next)
	}
	room, err := NewRoomRepository(db).Get(ctx, owner, cmd.RoomID)
	if err != nil || room.Price != 152345 || room.CurrentRent == nil ||
		*room.CurrentRent != 152345 {
		t.Fatalf("room=%+v,err=%v", room, err)
	}
}
