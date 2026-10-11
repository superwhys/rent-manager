# Rent Manager

租赁管理系统后端，基于 Go、Gin 和 GORM + Gen，使用 MySQL 存储业务数据、Redis 执行接口限流。当前提供邮箱注册与登录、房源与房间管理、月度抄表、租金账单、首页统计以及按房源授权的 RBAC 接口。

本文说明根目录的 Go 服务。`web/` 为 Vue 前端项目，构建产物通过 Go `embed` 嵌入二进制并由同一服务提供访问，前端开发说明见 [web/README.md](web/README.md)。

## 已实现功能

| 模块 | 当前能力 |
| --- | --- |
| 认证 | 邮箱验证码注册并设置密码，使用密码或验证码登录，查询与撤销会话 |
| 账号 | 通过会话获取 authkit 账号，修改当前账号名称 |
| 房源单元（Unit） | 创建、查询、更新、删除楼栋/单元，区分自有与被授权房源，配置默认抄表项和抄表日 |
| 房间 | 单元下创建与查询房间，维护房间信息、租金和出租状态 |
| 房型 | 当前账号下的房型增删改查 |
| 抄表项 | 创建、查询和更新抄表项，配置单价、差值计费或直接计费 |
| 月度抄表 | 录入房间月度读数，计算费用，查询房间状态与单元汇总 |
| 租金账单 | 按房间或单元生成月账单，查询账单，标记收款或取消 |
| 首页 | 汇总收入、空房和抄表/收款待办 |
| RBAC | 展示固定权限目录，管理账号私有角色与全局权限组，为指定房源向其他账号授予角色 |

当前实现的边界见文末“当前限制”，前端展示的功能不一定都有后端接口。

## 技术栈

| 技术 | 版本/用途 |
| --- | --- |
| Go | `go.mod` 声明 `1.27.1` |
| Gin | `v1.12.0`，HTTP 路由与中间件 |
| GORM / Gen | `v1.31.2` / `v0.3.29`，独立持久化模型、类型安全查询与数据库迁移 |
| goutils | `v1.3.1`，配置解析、服务启动、请求处理、日志和基础设施配置 |
| MySQL | 业务数据持久化 |
| Redis | 接口限流，使用 `go-redis/v9` 与 `ulule/limiter/v3` |
| authkit | `github.com/miebyte/authkit v1.9.0`，账号、邮箱验证码/密码认证与可撤销的会话令牌 |
| Swagger | `swag v1.16.6` 生成接口文档 |

## 本地启动

### 1. 准备环境

需要 Go 1.27.1 或兼容的更高版本，以及可连接的 MySQL、Redis。构建前端需要 Node.js 20.19+（20.x）或 >= 22.12.0，以及 pnpm 9.15.4。邮箱注册和验证码登录还需要可用的 SMTP 发件服务；不配置 SMTP 时仍可使用已有密码账号登录。

在 MySQL 中先创建数据库，例如：

```sql
CREATE DATABASE rent_manager
  CHARACTER SET utf8mb4
  COLLATE utf8mb4_unicode_ci;
```

服务启动时先检查权限表结构，再迁移 authkit 的认证表，通过 GORM AutoMigrate 创建或更新业务表；数据库账号需要相应权限。启动过程不负责创建数据库，也不自动初始化权限组或角色。权限目录由后端代码固定提供，无需数据库初始化。

通用账号键值配置功能已移除，`/api/settings` 接口不再提供。已有数据库的 `account_settings` 表和数据保留，新数据库不再创建该表。

新部署可使用空数据库。对于旧数据库，启动检查一旦发现原 `accounts` 表就会停止，避免把整型账号引用自动转换成无效的 authkit 身份。[账号迁移 SQL](migrations/20261009_authkit_accounts.sql) 仅适用于旧账号及相关业务表均为空的情况，会拒绝非空数据；请先检查脚本再按需手动执行。需要保留历史数据时，必须另行制定数据迁移方案，本项目不建立账号映射。

