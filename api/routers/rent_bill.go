package routers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/miebyte/goutils/ginutils"

	"github.com/superwhys/rent-manager/internal/app/billing"
)

// RentBillRouter 注册租金账单路由。
func RentBillRouter(books *billing.Service) ginutils.Option {
	return ginutils.WithGroupHandlers(
		ginutils.WithHandler(http.MethodGet, "/:rent_bill_id", GetRentBillHandler(books)),
		ginutils.WithHandler(http.MethodPost, "/:rent_bill_id/cancel", CancelBillHandler(books)),
		ginutils.WithHandler(http.MethodPost, "/:rent_bill_id/reissue", ReissueBillHandler(books)),
		ginutils.WithHandler(http.MethodPost, "/:rent_bill_id/regenerate", RegenerateBillHandler(books)),
		ginutils.WithHandler(
			http.MethodPost,
			"/:rent_bill_id/adjustments",
			AdjustBillHandler(books),
		),
		ginutils.WithHandler(
			http.MethodPost,
			"/:rent_bill_id/notify-record",
			NotifyBillHandler(books),
		),
		ginutils.WithHandler(http.MethodPost, "/:rent_bill_id/follow-up", FollowUpHandler(books)),
	)
}

// ListRoomRentBillsHandler godoc
// @Summary 获取房间账单列表
// @Tags rent_bill
// @Produce json
// @Param room_id path int true "房间ID"
// @Param tenant_id query int false "租约 ID"
// @Param from_date query string false "计划结算起日"
// @Param to_date query string false "计划结算止日"
// @Param fee_kind query string false "费用类别"
// @Param period_month query string false "账单月份 YYYY-MM"
// @Param status query string false "账单状态"
// @Param limit query int false "分页数量"
// @Param offset query int false "分页偏移"
// @Success 200 {object} ginutils.Ret[[]rentbill.RentBillResponse]
// @Security BearerAuth
// @Router /rooms/{room_id}/rent-bills [get]
func ListRoomRentBillsHandler(s *billing.Service) gin.HandlerFunc {
	return billingHandler(s.RoomBills)
}

// ListUnitRentBillsHandler godoc
// @Summary 获取单元账单列表
// @Tags rent_bill
// @Produce json
// @Param unit_id path int true "单元ID"
// @Param tenant_id query int false "租约 ID"
// @Param from_date query string false "计划结算起日"
// @Param to_date query string false "计划结算止日"
// @Param fee_kind query string false "费用类别"
// @Param period_month query string false "账单月份 YYYY-MM"
// @Param status query string false "账单状态"
// @Param limit query int false "分页数量"
// @Param offset query int false "分页偏移"
// @Success 200 {object} ginutils.Ret[[]rentbill.RentBillResponse]
// @Security BearerAuth
// @Router /units/{unit_id}/rent-bills [get]
func ListUnitRentBillsHandler(s *billing.Service) gin.HandlerFunc {
	return billingHandler(s.UnitBills)
}

// GetRentBillHandler godoc
// @Summary 获取账单详情
// @Description 有管理权限且原单可重新生成时返回 regeneration，含预览金额和确认用摘要。
// @Description meter_readings 和 fixed_items 为生成账单时的冻结明细，历史无快照时为 null，新账单无对应项目时为 []。fixed_items 包含 meter_item_id、code、amount（分），只需 rent_bill.view 权限。
// @Tags rent_bill
// @Produce json
// @Param rent_bill_id path int true "账单ID"
// @Success 200 {object} ginutils.Ret[rentbill.RentBillDetailResponse]
// @Security BearerAuth
// @Router /rent-bills/{rent_bill_id} [get]
func GetRentBillHandler(s *billing.Service) gin.HandlerFunc {
	return billingHandler(s.Detail)
}
