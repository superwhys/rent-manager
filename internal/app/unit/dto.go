package unit

import domainunit "github.com/superwhys/rent-manager/internal/domain/unit"

// CreateUnitCommand 是创建单元的请求体。
type CreateUnitCommand struct {
	Name                string             `json:"name"                   validate:"required,max=255"`
	Address             string             `json:"address"                validate:"required,max=255"`
	City                string             `json:"city"                   validate:"required,max=255"`
	Province            string             `json:"province"               validate:"required,max=255"`
	DefaultMeterItemIDs []int              `json:"default_meter_item_ids" validate:"omitempty,dive,min=1"`
	JsonExtend          *UnitConfigCommand `json:"json_extend"`
}

// UpdateUnitCommand 是更新单元的请求体。
type UpdateUnitCommand struct {
	UnitID              int                `uri:"unit_id" validate:"required,min=1"`
	Name                string             `              validate:"required,max=255"     json:"name"`
	Address             string             `              validate:"required,max=255"     json:"address"`
	City                string             `              validate:"required,max=255"     json:"city"`
	Province            string             `              validate:"required,max=255"     json:"province"`
	DefaultMeterItemIDs []int              `              validate:"omitempty,dive,min=1" json:"default_meter_item_ids"`
	JsonExtend          *UnitConfigCommand `                                              json:"json_extend"`
}

// ListUnitsQuery 是单元列表查询参数。
type ListUnitsQuery struct {
	Scope string `form:"scope" validate:"omitempty,oneof=owned granted all"`
}

// UnitIDQuery 是单元 ID 路径参数。
type UnitIDQuery struct {
	UnitID int `uri:"unit_id" validate:"required,min=1"`
}

// UnitMeterItemResponse 是单元默认抄表项响应。
type UnitMeterItemResponse struct {
	ID        int     `json:"id"`
	Code      string  `json:"code"`
	Unit      string  `json:"unit"`
	UnitPrice float64 `json:"unit_price"`
	IsSystem  bool    `json:"is_system"`
	CalcType  string  `json:"calc_type"`
	Remark    *string `json:"remark,omitempty"`
}

// UnitConfigCommand 是单元扩展配置请求体。
type UnitConfigCommand struct {
	MeterReadingDay *int `json:"meter_reading_day" validate:"omitempty,min=1,max=31"`
}

// UnitConfigResponse 是单元扩展配置响应。
type UnitConfigResponse struct {
	MeterReadingDay int `json:"meter_reading_day"`
}

// UnitResponse 是单元响应。
type UnitResponse struct {
	ID                int                     `json:"id"`
	AccountID         string                  `json:"account_id"`
	Name              string                  `json:"name"`
	Address           string                  `json:"address"`
	City              string                  `json:"city"`
	Province          string                  `json:"province"`
	AccessType        string                  `json:"access_type"`
	IsOwner           bool                    `json:"is_owner"`
	DefaultMeterItems []UnitMeterItemResponse `json:"default_meter_items"`
	JsonExtend        UnitConfigResponse      `json:"json_extend"`
	RoomCount         int                     `json:"room_count"`
	RentedCount       int                     `json:"rented_count"`
	MonthlyRentAmount string                  `json:"monthly_rent_amount"`
	OccupancyStatus   string                  `json:"occupancy_status"`
}

// Summary 包含当前账号可查看的单元列表详情及统计。
type Summary struct {
	*domainunit.Summary
	CanViewDetails             bool
	CanViewRooms               bool
	CanViewBills               bool
	CurrentMonthReceivedAmount int
}

