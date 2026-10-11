-- 增加按月固定计费项及账单固定费用快照。
-- 停止服务和其他写入并备份后，在目标数据库执行；新库由 AutoMigrate 建表。
-- MySQL DDL 隐式提交，按顺序执行；中断后先检查列和枚举状态，不要直接重跑。
-- 若新版服务已通过 AutoMigrate 完成这些变更，不要再次执行本迁移。
-- 既有账单固定费用默认为 0，固定项快照保留 NULL，不从当前收费定义回填。
-- 新生成的账单没有固定计费项时，fixed_items 保存 JSON []。

ALTER TABLE meter_items
    MODIFY COLUMN calc_type ENUM('DIFFERENCE', 'DIRECT', 'FIXED') NOT NULL DEFAULT 'DIFFERENCE';

ALTER TABLE rent_bills
    ADD COLUMN fixed_fee BIGINT NOT NULL DEFAULT 0 AFTER meter_fee,
    ADD COLUMN fixed_items JSON NULL AFTER fixed_fee;
