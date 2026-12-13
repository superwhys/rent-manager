package mysql

import (
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	appcore "github.com/superwhys/rent-manager/internal/app"
	"github.com/superwhys/rent-manager/internal/domain/rentbill"
	"github.com/superwhys/rent-manager/internal/domain/tenant"
)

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
