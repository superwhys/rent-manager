# Rent Manager

租序是给房东和受托管理人使用的租赁工作台。Go 服务提供 API 并内嵌 [Vue 前端](web/README.md)，使用 MySQL 存储数据，使用 Redis 限流。

## 房东怎么用

**V2 试用请新建独立空库，沿用原来的服务配置副本并更换数据库名。** 已有的按房间和自然月出账的库保留给原版。新旧前端和接口须成套使用。先阅读[演示和验证步骤](testdata/README.md)。

1. 在「收费项」设置水费、电费或固定月费，创建房源和房间。房源默认项目只在新建房间时复制。已登记租约独立保存当时的价格、项目和费率。
2. 在空房登记入住。姓名、电话选填。填写起止日、月租、押几付几和差值表起读数。核对首期费用，收齐后选「确认入住并收款」，未收齐则选「暂未收款」。两种方式都会自动生成首单，押金单独记账。缺表底保留待办，首单不收水电。
3. 在「经营概览」看今日应办、应出未出和全部待收。每户按起租日对月抄表。保存后可直接预览本户账单或继续抄下一户。当天也要交房租时，把上期水电与下一组预收房租合在一张单上。
4. 在「租金账单」核对、开单、导出 PNG。点击本单「收款」，核对默认金额或修改为本次实收金额。系统自动分配并计算待收，收齐即结清。调整费用、重新生成、更正收款或登记退款在账单详情的「更多操作」办理。
5. 在「租客管理」查看首单、补收押金、编辑资料、续租或单独调价。只收到部分入住款时，从首单和租客详情分别登记实际收到的租金与押金。退租核对最后计租日、交接读数、押金与实收实退。资料不全可先交房，填原因与跟进日，再从「退租未结」继续。旧租客的欠款留在原租约。
6. 「经营报表」按房源和截止月份查看收缴进度。选择月份查看经营实收、退款、净到账及授权范围内的押金收退，可导出收缴汇总 CSV。
7. 要委托他人管理，受托人从「账号设置」复制账号 ID。房东在「角色与授权」新建角色，按房源分配和撤销。同一房源多个角色的有效权限取并集。

### 押一付三示例

1 月 15 日入住，月租 2,000 元，押一付三，无固定费。1 月 15 日到 2 月 14 日为第一个租金月。

| 日期 | 房租 | 水电 | 押金 | 合计 |
| --- | ---: | ---: | ---: | ---: |
| 1 月 15 日 | 6,000 元，覆盖至 4 月 14 日 | 只记表底 | 2,000 元 | 8,000 元 |
| 2 月 15 日 | — | 60 元 | — | 60 元 |
| 3 月 15 日 | — | 40 元 | — | 40 元 |
| 4 月 15 日 | 6,000 元，覆盖至 7 月 14 日 | 80 元 | — | 6,080 元 |

4 月只收到 2,080 元时，默认先结水电 80 元，再结一个月房租 2,000 元，原单待收 4,000 元。后续按月出水电，欠款可单独追收。固定月费每个租金月开始时只预收一份。

## 试用和回退

- 用新库验证，切勿拿旧测试库试跑结构升级。启动前会检查旧租约列和房间月份唯一索引，发现旧结构时中止。不会自动推断历史租约、补账或删除旧索引。`migrations/` 的原版增量 SQL 无法完成 V2 租务迁移。
- V2 首次启动通过 AutoMigrate 建表，并准备 `rent.builtin.` 前缀的只读权限组。已有租约、读数或账单的房间不能删除或跨房源移动。已有房间的房源不能删除。
- 先用演示库验证一个完整的预收周期、期间水电和退租。替换版本前保留原二进制、服务配置、数据库及备份。试用失败时停止新服务，切回原版及原库。若已登记真实交易，应先停止写入并核对新增流水，避免丢失记录。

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

需要 Go 1.27.1 或兼容的更高版本，以及可连接的 MySQL、Redis。构建前端需要 Node.js 20.19+（20.x）或 >= 22.12.0，以及 pnpm 9.15.4。邮箱注册、重设密码和验证码登录还需要可用的 SMTP 发件服务；不配置 SMTP 时仍可使用已有密码账号登录。

