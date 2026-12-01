# 业务页面查看详情按钮与按钮权限

## 基本信息

- 提出日期：2026-11-30
- 当前状态：`active`
- 需求类型：功能增强（业务页面只读详情按钮 + GVA 按钮权限点）
- 优先级：高
- 需求文件：`aiDoc/memory/business/active/view-detail-buttons.md`

## 用户原始意图摘要

为 gin-vue-admin 能碳平台所有含【操作】列的业务页面增加【查看】详情按钮；先按 `admin_test`（角色 1000）可见菜单做业务价值判定，只给真正有详情价值的页面加，并新增统一 `view / 查看` 按钮权限点同步授权给相关角色。

## 影响范围

- 后端：`server/plugin/energy/initialize/menu.go`（新增按钮权限点初始化与角色补齐逻辑，推荐实现；T1 未改）
- 前端：`web/src/plugin/energy/components/docCrud/index.vue`、`masterCrud/index.vue`、`view/master/device.vue`、`view/alarm/record.vue`、`view/dev/maintainPlan.vue`、`view/dev/repair.vue`、`view/chem/mfgPlan.vue`、`view/chem/mfgWorkOrder.vue`（建议范围）
- 数据库：`sys_base_menu_btns`（10 条 `view/查看`）、`sys_authority_btns`（23 条角色关联）
- 文档：`docs/view-detail-menu-analysis.md`（T1 唯一实施依据）
- 插件 / 模块：`server/plugin/energy`、`web/src/plugin/energy`

## 涉及对象

- 模块：设备管理、报警中心、生产管理（化工）、能源与设备
- 接口：复用 `GET /energy/{base}/find`、`GET /energy/devMaintainPlan/items`、`GET /energy/mfgPlan/progress`、`GET /energy/mfgWorkOrder/list?planId=`
- 页面（需改造 10 个菜单）：
  - 设备台账（menu id 56，`energyDevice`）
  - 报警记录（64，`energyAlarmRecord`）
  - 维保计划（77，`devMaintainPlan`）
  - 设备维修（79，`devRepair`）
  - 生产计划（283，`chemMfgPlan`）
  - 生产工单（127，`chemMfgOrder`）
  - 领料单（404，`chemRequisition`）
  - 投料单（128，`chemFeeding`）
  - 退料单（284，`chemMfgReturn`）
  - 生产入库单（129，`chemMfgInbound`）
- 配置：`sys_base_menu_btns.name='view'`、`desc='查看'`；`sys_authority_btns` 按菜单现有 `sys_authority_menus` 授权角色补齐

## 已确认约束

- 判定原则：A. 数据记录列表且有行级操作列；B. 单条记录存在列表字段之外的详情价值（更多业务字段、子表/明细、处理记录、审计/追溯、关联单据等）；C. 增加只读查看确实有用且不重复已有「明细/详情/COA」等入口；D. 非纯看板、报表、分析、单页表单、导入页或整体配置页。满足 A+B 且 C、D 成立才算「需要」。
- `masterCrud` / `docCrud` 的【操作】列为共享组件隐式生成，必须纳入判定。
- 不需要的菜单绝不加按钮、不建权限点。
- 权限点只覆盖判定「需要」的 10 个菜单；`sys_base_menu_btns` 按菜单建 `view/查看`；`sys_authority_btns` 按该菜单当前授权的所有角色**补齐**（只增不删）；脚本必须幂等，重复执行不增行。
- 按钮权限前端统一使用 `web/src/utils/btnAuth.js` 的 `useBtnAuth()`（`route.meta.btns.view`）。
- 本期不改 GVA 内核系统页；`参数管理`已有「查看详情」，属等价入口不再重复。
- T1 仅分析，不修改业务代码。

## 当前进展

