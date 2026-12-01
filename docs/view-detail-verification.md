# 「查看详情」按钮改造验证报告（T5）

> 验证人：qa（测试与代码审查工程师）
> 验证日期：2026-12-01
> 验证对象：T2 后端按钮权限初始化、T3 前端共享组件、T4 前端定制页
> 唯一依据：`docs/view-detail-menu-analysis.md`（T1 分析与改造清单）
> **结论：PASS** —— 全部验收项通过，未发现本次改造引入的失败项。预先存在的 `TestDeviceMasterExcel` 死锁按裁决单列记录，不计入本次验收失败。

---

## 1. 验收结论摘要

| # | 验收项 | 结果 | 证据摘要 |
| --- | --- | --- | --- |
| 1 | 验证报告逐项对应 T1 清单中的需改造菜单，说明代码位置与查看入口证据 | **通过** | 第 4 节 10 个菜单逐项核验，均为 `useBtnAuth().view` 控制 |
| 2 | `cd server && go test -skip '^TestDeviceMasterExcel$' ./plugin/energy/...` 通过并记录 exit code；单列记录预先存在死锁复现与归因 | **通过** | exit code = 0；死锁复现与归因见 3.3，不计入验收失败 |
| 3 | `cd web && npm run build` 通过并记录 exit code / 关键输出 | **通过** | exit code = 0，`✓ built in 23.11s`，2805 modules transformed |
| 4 | 后端按钮权限初始化有单元测试证据：按钮创建、角色同步、幂等重复执行、缺失菜单跳过 | **通过** | 5 个用例全部 PASS（见 6.2）；另有 T5 独立 69 菜单反向用例 |
| 5 | 不存在未授权的写操作变化；只读详情不新增写接口 | **通过** | 详情仅使用现有 GET 接口；T2~T4 未改 api/service 路由代码（见 7.3/7.4） |
| 6 | 验证报告明确列出任何失败项与复现命令 | **通过** | 第 8 节完整列出；本次无改造引入的失败项 |

---

## 2. 验证环境与依据

| 项目 | 值 |
| --- | --- |
| 代码目录 | `/opt/code/gin-vue-admin` |
| 数据库 | 本地 MySQL 容器 `energy-local-mysql`（8.0.32，库 `gva`，只读核对） |
| Go | `go version go1.22.2 linux/amd64`（go.mod 工具链自动切换 `go1.26.10`） |
| Node / npm | `node v26.8.1` / `npm 11.19.0` |
| 前端构建命令 | `cd web && npm run build`（vite v8.3.5，production） |
| 后端测试命令 | `cd server && go test -skip '^TestDeviceMasterExcel$' ./plugin/energy/...` |

T1 基线（`docs/view-detail-menu-analysis.md`）：

- `admin_test`（角色 1000）授权菜单 **69** 个，侧边栏可见 **67** 个（另 2 个隐藏内置页）。
- **需要查看详情 10 个**：`energyDevice(56)`、`energyAlarmRecord(64)`、`devMaintainPlan(77)`、`devRepair(79)`、`chemMfgPlan(283)`、`chemMfgOrder(127)`、`chemRequisition(404)`、`chemFeeding(128)`、`chemMfgReturn(284)`、`chemMfgInbound(129)`。
- 其余 **59 个授权菜单不需要**（57 个可见 + 2 个隐藏内置页；含 10 个容器菜单与 10 个 GVA 内置页面）。
- 权限方案：10 条 `sys_base_menu_btns`（`name=view, desc=查看`）+ 23 条 `sys_authority_btns`（按现有 `sys_authority_menus` 角色补齐）。

---

## 3. 命令与结果

### 3.1 后端 Go 测试（正式验收命令）

```text
$ cd server && go test -skip '^TestDeviceMasterExcel$' ./plugin/energy/...
?   github.com/flipped-aurora/gin-vue-admin/server/plugin/energy          [no test files]
ok  github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/api      (cached)
?   .../plugin/energy/config                                            [no test files]
ok  github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/initialize (cached)
?   .../plugin/energy/model                                             [no test files]
?   .../plugin/energy/model/request                                     [no test files]
?   .../plugin/energy/plugin                                            [no test files]
?   .../plugin/energy/router                                            [no test files]
ok  github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/service  (cached)
GO_TEST_EXIT=0
```

为避免缓存掩盖执行，另跑一次 `-count=1`：