已有 `permissions` 表或 `permission_group_permissions.permission_id` 列的数据库会在 AutoMigrate 前被拒绝。停止服务和其他写入、备份后，手动执行 [固定权限迁移 SQL](migrations/20261010_builtin_permissions.sql)，然后启动新版服务；空的新数据库无需执行。脚本按旧权限真实 ID 转换为 `permission_code`，保留权限组、角色及楼栋授权，只迁移启用且未删除的权限绑定。未知编码、孤立绑定或异常外键会在修改业务表前拒绝，需要人工确认；MySQL DDL 隐式提交，迁移中断不能靠事务回滚，需从备份恢复后处理，不要加 `--force`。

### 2. 配置服务

在项目根目录创建 `config.local`，内容为 JSON。该文件名匹配现有 `.gitignore` 中的 `*.local`，适合保存本地配置。可复制 [config.example.json](config.example.json)，替换 SMTP 配置和数据库账号后使用：

```json
{
  "auth": {
    "smtp": {
      "host": "smtp.example.com",
      "port": 465,
      "username": "noreply@example.com",
      "password": "your-smtp-password",
      "from": "noreply@example.com",
      "from_name": "栖居",
      "timeout": "15s"
    },
    "session_ttl": "720h"
  },
  "admin": {
    "SuperAdminAccountIDs": []
  },
  "mysql": {
    "instance": "127.0.0.1:3306",
    "database": "rent_manager",
    "username": "rent_manager",
    "password": "your-mysql-password",
    "charset": "utf8mb4",
    "pool_size": 10
  },
  "redis": {
    "server": "127.0.0.1:6379",
    "db": 0,
    "username": "",
    "password": "",
    "poolsize": 20
  }
}
```

配置由 `github.com/miebyte/goutils/flags` 解析，通过 `--configFile`（或 `-f`）指定文件。不指定时，依次查找当前目录、`./configs`、用户主目录下的 `config.json`。

| 配置 | 说明 |
| --- | --- |
| `auth.smtp` | 完全不配置时禁用发码；启用时配置 `host`、`port`、`from`，SMTP 认证的 `username` / `password` 成对配置 |
| `auth.smtp.timeout` | SMTP 操作超时；465 使用 TLS，其他端口要求 STARTTLS，验证服务端证书 |
| `auth.session_ttl` | 会话有效时长，支持 `720h` 等字符串；零值默认 30 天，不允许负值 |
| `admin.SuperAdminAccountIDs` | 允许写入全局权限组及其权限绑定的 authkit 账号 ID 字符串列表，ID 为 64 位小写十六进制；空列表表示无人拥有该管理权限，固定权限目录只读 |
| `mysql.instance` | MySQL 的 `host:port`；`pool_size` 控制连接池大小 |
| `redis.server` | Redis 的 `host:port`；`poolsize` 为连接池大小 |

### 3. 启动与检查

在项目根目录执行：

```bash
go mod download
make build-web
go run . --configFile ./config.local
```

也可以先构建二进制：

```bash
make build
./rent-manager-server --configFile ./config.local
```

`make build-web` 安装锁定版本的前端依赖并构建 `web/dist`；`make build` 先执行该步骤，再将静态资源嵌入 `rent-manager-server`。首次运行 `go run`、`go test` 或 `go build` 前，需要先执行 `make build-web`；前端修改后也需重新构建静态资源和 Go 二进制。

部署时只需分发二进制和原有服务配置，并准备可连接的 MySQL、Redis（邮箱功能还需要 SMTP），无需单独分发 `web/dist` 或安装 Node.js。首页由 `/` 提供，直接访问或刷新 `/login`、`/dashboard` 等前端路由会回退到 `index.html`；`/api`、Swagger 和健康检查仍由原有服务路由处理。

当前监听地址在 `main.go` 中固定为 `0.0.0.0:8080`。

