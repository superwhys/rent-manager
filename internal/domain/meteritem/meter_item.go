package meteritem

import (
	"math"
	"strings"
	"time"
)

type MeterItem struct {
	ID        int
	AccountID string
	Code      string
	Unit      string
	UnitPrice float64
	IsSystem  bool
	CalcType  string
	Remark    *string
	CreatedAt time.Time
	UpdatedAt time.Time
}

func NewMeterItem(params CreateParams) (*MeterItem, error) {
	item := &MeterItem{
		AccountID: params.AccountID,
		Code:      strings.TrimSpace(params.Code),
		Unit:      strings.TrimSpace(params.Unit),
		UnitPrice: params.UnitPrice,
		CalcType:  normalizeCalcType(params.CalcType),
		Remark:    normalizeRemark(params.Remark),
	}
	if item.CalcType == CalcTypeFixed {
		item.Unit = "月"
	}
	if err := item.Validate(); err != nil {
		return nil, err
	}
	return item, nil
}

func (i *MeterItem) Update(params UpdateParams) error {
	i.ID = params.ID
	i.AccountID = params.AccountID
	i.Code = strings.TrimSpace(params.Code)
	i.Unit = strings.TrimSpace(params.Unit)
	i.UnitPrice = params.UnitPrice
	i.CalcType = normalizeCalcType(params.CalcType)
	i.Remark = normalizeRemark(params.Remark)
	if i.CalcType == CalcTypeFixed {
		i.Unit = "月"
	}
	return i.Validate()
}

func (i *MeterItem) Validate() error {
	if strings.TrimSpace(i.AccountID) == "" {
		return ErrAccountRequired
	}
	if i.Code == "" {
		return ErrCodeRequired
	}
	if i.Unit == "" {
		return ErrUnitRequired
	}
	if i.CalcType == CalcTypeFixed {
		_, err := i.FixedAmount()
		return err
	}
	if i.UnitPrice < 0 {
		return ErrInvalidUnitPrice
	}
	switch i.CalcType {
	case CalcTypeDifference, CalcTypeDirect:
		return nil
	default:
		return ErrInvalidCalcType
	}
}

// FixedAmount 返回无需抄表的每月固定金额，单位为分。
func (i *MeterItem) FixedAmount() (int, error) {
	if i.CalcType != CalcTypeFixed {
		return 0, ErrInvalidCalcType
	}
	if math.IsNaN(i.UnitPrice) || math.IsInf(i.UnitPrice, 0) ||
		i.UnitPrice < 0 || i.UnitPrice > MaxFixedAmount || math.Trunc(i.UnitPrice) != i.UnitPrice {
		return 0, ErrInvalidFixedAmount
	}
	return int(i.UnitPrice), nil
}

func normalizeCalcType(calcType string) string {
	calcType = strings.TrimSpace(calcType)
	if calcType == "" {
		return CalcTypeDifference
	}
	return calcType
}

func normalizeRemark(remark *string) *string {
	if remark == nil {
		return nil
	}
	value := strings.TrimSpace(*remark)
	if value == "" {
		return nil
	}
	return &value
}