```text
$ cd server && go test -count=1 -skip '^TestDeviceMasterExcel$' ./plugin/energy/...
ok  .../plugin/energy/api          0.212s
ok  .../plugin/energy/initialize   0.414s
ok  .../plugin/energy/service      16.298s
GO_TEST_COUNT1_EXIT=0
```

结论：**通过，exit code = 0**。`-skip '^TestDeviceMasterExcel$'` 仅跳过预先存在的死锁用例（见 3.3），未跳过任何本次改造相关测试。

### 3.2 前端构建

```text
$ cd web && npm run build
> gin-vue-admin@2.9.2 build
> vite build --mode production
vite v8.3.5 building client environment for production...
✓ 2805 modules transformed.
...
✓ built in 23.11s
NPM_BUILD_EXIT=0
```

关键 chunk 均生成：`masterCrud` 19.54 kB、`docCrud` 22.45 kB、`record` 10.37 kB、`device` 7.71 kB、`maintainPlan` 8.93 kB、`mfgPlan` 17.96 kB、`mfgWorkOrder` 11.98 kB，以及 `requisition/feeding/mfgReturn/mfgInbound` 各 1.65~2.18 kB。

说明：构建日志中有 vite 的 chunk > 500 kB 提示，为全仓库既有提示，与本次改造无关，不构成失败。

### 3.3 预先存在的 `TestDeviceMasterExcel` 死锁复现（单列，不计入本次验收失败）

```text
$ cd server && timeout 150s go test -count=1 -run '^TestDeviceMasterExcel$' ./plugin/energy/api -timeout 90s -v
=== RUN   TestDeviceMasterExcel
panic: test timed out after 1m30s
    running tests:
        TestDeviceMasterExcel (1m30s)
...
FAIL    github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/api  90.096s
FAIL
MASTER_EXCEL_EXIT=1
```

栈关键路径（完整栈见测试日志）：

```text
service.energyTypeValues()                    server/plugin/energy/service/energy_types.go:20
service.parseDeviceExcelRow(...)              server/plugin/energy/service/master_excel.go:448
service.ImportDeviceExcel.func1(...)          server/plugin/energy/service/master_excel.go:156
service.importMasterExcel[...]                server/plugin/energy/service/master_excel.go:308  ← global.GVA_DB.Transaction
api.importDevices(...)                        server/plugin/energy/api/master_excel.go:94
api.TestDeviceMasterExcel(...)                server/plugin/energy/api/master_excel_test.go:196
```

**归因（环境既有问题，非 T2/T3/T4 引入）：**

1. `importMasterExcel` 在 `global.GVA_DB.Transaction`（`master_excel.go:308`）内执行 `parseDeviceExcelRow` → `energyTypeValues()`；后者仍使用 `global.GVA_DB` 查询字典（`energy_types.go:20`），没有复用事务 `tx`。
2. 测试 `setupMasterExcelAPI` 将 sqlite 连接池限制为 `SetMaxOpenConns(1)`（`master_excel_test.go:35`）。
3. 事务占用唯一连接后，事务内再用 `global.GVA_DB` 请求第二条连接 → 永久等待，`go test -timeout` 触发 panic。
4. 涉及文件均为 2026-11-21 ~ 2026-11-27 的既有文件（修改时间早于本任务 2026-12-01 00:30 开工），T2/T3/T4 均未修改这些文件。

复现方式（后续修复时可直接使用）：

```bash
cd server && go test -count=1 -run '^TestDeviceMasterExcel$' ./plugin/energy/api -timeout 90s -v
```

---

## 4. T1 清单 A：10 个需改造菜单逐项核验

> 通用说明：
> - `masterCrud` 页面统一由 `web/src/plugin/energy/components/masterCrud/index.vue:113` 渲染【查看】，显示条件 `canView = props.config.view !== false && !!btnAuth?.view`（第 300 行，`btnAuth = useBtnAuth()` 读路由 `meta.btns.view`）；详情弹窗见第 241-276 行，仅【关闭】。
> - `docCrud` 页面统一由 `web/src/plugin/energy/components/docCrud/index.vue:92` 渲染【查看】，显示条件同款（第 450 行）；详情弹窗见第 340-393 行，数据仅走现有 `GET /energy/{path}/find?ID=`（第 649-652 行），仅【关闭】。
> - `energyAlarmRecord` 为自定义表格，单独在 `web/src/plugin/energy/view/alarm/record.vue:81` 渲染受控【查看】。

