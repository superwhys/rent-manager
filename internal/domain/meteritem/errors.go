package meteritem

import "github.com/superwhys/rent-manager/internal/xerr"

var (
	ErrAccountRequired    = xerr.New(204001, "账号不能为空")
	ErrCodeRequired       = xerr.New(204002, "抄表项编码不能为空")
	ErrUnitRequired       = xerr.New(204003, "抄表项计量单位不能为空")
	ErrInvalidUnitPrice   = xerr.New(204004, "抄表项单价不能小于 0")
	ErrInvalidCalcType    = xerr.New(204005, "抄表项计费类型不合法")
	ErrNotFound           = xerr.New(204006, "抄表项不存在")
	ErrCodeAlreadyExists  = xerr.New(204007, "抄表项编码已存在")
	ErrInvalidFixedAmount = xerr.New(204008, "固定金额必须为非负整数分，且不能超过最大安全金额")
	ErrInUse              = xerr.New(204009, "收费项仍被房源或房间使用，请先解除绑定")
	ErrSystemItem         = xerr.New(204010, "系统收费项不能删除")
)
