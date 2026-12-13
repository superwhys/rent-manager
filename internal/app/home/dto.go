package home

import (
	"fmt"
	"strconv"
)

// Summary 描述首页楼栋与房间汇总信息。
type Summary struct {
	Tasks                       TaskPage
	Report                      Report
	LeaseAlerts                 []LeaseAlert
	RoomUnitCount               int
	BuildingCount               int
	RoomCount                   int
	RentedRoomCount             int
	VacantRoomCount             int
	CurrentMonth                string
	CurrentMonthIncomeCents     int
	PreviousMonthIncomeCents    int
	MonthlyIncomeGrowthCents    int
	CurrentMonthUnpaidBillCount int
	Todos                       []Todo
}

// Todo 描述首页待办项。
type Todo struct {
	UnitID      int
	PeriodMonth string
	Title       string
	Description string
	Tag         string
}

// BuildingRoomSummaryResponse 是首页楼栋与房间汇总响应。
type BuildingRoomSummaryResponse struct {
	BuildingCount   int `json:"building_count"`
	RoomCount       int `json:"room_count"`
	RentedRoomCount int `json:"rented_room_count"`
	VacantRoomCount int `json:"vacant_room_count"`
}

// StatResponse 是首页核心统计项响应。
type StatResponse struct {
	Value string `json:"value"`
	Label string `json:"label"`
	Tone  string `json:"tone"`
}

