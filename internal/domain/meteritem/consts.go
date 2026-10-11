package meteritem

const (
	// CalcTypeDifference 表示按本次读数与上次读数差值计费。
	CalcTypeDifference = "DIFFERENCE"
	// CalcTypeDirect 表示直接录入费用或用量。
	CalcTypeDirect = "DIRECT"
	// CalcTypeFixed 表示每月自动收取固定金额，无需抄表。
	CalcTypeFixed = "FIXED"
	// MaxFixedAmount 是前后端都能精确表示的最大整数分金额。
	MaxFixedAmount = 1<<53 - 1
)