| # | 菜单（id/name） | 页面/实现 | 查看入口证据（代码位置） | 详情内容证据 | 权限点 / 授权角色 | 结果 |
| ---: | --- | --- | --- | --- | --- | --- |
| 1 | 56 `energyDevice` 设备台账 | `view/master/device.vue`（masterCrud） | `masterCrud/index.vue:113/300`；页面 `device.vue:2` 使用 `master-crud`，`config` 在 148-247 | 列表列 + 更多信息显示 `serialNo/commissionDate/maintainCycle/location`（`device.vue:241-244`）；`#detailExtra` 关联记录 3 页签（第 5-80 行），只读 GET `/energy/devMaintainPlan/list`、`/energy/devRepair/list`、`/energy/devStatusLog/list`（第 120-122 行） | `view/查看`；888,1000 | ✅ 通过 |
| 2 | 64 `energyAlarmRecord` 报警记录 | `view/alarm/record.vue`（自定义表格） | `record.vue:81` `v-if="canView"`；`canView` 第 186 行 | 只读弹窗第 128-168 行：报警快照 + 处理信息（`handleAt`/`handleRemark`）+ 规则快照；仅【关闭】（166 行） | `view/查看`；888,1000,1004 | ✅ 通过 |
| 3 | 77 `devMaintainPlan` 维保计划 | `view/dev/maintainPlan.vue`（masterCrud + 检查项） | `masterCrud/index.vue:113/300`；页面 `maintainPlan.vue:3` | `#detailExtra` 检查项只读子表第 45-63 行，数据 `GET /energy/devMaintainPlan/items?planId=`（149-158）；`content/remark` 由通用详情字段覆盖（265-266） | `view/查看`；888,1000,1002 | ✅ 通过 |
| 4 | 79 `devRepair` 设备维修 | `view/dev/repair.vue`（masterCrud） | `masterCrud/index.vue:113/300`；页面 `repair.vue:2` | `fields` 含 `reporter/faultCause/solution/fixedAt/remark`（`repair.vue:59-71`），通用详情自动展示列表外字段 | `view/查看`；888,1000,1002 | ✅ 通过 |
| 5 | 283 `chemMfgPlan` 生产计划 | `view/chem/mfgPlan.vue`（masterCrud） | `masterCrud/index.vue:113/300`；页面 `mfgPlan.vue:3` | `#detailExtra` 执行进度 + 关联工单第 96-133 行；`GET /energy/mfgPlan/progress?id=`、`GET /energy/mfgWorkOrder/list?planId=`（324-346）；`products` formatter 第 401-403 行 | `view/查看`；888,1000 | ✅ 通过 |
| 6 | 127 `chemMfgOrder` 生产工单 | `view/chem/mfgWorkOrder.vue`（masterCrud） | `masterCrud/index.vue:113/300`；页面 `mfgWorkOrder.vue:3` | `#detailExtra` 生产进度 + 5 类关联单据只读页签第 54-174 行；只读 GET 列表接口（225-251）；配方/工艺/备注由通用详情展示（333-382） | `view/查看`；888,1000 | ✅ 通过 |
| 7 | 404 `chemRequisition` 领料单 | `view/chem/requisition.vue`（docCrud） | `docCrud/index.vue:92/450`；页面 `requisition.vue:2` | `headerFields` 覆盖表头（orderId/batchNo/reqDate/operator/remark），`lineFields` 覆盖原料/理论用量/领料数量/仓库/仓位/剩余库存/原料批号（`requisition.vue` config）；通用详情只读 GET `/find` | `view/查看`；888,1000 | ✅ 通过 |
| 8 | 128 `chemFeeding` 投料单 | `view/chem/feeding.vue`（docCrud） | `docCrud/index.vue:92/450`；页面 `feeding.vue:2` | `headerFields` 覆盖表头，`lineFields` 覆盖理论用量/实际投料/仓库/仓位/库存/原料批号（`feeding.vue` config）；通用详情只读 GET `/find` | `view/查看`；888,1000 | ✅ 通过 |
| 9 | 284 `chemMfgReturn` 退料单 | `view/chem/mfgReturn.vue`（docCrud） | `docCrud/index.vue:92/450`；页面 `mfgReturn.vue:2` | `headerFields` 含退料日期/退料人/原因/备注，`lineFields` 含物料/退料数量/单位/退回仓库/退回仓位/原料批号（`mfgReturn.vue` config）；通用详情只读 GET `/find` | `view/查看`；888,1000 | ✅ 通过 |
| 10 | 129 `chemMfgInbound` 生产入库单 | `view/chem/mfgInbound.vue`（docCrud） | `docCrud/index.vue:92/450`；页面 `mfgInbound.vue:2` | `headerFields` 含工单/入库日期/保管员/备注，`lineFields` 含成品/入库数量/单位/批号/仓库/仓位/辅助属性（`mfgInbound.vue` config）；通用详情只读 GET `/find` | `view/查看`；888,1000 | ✅ 通过 |

