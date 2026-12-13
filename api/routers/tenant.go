package routers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/miebyte/goutils/ginutils"

	apiresponse "github.com/superwhys/rent-manager/api/response"
	apptenant "github.com/superwhys/rent-manager/internal/app/tenant"
	"github.com/superwhys/rent-manager/internal/xerr"
)

func TenantRouter(service *apptenant.Service) ginutils.Option {
	return ginutils.WithGroupHandlers(
		ginutils.WithHandler(http.MethodGet, "/:unit_id/tenants", ListTenantHandler(service)),
		ginutils.WithHandler(http.MethodPost, "/:unit_id/tenants", CreateTenantHandler(service)),
		ginutils.WithHandler(
			http.MethodPost,
			"/:unit_id/tenants/preview",
			PreviewTenantHandler(service),
		),
		ginutils.WithHandler(
			http.MethodPost,
			"/:unit_id/tenants/:tenant_id/terms",
			AdjustTermsHandler(service),
		),
		ginutils.WithHandler(
			http.MethodGet,
			"/:unit_id/tenants/:tenant_id",
			GetTenantHandler(service),
		),
		ginutils.WithHandler(
			http.MethodPut,
			"/:unit_id/tenants/:tenant_id",
			UpdateTenantHandler(service),
		),
		ginutils.WithHandler(
			http.MethodPost,
			"/:unit_id/tenants/:tenant_id/renew",
			RenewTenantHandler(service),
		),
	)
}

// ListTenantHandler godoc
// @Summary 获取租客与历史租约
// @Tags tenant
// @Produce json
// @Param unit_id path int true "房源ID"
// @Success 200 {object} ginutils.Ret[[]tenant.Response]
// @Security BearerAuth
// @Router /units/{unit_id}/tenants [get]
func ListTenantHandler(service *apptenant.Service) gin.HandlerFunc {
	return ginutils.RequestHandler(func(c *gin.Context, req *apptenant.UnitQuery) {
		result, err := service.List(c.Request.Context(), req)
		if apiresponse.HandleRouterError(c, err, "list tenant failed", xerr.ErrSysInternal) {
			return
		}
		data := make([]apptenant.Response, 0, len(result))
		for _, v := range result {
			data = append(data, apptenant.ToResponse(v))
		}
		c.JSON(http.StatusOK, apiresponse.ResponseWithData(data))
	})
}

// CreateTenantHandler godoc
// @Summary 登记入住并生成首期账单
// @Description 姓名和电话选填。collect_on_check_in 为 true 时按预览合计登记收款，押金单独记账且仅限房东收取。默认仅开单。
// @Tags tenant
// @Produce json
// @Param unit_id path int true "房源ID"
// @Accept json
// @Param request body tenant.CreateCommand true "租约信息，金额以分为单位，日期为 YYYY-MM-DD"
// @Success 200 {object} ginutils.Ret[tenant.Response]
// @Security BearerAuth
// @Router /units/{unit_id}/tenants [post]
func CreateTenantHandler(service *apptenant.Service) gin.HandlerFunc {
	return ginutils.RequestHandler(func(c *gin.Context, req *apptenant.CreateCommand) {
		result, err := service.Create(c.Request.Context(), req)
		if apiresponse.HandleRouterError(c, err, "create tenant failed", xerr.ErrSysInternal) {
			return
		}
		data := apptenant.ToResponse(result)
		c.JSON(http.StatusOK, apiresponse.ResponseWithData(data))
	})
}

// GetTenantHandler godoc
// @Summary 查看租客及租约详情
// @Tags tenant
// @Produce json
// @Param unit_id path int true "房源ID"
// @Param tenant_id path int true "租客ID"
// @Success 200 {object} ginutils.Ret[tenant.Response]
// @Security BearerAuth
// @Router /units/{unit_id}/tenants/{tenant_id} [get]
func GetTenantHandler(service *apptenant.Service) gin.HandlerFunc {
	return ginutils.RequestHandler(func(c *gin.Context, req *apptenant.TenantQuery) {
		result, err := service.Get(c.Request.Context(), req)
		if apiresponse.HandleRouterError(c, err, "get tenant failed", xerr.ErrSysInternal) {
			return
		}
		data := apptenant.ToResponse(result)
		c.JSON(http.StatusOK, apiresponse.ResponseWithData(data))
	})
}

