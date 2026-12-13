package tenant

import "github.com/superwhys/rent-manager/internal/xerr"

var (
	ErrNotFound      = xerr.New(208001, "未找到这份租约")
	ErrName          = xerr.New(208002, "租客姓名最多 64 个字符，不能包含控制字符")
	ErrPhone         = xerr.New(208003, "请填写有效的联系电话")
	ErrDates         = xerr.New(208004, "请填写有效租期，入住日期不能晚于今天或到期日")
	ErrAmount        = xerr.New(208005, "租金和押金必须是有效的非负金额")
	ErrRemark        = xerr.New(208006, "备注不能超过 500 个字符")
	ErrOccupied      = xerr.New(208007, "该房间已有在住租客，请先办理退租")
	ErrArchived      = xerr.New(208008, "租客已退租，不能再修改这份租约")
	ErrConflict      = xerr.New(208009, "租约或房间已变更，请刷新后重试")
	ErrRenew         = xerr.New(208010, "新到期日须晚于原到期日")
	ErrCheckoutDate  = xerr.New(208011, "退租日期须在入住日至今天之间")
	ErrRefund        = xerr.New(208012, "退还金额应在 0 元和已收押金之间")
	ErrPaymentMonths = xerr.New(208014, "请填写每次预收的月数，须为正整数")
	ErrEffectiveDate = xerr.New(208015, "请核对生效日，须在租约内并晚于上一次变更")
	ErrLockedTerms   = xerr.New(208016, "租约已生效，请通过调价、续租或结算处理费用变更")
	ErrChangeReason  = xerr.New(208017, "请填写变更原因，最多 255 个字符")
	ErrNoChanges     = xerr.New(208018, "租金、付款周期和收费项目均未变化")
	ErrOverlap       = xerr.New(208013, "该房间交接日期或计租日期重叠，请核对上次退租记录")
)