// TodoResponse 是首页待办项响应。
type TodoResponse struct {
	UnitID      int    `json:"unit_id"`
	PeriodMonth string `json:"period_month"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Tag         string `json:"tag"`
}

// Response 是首页聚合数据响应。
type Response struct {
	Tasks               TaskPage                    `json:"tasks"`
	Report              Report                      `json:"report"`
	LeaseAlerts         []LeaseAlert                `json:"lease_alerts"`
	RoomUnitCount       int                         `json:"room_unit_count"`
	BuildingRoomSummary BuildingRoomSummaryResponse `json:"building_room_summary"`
	IncomeAmount        string                      `json:"income_amount"`
	IncomeDecimal       string                      `json:"income_decimal"`
	MonthlyGrowth       string                      `json:"monthly_growth"`
	CurrentMonth        string                      `json:"current_month"`
	Stats               []StatResponse              `json:"stats"`
	Todos               []TodoResponse              `json:"todos"`
}

// ToSummaryResponse 将首页服务汇总转换为接口响应。
func ToSummaryResponse(summary *Summary) *Response {
	incomeAmount, incomeDecimal := formatCentsParts(summary.CurrentMonthIncomeCents)
	return &Response{
		Tasks:         summary.Tasks,
		Report:        summary.Report,
		LeaseAlerts:   summary.LeaseAlerts,
		RoomUnitCount: summary.RoomUnitCount,
		BuildingRoomSummary: BuildingRoomSummaryResponse{
			BuildingCount:   summary.BuildingCount,
			RoomCount:       summary.RoomCount,
			RentedRoomCount: summary.RentedRoomCount,
			VacantRoomCount: summary.VacantRoomCount,
		},
		IncomeAmount:  incomeAmount,
		IncomeDecimal: incomeDecimal,
		MonthlyGrowth: formatSignedCents(summary.MonthlyIncomeGrowthCents),
		CurrentMonth:  summary.CurrentMonth,
		Stats: []StatResponse{
			{
				Value: strconv.Itoa(summary.BuildingCount),
				Label: "楼栋",
				Tone:  "green",
			},
			{
				Value: strconv.Itoa(summary.RoomCount),
				Label: "房间",
				Tone:  "blue",
			},
			{
				Value: strconv.Itoa(summary.CurrentMonthUnpaidBillCount),
				Label: "待收",
				Tone:  "orange",
			},
		},
		Todos: toTodoResponses(summary.Todos),
	}
}

func toTodoResponses(todos []Todo) []TodoResponse {
	responses := make([]TodoResponse, 0, len(todos))
	for _, todo := range todos {
		responses = append(responses, TodoResponse(todo))
	}
	return responses
}

// formatCentsParts 将分金额拆成整数金额和小数金额字符串。
func formatCentsParts(cents int) (string, string) {
	value := int64(cents)
	sign := ""
	if value < 0 {
		sign = "-"
		value = -value
	}
	return sign + formatIntegerWithComma(value/100), fmt.Sprintf(".%02d", value%100)
}

// formatSignedCents 将分金额格式化为带人民币符号的增减金额。
func formatSignedCents(cents int) string {
	value := int64(cents)
	sign := "+"
	if value < 0 {
		sign = "-"
		value = -value
	}
	amount, decimal := formatCentsParts(int(value))
	if decimal == ".00" {
		return sign + "¥" + amount
	}
	return sign + "¥" + amount + decimal
}

// formatIntegerWithComma 将整数格式化为带千分位的字符串。
func formatIntegerWithComma(value int64) string {
	text := strconv.FormatInt(value, 10)
	if len(text) <= 3 {
		return text
	}
	firstGroupLength := len(text) % 3
	if firstGroupLength == 0 {
		firstGroupLength = 3
	}
	result := text[:firstGroupLength]
	for i := firstGroupLength; i < len(text); i += 3 {
		result += "," + text[i:i+3]
	}
	return result
}

type ReportQuery struct {
	UnitID      int    `form:"unit_id"      validate:"omitempty,min=1"`
	PeriodMonth string `form:"period_month"`
}

// Month 以账单月份汇总应收构成和收款进度，所有金额均为分。
type Month struct {
	Income      int    `json:"income"`
	Refunded    int    `json:"refunded"`
	NetIncome   int    `json:"net_income"`
	DepositIn   int    `json:"deposit_in"`
	DepositOut  int    `json:"deposit_out"`
	Unissued    int    `json:"unissued"`
	Expected    int    `json:"expected"`
	Credit      int    `json:"credit"`
	Overdue     int    `json:"overdue"`
	PeriodMonth string `json:"period_month"`
	BaseRent    int    `json:"base_rent"`
	MeterFee    int    `json:"meter_fee"`
	FixedFee    int    `json:"fixed_fee"`
	Received    int    `json:"received"`
	Unpaid      int    `json:"unpaid"`
	PaidCount   int    `json:"paid_count"`
	UnpaidCount int    `json:"unpaid_count"`
}

type Report struct {
	DepositUnits int         `json:"deposit_units"`
	Cash         []CashEntry `json:"cash,omitempty"`
	UnitCount    int         `json:"unit_count"`
	Months       []Month     `json:"months"`
}

type LeaseAlert struct {
	UnitID   int    `json:"unit_id"`
	UnitName string `json:"unit_name"`
	Count    int    `json:"count"`
}

type CashEntry struct {
	ID       int    `json:"id"`
	UnitID   int    `json:"unit_id"`
	UnitName string `json:"unit_name"`
	RoomID   int    `json:"room_id"`
	RoomNo   string `json:"room_no,omitempty"`
	TenantID int    `json:"tenant_id"`
	Date     string `json:"date"`
	Channel  string `json:"channel"`
	Income   int    `json:"income"`
	Deposit  int    `json:"deposit"`
	ActorID  string `json:"actor_id"`
}

type Task struct {
	Floor       *int     `json:"floor,omitempty"`
	Fees        []string `json:"fees,omitempty"`
	Missing     int      `json:"missing,omitempty"`
	Settled     int      `json:"settled,omitempty"`
	UnitID      int      `json:"unit_id"`
	UnitName    string   `json:"unit_name"`
	TenantID    int      `json:"tenant_id"`
	RoomID      int      `json:"room_id"`
	RoomNo      string   `json:"room_no,omitempty"`
	Name        string   `json:"name,omitempty"`
	Phone       string   `json:"phone,omitempty"`
	Date        string   `json:"date"`
	Kind        string   `json:"kind"`
	Description string   `json:"description"`
	Amount      *int     `json:"amount,omitempty"`
	BillID      int      `json:"bill_id,omitempty"`
	OverdueDays int      `json:"overdue_days,omitempty"`
	FollowUp    string   `json:"follow_up_date,omitempty"`
	Archived    bool     `json:"archived"`
}
type TaskPage struct {
	LeaseCount    int    `json:"lease_count"`
	TodayMissing  int    `json:"today_missing"`
	ReadingUnits  int    `json:"reading_units"`
	OverdueCount  int    `json:"overdue_count"`
	Rows          []Task `json:"rows"`
	Total         int    `json:"total"`
	TodayCount    int    `json:"today_count"`
	Missing       int    `json:"missing"`
	Unissued      int    `json:"unissued"`
	Overdue       int    `json:"overdue"`
	OverdueLeases int    `json:"overdue_leases"`
	Longest       int    `json:"longest"`
	Credit        int    `json:"credit"`
	Deposits      int    `json:"deposits"`
	PendingCount  int    `json:"pending_count"`
	PendingRefund int    `json:"pending_refund"`
}
type TasksQuery struct {
	GroupByLease bool   `form:"group_by_lease"`
	FeeKind      string `form:"fee_kind"       validate:"omitempty,oneof=RENT METER FIXED"`
	UnitID       int    `form:"unit_id"        validate:"min=0"`
	Kind         string `form:"kind"`
	From         string `form:"from_date"`
	To           string `form:"to_date"`
	Limit        int    `form:"limit"          validate:"min=0"`
	Offset       int    `form:"offset"         validate:"min=0"`
}
