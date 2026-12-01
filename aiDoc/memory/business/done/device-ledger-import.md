# 甲方设备台账数据导入（两份 Excel → 能碳平台设备台账）

## 基本信息

- 提出日期：2026-11-23
- 当前状态：`done`（数据已入库并通过独立质检，未部署）
- 需求类型：数据迁移/导入（前置主数据 + 设备台账），不改动业务代码
- 优先级：高
- 需求文件：`aiDoc/memory/business/done/device-ledger-import.md`

## 用户原始意图摘要

把甲方两份大型设备台账 Excel（`湖北隆桥硅材料设备台账总表.xlsx1.xlsx`、`硅油、环保、原料成品设备润滑台账.xlsx`）解析、去重后导入能碳平台「主数据 - 设备台账」；两个文件含大量嵌入图片，必须按工作表流式解析、禁止整本加载图片。

## 影响范围

- 后端：仅数据层（`ent_department`、`ent_area`、`mdm_supplier`、`ent_device`），未修改任何 Go 代码
- 前端：无改动；复核页面 `#/layout/chemMdm/energyDevice`
- 文档：`business/甲方的数据/analysis/` 下交付报告、映射方案、质检报告等
- 插件 / 模块：`server/plugin/energy` 的「主数据 - 设备台账」

## 涉及对象

- 表：`ent_department`、`ent_area`、`mdm_supplier`、`ent_device`
- 脚本：`business/甲方的数据/scripts/import_master_data.py`、`import_equipment.py`
- 页面 / 接口：设备台账页；`/api/energy/device/list`

## 已确认约束（用户口径）

- 设备状态统一 `运行`；日运行 12.00 h；维保周期 120 天；负载系数由设备编号 md5 派生到 0.60–0.90（可复现，非实测）。
- 能耗类型：有额定功率→电；无功率先查「蒸汽」再查「水」；都无→电。其中「水」做了换热介质消歧（循环水/冷却水不算水耗），结果 电 924 / 蒸汽 34 / 水 13。
- `device_class`、`device_type`、`serial_no` 按用户要求留空，不写入正式字段。
- 备注 = 源表「具体参数」全文（≤255）；数量 > 1 时追加「；数量：N」。
- 部门 5 个：LHCJ 联合车间 / GYCJ 硅油车间 / HBCJ 环保车间 / YLCJ 原料成品车间 / FXCJ 分析中心（分析中心用于承接「其他」工作表仅有的 1 台设备）；区域 5 个与车间同名，车间内部区域（263/01、罐区一、污水…）写入设备 `location`，不另建区域主数据。
- 区域面积源表无数据，`area_m2=1000.00` 占位（平台要求 > 0），已在 `remark` 标注待补。
- 编号规则：联合/硅油=设备类别-设备位号；环保=去掉位号重复的类别前缀；原料成品=完整位号；缺位号用 `车间代码-OTH-序号` 临时编号；跨车间重号按 联合→硅油→环保→原料→其他 保留首个、后续加 `-GY/-HB/-YZ/-FX`；表内重号加 `-1/-2`。
- 平台内置「设备导入」只有 14 列，缺 `serial_no/commission_date/location/maintain_cycle`，因此本次走直连库单事务写入（REST API 亦可）。
- 只做 INSERT/SELECT：不删除、不更新原有部门/区域/供应商与 12 台演示设备。

## 当前进展（2026-11-23）

- 解析：file1 971 行 / file2 969 行；file2 全部为 file1 跨文件重复（943 组完全一致、26 组有差异，以 file1 为准），去重基准 971 台/套。
- 前置主数据：部门 +5、区域 +5、供应商 +66（GYS007–GYS072），现有 12/11/72；原有 19 条 `(id, code, name)` 未变。
- 设备导入：971 条单事务入库，0 跳过 0 失败；全库 983 台 = 原有 12 台演示设备 + 新增 971 台（按部门 550/163/128/129/1）。
- 质检（t6）：PASS；50 条抽查 650 项 + 全量 971×18=17,478 项 0 不一致；页面与接口 total=983 正常。
- 备份：`/opt/energy-local/backup/gva-before-device-import-20261123215932.sql`（仓库外，1,106,932 字节，含 Dump completed）；回滚脚本 `analysis/rollback_device_import.sql`（971 个编号，已在事务内试跑验证）。

## 后续待办

