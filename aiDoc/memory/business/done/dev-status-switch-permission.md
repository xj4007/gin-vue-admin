# 设备状态「切换状态」按钮权限修复

## 基本信息

- 提出日期：2026-12-04
- 当前状态：`done`（2026-12-04 08:43 已部署线上并验证通过）
- 需求类型：权限缺陷修复（设备管理 / 设备状态）
- 优先级：高（角色已失去接口权限，但页面仍展示可点击按钮，点开表单提交才报「权限不足」）
- 需求文件：`aiDoc/memory/business/done/dev-status-switch-permission.md`

## 用户原始意图摘要

线上「设备状态」菜单：取消 [隆桥]（`admin_test`，角色 1000）对应角色的【切换状态】按钮权限后，
该用户打开设备状态页面时按钮应隐藏，而不是仍可点击打开表单、提交时才提示「权限不足」。

附带要求：所有含【操作】字段的列表都要有【查看】按钮，设备状态也在内；检查该菜单是否已有【查看】。

## 影响范围

- 后端：`server/plugin/energy/initialize/action_button.go`（新增）、`view_button.go`、`menu.go`
- 后端测试：`server/plugin/energy/initialize/action_button_test.go`（新增）、`view_button_test.go`
- 前端：`web/src/plugin/energy/view/dev/status.vue`
- 数据库：`sys_base_menu_btns`（`devStatus` 新增 `view/查看` 与 `switchStatus/切换状态`；另按「所有含操作列」口径新增 33 个共享组件菜单的 view）、
  `sys_authority_btns`（view 按菜单角色补齐；switchStatus 按接口权限播种）
- 文档：`aiDoc/memory/business/active/view-detail-buttons.md`、`docs/view-detail-menu-analysis.md`
- 插件 / 模块：energy 插件 → 设备管理 → 设备状态

## 涉及对象

- 页面：能源与设备 → 设备管理 → 设备状态（`plugin/energy/view/dev/status.vue`，menu 76）
- 接口：`POST /energy/dev/switchStatus`、`GET /energy/devStatusLog/list`、`GET /energy/device/list`、
  `GET /energy/device/all`、`GET /energy/department/tree`、`GET /energy/area/all`
- 角色：888（管理员）、1000（能源系统管理员，隆桥 `admin_test`）、1002（设备工程师）
- 权限点：`view / 查看`、`switchStatus / 切换状态`

## 原因分析

1. **前端没有读取按钮权限**：`status.vue` 的操作列直接渲染「切换状态」按钮，未使用
   `useBtnAuth()`（`route.meta.btns`），所以角色被取消权限后按钮仍显示。
2. **「切换状态」根本没有按钮权限点**：`sys_base_menu_btns` 里只有上一轮查看改造创建的
   `view/查看`，没有 `switchStatus`；用户实际是在角色管理的「接口权限」里取消了
   `POST /energy/dev/switchStatus`，casbin 已拦截，但页面无感知。
3. **缺少「查看」**：T1 分析曾以「已有状态流水页签」为由判定设备状态不需要查看；
   按最新「所有含操作列的列表都要查看」口径需要补齐。

## 实现约定

- 新增按钮权限点 `switchStatus`（desc=切换状态），与真实写接口 `POST /energy/dev/switchStatus` 对应。
- 播种规则（仅在按钮首次创建或按钮无任何授权时执行，之后尊重角色管理里的人工勾选）：
  - 从 `casbin_rule` 读取拥有该接口权限的角色；
  - 与 `sys_authority_menus` 中拥有设备状态菜单的角色取交集后写入 `sys_authority_btns`；
  - 因此接口权限被取消的角色不会获得按钮权限，也不会出现「按钮可见但提交被拒」。
- 前端：`切换状态` 受 `btnAuth.switchStatus` 控制；`查看` 受 `btnAuth.view` 控制；
  两者都无权限时整列操作列不渲染。