补充：上述 10 个页面均未配置 `view: false` 关闭开关（全仓库 `grep 'view: false' web/src/plugin/energy` 无结果），因此只要角色有 `view` 按钮权限即可显示【查看】。

---

## 5. T1 清单 B：不需要查看详情的 59 个菜单反向核验

### 5.1 静态扫描：不存在新增【查看】按钮

全仓库 `web/src/plugin/energy` 内检索实际渲染【查看】的代码，只命中 3 个文件：

| 文件 | 位置 | 所属菜单 | 是否在清单 A |
| --- | --- | --- | --- |
| `web/src/plugin/energy/components/masterCrud/index.vue` | 113 行 | 由各页面路由决定（仅 `view` 授权页面显示） | 共享组件，清单内页面使用 |
| `web/src/plugin/energy/components/docCrud/index.vue` | 92 行 | 由各页面路由决定（仅 `view` 授权页面显示） | 共享组件，清单内页面使用 |
| `web/src/plugin/energy/view/alarm/record.vue` | 81 行 | `energyAlarmRecord(64)` | ✅ 是 |

其余页面（包括 `master/enterprise`、`master/department`、`master/area`、`master/meter`、`master/pvDevice`、`dev/status`、`dev/maintainRecord`、`dev/predictRule`、`dev/dashboard`、`dev/checkItem`、`qa/*`、`chem/material`、`chem/bom`、`chem/route`、`chem/supplier`、`chem/customer`、`chem/team`、`chem/unit`、`chem/mfgReport`、`chem/byproduct`、`data/*`、`config/*`、`analysis/*`、`report/*`、`screen*/*`、`bi/*`、`mfg/*`、`simulate/*` 等）没有【查看】按钮实现；共享组件页面仅当路由 `meta.btns.view` 存在时才显示，而 `view` 按钮只由后端白名单 10 个菜单创建（见 5.2/5.3）。

GVA 内置页（`web/src/view/superAdmin`、`web/src/view/systemTools/loginLog`）均未改动，也无【查看】按钮新增。

### 5.2 后端白名单与 T1 清单精确比对

`server/plugin/energy/initialize/view_button.go:25-36` 的 `viewDetailMenuNames` 与 T1 5.8 节逐项比对：

```text
whitelist count: 10
whitelist: [energyDevice, energyAlarmRecord, devMaintainPlan, devRepair, chemMfgPlan, chemMfgOrder, chemRequisition, chemFeeding, chemMfgReturn, chemMfgInbound]
matches T1 order/content: True
missing: set()   extra: set()
```

`grep` 确认 energy 插件内只有 `view_button.go` 引用 `SysBaseMenuBtn` 的写入逻辑，没有第二个创建按钮的入口。

### 5.3 单元测试的反向断言

`server/plugin/energy/initialize/view_button_test.go:47-114` 的 `TestSyncViewButtonsCreatesButtonsAndGrantsMenuRoles`：

- 为 10 个清单菜单 + 1 个非清单菜单 `energyArea`（授权角色 888、1000）建库；
- 调用 `syncViewButtons` 后断言：10 个清单菜单各有且仅有一条 `view` 按钮、`desc=查看`、角色授权数量分别为 2/3/3/3/2/2/2/2/2/2（合计 **23**）；
- 断言 `energyArea` 的 `view` 按钮数 = **0**、按钮授权数 = **0**（第 109-113 行）。

### 5.4 T5 额外独立 sqlite 反向用例（覆盖 admin_test 全部 69 个菜单）

