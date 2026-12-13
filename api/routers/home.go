package routers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/miebyte/goutils/ginutils"

	apiresponse "github.com/superwhys/rent-manager/api/response"
	appcore "github.com/superwhys/rent-manager/internal/app"
	apphome "github.com/superwhys/rent-manager/internal/app/home"
	"github.com/superwhys/rent-manager/internal/xerr"
)

// HomeRouter 注册首页聚合数据路由。
func HomeRouter(homeService *apphome.Service) ginutils.Option {
	return ginutils.WithGroupHandlers(
		ginutils.WithHandler(http.MethodGet, "", GetHomeHandler(homeService)),
		ginutils.WithHandler(http.MethodGet, "/report", GetReportHandler(homeService)),
		ginutils.WithHandler(http.MethodGet, "/tasks", GetTasksHandler(homeService)),
	)
}

// GetHomeHandler godoc
// @Summary 获取首页聚合数据
// @Tags home
// @Produce json
// @Success 200 {object} ginutils.Ret[home.Response]
// @Security BearerAuth
// @Router /home [get]
func GetHomeHandler(homeService *apphome.Service) gin.HandlerFunc {
	return ginutils.RequestHandler(func(c *gin.Context, req *appcore.EmptyRequest) {
		summary, err := homeService.GetHomeSummary(c.Request.Context())
		if apiresponse.HandleRouterError(c, err, "get home failed", xerr.ErrSysInternal) {
			return
		}

		c.JSON(http.StatusOK, apiresponse.ResponseWithData(apphome.ToSummaryResponse(summary)))
	})
}

// GetReportHandler godoc
// @Summary 按账期统计最近十二个月的应收、实收、待收和费用构成
// @Tags home
// @Produce json
// @Param unit_id query int false "房源 ID，默认所有具备账单查看权限的房源"
// @Param period_month query string false "截止月份 YYYY-MM，默认当月"
// @Success 200 {object} ginutils.Ret[home.Report]
// @Security BearerAuth
// @Router /home/report [get]
func GetReportHandler(s *apphome.Service) gin.HandlerFunc {
	return ginutils.RequestHandler(func(c *gin.Context, req *apphome.ReportQuery) {
		report, err := s.GetReport(c.Request.Context(), req)
		if apiresponse.HandleRouterError(c, err, "get report failed", xerr.ErrSysInternal) {
			return
		}
		c.JSON(http.StatusOK, apiresponse.ResponseWithData(report))
	})
}

// GetTasksHandler godoc
// @Summary 查看全部租约待办和逾期明细
// @Tags home
// @Produce json
// @Param request query home.TasksQuery false "房源、类别、日期和分页"
// @Success 200 {object} ginutils.Ret[home.TaskPage]
// @Security BearerAuth
// @Router /home/tasks [get]
func GetTasksHandler(service *apphome.Service) gin.HandlerFunc {
	return billingHandler(service.GetTasks)
}
