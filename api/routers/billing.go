package routers

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/miebyte/goutils/ginutils"

	apiresponse "github.com/superwhys/rent-manager/api/response"
	"github.com/superwhys/rent-manager/internal/app/billing"
	"github.com/superwhys/rent-manager/internal/domain/rentbill"
	"github.com/superwhys/rent-manager/internal/xerr"
)

func billingHandler[Q, R any](run func(context.Context, *Q) (R, error)) gin.HandlerFunc {
	return ginutils.RequestHandler(func(c *gin.Context, req *Q) {
		data, err := run(c.Request.Context(), req)
		if apiresponse.HandleRouterError(c, err, "billing "+c.FullPath(), xerr.ErrSysInternal) {
			return
		}
		c.JSON(http.StatusOK, apiresponse.ResponseWithData(data))
	})
}

func PaymentRouter(s *billing.Service) ginutils.Option {
	return ginutils.WithGroupHandlers(
		ginutils.WithHandler(http.MethodPost, "/:payment_id/reverse", ReversePaymentHandler(s)),
		ginutils.WithHandler(http.MethodPost, "/:payment_id/refund", RefundPaymentHandler(s)),
	)
}

// PreviewBillsHandler godoc
// @Summary 预览本期可出费用和缺项
// @Tags rent_bill
// @Produce json
// @Param unit_id path int true "unit_id"
// @Accept json
// @Param request body billing.BillQuery true "预览本期可出费用和缺项，金额单位为分"
// @Success 200 {object} ginutils.Ret[[]billing.Due]
// @Security BearerAuth
// @Router /units/{unit_id}/rent-bills/preview [post]
func PreviewBillsHandler(s *billing.Service) gin.HandlerFunc {
	return billingHandler(s.Preview)
}

// GenerateUnitRentBillsHandler godoc
// @Summary 按选中租约与结算日分户开单
// @Tags rent_bill
// @Produce json
// @Param unit_id path int true "unit_id"
// @Accept json
// @Param request body billing.GenerateCommand true "按选中租约与结算日分户开单，金额单位为分"
// @Success 200 {object} ginutils.Ret[[]billing.IssueResult]
// @Security BearerAuth
// @Router /units/{unit_id}/rent-bills/generate [post]
func GenerateUnitRentBillsHandler(s *billing.Service) gin.HandlerFunc {
	return billingHandler(s.Generate)
}

// BillPageHandler godoc
// @Summary 按租约筛选并汇总应收、已结与余额
// @Tags rent_bill
// @Produce json
// @Param unit_id path int true "unit_id"
// @Param request query billing.BillQuery false "筛选条件"
// @Success 200 {object} ginutils.Ret[billing.BillPage]
// @Security BearerAuth
// @Router /units/{unit_id}/rent-bills/summary [get]
func BillPageHandler(s *billing.Service) gin.HandlerFunc {
	return billingHandler(s.Bills)
}

// LeaseAccountHandler godoc
// @Summary 查看单份租约账单、收款与结算记录
// @Tags rent_bill
// @Produce json
// @Param unit_id path int true "unit_id"
// @Param tenant_id path int true "tenant_id"
// @Success 200 {object} ginutils.Ret[billing.Account]
// @Security BearerAuth
// @Router /units/{unit_id}/tenants/{tenant_id}/account [get]
func LeaseAccountHandler(s *billing.Service) gin.HandlerFunc {
	return billingHandler(s.Account)
}

// CollectHandler godoc
// @Summary 登记收款或处理押金
// @Description 服务端以确认时间记账，无需提交渠道和到账时间。账单分配可省略费用项，押金分配仅房东可用。
// @Tags rent_bill
// @Produce json
// @Param unit_id path int true "unit_id"
// @Accept json
// @Param request body billing.PaymentCommand true "登记分笔收款、分配或押金处理，金额单位为分"
// @Success 200 {object} ginutils.Ret[rentbill.Result]
// @Security BearerAuth
// @Router /units/{unit_id}/payments [post]
func CollectHandler(s *billing.Service) gin.HandlerFunc {
	return billingHandler(s.Pay)
}

// PreviewCheckoutHandler godoc
// @Summary 预览退租费用、抵扣及应退金额
// @Tags tenant
// @Produce json
// @Param unit_id path int true "unit_id"
// @Param tenant_id path int true "tenant_id"
// @Accept json
// @Param request body billing.CheckoutCommand true "预览退租费用、抵扣及应退金额，金额单位为分"
// @Success 200 {object} ginutils.Ret[billing.CheckoutPreview]
// @Security BearerAuth
// @Router /units/{unit_id}/tenants/{tenant_id}/checkout/preview [post]
func PreviewCheckoutHandler(s *billing.Service) gin.HandlerFunc {
	return billingHandler(s.PreviewCheckout)
}

// CheckoutHandler godoc
// @Summary 确认退租交接或继续处理原租约结算
// @Tags tenant
// @Produce json
// @Param unit_id path int true "unit_id"
// @Param tenant_id path int true "tenant_id"
// @Accept json
// @Param request body billing.CheckoutCommand true "确认退租交接或继续处理原租约结算，金额单位为分"
// @Success 200 {object} ginutils.Ret[rentbill.Result]
// @Security BearerAuth
// @Router /units/{unit_id}/tenants/{tenant_id}/checkout [post]
func CheckoutHandler(s *billing.Service) gin.HandlerFunc {
	return billingHandler(s.Checkout)
}

