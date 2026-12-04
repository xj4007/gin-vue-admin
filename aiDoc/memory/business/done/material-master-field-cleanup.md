# 物料主数据字段清理与化验指标空值展示

## 基本信息

- 提出日期：2026-12-03
- 当前状态：`done`
- 需求类型：主数据页面字段调整
- 优先级：普通
- 需求文件：`aiDoc/memory/business/done/material-master-field-cleanup.md`

## 用户原始意图摘要

物料主数据菜单删除「安全库存」字段；纯度%、pH、水分% 未填时显示「—」而不是 0。

## 影响范围

- 后端：`server/plugin/energy/service/master_excel.go`（物料导入模板、导入、导出去掉「安全库存」列）
- 前端：`web/src/plugin/energy/view/chem/material.vue`（列表与表单删除安全库存；三个化验字段空值格式化；编辑时未填回显为空）
- 文档：`docs/operations-manual.md`
- 插件 / 模块：energy 主数据

## 涉及对象

- 模块：物料主数据（`chemMaterial`）
- 接口：`/energy/material/*`（主数据 CRUD 契约不变）、`/energy/material/importTemplate|import|export`
- 页面：`主数据 → 物料主数据`
- 配置：无

## 已确认约束

- 历史数据里这三个化验字段的「未填」在 `mdm_material` 中是 `0`（decimal 列，没有 NULL），前端按业务口径把 `0` 视为未填显示「—」
- 「安全库存」只从物料菜单和物料 Excel 中移除；`mdm_material.safety_stock` 列与库存汇总的低库存标记保留，避免历史数据丢失
- 空值占位符沿用页面现有「—」，与其它空值展示保持一致
- 编辑物料时，这三个字段为 0 时回显为空；留空保存仍会按后端 `float64` 落成 0，列表继续显示「—」

## 当前进展

- 2026-12-03：前端列表/编辑弹窗去除安全库存字段；三个化验字段加 `formatter`（未填/0 → 「—」），编辑表单 `default: null` + `onFormOpen` 归一化 0 为空
- 2026-12-03：物料 Excel 表头、导入、导出去掉「安全库存」，`master_excel_test.go` 断言同步更新，`go test ./plugin/energy/api -run TestMaterialMasterExcel` 通过
- 2026-12-03：临时构建到 `/tmp/energy-verify` 并用 Playwright 登录本地环境复核：列表无安全库存列，未填化验指标显示「—」，编辑弹窗无安全库存且三个数字框为空
- 2026-12-03 15:43–15:52：用户部署线上 `129.204.53.183:9005` 后复核通过：列表表头无「安全库存」（共 162 条），未填显示「—」，已填纯度（三甲A=98）正常显示，编辑弹窗无安全库存且三个数字框为空；下载导入模板/导出 Excel 表头均为 11 列（无安全库存），空模板导入返回「Excel 没有可导入的数据」，证明前后端均已更新

## 后续待办

- Excel 导出中未填的纯度/pH/水分仍写 `0`（列表展示已按「—」处理）；若需要导出同样留空/显示占位符，需再改 `ExportMaterialExcel`