- `view/查看` 按钮加入 `viewDetailMenuNames`，启动时按菜单现有角色自动补齐授权。
- 查看弹窗只读展示设备台账全字段：编号/名称/类型/当前状态/部门/区域/厂商/型号/资产编号/
  投运日期/安装位置/维保周期/能耗类型/额定功率/负载系数/日运行小时/备注；不含保存或切换入口。

## 当前进展

- 2026-12-04：后端新增 `action_button.go`（幂等、单事务、软删恢复/重复清理复用
  `ensureMenuButton`），`viewDetailMenuNames` 追加 `devStatus`；新增 6 个 action button 单测，
  更新 view button 单测（10 → 11 个菜单、23 → 26 条授权）。
- 2026-12-04：按用户确认的「补齐 33 个共享组件列表」口径，`viewDetailMenuNames` 从 11 个扩到
  **44 个**；新增 `TestSyncViewButtonsCoversSharedComponentMenus`（33 个按钮 / 66 条授权断言）。
- 2026-12-04 08:43：线上部署完成。同步 6 个文件（`action_button.go`、`action_button_test.go`、
  `menu.go`、`view_button.go`、`view_button_test.go`、`status.vue`），重建
  `energy-server b41a8ac2b9f7` / `energy-web 76f4a1a2d3a7`，`energy-mysql` 未动；
  备份 `backup/devstatus-perm-20261204-0840/`（全库 373K + 按钮两表 + 源码 + 旧镜像 tag）。
- 2026-12-04：前端 `status.vue` 完成权限门控与查看弹窗；部门/区域名称映射接口失败时降级为「—」。
- 验证：
  - `go test -count=1 ./plugin/energy/initialize/` PASS；`go test -count=1 -skip '^TestDeviceMasterExcel$' ./plugin/energy/...` PASS；`go build ./...` PASS。
  - 前端 `npm run build` PASS、`npx eslint src/plugin/energy/view/dev/status.vue` 无告警。
  - 本地隔离后端（8890）模拟线上：删除角色 1000 的 `switchStatus` casbin 策略后重启，
    `sys_base_menu_btns` 生成 `view`(76) 与 `switchStatus`(76)；
    `sys_authority_btns` 中 `switchStatus` 只授给 888/1002，1000 没有。
  - `admin_test` 调 `POST /menu/getMenu`：`devStatus.btns = {"view":1000}`（无 switchStatus）。
  - Playwright：角色 1000 页面操作列只有【查看】，点击弹出「设备详情」全字段；角色 888 页面
    操作列有【查看】+【切换状态】，切换弹窗正常。截图：
    `docs/screenshots/dev-status-role1000-buttons-20261204.png`、
    `docs/screenshots/dev-status-role1000-detail-20261204.png`、
    `docs/screenshots/dev-status-admin-buttons-20261204.png`。
  - 角色 1000 调 `POST /energy/dev/switchStatus` 仍返回 `{"code":7,"msg":"权限不足"}`（接口保护不变）。

- 线上验证：`sys_base_menu_btns` 44 条 view + 1 条 switchStatus；`sys_authority_btns`
  view 132 条、switchStatus 2 条（888/1002）；admin_test 的 `devStatus.btns={"view":1000}`，
  Playwright 页面只有【查看】；admin 为 `{"switchStatus":888,"view":888}`，页面两按钮均出现；
  共享组件页「计量仪表」出现【查看】并正常打开详情；首页 200、无 panic。

## 后续待办

- 剩余 4 个自定义表格（部门管理、来料/过程/成品检验）仍缺【查看】，按本次确认口径暂缓；
  后续需逐页确认是否复用「成员 / 明细 / COA」等既有入口。
- 如需对 44 个菜单做全量 UI 点击验收，用 `admin_test` 重新登录后逐个菜单点【查看】；
  DB/API 与设备状态、计量仪表的 Playwright 抽验已完成。
