-- Rent Manager 演示数据（当前业务模型 + authkit v1.9.0，MySQL 8.0+）。
-- V2 仅在独立空库先启动服务完成 AutoMigrate，再执行本文件。
-- 成功后运行 node testdata/seed_bill_snapshots.mjs 8080 补齐月度读数、账单与流水。
-- mysql --default-character-set=utf8mb4 -u <用户名> -p <数据库名> < testdata/seed_demo.sql
-- 需要目标库 INSERT/SELECT 和 CREATE ROUTINE/ALTER ROUTINE 权限。
-- 一次性导入；演示账号/邮箱/权限组已存在时会报错并停止，不覆盖已有数据。
-- 所有数据写入在同一事务内；本脚本不关闭外键、不清表、不修改已有账号。
-- 5 个演示账号的共同密码：RentDemo2026!（仅用于测试环境）。
-- 邮箱：owner / manager / reader / finance / other-owner @rent-demo.test。
-- owner 是业务楼栋所有者；如需全局权限组写操作，另将其 ID 加入
-- config 中 admin.SuperAdminAccountIDs（SQL 不会改变服务配置）。
-- 金额单位为分；unit_price 为分/计量单位；is_active=0 已租，1 空房。

SET NAMES utf8mb4;
SET time_zone = '+08:00';

DELIMITER $$