| 地址 | 用途 |
| --- | --- |
| [前端工作台](http://localhost:8080/) | 嵌入二进制的 Vue 前端 |
| `http://localhost:8080/api` | 业务接口前缀 |
| [Swagger UI](http://localhost:8080/swagger/index.html) | 查看接口与请求字段 |
| `http://localhost:8080/swagger/doc.json` | Swagger JSON |
| `http://localhost:8080/health_check` | 服务进程健康检查，成功返回 `ok` |

```bash
curl http://localhost:8080/health_check
```

健康检查由 `cores` 提供，返回进程响应状态，不检查 MySQL、Redis 或 SMTP 服务的可用性。当前 `main.go` 使用 `SwaggerRouter(false)`，始终启用 Swagger。

## 演示数据

需要体验完整业务及楼栋授权流程时，可在测试数据库执行 [testdata/seed_demo.sql](testdata/seed_demo.sql)。脚本生成 5 个可登录账号、4 栋楼、24 间房及最近三个月的抄表和账单，包含管家、抄表员、财务、只读和撤权场景；执行方式、账号密码及数据范围见 [演示数据说明](testdata/README.md)。

## 接口调用

### 登录与会话

注册前发送验证码，`data` 返回重发等待秒数和有效期秒数（默认 60 / 600）。验证码只通过邮件投递，不在 API 响应中返回：

```bash
curl -X POST http://localhost:8080/api/auth/email/code \
  -H 'Content-Type: application/json' \
  -d '{"email":"tenant@example.com"}'
```

用邮箱收到的验证码注册并设置 8–128 字符的密码，成功后自动登录：

```bash
curl -X POST http://localhost:8080/api/auth/register \
  -H 'Content-Type: application/json' \
  -d '{"email":"tenant@example.com","code":"123456","password":"your-password"}'
```

已有账号可选择密码登录：

```bash
curl -X POST http://localhost:8080/api/auth/password-login \
  -H 'Content-Type: application/json' \
  -d '{"email":"tenant@example.com","password":"your-password"}'
```

或先请求新验证码，再通过验证码登录：

```bash
curl -X POST http://localhost:8080/api/auth/email-login \
  -H 'Content-Type: application/json' \
  -d '{"email":"tenant@example.com","code":"123456"}'
```

两种登录方式只认证已有账号，不自动注册。注册会在同一个事务内验证邮箱、创建两种凭证并签发有效会话；再次注册已有邮箱不会更改原密码。密码保持原值，不裁剪空格；邮箱由 authkit 规范化。

成功响应示例：

```json
{
  "code": 0,
  "data": {
    "account": {
      "ID": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
      "Username": "",
      "Email": "tenant@example.com"
    },
    "access_token": "...",
    "expires_at": "2026-11-08T00:00:00Z",
    "created": true
  },
  "message": "success"
}
```

`account` 直接返回 authkit 的账号对象，字段名为 `ID`、`Username`、`Email`；`created` 表示本次登录是否创建了账号。`access_token` 是 authkit 签发的会话令牌，客户端应原样保存并以 `Authorization: Bearer <access_token>` 传入。会话过期后重新登录。

查询当前会话，响应 `data` 包含 `account` 和 `expires_at`：

```bash
curl http://localhost:8080/api/auth/session \
  -H 'Authorization: Bearer your-access-token'
```

退出登录并撤销当前会话：

```bash
curl -X DELETE http://localhost:8080/api/auth/session \
  -H 'Authorization: Bearer your-access-token'
```

旧的 `/auth/refresh-token` 和 `/accout/self` 接口已移除。账号由 authkit 统一管理，本项目不保留独立账号模型或账号映射。

### 接口概览

下表路径均以 `/api` 为前缀。发码、注册、密码登录和验证码登录接口公开，其余接口均校验 authkit 会话令牌。`:id` 等表示路径参数，详细请求和响应字段见 Swagger 及 `internal/app/<业务>/dto.go`。

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| POST | `/auth/email/code` | 发送邮箱验证码 |
| POST | `/auth/register` | 验证邮箱、设置密码并注册 |
| POST | `/auth/password-login` | 邮箱密码登录 |
| POST | `/auth/email-login` | 邮箱验证码登录 |
| GET / DELETE | `/auth/session` | 查询当前账号与会话有效期、撤销当前会话 |
| GET | `/home` | 首页聚合数据 |
| GET / POST | `/units` | 单元列表、创建单元 |
| GET / PUT / DELETE | `/units/:unit_id` | 单元详情、更新、删除 |
| GET / POST | `/units/:unit_id/rooms` | 单元房间列表、创建房间 |
| GET / PUT / DELETE | `/rooms/:room_id` | 房间详情、更新、删除 |
| GET / POST | `/room-types` | 房型列表、创建房型 |
| GET / PUT / DELETE | `/room-types/:room_type_id` | 房型详情、更新、删除 |
| GET / POST | `/meter-items` | 抄表项列表、创建抄表项 |
| GET / PUT | `/meter-items/:meter_item_id` | 抄表项详情、更新 |
| GET / PUT | `/rooms/:room_id/meter-readings` | 查询、保存房间月度抄表 |
| GET | `/units/:unit_id/meter-readings` | 单元月度抄表汇总 |
| GET | `/rooms/:room_id/rent-bills`、`/units/:unit_id/rent-bills` | 房间、单元账单列表 |
| POST | `/rooms/:room_id/rent-bills/generate`、`/units/:unit_id/rent-bills/generate` | 生成月账单 |
| GET | `/rent-bills/:rent_bill_id` | 账单详情 |
| POST | `/rent-bills/:rent_bill_id/paid`、`/rent-bills/:rent_bill_id/cancel` | 标记收款、取消账单 |
| GET | `/roles` | 当前账号角色列表 |
| POST | `/roles/batch` | 批量创建角色 |
| GET / PUT / DELETE | `/roles/:role_id` | 角色详情、更新、删除 |
| POST / DELETE | `/roles/:role_id/permission-groups` | 绑定、移除角色权限组 |
| GET | `/admin/permissions`、`/admin/permission-groups` | 固定权限目录、全局权限组列表 |
| POST | `/admin/permission-groups/batch` | 批量创建全局权限组 |
| POST / DELETE | `/admin/permission-groups/:permission_group_id/permissions` | 绑定、移除权限组中的权限 |
| GET | `/units/:unit_id/grants` | 单元授权列表 |
| POST / DELETE | `/units/:unit_id/accounts/:account_id/roles` | 授予、撤销目标账号的单元角色 |

### 业务约定

- 月度抄表和账单使用 `period_month`，格式为 `YYYY-MM`。
- 单元月度抄表默认仅显示当前已出租房间；设置 `include_vacant_records=true` 可同时查看所有空房，包括所选月份尚未录入的空房。空房不计入待录入数量。列表、已录入数量、用量及费用汇总随房间范围同步变化。出租状态使用房间当前状态；系统暂无历史租期，不能还原所选月份的出租情况。
- 楼栋的 `meter_reading_day` 是每月当月抄表的计划日，可提前录入。首页每月检查当月抄表：计划日前显示待抄表，计划日当天提醒当日完成，之后未完成则提示逾期；短月的 29–31 日按月末处理。抄表日不控制账单月份。
- 首页优先显示当月抄表提醒，再按月份保留历史未完成事项，最多展示 10 条。当前已出租房间的历史月份已有抄表记录且尚未出账时，缺漏继续提示逾期；已有完整读数的历史月份继续提示待生成账单，不会推测全无记录的历史月份是否出租。待生成账单按对应月份的抄表记录判断，由用户手动生成。待收租按实际 `UNPAID` 账单逐月展示，包含当前已空置房间的旧欠费。
- 房间 `price`、账单 `base_rent`/`meter_fee`/`total_amount` 和抄表 `fee`/`total_fee` 以整数“分”表示；`unit_price` 单位为“分/计量单位”。首页收入相关字段则按元格式化展示。
- 抄表项支持 `DIFFERENCE`（本次与上次读数差值）和 `DIRECT`（本次输入值）计费，费用为用量乘单价后四舍五入到分。
- 差值型抄表首次录入需要基准读数，后续可取此前最新读数；不能录入下降读数或未绑定到房间的抄表项。
- 月账单由基础租金和抄表费用组成，缺失所需抄表记录时不能生成；单元批量生成只处理已出租房间。生成时保存全部抄表项定义、单价、读数、用量、费用及录入信息的快照，之后修改原记录、调整单价或解绑抄表项不会改变已保存的明细。
- 账单状态为 `UNPAID`、`PAID`、`CANCELLED`。重新生成可同时更新未付款账单的金额和抄表快照，已付款或已取消的账单会跳过；登记收款和取消保留原快照。
- 账单详情通过 `rent_bill.view` 返回冻结的 `meter_readings`，不额外要求 `meter_reading.view`。历史无快照账单返回 `null`，生成时未配置抄表项返回 `[]`；历史数据不回填，未付款账单可重新生成以保存当前抄表快照。

### 响应与限流

接口统一返回 `code`、`data`、`message`：`code == 0` 表示成功，失败时 `data` 通常为 `null`，`message` 提供错误说明。

多数业务错误仍返回 HTTP 200，客户端需要同时检查业务 `code`。认证失败通常返回 HTTP 401；触发限流返回 HTTP 429，限流存储异常返回 HTTP 500。

`/api` 接口使用 Redis 限流，当前每个“Authorization 请求头 + 请求路径 + 客户端 IP”组合在 10 秒内允许 10 次请求，包括公开认证接口。

默认不信任转发头，客户端 IP 来自直接连接，防止伪造 `X-Forwarded-For` 绕过发码或密码限流。部署在反向代理后时，需要在 `api.SetupRouter` 中显式设置可信代理地址或网段，不要恢复信任全部来源。authkit 另外限制验证码重发间隔、错误尝试次数，以及邮箱/密码账号和 IP 的请求频率。

## 权限与数据归属

资源以 authkit 账号为归属边界。所有 `account_id`、`granted_by_account_id` 和可空的 `reader_id` 都直接使用 authkit 账号 ID（64 位小写十六进制字符串），单元、角色、房间等业务资源 ID 仍为整数。单元、角色、房型和抄表项归属账号，房间归属单元，抄表记录和账单归属房间。

- 账号可以管理自己拥有的资源；删除单元及管理单元授权仅限所有者。
- 访问他人单元的业务数据时，服务检查该单元下的授权角色和权限代码。
- 角色属于创建它的账号，可以绑定全局权限组；权限组通过 `permission_code` 关联后端固定权限目录，不再保存权限目录表。
- 普通登录账号可以查询固定权限与全局权限组；权限组及其权限绑定的写入要求账号 ID 位于 `admin.SuperAdminAccountIDs` 中。页面和 API 均不支持新增权限。
- 楼栋列表无 `unit.view` 时仅返回 `id/name/access_type/is_owner` 作为入口；房间统计和租金字段还分别要求 `room.view`、`rent_bill.view`。首页同样按各楼栋的房间、账单查看权限汇总数据。
- 角色查询返回 `permission_group_ids`，权限组查询返回 `permission_codes`；权限组绑定、移除接口也传入 `permission_codes`，只接受固定目录中的编码。未绑定时返回空数组。批量授予角色在同一事务内完成，失败时全部回滚。
- 房型和收费项目的 GET 列表、详情支持 `?unit_id=楼栋ID`，分别校验该楼栋的 `room_type.view`、`meter_item.view` 后读取所有者的共享目录，供授权楼栋选用；不传时仍读取当前账号自己的目录。
- 共享房型和收费项目定义仍仅由所有者维护，下级用 `room.manage`、`unit.update` 在授权楼栋选用已有定义。`room_type.manage`、`meter_item.manage` 保留兼容，但不授予跨楼栋共享定义的写权限。

授权关系为：

```text
被授权账号 → UnitAccountRole → 房源所有者的 Role → PermissionGroup → 固定权限编码
```

授予单元角色前，应用服务通过 authkit 的账号仓储校验目标账号是否存在。共享房源时，超级管理员创建权限组并选择固定权限，所有者创建角色并绑定权限组，再将该角色授予目标账号在指定单元使用。固定的 10 个权限及其中文说明统一在 [internal/domain/rbac/permissions.go](internal/domain/rbac/permissions.go) 维护，例如 `unit.view`、`room.manage`、`meter_reading.manage`、`rent_bill.manage`。业务服务按这些代码校验权限；新增功能权限时必须同时更新后端目录和业务校验。

## 项目结构

```text
.
├── main.go                         # 配置解析、依赖组装、迁移与服务启动
├── config/                         # 邮箱发件、会话与管理员配置
├── api/
│   ├── api.go                      # 路由与 Swagger 入口
│   ├── routers/                    # HTTP Handler 与 Swagger 注解
│   ├── middlewares/                # authkit 会话校验、Redis 限流
│   ├── response/                   # 统一响应与错误处理
│   └── docs/                       # 生成的 Swagger 文档
├── internal/
│   ├── app/                        # 按业务拆分的用例服务、DTO 与测试
│   ├── domain/                     # 领域模型、业务规则与仓储接口
│   ├── infra/
│   │   ├── persistence/
│   │   │   ├── mysql/              # GORM + Gen 仓储实现，query/ 保存生成查询
│   │   │   └── models/             # 业务持久化模型与 AllModels 迁移清单
│   │   ├── cache/                  # 缓存辅助代码
│   │   └── ratelimit/              # Redis 限流器
│   └── xerr/                       # 业务错误与错误码
├── cmd/generate/                   # 从业务模型生成 Gen Query
├── Makefile                        # 前后端构建、Gen 与 Swagger 生成入口
└── web/                            # Vue 前端与静态资源 embed 包
```

认证 Handler 调用 `internal/app/auth`，其中注册流程通过 authkit 身份事务编排；业务 HTTP Handler 调用应用服务，应用服务编排领域规则与仓储，MySQL 仓储负责业务持久化。`main.go` 组装这些依赖。

## 开发与验证

在根目录运行：

```bash
# 首次检出或前端修改后，准备 Go embed 所需的静态资源
make build-web

# 运行全部测试并编译各包
go test ./...

# 运行应用层、领域层测试
go test ./internal/app/... ./internal/domain/...

# 编译全部包
go build ./...
```

修改 Go 文件后执行 `gofmt -w <files>`。领域与应用测试使用内存仓储替身；仓储测试默认使用纯 Go SQLite，覆盖账号隔离、软删除、关联和事务。MySQL 仓储测试可使用临时数据库验证实际数据库行为；Redis 和真实 SMTP 投递仍需单独集成验证。

修改 `internal/infra/persistence/models/` 后重新生成 Query（无需连接数据库）：

```bash
go generate ./cmd/generate
```

修改 HTTP 接口或 Swagger 注解后生成文档。先安装当前版本的 `swag`，并确保 Go 的二进制安装目录在 `PATH` 中：

```bash
go install github.com/swaggo/swag/cmd/swag@v1.16.6
go generate ./api
```

`make generate` 会依次生成 Gen Query 和 Swagger。生成结果位于 `internal/infra/persistence/mysql/query/` 和 `api/docs/`，不要手工编辑生成文件。业务模型的账号引用使用 `varchar(64)` 和二进制排序规则，抄表人的 `reader_id` 可空；不再关联本项目原 `accounts` 表。authkit 的表由 `authmysql.Models()` 提供，业务表由 `models.AllModels()` 提供。旧整型账号及其业务引用不能通过简单修改列类型变为 authkit 身份；已有数据库需要另行处理历史数据，删除表等破坏性改动需单独提供版本化 SQL。

账单快照存储在 `rent_bills.meter_readings` 可空 JSON 列。已有数据库可在停止写入并备份后执行 [账单抄表快照迁移](migrations/20261010_rent_bill_meter_reading_snapshots.sql)，只增加列，不回填历史账单；新数据库和已由新版 AutoMigrate 增加该列的数据库无需执行。

仓储的 MySQL 集成测试可显式提供 DSN。测试账号需要创建和删除数据库的权限，每个测试会创建独立临时库并在结束时删除，不修改 DSN 中的现有数据库：

```bash
RENT_MANAGER_TEST_MYSQL_DSN='root@tcp(127.0.0.1:3306)/?parseTime=true' go test ./internal/infra/persistence/mysql
```

## 当前限制

- 单元列表的 `monthly_rent_amount` 目前来自占位计算，单元详情的预估月收入、房间数和在租数仍有待补充。首页收入按账单月份汇总已收款账单，`monthly_growth` 表示金额差。
- 当前抄表接口为手工录入；存在导入和自动来源枚举，但尚无对应导入或自动抄表接口。
- 账单收款接口用于标记状态，尚未接入在线支付。当前没有独立的租客、合同管理接口。
- `SuperAdmin` 和 `SYSTEM_ALLOW_ALL` 是已有常量；当前全局管理权限以配置中的账号 ID 为准，资源权限按具体代码检查。