// CancelBillHandler godoc
// @Summary 取消未结算账单
// @Tags rent_bill
// @Produce json
// @Param rent_bill_id path int true "rent_bill_id"
// @Accept json
// @Param request body billing.BillAction true "取消未结算账单，金额单位为分"
// @Success 200 {object} ginutils.Ret[rentbill.Result]
// @Security BearerAuth
// @Router /rent-bills/{rent_bill_id}/cancel [post]
func CancelBillHandler(s *billing.Service) gin.HandlerFunc {
	return billingHandler(
		func(ctx context.Context, req *billing.BillAction) (rentbill.Result, error) {
			return s.MutateBill(ctx, "cancel", req)
		},
	)
}

// ReissueBillHandler godoc
// @Summary 重新开具已取消账单
// @Tags rent_bill
// @Produce json
// @Param rent_bill_id path int true "rent_bill_id"
// @Accept json
// @Param request body billing.BillAction true "重新开具已取消账单，金额单位为分"
// @Success 200 {object} ginutils.Ret[rentbill.Result]
// @Security BearerAuth
// @Router /rent-bills/{rent_bill_id}/reissue [post]
func ReissueBillHandler(s *billing.Service) gin.HandlerFunc {
	return billingHandler(
		func(ctx context.Context, req *billing.BillAction) (rentbill.Result, error) {
			return s.MutateBill(ctx, "reissue", req)
		},
	)
}

// RegenerateBillHandler godoc
// @Summary 按详情预览原子替换无资金记录的账单
// @Tags rent_bill
// @Produce json
// @Param rent_bill_id path int true "rent_bill_id"
// @Accept json
// @Param request body billing.BillAction true "请求号、原单版本及详情中 regeneration.preview_hash"
// @Success 200 {object} ginutils.Ret[rentbill.Result]
// @Security BearerAuth
// @Router /rent-bills/{rent_bill_id}/regenerate [post]
func RegenerateBillHandler(s *billing.Service) gin.HandlerFunc {
	return billingHandler(func(ctx context.Context, req *billing.BillAction) (rentbill.Result, error) {
		return s.MutateBill(ctx, "regenerate", req)
	})
}

// AdjustBillHandler godoc
// @Summary 调整费用或免收项目
// @Tags rent_bill
// @Produce json
// @Param rent_bill_id path int true "rent_bill_id"
// @Accept json
// @Param request body billing.BillAction true "调整费用或免收项目，金额单位为分"
// @Success 200 {object} ginutils.Ret[rentbill.Result]
// @Security BearerAuth
// @Router /rent-bills/{rent_bill_id}/adjustments [post]
func AdjustBillHandler(s *billing.Service) gin.HandlerFunc {
	return billingHandler(
		func(ctx context.Context, req *billing.BillAction) (rentbill.Result, error) {
			return s.MutateBill(ctx, "adjustments", req)
		},
	)
}

// NotifyBillHandler godoc
// @Summary 记录已通知日期和付款截止日
// @Tags rent_bill
// @Produce json
// @Param rent_bill_id path int true "rent_bill_id"
// @Accept json
// @Param request body billing.BillAction true "记录已通知日期和付款截止日，金额单位为分"
// @Success 200 {object} ginutils.Ret[rentbill.Result]
// @Security BearerAuth
// @Router /rent-bills/{rent_bill_id}/notify-record [post]
func NotifyBillHandler(s *billing.Service) gin.HandlerFunc {
	return billingHandler(
		func(ctx context.Context, req *billing.BillAction) (rentbill.Result, error) {
			return s.MutateBill(ctx, "notify-record", req)
		},
	)
}

// FollowUpHandler godoc
// @Summary 记录催收跟进结果
// @Tags rent_bill
// @Produce json
// @Param rent_bill_id path int true "rent_bill_id"
// @Accept json
// @Param request body billing.BillAction true "记录催收跟进结果，金额单位为分"
// @Success 200 {object} ginutils.Ret[rentbill.Result]
// @Security BearerAuth
// @Router /rent-bills/{rent_bill_id}/follow-up [post]
func FollowUpHandler(s *billing.Service) gin.HandlerFunc {
	return billingHandler(
		func(ctx context.Context, req *billing.BillAction) (rentbill.Result, error) {
			return s.MutateBill(ctx, "follow-up", req)
		},
	)
}

// ReversePaymentHandler godoc
// @Summary 冲正误登记的交易
// @Tags rent_bill
// @Produce json
// @Param payment_id path int true "payment_id"
// @Accept json
// @Param request body billing.PaymentCorrection true "冲正误登记的交易，金额单位为分"
// @Success 200 {object} ginutils.Ret[rentbill.Result]
// @Security BearerAuth
// @Router /payments/{payment_id}/reverse [post]
func ReversePaymentHandler(s *billing.Service) gin.HandlerFunc {
	return billingHandler(
		func(ctx context.Context, req *billing.PaymentCorrection) (rentbill.Result, error) {
			return s.Correct(ctx, "reverse", req)
		},
	)
}

// RefundPaymentHandler godoc
// @Summary 按原始收款登记实际退款
// @Description 传入 bill_id 将退款限定在该账单的实收范围内，押金不参与退款。
// @Tags rent_bill
// @Produce json
// @Param payment_id path int true "payment_id"
// @Accept json
// @Param request body billing.PaymentCorrection true "按原始收款登记实际退款，金额单位为分"
// @Success 200 {object} ginutils.Ret[rentbill.Result]
// @Security BearerAuth
// @Router /payments/{payment_id}/refund [post]
func RefundPaymentHandler(s *billing.Service) gin.HandlerFunc {
	return billingHandler(
		func(ctx context.Context, req *billing.PaymentCorrection) (rentbill.Result, error) {
			return s.Correct(ctx, "refund", req)
		},
	)
}
