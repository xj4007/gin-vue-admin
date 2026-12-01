# 生产/质量/设备菜单列表按业务日期倒序

## 基本信息

- 提出日期：2026-11-27
- 当前状态：`done`（已部署线上 129.204.53.183:9005 并验证）
- 需求类型：列表排序修正（生产管理 / 质量管理 / 设备管理）
- 优先级：高（线上列表首屏无法反映最新业务）
- 需求文件：`aiDoc/memory/business/done/list-business-date-desc.md`

## 用户原始意图摘要

线上「生产计划、领料单、投料单、工单报工、生产入库单、成品检验、维保记录」七个菜单的列表数据排序不对，
应改为按各菜单的业务时间字段倒序（最新业务排在首屏）。

## 涉及菜单与业务时间字段

| 菜单 | 页面 | 接口 | 排序字段 |
| --- | --- | --- | --- |
| 生产计划 | `chem/mfgPlan.vue` | `/energy/mfgPlan/list` | `start_date` 计划开始日 |
| 领料单 | `chem/requisition.vue` | `/energy/mfgRequisition/list` | `req_date` 领料日期 |
| 投料单 | `chem/feeding.vue` | `/energy/mfgFeeding/list` | `feed_date` 投料日期 |
| 工单报工 | `chem/mfgReport.vue` | `/energy/mfgReport/list` | `report_date` 报工日期 |
| 生产入库单 | `chem/mfgInbound.vue` | `/energy/mfgInbound/list` | `inbound_date` 入库日期 |
| 成品检验 | `qa/final.vue`（共用 `qa/inspection.vue`） | `/energy/qaInspection/list` | `inspect_date` 检验日期 |
| 维保记录 | `dev/maintainRecord.vue` | `/energy/devMaintainRecord/list` | `execute_date` 执行日期 |

- 排序统一为 `<业务日期> DESC, id DESC`：同一天内后录入的记录排在前面。
- 生产计划另有 `end_date`（计划完成日），列表首屏排序按业务开始日 `start_date`。
- 单据的 `created_at` / `updated_at` 是系统时间，不作为业务排序依据。

## 实现约定

- 通用单据模块 `docOpts` 与基础 CRUD 模块 `crudOpts` 增加 `order` 配置，空值时保持原有 `id desc`；
  `CrudListOrdered` 只接收代码中的常量排序表达式，不接收用户输入。
- 三个生产单据（领料、投料、生产入库）和三个生产基础列表（计划、报工、维保）分别配置业务日期排序。
- 检验单列表由来料/过程/成品三个阶段共用，统一按 `inspect_date desc, id desc`；不改变各阶段筛选。
- 前端页面、接口字段、数据库结构与数据均未改动，刷新页面即生效。

## 验证与发布

- 本地：`go test ./plugin/energy/service -run TestCrudList` 通过；用独立端口实例逐菜单验证全量分页有序。
- 线上部署前：七个菜单首屏日期均非倒序（如生产计划以 9 月排在最前）。
- 线上部署后：七个菜单全量分页 `desc=True`、同日 `id desc=True`，其他生产/设备/质量接口抽查 `code:0`。
- 线上发布：仅同步 7 个 Go 文件，重建 `energy-server` 镜像并仅重启该容器；未改数据库、未重建 web。
- 发布前备份：`/www/dk_project/dk_app/gva/backup/sort-fix-20261127-120137/`
  （源码、镜像信息、容器信息、容器内旧二进制、旧镜像 tag `energy-server:before-sort-20261127-120137`）。

## 后续待办

- 其余单据菜单（采购/销售等）仍按 `id desc`；如需统一按业务日期排序，可在各路由补同样的 `order` 配置。
- 若后续需要点击表头切换升/降序，再在 `docCrud` / `masterCrud` 增加受控的排序参数，不能直接拼接用户输入。
