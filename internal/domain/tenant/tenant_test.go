package tenant

import (
	"errors"
	"strings"
	"testing"
)

func TestTenantValidate(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		edit func(*Tenant)
		want error
	}{
		{"有效档案", func(*Tenant) {}, nil},
		{"只填电话", func(v *Tenant) { v.Name = "" }, nil},
		{"只填姓名", func(v *Tenant) { v.Phone = "" }, nil},
		{"均未填写", func(v *Tenant) { v.Name, v.Phone = "", "" }, nil},
		{"均为空白", func(v *Tenant) { v.Name, v.Phone = "　", "  " }, nil},
		{"姓名过长", func(v *Tenant) { v.Name = strings.Repeat("王", 65) }, ErrName},
		{"姓名含控制字符", func(v *Tenant) { v.Name = "王\n女士" }, ErrName},
		{"电话数字过少", func(v *Tenant) { v.Phone = "123-45" }, ErrPhone},
		{"错误电话", func(v *Tenant) { v.Phone = "123<4>" }, ErrPhone},
		{"负押金", func(v *Tenant) { v.Deposit = -1 }, ErrAmount},
		{"租金溢出", func(v *Tenant) { v.MonthlyRent = 1 << 53 }, ErrAmount},
		{"无效日期", func(v *Tenant) { v.StartDate = "2026-02-29" }, ErrDates},
		{"结束早于开始", func(v *Tenant) { v.EndDate = "2025-10-10" }, ErrDates},
		{"尚未入住", func(v *Tenant) { v.StartDate = "2026-12-14" }, ErrDates},
		{"备注过长", func(v *Tenant) { v.Remark = strings.Repeat("好", 501) }, ErrRemark},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := &Tenant{
				Name:      " 王女士 ",
				Phone:     " 13800138000 ",
				StartDate: "2026-01-20",
				EndDate:   "2027-01-19",
			}
			tc.edit(v)
			if got := v.Validate("2026-12-13"); !errors.Is(got, tc.want) {
				t.Fatalf("Validate=%v, want %v", got, tc.want)
			}
			if v.Name != strings.TrimSpace(v.Name) || v.Phone != strings.TrimSpace(v.Phone) {
				t.Fatal("姓名和电话应去掉首尾空白")
			}
		})
	}
}

func TestRenewAndCheckout(t *testing.T) {
	t.Parallel()
	const today = "2026-12-13"
	v := &Tenant{
		Name:        "王女士",
		Phone:       "13800138000",
		StartDate:   "2026-01-20",
		EndDate:     "2026-12-10",
		Deposit:     110000,
		MonthlyRent: 140000,
	}
	if err := v.Renew("2026-12-10", 150000, today); !errors.Is(err, ErrRenew) {
		t.Fatal(err)
	}
	if err := v.Renew("2027-12-10", 150000, today); err != nil {
		t.Fatal(err)
	}
	if len(v.Renewals) != 1 || v.Renewals[0].PreviousEndDate != "2026-12-10" ||
		v.Renewals[0].PreviousRent != 140000 ||
		v.MonthlyRent != 140000 || v.Renewals[0].MonthlyRent != 150000 {
		t.Fatalf("renewal=%+v", v)
	}
	if err := v.Checkout(today, 110001, "", today); !errors.Is(err, ErrRefund) {
		t.Fatal(err)
	}
	if err := v.Checkout("2026-12-14", 0, "", today); !errors.Is(err, ErrCheckoutDate) {
		t.Fatal(err)
	}
	if err := v.Checkout("2026-01-19", 0, "", today); !errors.Is(err, ErrCheckoutDate) {
		t.Fatal(err)
	}
	if err := v.Checkout(today, 0, " 已结清 ", today); err != nil {
		t.Fatal(err)
	}
	if v.Refund == nil || *v.Refund != 0 || v.CheckoutRemark != "已结清" {
		t.Fatalf("checkout=%+v", v)
	}
	if err := v.Renew("2028-12-10", 150000, today); !errors.Is(err, ErrArchived) {
		t.Fatal(err)
	}
	if err := v.Checkout(today, 90000, "", today); !errors.Is(err, ErrArchived) {
		t.Fatal(err)
	}
}