DROP PROCEDURE IF EXISTS seed_20261010_rent_manager_demo$$
CREATE PROCEDURE seed_20261010_rent_manager_demo()
BEGIN
    DECLARE conflict_count BIGINT DEFAULT 0;
    DECLARE seed_now DATETIME DEFAULT NOW();
    DECLARE auth_now DATETIME(6) DEFAULT UTC_TIMESTAMP(6);
    DECLARE month_start DATE;
    DECLARE owner_id VARCHAR(64);
    DECLARE other_owner_id VARCHAR(64);

    DECLARE EXIT HANDLER FOR SQLEXCEPTION
    BEGIN
        ROLLBACK;
        RESIGNAL;
    END;

    IF DATABASE() IS NULL THEN
        SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = '请先选择已完成当前版本迁移的测试数据库。';
    END IF;
    SET month_start = CAST(DATE_FORMAT(CURRENT_DATE(), '%Y-%m-01') AS DATE);

    DROP TEMPORARY TABLE IF EXISTS tmp_rent_demo_accounts;
    CREATE TEMPORARY TABLE tmp_rent_demo_accounts (
        seed_key INT PRIMARY KEY, account_id VARCHAR(64) COLLATE utf8mb4_bin,
        email VARCHAR(254), username VARCHAR(64), password_hash VARCHAR(255)
    );
    INSERT INTO tmp_rent_demo_accounts VALUES
        (1, SHA2('rent-manager-demo-v1:owner', 256), 'owner@rent-demo.test', '演示主账号',
         '$argon2id$v=19$m=19456,t=2,p=1$IVj5VXut+0Wey8shx7itLw$Ihm2LXckrm0/E30L1kOIMo9Fu2lHqg3y0L/zdgvSwxE'),
        (2, SHA2('rent-manager-demo-v1:manager', 256), 'manager@rent-demo.test', '演示管家',
         '$argon2id$v=19$m=19456,t=2,p=1$i8O3Ga1mzz6ayu/OLzqS9g$+fys5O+lbwHwHblcpCXolh6CSvCnSq7NO0Q4wwTn/oI'),
        (3, SHA2('rent-manager-demo-v1:reader', 256), 'reader@rent-demo.test', '演示抄表员',
         '$argon2id$v=19$m=19456,t=2,p=1$jGDQrU5trBoEV5PNyvVd8Q$xvLFOIt7nEOhjXE/wmKDaRjLCWZmH8wct64tAEIZjgw'),
        (4, SHA2('rent-manager-demo-v1:finance', 256), 'finance@rent-demo.test', '演示财务',
         '$argon2id$v=19$m=19456,t=2,p=1$V4R1Ak1iGiCulOYR8+4sDA$gzebj2gKglxABPltML8jagAW57n78XEaJ2cycoHXkio'),
        (5, SHA2('rent-manager-demo-v1:other-owner', 256), 'other-owner@rent-demo.test', '演示独立业主',
         '$argon2id$v=19$m=19456,t=2,p=1$Phrs0j52jugotgz88yRDEw$vUpmTlDcOWyji9VAGkbAbIf/nVSA3waRXniNnm845mk');

    SELECT account_id INTO owner_id FROM tmp_rent_demo_accounts WHERE seed_key = 1;
    SELECT account_id INTO other_owner_id FROM tmp_rent_demo_accounts WHERE seed_key = 5;
    SELECT COUNT(*) INTO conflict_count
    FROM auth_accounts a JOIN tmp_rent_demo_accounts d ON a.id = d.account_id;
    IF conflict_count > 0 THEN
        SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = '演示账号已存在，未写入数据；本脚本只导入一次。';
    END IF;
    SELECT COUNT(*) INTO conflict_count
    FROM auth_bindings b JOIN tmp_rent_demo_accounts d ON b.identifier = d.email;
    IF conflict_count > 0 THEN
        SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = '演示邮箱已有认证绑定，未写入数据，请使用其他测试库。';
    END IF;
    SELECT
        (SELECT COUNT(*) FROM units WHERE account_id IN (owner_id, other_owner_id)) +
        (SELECT COUNT(*) FROM roles WHERE account_id IN (owner_id, other_owner_id)) +
        (SELECT COUNT(*) FROM room_types WHERE account_id IN (owner_id, other_owner_id)) +
        (SELECT COUNT(*) FROM meter_items WHERE account_id IN (owner_id, other_owner_id)) +
        (SELECT COUNT(*) FROM permission_groups WHERE code LIKE 'rent_demo.%')
    INTO conflict_count;
    IF conflict_count > 0 THEN
        SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = '存在冲突的演示业务数据或权限组，未写入数据。';
    END IF;

    START TRANSACTION;

    -- 账号采用双绑定，密码登录可直接使用，账号响应可正常显示邮箱。
    INSERT INTO auth_accounts (id, username, created_at, updated_at)
    SELECT account_id, username, auth_now, auth_now FROM tmp_rent_demo_accounts;
    INSERT INTO auth_bindings (method, identifier, account_id, password_hash, created_at, updated_at)
    SELECT 'email', email, account_id, NULL, auth_now, auth_now FROM tmp_rent_demo_accounts;
    INSERT INTO auth_bindings (method, identifier, account_id, password_hash, created_at, updated_at)
    SELECT 'password', email, account_id, password_hash, auth_now, auth_now FROM tmp_rent_demo_accounts;

    -- 权限目录由后端固定定义；这里只列出演示权限组需要绑定的编码。
    DROP TEMPORARY TABLE IF EXISTS tmp_rent_demo_permissions;
    CREATE TEMPORARY TABLE tmp_rent_demo_permissions (
        code VARCHAR(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin PRIMARY KEY
    );
    INSERT INTO tmp_rent_demo_permissions VALUES
        ('unit.view'), ('unit.update'), ('room.view'), ('room.manage'),
        ('room_type.view'), ('meter_item.view'),
        ('meter_reading.view'), ('meter_reading.manage'), ('rent_bill.view'), ('rent_bill.manage'),
        ('tenant.view'), ('tenant.manage'), ('rent_bill.collect');

    INSERT INTO permission_groups (code, name, description, sort_order, is_active, created_at, updated_at) VALUES
        ('rent_demo.operations', '演示·楼栋运营', '所有当前楼栋业务权限，共享定义仍由业主管理', 100, 1, seed_now, seed_now),
        ('rent_demo.readings', '演示·抄表协作', '查看楼栋和房间，录入抄表，不可查看账单', 110, 1, seed_now, seed_now),
        ('rent_demo.finance', '演示·财务协作', '查看楼栋和房间，管理账单，不可修改房间或抄表', 120, 1, seed_now, seed_now),
        ('rent_demo.readonly', '演示·只读查看', '查看业务资料，不可修改', 130, 1, seed_now, seed_now);
    INSERT INTO permission_group_permissions (permission_group_id, permission_code)
    SELECT g.id, p.code FROM permission_groups g CROSS JOIN tmp_rent_demo_permissions p
    WHERE g.code = 'rent_demo.operations'
       OR (g.code = 'rent_demo.readings' AND p.code IN
           ('unit.view', 'room.view', 'room_type.view', 'meter_item.view', 'meter_reading.view', 'meter_reading.manage'))
       OR (g.code = 'rent_demo.finance' AND p.code IN
           ('unit.view', 'room.view', 'room_type.view', 'meter_item.view', 'rent_bill.view', 'rent_bill.manage'))
       OR (g.code = 'rent_demo.readonly' AND p.code IN
           ('unit.view', 'room.view', 'room_type.view', 'meter_item.view', 'meter_reading.view', 'rent_bill.view'));

    DROP TEMPORARY TABLE IF EXISTS tmp_rent_demo_roles;
    CREATE TEMPORARY TABLE tmp_rent_demo_roles (
        seed_key INT PRIMARY KEY, name VARCHAR(255), group_code VARCHAR(255), is_active BOOLEAN, role_id BIGINT
    );
    INSERT INTO tmp_rent_demo_roles VALUES
        (1, '演示·管家', 'rent_demo.operations', 1, NULL),
        (2, '演示·抄表员', 'rent_demo.readings', 1, NULL),
        (3, '演示·财务', 'rent_demo.finance', 1, NULL),
        (4, '演示·只读', 'rent_demo.readonly', 1, NULL),
        (5, '演示·仅入口', NULL, 1, NULL),
        (6, '演示·已停用', 'rent_demo.operations', 0, NULL);
    INSERT INTO roles (name, is_default_owner, is_active, account_id, created_at, updated_at)
    SELECT name, 0, is_active, owner_id, seed_now, seed_now FROM tmp_rent_demo_roles;
    UPDATE tmp_rent_demo_roles d JOIN roles r ON r.account_id = owner_id AND r.name = d.name SET d.role_id = r.id;
    INSERT INTO role_permission_groups (role_id, permission_group_id)
    SELECT r.role_id, g.id FROM tmp_rent_demo_roles r JOIN permission_groups g ON g.code = r.group_code;

    -- 两个所有者各自的共享定义；未绑定的燃气项目可用于测试下级选用完整目录。
    DROP TEMPORARY TABLE IF EXISTS tmp_rent_demo_room_types;
    CREATE TEMPORARY TABLE tmp_rent_demo_room_types (
        seed_key INT PRIMARY KEY, account_id VARCHAR(64) COLLATE utf8mb4_bin, name VARCHAR(12), room_type_id BIGINT
    );
    INSERT INTO tmp_rent_demo_room_types VALUES
        (1, owner_id, '演示单间', NULL), (2, owner_id, '演示一居', NULL), (3, owner_id, '演示两居', NULL),
        (4, other_owner_id, '演示单间', NULL), (5, other_owner_id, '演示一居', NULL);
    INSERT INTO room_types (name, account_id, created_at, updated_at)
    SELECT name, account_id, seed_now, seed_now FROM tmp_rent_demo_room_types;
    UPDATE tmp_rent_demo_room_types d JOIN room_types r ON r.account_id = d.account_id AND r.name = d.name
    SET d.room_type_id = r.id;

    DROP TEMPORARY TABLE IF EXISTS tmp_rent_demo_meter_items;
    CREATE TEMPORARY TABLE tmp_rent_demo_meter_items (
        seed_key INT PRIMARY KEY, account_id VARCHAR(64) COLLATE utf8mb4_bin, code VARCHAR(255),
        unit VARCHAR(255), unit_price DOUBLE, calc_type VARCHAR(16), meter_item_id BIGINT
    );
    INSERT INTO tmp_rent_demo_meter_items VALUES
        (1, owner_id, '演示水费', '吨', 450, 'DIFFERENCE', NULL),
        (2, owner_id, '演示电费', '度', 85, 'DIFFERENCE', NULL),
        (3, owner_id, '演示物业费', '月', 5000, 'FIXED', NULL),
        (4, owner_id, '演示燃气费', '立方米', 320, 'DIFFERENCE', NULL),
        (5, other_owner_id, '演示水费', '吨', 500, 'DIFFERENCE', NULL),
        (6, other_owner_id, '演示电费', '度', 80, 'DIFFERENCE', NULL),
        (7, other_owner_id, '演示物业费', '月', 3000, 'FIXED', NULL);
    INSERT INTO meter_items (code, unit, unit_price, is_system, calc_type, remark, account_id, created_at, updated_at)
    SELECT code, unit, unit_price, 0, calc_type, '演示数据：单价单位为分', account_id, seed_now, seed_now
    FROM tmp_rent_demo_meter_items;
    UPDATE tmp_rent_demo_meter_items d JOIN meter_items m ON m.account_id = d.account_id AND m.code = d.code
    SET d.meter_item_id = m.id;

    DROP TEMPORARY TABLE IF EXISTS tmp_rent_demo_units;
    CREATE TEMPORARY TABLE tmp_rent_demo_units (
        seed_key INT PRIMARY KEY, account_id VARCHAR(64) COLLATE utf8mb4_bin, name VARCHAR(255),
        address VARCHAR(255), base_price BIGINT, unit_id BIGINT
    );
    INSERT INTO tmp_rent_demo_units VALUES
        (1, owner_id, '演示·梧桐公寓', '南山区演示路 101 号', 200000, NULL),
        (2, owner_id, '演示·海棠公寓', '福田区演示路 202 号', 220000, NULL),
        (3, owner_id, '演示·银杏公寓', '宝安区演示路 303 号', 180000, NULL),
        (4, other_owner_id, '演示·独立业主公寓', '龙华区演示路 404 号', 160000, NULL);
    INSERT INTO units (name, address, city, province, json_extend, account_id, created_at, updated_at)
    SELECT name, address, '深圳市', '广东省', '{}', account_id, seed_now, seed_now
    FROM tmp_rent_demo_units;
    UPDATE tmp_rent_demo_units d JOIN units u ON u.account_id = d.account_id AND u.name = d.name SET d.unit_id = u.id;
    INSERT INTO unit_meter_items (unit_id, meter_item_id)
    SELECT u.unit_id, m.meter_item_id FROM tmp_rent_demo_units u
    JOIN tmp_rent_demo_meter_items m ON m.account_id = u.account_id WHERE m.seed_key <> 4;

    -- 每栋 6 间：101/102/201/202 已租，301/302 空房。租金在 1600~3200 元之间。
    DROP TEMPORARY TABLE IF EXISTS tmp_rent_demo_room_slots;
    CREATE TEMPORARY TABLE tmp_rent_demo_room_slots (
        slot_key INT PRIMARY KEY, room_no VARCHAR(255), floor INT, price_delta BIGINT, size INT, is_active BOOLEAN
    );
    INSERT INTO tmp_rent_demo_room_slots VALUES
        (1, '101', 1, 0, 22, 0), (2, '102', 1, 20000, 28, 0),
        (3, '201', 2, 80000, 42, 0), (4, '202', 2, 100000, 48, 0),
        (5, '301', 3, 10000, 25, 1), (6, '302', 3, 60000, 38, 1);
    INSERT INTO rooms (room_no, floor, price, size, is_active, room_type_id, unit_id, created_at, updated_at)
    SELECT s.room_no, s.floor, u.base_price + s.price_delta, s.size, s.is_active, t.room_type_id, u.unit_id, seed_now, seed_now
    FROM tmp_rent_demo_units u CROSS JOIN tmp_rent_demo_room_slots s
    JOIN tmp_rent_demo_room_types t ON t.seed_key = CASE
        WHEN u.seed_key = 4 THEN IF(s.slot_key IN (1, 2, 5), 4, 5)
        WHEN s.slot_key IN (1, 2, 5) THEN 1 WHEN s.slot_key IN (3, 6) THEN 2 ELSE 3 END;
    DROP TEMPORARY TABLE IF EXISTS tmp_rent_demo_rooms;
    CREATE TEMPORARY TABLE tmp_rent_demo_rooms AS
    SELECT (u.seed_key - 1) * 6 + s.slot_key AS seed_key, u.seed_key AS unit_key, s.slot_key,
           r.id AS room_id, r.unit_id, r.price, r.is_active
    FROM tmp_rent_demo_units u CROSS JOIN tmp_rent_demo_room_slots s
    JOIN rooms r ON r.unit_id = u.unit_id AND r.room_no = s.room_no;
    INSERT INTO room_meter_items (room_id, meter_item_id)
    SELECT r.room_id, m.meter_item_id FROM tmp_rent_demo_rooms r
    JOIN unit_meter_items m ON m.unit_id = r.unit_id;

    -- 按楼栋授予 owner 创建的角色；另一业主的楼栋未共享，用于验证账号隔离。
    DROP TEMPORARY TABLE IF EXISTS tmp_rent_demo_grants;
    CREATE TEMPORARY TABLE tmp_rent_demo_grants (unit_key INT, account_key INT, role_key INT, status VARCHAR(16));
    INSERT INTO tmp_rent_demo_grants VALUES
        (1, 2, 1, 'active'), (2, 2, 4, 'active'), (3, 2, 1, 'disabled'),
        (1, 3, 2, 'active'), (2, 3, 5, 'active'), (3, 3, 6, 'active'),
        (1, 4, 3, 'active'), (2, 4, 3, 'active');
    INSERT INTO unit_account_roles (unit_id, account_id, role_id, granted_by_account_id, status, created_at, updated_at)
    SELECT u.unit_id, a.account_id, r.role_id, owner_id, d.status, seed_now, seed_now
    FROM tmp_rent_demo_grants d JOIN tmp_rent_demo_units u ON u.seed_key = d.unit_key
    JOIN tmp_rent_demo_accounts a ON a.seed_key = d.account_key JOIN tmp_rent_demo_roles r ON r.seed_key = d.role_key;

    -- 按真实入住创建租约、冻结收费条款与表底。账单和收款由配套脚本通过 HTTP 写入。
    INSERT INTO tenants (room_id, name, phone, start_date, end_date, monthly_rent,
        deposit_amount, deposit_months, last_rent_date, remark, renewals, checkout_remark, created_at, updated_at)
    SELECT r.room_id, ELT(r.slot_key,'王女士','李先生','林女士','张先生'), '',
        DATE_FORMAT(DATE_SUB(month_start, INTERVAL 3 MONTH) +
            INTERVAL ELT(r.slot_key,0,LEAST(DAY(CURRENT_DATE())-1,26),6,20) DAY,'%Y-%m-%d'),
        DATE_FORMAT(IF(r.slot_key=1,CURRENT_DATE()+INTERVAL 16 DAY,month_start+INTERVAL 9 MONTH-INTERVAL 1 DAY),'%Y-%m-%d'),
        r.price, r.price * IF(r.slot_key=3,2,1), IF(r.slot_key=3,2,1), '', '演示租约', JSON_ARRAY(), '', seed_now, seed_now
    FROM tmp_rent_demo_rooms r WHERE r.is_active = 0;

    INSERT INTO tenant_terms (tenant_id,effective_from,monthly_rent,rent_payment_months,payment_from,
        items,actor_id,reason,created_at)
    SELECT t.id,t.start_date,t.monthly_rent,IF(r.slot_key IN (2,3),3,1),0,
        JSON_ARRAYAGG(JSON_OBJECT('id',m.id,'code',m.code,'unit',m.unit,'unit_price',m.unit_price,'calc_type',m.calc_type)),
        u.account_id,'入住',seed_now
    FROM tmp_rent_demo_rooms r JOIN tenants t ON t.room_id=r.room_id
    JOIN units u ON u.id=r.unit_id JOIN room_meter_items rm ON rm.room_id=t.room_id
    JOIN meter_items m ON m.id=rm.meter_item_id
    GROUP BY t.id,t.start_date,t.monthly_rent,r.slot_key,u.account_id;

    INSERT INTO meter_readings (room_id,tenant_id,meter_item_id,period_month,point_key,scheduled_date,kind,
        combined,shared_point_id,current_reading,reading_time,reader_id,source,created_at,updated_at)
    SELECT t.room_id,t.id,m.id,LEFT(t.start_date,7),CONCAT(t.id,'/',m.id,'/OPEN/',t.start_date),
        t.start_date,'OPEN',0,0,IF(m.unit='吨',100,500),CAST(t.start_date AS DATETIME),u.account_id,'MANUAL',seed_now,seed_now
    FROM tmp_rent_demo_rooms r JOIN tenants t ON t.room_id=r.room_id
    JOIN units u ON u.id=r.unit_id JOIN room_meter_items rm ON rm.room_id=t.room_id
    JOIN meter_items m ON m.id=rm.meter_item_id WHERE m.calc_type='DIFFERENCE';

    COMMIT;

    -- 导入结果与可登录账号；密码仅在文件说明中提供。
    SELECT username AS `账号`, email AS `登录邮箱`, account_id AS `账号ID` FROM tmp_rent_demo_accounts ORDER BY seed_key;
    SELECT u.name AS `楼栋`, u.account_id AS `所有者ID`, u.unit_id AS `楼栋ID`,
           COUNT(r.room_id) AS `房间数`, SUM(r.is_active = 0) AS `已租`, SUM(r.is_active = 1) AS `空房`
    FROM tmp_rent_demo_units u JOIN tmp_rent_demo_rooms r ON r.unit_id = u.unit_id GROUP BY u.seed_key, u.name, u.account_id, u.unit_id;
    DROP TEMPORARY TABLE tmp_rent_demo_grants, tmp_rent_demo_rooms,
        tmp_rent_demo_room_slots, tmp_rent_demo_units, tmp_rent_demo_meter_items, tmp_rent_demo_room_types,
        tmp_rent_demo_roles, tmp_rent_demo_permissions, tmp_rent_demo_accounts;
END$$

CALL seed_20261010_rent_manager_demo()$$
DROP PROCEDURE seed_20261010_rent_manager_demo$$

DELIMITER ;
