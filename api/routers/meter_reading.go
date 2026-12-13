package routers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/miebyte/goutils/ginutils"

	"github.com/superwhys/rent-manager/internal/app/billing"
	"github.com/superwhys/rent-manager/internal/domain/rentbill"
)

func RoomReadingRouter(s *billing.Service) ginutils.Option {
	return ginutils.WithGroupHandlers(
		ginutils.WithHandler(
			http.MethodGet,
			"/:room_id/meter-readings",
			GetRoomMeterReadingsHandler(s),
		),
		ginutils.WithHandler(
			http.MethodPut,
			"/:room_id/meter-readings",
			SaveRoomMeterReadingsHandler(s),
		),
		ginutils.WithHandler(
			http.MethodPost,
			"/:room_id/meter-readings/preview",
			PreviewReadingHandler(s),
		),
	)
}

// GetUnitMeterReadingsHandler godoc
// @Summary 查询每户的交接与月度抄表任务
// @Tags meter_reading
// @Produce json
// @Param unit_id path int true "unit_id"
// @Param request query billing.ReadingQuery false "筛选条件"
// @Success 200 {object} ginutils.Ret[billing.Readings]
// @Security BearerAuth
// @Router /units/{unit_id}/meter-readings [get]
func GetUnitMeterReadingsHandler(s *billing.Service) gin.HandlerFunc {
	return billingHandler(s.Readings)
}

// GetRoomMeterReadingsHandler godoc
// @Summary 读取单户指定结算日的表底和用量
// @Tags meter_reading
// @Produce json
// @Param room_id path int true "room_id"
// @Param request query billing.RoomReadingQuery false "筛选条件"
// @Success 200 {object} ginutils.Ret[billing.ReadingSlot]
// @Security BearerAuth
// @Router /rooms/{room_id}/meter-readings [get]
func GetRoomMeterReadingsHandler(s *billing.Service) gin.HandlerFunc {
	return billingHandler(s.Reading)
}

// PreviewReadingHandler godoc
// @Summary 预览抄表和补录影响
// @Tags meter_reading
// @Produce json
// @Param room_id path int true "room_id"
// @Accept json
// @Param request body billing.ReadingCommand true "预览抄表和补录影响，金额单位为分"
// @Success 200 {object} ginutils.Ret[billing.ReadingPreview]
// @Security BearerAuth
// @Router /rooms/{room_id}/meter-readings/preview [post]
func PreviewReadingHandler(s *billing.Service) gin.HandlerFunc {
	return billingHandler(s.PreviewReading)
}

// SaveRoomMeterReadingsHandler godoc
// @Summary 确认交接读数或月度抄表更正
// @Tags meter_reading
// @Produce json
// @Param room_id path int true "room_id"
// @Accept json
// @Param request body billing.ReadingCommand true "确认交接读数或月度抄表更正，金额单位为分"
// @Success 200 {object} ginutils.Ret[rentbill.Result]
// @Security BearerAuth
// @Router /rooms/{room_id}/meter-readings [put]
func SaveRoomMeterReadingsHandler(s *billing.Service) gin.HandlerFunc {
	return billingHandler[billing.ReadingCommand, rentbill.Result](s.SaveReadings)
}
