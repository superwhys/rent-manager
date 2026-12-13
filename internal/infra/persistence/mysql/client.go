package mysql

import (
	"errors"

	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/miebyte/goutils/mysqlutils"
	"gorm.io/gorm"
)

var ErrLegacyAccountSchema = errors.New("检测到旧版 accounts 表，请备份并确认历史账号迁移方案后再启动")

var ErrLegacyPermissionSchema = errors.New(
	"检测到旧权限表或权限 ID 绑定，请先备份并执行 migrations/20261010_builtin_permissions.sql",
)

// OpenMysqlClient initializes a GORM client from MySQL config.
func OpenMysqlClient(conf *mysqlutils.MysqlConfig) (*gorm.DB, error) {
	return conf.DialMysqlGormWithConfig(&gorm.Config{
		PrepareStmt:    true,
		TranslateError: true,
	})
}

// EnsureBuiltinPermissionSchema prevents AutoMigrate from changing legacy grants.
func EnsureBuiltinPermissionSchema(db *gorm.DB) error {
	if db.Migrator().HasTable("accounts") {
		return ErrLegacyAccountSchema
	}
	if db.Migrator().HasTable("permissions") ||
		(db.Migrator().HasTable("permission_group_permissions") && db.Migrator().HasColumn("permission_group_permissions", "permission_id")) {
		return ErrLegacyPermissionSchema
	}
	return nil
}

var ErrLegacyBillingSchema = errors.New("检测到旧版租务表或按房间月份唯一的索引，请保留旧库，切换至独立空库初始化新版租务系统")

// EnsureBillingSchema never drops existing charges or the indexes protecting them.
func EnsureBillingSchema(db *gorm.DB) error {
	m := db.Migrator()
	if (m.HasTable("tenants") && !m.HasColumn("tenants", "deposit_amount")) ||
		(m.HasTable("rent_bills") && (!m.HasColumn("rent_bills", "tenant_id") || m.HasIndex("rent_bills", "rentbill_room_id_period_month"))) ||
		(m.HasTable("meter_readings") && (!m.HasColumn("meter_readings", "point_key") || m.HasIndex("meter_readings", "meterreading_room_id_meter_item_id_period_month"))) {
		return ErrLegacyBillingSchema
	}
	return nil
}

func isConstraintError(err error) bool {
	if errors.Is(err, gorm.ErrDuplicatedKey) || errors.Is(err, gorm.ErrForeignKeyViolated) {
		return true
	}
	var mysqlErr *mysqldriver.MySQLError
	return errors.As(err, &mysqlErr) &&
		(mysqlErr.Number == 1062 || mysqlErr.Number == 1451 || mysqlErr.Number == 1452)
}