为加强反向核验，T5 以本地 MySQL 中 `admin_test`（角色 1000）实际授权的全部 69 个菜单名为基线，另写一次性 sqlite 用例：为 69 个菜单各建 `sys_authority_menus`（非清单菜单也授权 888），调用 `syncViewButtons` 后断言：

```text
=== RUN   TestT5VerifyWhitelistOnAdminTestMenus
--- PASS: TestT5VerifyWhitelistOnAdminTestMenus (0.13s)
PASS
ok  github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/initialize  0.397s
T5_REVERSE_TEST_EXIT=0
```

断言内容：`view` 按钮总数 = **10**（且全部命中清单 A）；清单外 69-10 = **59 个菜单的 view 按钮数 = 0、`sys_authority_btns` 授权数 = 0**；按钮授权总数 = **23**。
（该临时测试文件仅用于 T5 验证，运行后已删除，仓库无残留。）

### 5.5 本地 MySQL 只读基线

```sql
SELECT COUNT(*) FROM sys_authority_menus WHERE sys_authority_authority_id = 1000; -- 69
SELECT COUNT(*) FROM sys_authority_menus am JOIN sys_base_menus m ON m.id=am.sys_base_menu_id
 WHERE am.sys_authority_authority_id=1000 AND m.hidden=0 AND m.deleted_at IS NULL; -- 67
SELECT COUNT(*) FROM sys_base_menu_btns;    -- 0
SELECT COUNT(*) FROM sys_authority_btns;    -- 0
-- 非清单菜单的 view 按钮：0（当前两表为空，故必然为 0）
```

说明：T2 按任务要求未写本地库（两表当前均为 0 行）；下次服务启动时 `Menu(ctx)` 会按白名单创建 10 个按钮 + 23 条授权。当前库不存在任何多余按钮/授权；`sys_authority_menus` 授权关系保持 69 条不变（T2 代码仅 SELECT `sys_authority_menus`，没有任何写菜单授权操作）。

---

## 6. 后端按钮权限初始化核验

### 6.1 代码核对（`server/plugin/energy/initialize/view_button.go`）

| 检查点 | 证据 | 结果 |
| --- | --- | --- |
| 只覆盖清单 A 10 个菜单 | `viewDetailMenuNames`（25-36 行）与 T1 5.8 精确一致（5.2 已比对） | ✅ |
| 在 `Menu(ctx)` 末尾调用 | `server/plugin/energy/initialize/menu.go:116`：位于 `restructureMenus()`/`grantMenusToSuperAdmin()`/`grantMenuLikeSibling()` 之后 | ✅ |
| 幂等创建按钮 | `syncViewButtons` 单事务（53-65 行）；`ensureViewButton` 先 `Unscoped().Find` 再创建/恢复/纠正（96-143 行）；重复执行不新增 | ✅ |
| 软删恢复与历史重复清理 | `ensureViewButton` 恢复最小 ID 的软删记录并纠正 `desc`；对重复记录删除其 `SysAuthorityBtn` 后硬删（116-142 行） | ✅ |
| 角色同步 | `grantViewButtonToMenuRoles` 按 `sys_authority_menus` 当前角色补齐，三元组判重只增不删（147-186 行） | ✅ |
| 缺失菜单跳过 | `syncViewButtonForMenu` 用 `Find` 判空，菜单不存在时 `return nil`（72-80 行） | ✅ |
| 不写菜单授权 | 全文件对 `sys_authority_menus` 只有 `Find` 查询，没有 Create/Update/Delete | ✅ |
| 整体事务 | `db.Transaction(...)`（57-64 行），中途失败全部回滚 | ✅ |

### 6.2 单元测试证据（5 个用例全部通过）

```text
$ cd server && go test -count=1 -run 'TestSyncViewButtons' -v ./plugin/energy/initialize
=== RUN   TestSyncViewButtonsCreatesButtonsAndGrantsMenuRoles                       --- PASS
=== RUN   TestSyncViewButtonsIsIdempotent                                           --- PASS
=== RUN   TestSyncViewButtonsSkipsMissingMenu                                       --- PASS
=== RUN   TestSyncViewButtonsRepairsSoftDeletedAndDuplicateButtons                  --- PASS
=== RUN   TestSyncViewButtonsWithoutDatabase                                        --- PASS
PASS
ok  .../plugin/energy/initialize  0.274s
VIEW_BUTTON_TEST_EXIT=0
```

