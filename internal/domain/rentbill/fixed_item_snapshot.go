package rentbill

// FixedItemSnapshot 保存开单时的固定计费项和金额，不随收费定义变化。
type FixedItemSnapshot struct {
	MeterItemID int    `json:"meter_item_id"`
	Code        string `json:"code"`
	Amount      int    `json:"amount"`
}
