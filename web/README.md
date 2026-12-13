# 租序 · 租赁管理工作台

Vue 3、TypeScript 和 Element Plus 构建的房东工作台。宽屏使用自适应侧栏，平板使用紧凑导航，手机使用底部标签栏和表单面板。支持深浅色、键盘操作、减少动态效果和降低透明度。

## 启动与验证

- Node.js 20.19+（20.x）或 >= 22.12.0；运行原生 TypeScript 测试建议 Node.js 24。
- pnpm 9.15.4（由 `package.json` 的 `packageManager` 字段固定版本）。

```bash
cd rent-manager/web
corepack enable
pnpm install --frozen-lockfile
pnpm dev
pnpm typecheck
pnpm test
pnpm build
pnpm preview
```

开发时 `/api` 默认代理到 `http://127.0.0.1:8080`。可通过 `.env.local` 的 `API_PROXY_TARGET` 修改代理目标；前端默认使用同源 `/api`，部署到其他 API 地址时设置 `VITE_API_BASE_URL`。

## 嵌入 Go 二进制

在仓库根目录执行：

```bash
make build
./rent-manager-server --configFile ./config.local
```

`make build` 会安装锁定版本的前端依赖、构建 `web/dist`，再通过 Go `embed` 将产物编入二进制。访问 [http://localhost:8080/](http://localhost:8080/) 即可打开前端，同源 `/api` 由 Go 服务处理。Go 静态资源 Handler 支持 history 路由回退，直接访问或刷新 `/login`、`/dashboard` 等页面会返回 `index.html`。

仅构建前端时，在仓库根目录运行 `make build-web`。`web/dist` 不提交到版本库，因此首次执行 `go run`、`go test` 或 `go build` 前需要先完成这一步；前端修改后需重新构建静态资源和 Go 二进制。

V2 部署时成套更新后端和内嵌静态资源，配置独立空白 MySQL 库和 Redis。邮箱功能还需要 SMTP。无需额外部署静态资源或安装 Node.js。配置说明见 [根目录 README](../README.md)。

## 登录

仅支持邮箱注册与登录。`/register` 需要邮箱验证码和 8–128 字符的密码，注册成功后自动进入工作台；`/login` 可选择密码或邮箱验证码登录已有账号。验证码发出后显示重发倒计时，密码与验证码只保留在页面内存中。会话令牌保存在同源标签页共享的 `localStorage`，新标签页或重新打开浏览器时通过 `/auth/session` 验证后恢复登录。退出登录会调用服务端撤销会话并清除令牌；其他标签页登录、切换账号或清除令牌时，当前页会刷新并重新验证会话。房源选择仍使用当前标签页的 `sessionStorage`，按账号隔离，各标签页独立选择。旧版本的会话存储不迁移，更新后需重新登录一次。

忘记密码可从登录页或账号设置进入 `/reset-password`。重设使用新的邮箱验证码，成功后其他设备的会话失效，并在本浏览器重新登录。邮箱验证码依赖服务端 `auth.smtp` 配置。

## 路由

| 页面 | 能力 |
| --- | --- |
| `/dashboard` 经营概览 | 实收趋势、空房、租约到期、抄表及跨月份全部待收。点击待办进入对应房源、账期和筛选状态 |
| `/properties` 房源管理 | 自有、受托、搜索、新增编辑和删除，默认收费项、今日应抄和应收房租户数 |
| `/rooms` 房间管理 | 房号搜索、房型、出租状态筛选，新增房型、设置租金和收费项、登记入住、查看租约 |
| `/tenants` 租客管理 | 每间房限一份在住租约。姓名和电话均选填，支持押几付几、入住自动开单并可合收押金、独立补押、提前续租、分段调价、退租结算、未结跟进及凭据导出 |
| `/utilities` 月度抄表 | 按入住日逐户安排，支持表底、直接用量、交接、换表、换价、补录差额和复核 |
| `/bills` 租金账单 | 按月份、房间和收款状态筛选，单间或批量出账。本单收款支持分次登记，详情支持调整费用、重新生成、冲正、退款和 PNG 导出 |
| `/reports` 经营报表 | 按计划结算日统计收缴，按服务端确认时间汇总到账，押金单列，可导出收缴汇总 CSV |
| `/room-types` 房型 | 账号共享的房型目录，名称按 Unicode 字符计数，上限 12 个字符 |
| `/meter-items` 收费项 | 差值、直接用量和固定月费，保存单价、修改备注及删除未使用的收费项 |
| `/users` 角色与授权 | 房东直接勾选权限或选用权限组，按房源分配、撤销或停用角色。全局自定义组仅由管理员维护 |
| `/settings` 账号设置 | 账号名称、邮箱、会话期限、协作账号 ID 和重设密码 |

## 数据与权限

- 入口权限由 `/roles/access` 和 `/units` 提供，服务端仍逐项校验。受托人无权访问的房源不显示业务操作。缺少授权字段的统计不会当成 0 元或 0 间处理。
- 切回工作台时重新检查房源和权限。权限变化后，概览和报表会重新加载。导出账单图片或报表 CSV 前会重新查询服务端，避免导出过时金额或已撤销权限的内容。
- 房间 `is_active=true` 表示空置，`false` 表示出租。`has_tenant` 表示有未退租的租约，租金和房态需通过租约修改。联系方式不返回到房间列表。
- 月份按北京时间选择，金额在接口中使用分，在界面中以元显示。非固定单价可以包含小数分。读数支持小数和零，费用按单项四舍五入到分。
- 开单采用租约当期有效价格和读数。原单冻结，更正时追加差额。状态、期间、房间、租约及费用类型参与服务端汇总，翻页不改变汇总。
- 提交写入需保留预览摘要、账目版本或账单版本。网络中断时同一输入使用同一请求号。收款时不填写渠道或时间。账单图片不含内部备注和收款记录。
- 租金只预收，水电按月结算。固定月费按每个租金月预收一份。交接默认计租至前一天，房东可明确截止日。押金和待退余额单列，页面不执行转账。
- 统一处理 HTTP 错误和响应体中的业务错误码。只有认证失效才清除会话。切换账号时丢弃之前房源选择和权限请求的迟到结果。

## 目录

```text
src/
  api/                  # 请求边界和按业务划分的接口
  components/
    common/             # 图标、加载/空/失败状态、标题
    layout/             # 共享导航与工作台布局
    units/ rooms/ ...   # 表单、列表和业务面板
  routers/index.ts      # 唯一路由实例与会话守卫
  stores/               # 当前会话、房源列表与选择
  types/                # 真实后端 DTO
  utils/                # 格式转换、输入校验
  views/                # 每个页面路由独立的 View
  style.css             # 共享设计变量与基础样式
```

`tests/*.test.mjs` 使用 Node 原生测试运行器。需要真实 MySQL、Redis 与 authkit 的端到端验证时，请在独立测试库按 [演示和验收说明](../testdata/README.md) 操作。正式应用不会回退到模拟数据。

## 登录插画

[海湾公寓](src/assets/coast.webp) 使用内置 ImageGen 生成并转码为 WebP，随应用打包。生成提示词保留如下。

```text
Wide 16:10 landscape artwork for the full bleed background of a beautifully designed rental property app. An elegant sunlit modern apartment building at the edge of a tranquil coastal neighborhood in southern China. A distinctive six-story ivory apartment with beautifully rounded balcony slabs and cobalt blue window frames, pale blue reflecting glass, a few warm honey wood accents and potted plants, flanked by airy lush green trees, a quiet street in front catching dappled light. Layered pale blue hills and a hazy distant skyline across a calm blue bay on the right, a few tiny white birds, soft white cumulus. Clear luminous morning. Premium stylized architectural illustration with an exquisite, tangible, finely detailed miniature 3D model feel, restrained textures, realistic proportions, graphic sun and shadow shapes, art directed like a serene, polished modern operating system wallpaper. Composition matters: focus all the distinct architecture at the LEFT third (center of building at x=28%, with its roof at y=28% and ground at y=86%), space above it for blue sky. The right 47% should be visually quiet, light blue open sky and the distant bay with low contrast receding hills. Sky blue, warm ivory, leafy green, sapphire. Seamless edge-to-edge scene. No humans, text, lettering, branding, signage, logos, frames, interface elements or watermarks.
```