对应验收要求：

- **按钮创建**：`TestSyncViewButtonsCreatesButtonsAndGrantsMenuRoles`（10 个按钮、desc=查看）；
- **角色同步**：同上断言 23 条 `sys_authority_btns` 且角色逐项匹配；
- **幂等重复执行**：`TestSyncViewButtonsIsIdempotent`（`syncViewButtons` 两次 + `ensureViewButtons()` 一次，按钮 1 条、授权 2 条不增）；
- **缺失菜单跳过**：`TestSyncViewButtonsSkipsMissingMenu`（仅存在 `devRepair` 时只建 1 条按钮、不报错）；
- 另含软删/重复按钮修复、nil DB 防御两个补充用例。

---

## 7. 前端只读性与无写操作核验

### 7.1 共享组件（T3）

| 检查点 | 证据 | 结果 |
| --- | --- | --- |
| 【查看】受 `useBtnAuth().view` 控制 | `masterCrud/index.vue:299-300`、`docCrud/index.vue:449-450`；`web/src/utils/btnAuth.js` 返回 `route.meta.btns` | ✅ |
| 无授权不显示、`config.view=false` 可关闭 | 组件内 `v-if="canView"`；T5 复跑运行时挂载断言（见 7.3） | ✅ |
| 只读详情无保存/提交 | `masterCrud` 详情 footer 仅【关闭】（274 行）；`docCrud` 详情 footer 仅【关闭】（391 行） | ✅ |
| 详情不触发写接口 | `masterCrud.openDetail` 仅赋 `detailRow`（485-488 行，无请求）；`docCrud.openDetail` 仅 GET `/energy/{path}/find`（641-671 行） | ✅ |
| 编辑/删除/审核/下推原逻辑未改 | `docCrud` 的 `submit/onAudit/onUnaudit/onDelete/onPush` 仍在 779-900 行且仅由各自按钮触发；`masterCrud` 的 `submit/onDelete` 在 636-723 行 | ✅ |
| 操作列宽度自适应 | `masterCrud:302`、`docCrud:452` 仅在 `canView` 时 +48px | ✅ |

### 7.2 页面级详情（T4）只读接口核对

| 页面 | detailExtra 使用的接口 | 接口类型/存在性证据 |
| --- | --- | --- |
| `master/device.vue` | `/energy/devMaintainPlan/list`、`/energy/devRepair/list`、`/energy/devStatusLog/list`（均带 `deviceId`） | 后端 `api/dev.go` 的 `devStatusLog/list`（50 行）、`devMaintainPlan` filter（89-95 行）、`devRepair` filter（248-255 行）均支持 `deviceId` |
| `dev/maintainPlan.vue` | `GET /energy/devMaintainPlan/items?planId=` | `api/dev.go:106-117`，`parseUintQuery(c,"planId")` |
| `chem/mfgPlan.vue` | `GET /energy/mfgPlan/progress?id=`、`GET /energy/mfgWorkOrder/list?planId=` | `api/mfg.go:242`（`planProgressHandler` 读 `id`）；`api/mfg.go:132-134`（`planId` filter） |
| `chem/mfgWorkOrder.vue` | `/energy/mfgRequisition|mfgFeeding|mfgReturn|mfgInbound /list?orderId=`、`/energy/mfgReport/list?workOrderId=` | `api/production.go:46/82/122/158`、`api/mfg_flow.go:59`、`api/mfg.go:151` 均支持对应过滤 |
| `alarm/record.vue` | 直接使用列表行对象，不发起请求 | 详情 `openDetail` 仅赋值 `detailRow`（218-221 行） |

所有详情接口均为 **GET 只读**；T4 未新增任何接口。

### 7.3 运行时挂载回归（T3 组件，T5 独立复跑）

使用 Vue `createRenderer`（无需浏览器 DOM）+ 桩路由/请求/按钮权限，对 `masterCrud`、`docCrud` 真实组件做挂载验证，T5 独立复跑结果 **22/22 通过**，关键断言：

