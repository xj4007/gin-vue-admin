# 设备状态列表分页与筛选

## 基本信息

- 提出日期：2026-12-01
- 当前状态：`done`（本地构建并验证）
- 需求类型：列表交互改造（设备管理 / 设备状态）
- 优先级：中（原列表一次性加载 500 条，页面只能靠滚轮长距离滚动）
- 需求文件：`aiDoc/memory/business/done/dev-status-pagination.md`

## 用户原始意图摘要

「设备状态」菜单的列表没有右侧滚动条，只能一直用滚轮往下滚；希望改成和其他列表一样的分页样式，并新增「类型」「安装位置」两个筛选条件。

## 影响范围

- 前端：`web/src/plugin/energy/view/dev/status.vue`
- 后端：`server/plugin/energy/api/master.go`（`filterDeviceList` 增加 `location` 模糊筛选）、`server/plugin/energy/api/master_excel.go`（导出接口 Swagger 注释）
- 文档：`aiDoc/frontend-backend/boundary.md`
- 插件 / 模块：energy 插件

## 涉及对象

- 模块：能源与设备 → 设备管理 → 设备状态
- 接口：`GET /energy/device/list`、`GET /energy/device/all`、`GET /energy/devStatusLog/list`
- 页面：`web/src/plugin/energy/view/dev/status.vue`
- 配置：无

## 已确认约束

- 「设备状态」页签和「状态流水」页签都使用统一 `gva-pagination` 样式，页大小 `10 / 20 / 50 / 100`，查询时回到第一页。
- 「类型」筛选字段为 `deviceType`（与列表「类型」列一致）；「安装位置」筛选字段为 `location`，使用 LIKE 模糊匹配。
- 状态流水页签的设备下拉和流水行设备名回显使用 `/energy/device/all` 全量设备，不能复用分页后的设备列表。

## 当前进展

- 已完成前端分页、类型/安装位置筛选、重置按钮、状态流水分页；表格列增加 `show-overflow-tooltip`，避免型号/名称换行把表格撑高。
- 后端 `filterDeviceList` 新增 `location` 参数，`device/export` 同步支持；未改数据库结构与数据。
- 验证：前端 `npm run build` exit 0；本地 API 验证 `device/list` 总数 983、`location=联合车间 263/01` 为 89 条、`deviceType=动力设备` 为 6 条；Playwright 页面验证两个页签分页均正常（状态流水 68 条），筛选结果与接口一致。

## 后续待办

- 无。线上生产环境如需发布，按既有流程重建 web 镜像；后端仅 `master.go` / `master_excel.go` 变更，重建 server 后仅重启 `energy-server` 容器。
