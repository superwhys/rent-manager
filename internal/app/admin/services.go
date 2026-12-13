package admin

import (
	"github.com/superwhys/rent-manager/internal/app/billing"
	apphome "github.com/superwhys/rent-manager/internal/app/home"
	appmeteritem "github.com/superwhys/rent-manager/internal/app/meteritem"
	apprbac "github.com/superwhys/rent-manager/internal/app/rbac"
	approom "github.com/superwhys/rent-manager/internal/app/room"
	approomtype "github.com/superwhys/rent-manager/internal/app/roomtype"
	apptenant "github.com/superwhys/rent-manager/internal/app/tenant"
	appunit "github.com/superwhys/rent-manager/internal/app/unit"
)

// Services 聚合后台路由需要的应用服务。
type Services struct {
	Home      *apphome.Service
	Tenant    *apptenant.Service
	RBAC      *apprbac.Service
	Unit      *appunit.Service
	Room      *approom.Service
	RoomType  *approomtype.Service
	MeterItem *appmeteritem.Service
	Billing   *billing.Service
}
