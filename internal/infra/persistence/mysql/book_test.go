package mysql

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	appcore "github.com/superwhys/rent-manager/internal/app"
	"github.com/superwhys/rent-manager/internal/app/billing"
	apibill "github.com/superwhys/rent-manager/internal/app/rentbill"
	"github.com/superwhys/rent-manager/internal/domain/rentbill"
	"github.com/superwhys/rent-manager/internal/domain/tenant"
)

func TestCollectionUsesConfirmationTime(t *testing.T) {
	db, ctx, _, leases, cmd := tenantFixture(t)
	v, err := checkInFixture(ctx, leases, cmd)
	if err != nil {
		t.Fatal(err)
	}
	repos := NewRepositoryFactory(db).Repositories()
	svc := billing.NewService(repos.Books, repos.RentBill, repos.Room, repos.Unit, repos.RBAC)
	q := billing.Lease{Unit: billing.Unit{UnitID: v.UnitID}, TenantID: v.ID}
	a, err := svc.Account(ctx, &q)
	if err != nil || len(a.Bills) != 1 {
		t.Fatal(a, err)
	}
	bill := a.Bills[0]
	p := billing.PaymentCommand{Unit: q.Unit, TenantID: v.ID, RequestID: "first-payment", Revision: a.Revision, Amount: 100000,
		Allocations: []rentbill.Allocation{{BillID: bill.ID, Version: bill.Version, Amount: 100000}}}
	if err := json.Unmarshal([]byte(`{"channel":"WECHAT","occurred_at":"2001-01-01T00:00:00Z"}`), &p); err != nil {
		t.Fatal(err)
	}
	start := time.Now().Add(-time.Second)
	if _, err = svc.Pay(ctx, &p); err != nil {
		t.Fatal(err)
	}
	after, err := svc.Account(ctx, &q)
	if err != nil || len(after.Payments) != 1 || after.Payments[0].OccurredAt.Before(start) ||
		after.Payments[0].Channel != "" || after.Outstanding != 52345 {
		t.Fatal(after, err)
	}
	if _, err = svc.Pay(ctx, &p); err != nil {
		t.Fatal(err)
	}
	retried, err := svc.Account(ctx, &q)
	if err != nil || len(retried.Payments) != 1 || !after.Payments[0].OccurredAt.Equal(retried.Payments[0].OccurredAt) {
		t.Fatal(retried, err)
	}
	p.RequestID = "new-payment"
	if _, err = svc.Pay(ctx, &p); !errors.Is(err, rentbill.ErrBillChanged) {
		t.Fatal("旧版本收款", err)
	}
}