// UnitListResponse 始终保留楼栋入口，其余字段仅在有对应查看权限时返回。
type UnitListResponse struct {
	ID                         int                      `json:"id"`
	Name                       string                   `json:"name"`
	AccessType                 string                   `json:"access_type"`
	IsOwner                    bool                     `json:"is_owner"`
	AccountID                  string                   `json:"account_id,omitempty"`
	Address                    string                   `json:"address,omitempty"`
	City                       string                   `json:"city,omitempty"`
	Province                   string                   `json:"province,omitempty"`
	DefaultMeterItems          *[]UnitMeterItemResponse `json:"default_meter_items,omitempty"`
	JsonExtend                 *UnitConfigResponse      `json:"json_extend,omitempty"`
	RoomCount                  *int                     `json:"room_count,omitempty"`
	RentedCount                *int                     `json:"rented_count,omitempty"`
	MonthlyRentAmount          *string                  `json:"monthly_rent_amount,omitempty"`
	CurrentMonthReceivedAmount *int                     `json:"current_month_received_amount,omitempty"` // 单位分，按到账月份统计经营收款净额。
	OccupancyStatus            *string                  `json:"occupancy_status,omitempty"`
}

// ToUnitResponse 将单元领域对象转换为响应对象。
func ToUnitResponse(unit *domainunit.Unit) UnitResponse {
	return UnitResponse{
		ID:                unit.ID,
		AccountID:         unit.AccountID,
		Name:              unit.Name,
		Address:           unit.Address,
		City:              unit.City,
		Province:          unit.Province,
		AccessType:        unit.AccessType,
		IsOwner:           unit.AccessType == domainunit.AccessTypeOwned,
		DefaultMeterItems: toUnitMeterItemResponses(unit.DefaultMeterItems),
		JsonExtend:        toUnitConfigResponse(unit.Config),
	}
}

// ToUnitSummaryResponse 将单元统计对象转换为响应对象。
func ToUnitSummaryResponse(summary *Summary) UnitListResponse {
	unit := summary.Unit
	response := UnitListResponse{
		ID:         unit.ID,
		Name:       unit.Name,
		AccessType: unit.AccessType,
		IsOwner:    unit.AccessType == domainunit.AccessTypeOwned,
	}
	if !summary.CanViewDetails {
		return response
	}
	response.AccountID = unit.AccountID
	response.Address = unit.Address
	response.City = unit.City
	response.Province = unit.Province
	response.DefaultMeterItems = new(toUnitMeterItemResponses(unit.DefaultMeterItems))
	response.JsonExtend = new(toUnitConfigResponse(unit.Config))
	if summary.CanViewRooms {
		response.RoomCount = &summary.RoomCount
		response.RentedCount = &summary.RentedCount
		response.OccupancyStatus = &summary.OccupancyStatus
	}
	if summary.CanViewBills {
		response.MonthlyRentAmount = &summary.MonthlyRentAmount
		response.CurrentMonthReceivedAmount = &summary.CurrentMonthReceivedAmount
	}
	return response
}

func toDomainUnitConfig(
	cmd *UnitConfigCommand,
	config domainunit.UnitConfig,
) (*domainunit.UnitConfig, error) {
	if cmd != nil && cmd.MeterReadingDay != nil {
		config.MeterReadingDay = *cmd.MeterReadingDay
	}
	if err := config.Validate(); err != nil {
		return nil, err
	}
	return &config, nil
}

func toUnitConfigResponse(config domainunit.UnitConfig) UnitConfigResponse {
	if config.MeterReadingDay == 0 {
		config.MeterReadingDay = domainunit.DefaultMeterReadingDay
	}
	return UnitConfigResponse{
		MeterReadingDay: config.MeterReadingDay,
	}
}

// ToUnitListResponse 将单元统计列表转换为响应列表。
func ToUnitListResponse(summaries []*Summary) []UnitListResponse {
	ret := make([]UnitListResponse, 0, len(summaries))
	for _, summary := range summaries {
		ret = append(ret, ToUnitSummaryResponse(summary))
	}
	return ret
}

// toUnitMeterItemResponses 将单元默认抄表项转换为响应列表。
func toUnitMeterItemResponses(items []*domainunit.MeterItem) []UnitMeterItemResponse {
	ret := make([]UnitMeterItemResponse, 0, len(items))
	for _, item := range items {
		ret = append(ret, UnitMeterItemResponse{
			ID:        item.ID,
			Code:      item.Code,
			Unit:      item.Unit,
			UnitPrice: item.UnitPrice,
			IsSystem:  item.IsSystem,
			CalcType:  item.CalcType,
			Remark:    item.Remark,
		})
	}
	return ret
}