在 MySQL 中先创建数据库，例如：

```sql
CREATE DATABASE rent_manager_v2
  CHARACTER SET utf8mb4
  COLLATE utf8mb4_unicode_ci;
```

服务会在 AutoMigrate 之前检查租务、账号和权限结构。数据库账号需要建表、创建索引和读写权限。

通用账号键值配置功能已移除，`/api/settings` 接口不再提供。已有数据库的 `account_settings` 表和数据保留，新数据库不再创建该表。

旧版账号表 `accounts`、旧权限表 `permissions` 和旧的数字权限绑定也会阻止启动。空白 V2 库不需要执行历史 SQL。保留旧账号、旧授权或业务数据需要单独制定迁移与核对计划。

### 2. 配置服务

在项目根目录创建 `config.local`，内容为 JSON。该文件名匹配现有 `.gitignore` 中的 `*.local`，适合保存本地配置。可复制 [config.example.json](config.example.json)，指定新建的 `rent_manager_v2` 并替换 SMTP 配置和数据库账号后使用：

```json
{
  "auth": {
    "smtp": {
      "host": "smtp.example.com",
      "port": 465,
      "username": "noreply@example.com",
      "password": "your-smtp-password",
      "from": "noreply@example.com",
      "from_name": "租序",
      "timeout": "15s"
    },
    "session_ttl": "720h"
  },
  "admin": {
    "super_admin_account_ids": []
  },
  "mysql": {
    "instance": "127.0.0.1:3306",
    "database": "rent_manager_v2",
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
| `admin.super_admin_account_ids` | 允许写入全局权限组及其权限绑定的 authkit 账号 ID 字符串列表，ID 为 64 位小写十六进制；空列表表示无人拥有该管理权限，固定权限目录只读 |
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

新库启动后，按[演示数据说明](testdata/README.md)先导入 `testdata/seed_demo.sql`，再执行 `node testdata/seed_bill_snapshots.mjs 8080`。第一步生成 5 个账号、4 栋楼、24 间房、16 份在住租约和表底。第二步调用真实 API 生成月度读数、账单和流水。仅在独立测试环境使用公开演示账号。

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

下表路径均以 `/api` 为前缀。发码、注册、重设密码、密码登录和验证码登录接口公开，其余接口均校验 authkit 会话令牌。`:id` 等表示路径参数，详细请求和响应字段见 Swagger 及 `internal/app/<业务>/dto.go`。

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| POST | `/auth/email/code` | 发送邮箱验证码 |
| POST | `/auth/register` | 验证邮箱、设置密码并注册 |
| POST | `/auth/password-reset` | 使用已有账号的邮箱、验证码和新密码重设密码，撤销旧会话并重新登录 |
| PATCH | `/auth/account` | 更新当前账号的显示名称 |
| POST | `/auth/password-login` | 邮箱密码登录 |
| POST | `/auth/email-login` | 邮箱验证码登录 |
| GET / DELETE | `/auth/session` | 查询当前账号与会话有效期、撤销当前会话 |
| GET | `/home` | 首页汇总、收入趋势、临期租约和可定位到房源及月份的待办 |
| GET | `/home/tasks` | 待办明细，支持房源、任务、费用类型、日期范围和分页 |
| GET | `/home/report` | 截至 `period_month` 的 12 个月报表，可通过 `unit_id` 限定房源 |
| GET / POST | `/units` | 单元列表、创建单元 |
| GET / PUT / DELETE | `/units/:unit_id` | 单元详情、更新、删除 |
| GET / POST | `/units/:unit_id/rooms` | 按房号、房型、出租状态筛选房间或创建房间 |
| GET / PUT / DELETE | `/rooms/:room_id` | 房间详情、更新、删除 |
| GET / POST | `/units/:unit_id/tenants` | 读取本房源的在住和已退租档案、登记入住 |
| GET / PUT | `/units/:unit_id/tenants/:tenant_id` | 查看租约，更新姓名、电话和备注 |
| POST | `/units/:unit_id/tenants/preview` | 试算入住、续约或调价，返回费用日程和预览摘要 |
| POST | `/units/:unit_id/tenants/:tenant_id/renew`、`/terms` | 延长租期，或单独调整价格、付款周期与收费项 |
| GET | `/units/:unit_id/tenants/:tenant_id/account` | 本租约账单、余额、流水、待核对差额和授权可见的押金 |
| POST | `/units/:unit_id/tenants/:tenant_id/checkout/preview`、`/checkout` | 试算退租与确认交房，支持继续处理已归档租约 |
| GET / POST | `/room-types` | 房型列表、创建房型 |
| GET / PUT / DELETE | `/room-types/:room_type_id` | 房型详情、更新、删除 |
| GET / POST | `/meter-items` | 抄表项列表、创建抄表项 |
| GET / PUT / DELETE | `/meter-items/:meter_item_id` | 收费项详情、更新、删除未使用的非系统项 |
| GET / PUT | `/rooms/:room_id/meter-readings` | 按租约、计划日和读数类型查询或确认 |
| POST | `/rooms/:room_id/meter-readings/preview` | 试算读数、补抄差额与可转抵金额 |
| GET | `/units/:unit_id/meter-readings` | 抄表清单、缺项与汇总 |
| GET | `/rooms/:room_id/rent-bills`、`/units/:unit_id/rent-bills` | 按房间、房源或租约筛选账单 |
| GET | `/units/:unit_id/rent-bills/summary` | 返回当前页及完整筛选范围的金额与数量 |
| POST | `/units/:unit_id/rent-bills/preview`、`/generate` | 预览、选择并分户出账 |
| GET | `/rent-bills/:rent_bill_id` | 账单冻结明细、后续调整和可用的重新生成预览 |
| POST | `/rent-bills/:rent_bill_id/adjustments`、`/cancel`、`/reissue` | 差额、减免及兼容旧版的取消、重开 |
| POST | `/rent-bills/:rent_bill_id/regenerate` | 按详情中的预览摘要在一个事务内替换无资金记录的账单 |
| POST | `/rent-bills/:rent_bill_id/notify-record`、`/follow-up` | 兼容旧客户端，新页面不再使用，不影响待收待办 |
| POST | `/units/:unit_id/payments` | 按费用行登记实收、转抵、押金抵账、扣款或退押 |
| POST | `/payments/:payment_id/reverse`、`/refund` | 冲正误登记或登记实际退款 |
| GET | `/roles` | 当前账号角色列表 |
| GET | `/roles/access` | 当前账号的全局管理标记和各受托房源的有效权限 |
| POST | `/roles/batch` | 批量创建角色 |
| GET / PUT / DELETE | `/roles/:role_id` | 角色详情、更新、删除 |
| POST / DELETE | `/roles/:role_id/permission-groups` | 绑定、移除角色权限组 |
| GET | `/admin/permissions`、`/admin/permission-groups` | 固定权限目录、全局权限组列表 |
| POST | `/admin/permission-groups/batch` | 批量创建全局权限组 |
| POST / DELETE | `/admin/permission-groups/:permission_group_id/permissions` | 绑定、移除权限组中的权限 |
| GET | `/units/:unit_id/grants` | 单元授权列表 |
| POST / DELETE | `/units/:unit_id/accounts/:account_id/roles` | 授予、撤销目标账号的单元角色 |

### 业务约定

- 金额以整数分传输，单价为分/计量单位。`DIFFERENCE` 使用相邻实读差值，`DIRECT` 使用本期直接填报用量，`FIXED` 使用整数分月费。读数可以为 0，空白表示待补。日期按北京时间，时间戳带时区。
- 每次入住都获得新 `tenant_id`。房间 `price` 是挂牌价，租约有效条款存入 `tenant_terms`。对月按最初入住日推算，短月取月底，后续恢复原日。到期日含当天，未续签时停止预收，房间仍需明确交还。超期入住可从续租补录实际临时租期，再确认交房。
- 整月按约定价收取。短月、调价及提前退租按完整租金月天数折算，同月同项合并取整到分。续约补齐原付款组缺少的部分。修改付几从下一完整组起执行，已开月份不重复预收。
- 每月抄表日独立于房租付款间隔。入住记表底，交房记末值。同日交接沿用同一读数，有间隔时记录房东空置用量。若共用的表底有误，房东在「含退租记录」中打开上一份租约的退租交接读数，预览并确认两户差额。两份租约同时更新，款项分别结算。换表记旧末值及新初值，换价需有分界读数。跨期合并只适用于同一租约、同一表具和费率。
- 按租约和费用来源逐项查漏。未付、已收均保留原始快照，变更后追加调整。见 `bill_items`、`payments`、`payment_allocations`、`checkout_settlements` 和 `billing_operations`。有效来源唯一，免收保留占用，取消释放占用。
- `period_month` 为展示和筛选用的计划结算月份。收缴汇总排除取消单，多收只在本单单列。现金按到账或真实退款的发生日统计。冲正修正原交易月份。押金单列，内部抵扣、转抵不计现金。首页和房源卡片的本月净到账均按相同口径。
- 首页「全部待收」按未结余额统计，包含往月和已退租原租约，排除押金、取消单及待退金额。使用 `/home/tasks?kind=collect` 查看。退租默认计费至交房前一天，房东可明确最后计租日。交房后仍按原租约追收或退还，不把账款转给下一任。

### 写入流程

1. **试算与确认。** 入住时提交 `room_id`、`start_date`、`end_date`、`monthly_rent`、正整数 `rent_payment_months`。`deposit_months` 和 `deposit_amount` 二选一，0 代表免押。`openings` 可填 `meter_item_id` 和 `reading`。将试算参数、返回的 `preview_hash` 和本次唯一 `request_id` 一起发送到入住接口。入住在同一事务中创建租约、保存表底并生成起租日首单。传 `collect_on_check_in=true` 按 `first_total` 全额登记，`payment_remark` 为可选收款备注。首单金额等于 `first_total - deposit_amount`。省略收款意图默认只开单，历史租约不自动补单。续租和调价试算还需 `tenant_id`、`version`、`effective_from`，单独调价应设置 `adjust_terms=true` 并填 `reason`。选择 `refresh_items=true` 才会从生效日起采用房间新费率。
2. **抄表。** 从当日抄表任务取 `tenant_id`、`scheduled_date`、`kind` 和 `revision`。试算后用同一输入和摘要确认。已开单的差额由房东核对，`transfer_credit` 只用于明确同意的转抵。抄表员可提交申请，房东也可暂存待核对。相关租约暂停发单和收款，核对前保留原读数。
3. **开单。** 单户与批量确认共用 `selections`。每项携带 `room_id`、`tenant_id`、`scheduled_date` 和该组 `preview_hash`。默认合单，可用 `fee_kind` 指定 RENT、METER 或 FIXED 单独出账。确认时沿用对应的费用类型。缺读数默认不选，确认先收已知费用可指定 `allow_missing=true`。批量返回逐户结果，仅处理失败项。重新生成时从详情获取 `regeneration`，向 `/regenerate` 提交 `version`、`request_id` 和 `regeneration.preview_hash`。有资金记录的原单不能重新生成。
4. **收退。** 从 `account` 获取 `revision` 和当前账单 `version`。普通收款提交 `tenant_id`、`request_id`、`revision`、`amount`、可选 `reason` 和一条 `allocations`（`bill_id`、`amount`、`version`）。系统优先结水电。补收押金单独提交 `bill_id=0` 的分配。服务端按确认时间记账，不采纳客户端的 `channel`、`occurred_at`。退款带上 `bill_id` 限定本单，冲正撤销原交易的全部分配。退租的实际收退、抵扣和末次读数使用同一份试算输入确认。
5. **失败重试。** 网络中断时原样重试并复用请求号。更改参数后重新预览并使用新请求号。预览过期或权限已变化时刷新页面，按最新业务状态处理。可执行请求示例见 [完整流程](testdata/verify_workflow.mjs)、[收退验收](testdata/verify_billing.mjs)和[换租验收](testdata/verify_handover.mjs)。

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
- 普通登录账号可以查询固定权限与全局权限组；权限组及其权限绑定的写入要求账号 ID 位于 `admin.super_admin_account_ids` 中。页面和 API 均不支持新增权限。
- 楼栋列表无 `unit.view` 时仅返回 `id/name/access_type/is_owner` 作为入口；房间统计和租金字段还分别要求 `room.view`、`rent_bill.view`。首页同样按各楼栋的房间、账单查看权限汇总数据。
- 角色查询返回 `permission_group_ids`，权限组查询返回 `permission_codes`；权限组绑定、移除接口也传入 `permission_codes`，只接受固定目录中的编码。未绑定时返回空数组。批量授予角色在同一事务内完成，失败时全部回滚。
- 房型和收费项目的 GET 列表、详情支持 `?unit_id=楼栋ID`，分别校验该楼栋的 `room_type.view`、`meter_item.view` 后读取所有者的共享目录，供授权楼栋选用；不传时仍读取当前账号自己的目录。
- 共享房型和收费项目定义仍仅由所有者维护，下级用 `room.manage`、`unit.update` 在授权楼栋选用已有定义。`room_type.manage`、`meter_item.manage` 保留兼容，但不授予跨楼栋共享定义的写权限。

授权关系为：

```text
被授权账号 → UnitAccountRole → 房源所有者的 Role → PermissionGroup → 固定权限编码
```

授权前，服务校验房源所有权、角色归属与启用状态，并通过 authkit 确认目标账号存在。房东不能向自己授权，受托人不能转授权。全局管理员权限只用于维护自定义权限组。

固定的 13 项权限及中文说明见 [权限目录](internal/domain/rbac/permissions.go)。`tenant.view` 可查看该房源的租客联系方式、押金和租约，`tenant.manage` 配合查看权限支持入住、编辑、续租和退租。界面上登记入住还会用到 `room.view` 选择房间。只读和抄表角色不默认获得租客或账单权限。

`rent_bill.view` 可查看已出账快照。自动首单仅随本次入住生成，不额外授予查看或收款权限。`rent_bill.manage` 搭配查看权支持手动开单、普通收款和重新生成。`rent_bill.collect` 搭配查看权仅允许普通代收。抄表需要 `meter_reading.view`，保存还需要 `meter_reading.manage`。改价还需 `room.manage`。有押金的入住单由房东确认合收。受托管家可先办理入住并生成待收账单，也可交房并提交待结算。只有房东能确认押金处置、减免、转抵、冲正、退款和已出账差额。

创建和编辑角色支持同时传入 `permission_group_ids`，服务以事务更新角色及其权限。更新时省略该字段保留原绑定，显式传空数组可清空。一个角色可以同时选用内置单项权限组和管理员创建的组合权限组。修改角色会影响使用该角色的所有房源，撤销单条房源授权不会改变其他授权。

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

计费主流程在 `internal/domain/tenant/calendar.go`、`internal/domain/meterreading/points.go`、`internal/domain/rentbill/` 和 `internal/app/billing/`。写入在 `mysql.BookRepository.Change` 内先锁定房间，再核对版本、费用和资金分配。保留 `rent_bills.meter_readings` 与 `fixed_items` 的冻结快照。无对应项目为 `[]`，缺失历史快照为 `null`。

仓储的 MySQL 集成测试可显式提供 DSN。测试账号需要创建和删除数据库的权限，每个测试会创建独立临时库并在结束时删除，不修改 DSN 中的现有数据库：

```bash
RENT_MANAGER_TEST_MYSQL_DSN='root@tcp(127.0.0.1:3306)/?parseTime=true' go test -race -tags=integration -count=1 ./...
(cd web && pnpm test)
```

## 使用边界

- 同一房间同一计租日归一份租约。入住时自动生成首单，后续账期由有权限的经办人确认出账。
- 收款、押金和退款是业务登记，系统不发起支付或转账。租约记录不提供电子签章。抄表使用人工录入。
- 邮箱功能依赖可用的 SMTP，外部邮箱是否送达还需在部署环境验证。演示账号只能用于独立测试库。