- 补 5 个区域实测面积（占位值会影响能耗强度与分摊）。
- 与甲方确认 2 个编号语义：`B-O-101` → 是否 `BO-101`、`K-T-101A~D` → 是否 `KT-101A~D`（质检 Q-01/Q-02）。
- 补 584 条设备的额定功率、26 条厂商、41 条型号。
- 决定是否清理 12 台演示设备（`RF-001`…`HV-001`）。
- 确认 3 组疑似同一供应商是否合并（合并后 63 条）、数量 > 1 是否按台拆分。
- 设备分类/设备类型/出厂编号后续单独维护。

## 关键产物

- 交付报告：`business/甲方的数据/analysis/交付报告.md`
- 映射方案：`business/甲方的数据/analysis/mapping_spec.md`
- 质检报告：`business/甲方的数据/analysis/qa_report.md`
- 数据集：`analysis/equipment_import.csv`（971 行）、`analysis/master_data_plan.csv`（76 行）
- 导入结果：`analysis/import_result.json`、`analysis/import_run.log`、`analysis/master_data_ids.json`
- 回滚：`analysis/rollback_device_import.sql`
- 脚本：`business/甲方的数据/scripts/import_master_data.py`、`import_equipment.py`

## 线上生产库导入与核验（2026-11-24）

- 线上目标：`129.204.53.183:13306/gva`（MySQL 8.0.46），系统地址 `http://129.204.53.183:9005`。
- **导入执行方**：`maintenance-import-prod` 团队（2026-11-24 12:25:06~12:25:40）。设备新增 970、复用 C-901 1 台，最终 `ent_device` **971**；`ent_department` **35**（新增 FXCJ 分析中心 id=42）、`ent_area` **25**（新增 GY265 id=41、FXQY id=42）、`mdm_supplier` **50**（不变）。
- **本团队角色**：t1 只读盘点 → t2 映射方案 → t3 导入数据集 → t4 因并行团队同批导入风险被队长 HOLD（仅备份 + dry-run，**未写线上库**，任务 blocked）→ t5~t7 取消 → t8 独立核验 → t9 交付报告。本团队**未对线上库执行任何 INSERT/UPDATE/DELETE/DDL**。
- **核验结论 PASS**（t8 `qa_report_final.md`）：971 个 code 与本地 `device_code_plan.csv` 一一对应（缺失/多余/重复/软删除均 0）；970 台设备 13 字段零差异；C-901 原记录保留（id=1、created_at=updated_at=2026-11-18 16:12:41.264，load 0.750 / duty 8.00 / remark、location 空，按用户决定不覆盖）；部门分布 29:550、28:163、24:129、30:128、42:1；API `GET /api/energy/device/list` total=971。
- **非阻断差异（7 项）**：N1 `device_class` 按用户口径未填（后续如需要可用 `device_class_optional` 按 `final_code` 补录，需用户确认，非导入缺陷）；N2 三效/503→HB01、冰机房→CP10 属区域粒度合并；N3 `YZ-OTH-01/04/05` 实际落 CP01 而计划 CP03（唯一实质偏差，待确认，勿直接改库）；N4 C-901 四字段差异按用户决定保留；N5 分析中心实际新建 FXCJ/FXQY 优于计划；N6 源数据缺失与本地一致；N7 qty 未落库按约定说明。
- **备份/回滚**：主备份 `/opt/energy-local/backup/gva-prod-before-maintenance-import-20261124121445.sql`（644,894 字节，sha256 `9485bfd155ba683b52aded2e23d44249053d9842d1d68239e96fde751724b36d`，含 Dump completed，早于 12:25 apply）；回滚脚本 `analysis/production/rollback_production_import.sql`（13 条 DELETE，覆盖 970 台新增设备且排除 C-901，事务内试跑通过）。
- **警告**：严禁使用 `analysis/rollback_device_import.sql`（本地 t5 批次，`DELETE ... code IN (...)` 含 `C-901`，线上执行会误删真实设备）。
- **交付报告**：`business/甲方的数据/online_analysis/交付报告_线上_核验.md`（结论以 t8 `qa_report_final.md` 为准）。

## 更新规则

- 同一需求始终维护在本文件中
- 新信息优先补充到对应段落，不要另起一份重复记录
- 只有需求状态变化时，才在 `active/` 与 `done/` 之间移动文件