- **2026-11-30 T1 分析完成**：
  - `admin_test` 授权菜单 **69** 条（侧边栏实际可见 **67**，另 2 个隐藏内置页：个人信息、关于我们）；其中容器菜单 10 个、页面菜单 59 个（可见 57 + 隐藏 2）。
  - 逐项判定后**需要查看详情 10 个菜单**：设备台账、报警记录、维保计划、设备维修、生产计划、生产工单、领料单、投料单、退料单、生产入库单。
  - **不需要改造 59 个授权菜单**（可见口径 57 个）：列表字段已完整 18 个、已有等价入口 10 个、纯看板/报表/分析/大屏 8 个、单页表单/导入/布局 3 个、GVA 内置系统页 8 个（另 2 个隐藏页）、容器菜单 10 个。
  - 权限方案：`sys_base_menu_btns` 建 10 条 `view/查看`；`sys_authority_btns` 预期补齐 **23 条**（设备类 2+3+3+3、化工类 2×6）。
  - 产出：`docs/view-detail-menu-analysis.md`（含判定矩阵、实施拆分、验收清单、幂等 SQL 模板）。
- **2026-12-01 T2~T5 实施完成（T6 复核 PASS）**：
  - T2 后端：新增 `server/plugin/energy/initialize/view_button.go`（白名单 10 个菜单、幂等创建 `sys_base_menu_btns(name=view, desc=查看)`、软删恢复/重复清理、按 `sys_authority_menus` 当前角色补齐 `sys_authority_btns`、单事务）及 `view_button_test.go` 5 个用例；`menu.go` 在 `Menu(ctx)` 末尾调用 `ensureViewButtons()`。
  - T3 前端共享组件：`masterCrud` / `docCrud` 新增受 `useBtnAuth().view` 控制的【查看】与只读详情弹窗；`masterCrud` 支持 `#detailExtra`、`docCrud` 复用 `/find` 加载表头+明细。
  - T4 前端定制页：`alarm/record.vue` 自定义查看；`master/device.vue`、`dev/maintainPlan.vue`、`chem/mfgPlan.vue`、`chem/mfgWorkOrder.vue` 通过 `#detailExtra` 增加关联记录/检查项/进度/工单等只读内容。
  - T5 独立验证：`docs/view-detail-verification.md` 结论 **PASS**；10 个需改造菜单逐项通过、59 个不需要菜单反向核验通过；后端单测/插件测试/前端构建 exit=0。
  - T6 复核：独立复跑 `TestSyncViewButtons` 5/5 PASS、`go test -count=1 -skip '^TestDeviceMasterExcel$' ./plugin/energy/...` exit=0；静态扫描确认查看按钮仅 3 处实现、后端白名单 10 个；结论 **PASS**，详见 `docs/view-detail-menu-analysis.md` 第 13 节。
  - 当前本地 MySQL `sys_base_menu_btns` / `sys_authority_btns` 仍为 0 行（T2 未写库）；下次服务启动后自动落库 10 个按钮 + 23 条角色授权。
- 本机数据库现有 `sys_base_menu_btns` / `sys_authority_btns` 均为 0 条，本次为全新增量，不冲突。

## 后续待办

- 部署/重启服务后执行 `docs/view-detail-menu-analysis.md` 第 8.5 节 SQL，确认：`sys_base_menu_btns` 10 行、`sys_authority_btns` 23 行、非清单菜单 view 按钮为 0；随后按第 10 节做页面/权限可见性验收。
- 预先存在的 `TestDeviceMasterExcel` sqlite 单连接死锁另行立项修复（根因：`service/energy_types.go:20` 在事务内使用 `global.GVA_DB`，非本次改造范围）。
- 若后续把采购/销售单据授权给业务角色，复用 `docCrud` 的通用查看能力，并单独为对应菜单建立 `view` 按钮权限。

## 更新规则

- 同一需求始终维护在同一个文件中
- 新信息优先补充到对应段落，不要另起一份重复记录
- 只有需求状态变化时，才在 `active/` 与 `done/` 之间移动文件