func TestRegenerateBillIsAtomic(t *testing.T) {
	db, ctx, _, leases, cmd := tenantFixture(t)
	v, err := checkInFixture(ctx, leases, cmd)
	if err != nil {
		t.Fatal(err)
	}
	repos := NewRepositoryFactory(db).Repositories()
	svc := billing.NewService(repos.Books, repos.RentBill, repos.Room, repos.Unit, repos.RBAC)
	q := billing.Lease{Unit: billing.Unit{UnitID: v.UnitID}, TenantID: v.ID}
	a, err := svc.Account(ctx, &q)
	if err != nil || len(a.Bills) != 1 {
		t.Fatal(a, err)
	}
	original := a.Bills[0]
	detail := func(id int) apibill.RentBillDetailResponse {
		t.Helper()
		d, err := svc.Detail(ctx, &apibill.RentBillIDQuery{RentBillID: id})
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	adjust := &billing.BillAction{ID: original.ID, Version: original.Version, RequestID: "fee", ItemID: original.Items[0].ID, Delta: -5000, Reason: "减免"}
	if _, err = svc.MutateBill(ctx, "adjustments", adjust); err != nil {
		t.Fatal(err)
	}
	d := detail(original.ID)
	if d.Regeneration == nil || d.Regeneration.Amount != original.TotalAmount || d.Balance != original.TotalAmount-5000 {
		t.Fatal(d)
	}
	req := &billing.BillAction{ID: d.ID, Version: d.Version, RequestID: "regenerate", PreviewHash: "stale"}
	if _, err := svc.MutateBill(ctx, "regenerate", req); !errors.Is(err, rentbill.ErrBillChanged) {
		t.Fatal("过期预览被接受", err)
	}
	req.PreviewHash = d.Regeneration.PreviewHash
	fail := errors.New("新单写入失败")
	if err := db.Callback().Create().Before("gorm:create").Register("test:fail_replacement", func(tx *gorm.DB) {
		if tx.Statement.Table == "bill_items" {
			_ = tx.AddError(fail)
		}
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.MutateBill(ctx, "regenerate", req); !errors.Is(err, fail) {
		t.Fatal(err)
	}
	if err := db.Callback().Create().Remove("test:fail_replacement"); err != nil {
		t.Fatal(err)
	}
	if old := detail(d.ID); old.Status != rentbill.StatusUnpaid || old.Version != d.Version || old.Balance != d.Balance {
		t.Fatal(old)
	}
	for range 2 {
		if _, err := svc.MutateBill(ctx, "regenerate", req); err != nil {
			t.Fatal(err)
		}
	}
	a, err = svc.Account(ctx, &q)
	if err != nil || len(a.Bills) != 2 || a.Bills[0].Status != rentbill.StatusCancelled || a.Bills[1].ReplacesID != d.ID ||
		a.Outstanding != original.TotalAmount || a.ReviewRequired {
		t.Fatal(a, err)
	}
	replacement := a.Bills[1]
	p := &billing.PaymentCommand{Unit: q.Unit, TenantID: v.ID, RequestID: "payment", Amount: 100, Revision: a.Revision,
		Allocations: []rentbill.Allocation{{BillID: replacement.ID, Version: replacement.Version, Amount: 100}}}
	if _, err = svc.Pay(ctx, p); err != nil {
		t.Fatal(err)
	}
	next := detail(replacement.ID)
	if next.Regeneration != nil {
		t.Fatal("已收款账单不应提供重开预览")
	}
	req.ID, req.Version, req.RequestID = next.ID, next.Version, "again"
	if _, err = svc.MutateBill(ctx, "regenerate", req); !errors.Is(err, rentbill.ErrSettled) {
		t.Fatal(err)
	}
	a, err = svc.Account(ctx, &q)
	if err != nil || len(a.Payments) != 1 {
		t.Fatal(a, err)
	}
	if _, err := svc.Correct(ctx, "reverse", &billing.PaymentCorrection{
		ID: a.Payments[0].ID, Revision: a.Revision, RequestID: "reverse", Reason: "误收",
	}); err != nil {
		t.Fatal(err)
	}
	reversed := detail(replacement.ID)
	if reversed.Settled != 0 || reversed.Regeneration != nil {
		t.Fatal("冲正后仍有历史收款，不能重新生成", reversed)
	}
	req.Version, req.RequestID = reversed.Version, "after-reversal"
	if _, err = svc.MutateBill(ctx, "regenerate", req); !errors.Is(err, rentbill.ErrSettled) {
		t.Fatal(err)
	}
}

func TestBookTransaction(t *testing.T) {
	db, ctx, _, svc, cmd := tenantFixture(t)
	owner, _ := appcore.AccountIDFromContext(ctx)
	repo := NewBookRepository(db)
	v, err := checkInFixture(ctx, svc, cmd)
	if err != nil {
		t.Fatal(err)
	}
	op := rentbill.Mutation{
		Scope: rentbill.Scope{
			Owner:    owner,
			UnitID:   cmd.UnitID,
			TenantID: v.ID,
			RoomID:   v.RoomID,
		},
		ActorID:   owner,
		Action:    "issue",
		RequestID: "test-issue",
		Digest:    rentbill.Digest(cmd),
	}
	now := time.Now()
	issue := func(b *rentbill.Book) error {
		p, err := b.Plan()
		if err != nil {
			return err
		}
		_, err = b.Issue(p.Groups[0], "", now)
		return err
	}
	res, err := repo.Change(ctx, op, issue)
	if err != nil || len(res.BillIDs) != 1 {
		t.Fatalf("开单 %+v %v", res, err)
	}
	id := res.BillIDs[0]
	legacy := NewRentBillRepository(db)
	fake := &rentbill.RentBill{
		ID:          id,
		RoomID:      v.RoomID,
		PeriodMonth: "2020-01",
		TotalAmount: v.MonthlyRent,
		Status:      rentbill.StatusPaid,
		PaidAt:      &now,
	}
	if _, err := legacy.SetStatus(ctx, owner, fake); !errors.Is(err, rentbill.ErrBillChanged) {
		t.Fatal("旧状态入口仍可直接标记收款", err)
	}
	if _, err := legacy.SaveGeneratedBills(
		ctx,
		owner,
		v.UnitID,
		[]*rentbill.RentBill{fake},
	); !errors.Is(
		err,
		rentbill.ErrBillChanged,
	) {
		t.Fatal("旧批处理仍可覆盖新单", err)
	}
	if err := legacy.Delete(ctx, owner, id); !errors.Is(err, rentbill.ErrNotFound) {
		t.Fatal("旧删除入口仍可修改租约", err)
	}

	res, err = repo.Change(
		ctx,
		op,
		func(b *rentbill.Book) error { t.Fatal("重复请求重新执行"); return nil },
	)
	if err != nil || res.BillIDs[0] != id {
		t.Fatal(res, err)
	}
	op.Digest = rentbill.Digest("other")
	if _, err = repo.Change(ctx, op, issue); !errors.Is(err, rentbill.ErrOperation) {
		t.Fatal("请求号冲突", err)
	}
	op.Action = "collect"
	pay := func(b *rentbill.Book) error {
		return b.Receive(
			&rentbill.Payment{
				Channel:     "WECHAT",
				Amount:      100000,
				OccurredAt:  now,
				Allocations: []rentbill.Allocation{{Amount: 100000, BillID: id, Version: 1}},
			},
			now,
		)
	}
	failure := errors.New("分配写入失败")
	if err := db.Callback().
		Create().
		Before("gorm:create").
		Register("test:fail_allocation", func(tx *gorm.DB) {
			if tx.Statement.Table == "payment_allocations" {
				_ = tx.AddError(failure)
			}
		}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Change(ctx, op, pay); !errors.Is(err, failure) {
		t.Fatal("回滚", err)
	}
	if err := db.Callback().Create().Remove("test:fail_allocation"); err != nil {
		t.Fatal(err)
	}
	get := func() *rentbill.Book {
		books, err := repo.List(ctx, op.Scope)
		if err != nil || len(books) != 1 {
			t.Fatal(books, err)
		}
		return books[0]
	}
	b := get()
	if len(b.Payments) != 0 || b.Bill(id).Settled != 0 || b.Bill(id).Version != 1 {
		t.Fatal("有部分写入", b)
	}
	if _, err := repo.Change(ctx, op, pay); err != nil {
		t.Fatal(err)
	}
	b = get()
	if len(b.Payments) != 1 || b.Bill(id).Settled != 100000 || b.Bill(id).Balance() != 52345 ||
		b.Bill(id).Items[0].Settled != 100000 {
		t.Fatal("余额错误", b.Bill(id))
	}
	op.RequestID = "new-collect"
	if _, err := repo.Change(ctx, op, pay); !errors.Is(err, rentbill.ErrBillChanged) {
		t.Fatal("仍允许旧版本收款", err)
	}
	op.Owner = testAccountID("other")
	if _, err := repo.Change(ctx, op, pay); !errors.Is(err, tenant.ErrNotFound) {
		t.Fatal("不允许访问其他房东的账", err)
	}
}