```text
PASS  masterCrud[view] 操作列出现「查看」
PASS  masterCrud[view] 详情不触发任何写接口            [仅 /energy/test/list]
PASS  masterCrud[无 view] 不出现「查看」
PASS  masterCrud[config.view=false] 不出现「查看」
PASS  masterCrud 删除仍调用原接口                      [/energy/test/list,/energy/test/delete,/energy/test/list]
PASS  docCrud[view] 查看走现有 /find 接口              [/energy/mfgRequisition/find]
PASS  docCrud[view] 查看不触发写操作                   [/energy/mfgRequisition/list,/energy/mfgRequisition/find]
PASS  docCrud[无 view] 不出现「查看」
PASS  docCrud 审核仍调用原接口                         [/energy/mfgRequisition/list,/energy/mfgRequisition/audit?ID=5,/energy/mfgRequisition/list]
22/22 runtime checks passed
```

（临时 harness 目录已删除，`git status` 无残留。）

### 7.4 无新增写接口 / 写操作变化

- **后端**：`server/plugin/energy/api`、`service`、`model`、`router` 目录没有 T2~T4 时间窗（2026-12-01 00:31 之后）内的改动；这些目录在 2026-12-01 00:00 之后唯一的改动是 `service/bi.go`（00:05，早于 T2 开工，且与查看按钮无关）。`view_button.go` 不含任何 `route(` 注册或 `service.` 调用。
- **前端**：检索 7 个相关文件的写方法，所有 `method: 'post'/'put'/'delete'` 均位于既有编辑/审核/弃审/删除/下推/启动/下达流程（`docCrud:818/845/866/888`、`maintainPlan:286`、`mfgPlan:449/677`、`mfgWorkOrder:398`），详情路径（`openDetail`）不包含任何写方法。
- **菜单授权**：`view_button.go` 对 `sys_authority_menus` 仅 SELECT；MySQL 基线 69 条不变。

---

## 8. 失败项与复现命令

### 8.1 本次改造无失败项

T1 清单 A 的 10 个菜单、T1 清单 B 的反向核验、Go 测试（排除已知死锁）、前端构建、只读性/无写操作检查均通过。

### 8.2 单列的预先存在失败项（非本次验收失败，不计入验收结论）

| 项目 | 内容 |
| --- | --- |
| 失败项 | `TestDeviceMasterExcel` 在 sqlite 单连接测试下死锁，`go test -timeout 90s` 超时 panic |
| 错误输出 | `panic: test timed out after 1m30s`，`FAIL .../plugin/energy/api 90.096s` |
| 根因 | `service/energy_types.go:20` 的 `energyTypeValues()` 使用 `global.GVA_DB`，在 `master_excel.go:308` 的 `global.GVA_DB.Transaction` 内调用；测试 `master_excel_test.go:35` 设置 `SetMaxOpenConns(1)`，事务占用唯一连接后再次取连接永远等待 |
| 归属 | 预先存在的 out-of-scope 代码（文件修改时间 2026-11-21~11-27，早于本任务；T2/T3/T4 未触碰） |
| 复现命令 | `cd server && go test -count=1 -run '^TestDeviceMasterExcel$' ./plugin/energy/api -timeout 90s -v` |
| 处理建议（后续单独立项） | 将 `energyTypeValues()` 改为接收 `tx *gorm.DB`（或在事务内用 `tx` 查询字典），或放宽该测试连接池；本期不修改，避免超范围 |

---

## 9. 验证结论

1. **T1 清单 A 的 10 个「需要查看详情」菜单全部具备受 `useBtnAuth().view` 控制的【查看】入口**；5 个共享组件页面通过 `masterCrud`/`docCrud` 统一提供，报警记录为自定义页面单独实现，详情均为只读。
2. **T1 清单 B 的 59 个「不需要」菜单没有任何新增【查看】按钮或 `view` 按钮权限点**：静态扫描仅 3 个文件存在查看按钮实现（其中报警记录属清单 A，两个共享组件受权限开关控制），白名单精确为 10 个，单元测试 + T5 独立 69 菜单 sqlite 用例均断言非清单菜单 0 按钮、0 授权；本地 MySQL 当前 0 行按钮/授权，无污染。
3. 后端按钮权限初始化：白名单、事务、幂等、软删恢复/去重、按现有菜单角色补齐 23 条授权、缺失菜单跳过均有代码与单测证据，且在 `Menu(ctx)` 末尾调用。
4. 前端构建通过（exit 0），Go 测试通过（exit 0）；`TestDeviceMasterExcel` 死锁为预先存在的环境问题，已单列复现与归因，不计入本次验收失败。
5. **总体结论：PASS。**