// UpdateTenantHandler godoc
// @Summary 更新租客姓名、电话和备注
// @Description 租客姓名和联系电话均为选填，留空或省略对应字段会清空原值。
// @Tags tenant
// @Produce json
// @Param unit_id path int true "房源ID"
// @Param tenant_id path int true "租客ID"
// @Accept json
// @Param request body tenant.UpdateCommand true "租约信息，金额以分为单位，日期为 YYYY-MM-DD"
// @Success 200 {object} ginutils.Ret[tenant.Response]
// @Security BearerAuth
// @Router /units/{unit_id}/tenants/{tenant_id} [put]
func UpdateTenantHandler(service *apptenant.Service) gin.HandlerFunc {
	return ginutils.RequestHandler(func(c *gin.Context, req *apptenant.UpdateCommand) {
		result, err := service.Update(c.Request.Context(), req)
		if apiresponse.HandleRouterError(c, err, "update tenant failed", xerr.ErrSysInternal) {
			return
		}
		data := apptenant.ToResponse(result)
		c.JSON(http.StatusOK, apiresponse.ResponseWithData(data))
	})
}

// RenewTenantHandler godoc
// @Summary 续租并保留原有租期和租金
// @Tags tenant
// @Produce json
// @Param unit_id path int true "房源ID"
// @Param tenant_id path int true "租客ID"
// @Accept json
// @Param request body tenant.RenewCommand true "租约信息，金额以分为单位，日期为 YYYY-MM-DD"
// @Success 200 {object} ginutils.Ret[tenant.Response]
// @Security BearerAuth
// @Router /units/{unit_id}/tenants/{tenant_id}/renew [post]
func RenewTenantHandler(service *apptenant.Service) gin.HandlerFunc {
	return ginutils.RequestHandler(func(c *gin.Context, req *apptenant.RenewCommand) {
		result, err := service.Renew(c.Request.Context(), req)
		if apiresponse.HandleRouterError(c, err, "renew tenant failed", xerr.ErrSysInternal) {
			return
		}
		data := apptenant.ToResponse(result)
		c.JSON(http.StatusOK, apiresponse.ResponseWithData(data))
	})
}

// PreviewTenantHandler godoc
// @Summary 试算入住、续约或调价后的押金、预收租金和每月费用
// @Tags tenant
// @Accept json
// @Produce json
// @Param unit_id path int true "房源ID"
// @Param request body tenant.PreviewCommand true "租约与押付方式"
// @Success 200 {object} ginutils.Ret[tenant.Preview]
// @Security BearerAuth
// @Router /units/{unit_id}/tenants/preview [post]
func PreviewTenantHandler(service *apptenant.Service) gin.HandlerFunc {
	return ginutils.RequestHandler(func(c *gin.Context, req *apptenant.PreviewCommand) {
		data, err := service.Preview(c.Request.Context(), req)
		if apiresponse.HandleRouterError(c, err, "preview tenant failed", xerr.ErrSysInternal) {
			return
		}
		c.JSON(http.StatusOK, apiresponse.ResponseWithData(data))
	})
}

// AdjustTermsHandler godoc
// @Summary 调整租约价格、付款周期或收费项，保留到期日和押金
// @Tags tenant
// @Accept json
// @Produce json
// @Param unit_id path int true "房源ID"
// @Param tenant_id path int true "租约ID"
// @Param request body tenant.RenewCommand true "租约版本、生效日、调整原因及试算摘要"
// @Success 200 {object} ginutils.Ret[tenant.Response]
// @Security BearerAuth
// @Router /units/{unit_id}/tenants/{tenant_id}/terms [post]
func AdjustTermsHandler(service *apptenant.Service) gin.HandlerFunc {
	return ginutils.RequestHandler(func(c *gin.Context, req *apptenant.RenewCommand) {
		result, err := service.AdjustTerms(c.Request.Context(), req)
		if apiresponse.HandleRouterError(c, err, "change lease terms failed", xerr.ErrSysInternal) {
			return
		}
		c.JSON(http.StatusOK, apiresponse.ResponseWithData(apptenant.ToResponse(result)))
	})
}
