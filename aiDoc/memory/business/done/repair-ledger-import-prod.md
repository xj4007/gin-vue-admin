# 维修台账线上导入（隆桥 9~10 月维修台账 → dev_repair_order）

## 基本信息

- 提出日期：2026-11-25
- 当前状态：`done`（9~10 月 68 条已写入线上生产库并通过独立质检/评审/页面集成验收；11 月待客户补数据）
- 需求类型：业务数据导入（前置主数据补建 + 维修单），不改业务代码
- 优先级：高
- 需求文件：`aiDoc/memory/business/done/repair-ledger-import-prod.md`

## 用户原始意图摘要

把甲方《隆桥维修台账-2026.10.xlsx》的设备维修记录按能碳平台 `dev_repair_order` 契约映射后导入**线上生产库** `129.204.53.183:13306/gva`，缺失设备按前置关联数据补建，并在页面/看板可查、可回滚。

## 影响范围

- 后端：仅数据层（`dev_repair_order` +68、`ent_device` +29），未修改任何 Go 代码；未写 `dev_status_log`、`dev_predict_rule`
- 前端：无改动；复核页面 `#/layout/energyDev/dev/devRepair`（组件 `plugin/energy/view/dev/repair.vue`）、设备驾驶舱 `devDashboard`、3D 驾驶舱 `bi`
- 文档：`business/甲方的数据/analysis/repair/` 下规范、数据集、质检、评审、交付报告
- 插件 / 模块：`server/plugin/energy` 的「能源与设备 → 设备管理 → 设备维修」

## 涉及对象

- 表：`dev_repair_order`、`ent_device`、`ent_department`、`ent_area`
- 接口：`/api/energy/devRepair/list|find`、`/api/energy/device/all`、`/api/energy/dashboard/device`、`/api/menu/getMenu`
- 脚本：`business/甲方的数据/scripts/` 下 `parse_repair_ledger.py`、`build_repair_dataset.py`、`import_repair_orders.py`、`validate_repair_import.py`、`verify_repair_import_independent.py`、`accept_repair_delivery.py`
- 页面：设备维修列表（9 列）、设备驾驶舱「故障统计 TOP」

## 已确认约束（用户口径）

- 单号 `WX` + 故障日期 `yyyyMMdd` + 3 位当日序号（例 `WX20260901001`），全局唯一。
- 报修时间取源「故障时间」（源表仅日期 ⇒ 补 08:00–17:00 确定性随机时分，种子由源文件 sha256 + 固化戳派生，可复现）；修复时间同日报修后 30–480 分钟、不跨天；`down_minutes` = 分钟差。
- 映射：故障类别 ← 源「故障原因」、故障现象 ← 源「故障情况」、故障原因 ← 源「故障分析」、处理措施 ← 源「维修情况」、费用 ← 源「维修费用」（`'/'` 记 0，仅有预计金额的 6 条写入 `remark`）；状态统一「已修复」；源表现场照片系统无字段，不导入。
- 设备匹配以**线上 `ent_device` 为基准**，位号规范化 + 名称 + 车间三重校验；匹配不上按前置关联数据补建设备（同车间同名复用一台、编码不冲突），**禁止强行挂靠无关设备**。
- 线上导入必须支持 dry-run、mysqldump 备份门禁（含 `Dump completed` + sha256）、单事务、幂等、可回滚；独立质检与评审通过后才交付。
- 范围：只写线上库；不改 server/web 源码；不导入本地库；不覆盖线上既有部门/区域/设备/维保数据。

## 当前进展（2026-11-25）

- **范围事实**：源 xlsx 只有「9月」「10月」两张数据工作表，**无 11 月表**；9月表 31 行 + 10月表 37 行 = 68 条，故障日期 2026-09-01~2026-10-25；按 `report_at` 月份 9月 35 / 10月 33（表名是登记月，非故障月）。
- 线上结果：`dev_repair_order` 0 → **68**；`ent_device` 971 → **1000**（补建 29 台：GY-WX-01~10 / LH-WX-01~14 / HB-WX-01~04 / YZ-WX-01）；费用合计 **155,332.00 元**（61 条数值 + 7 条 `'/'` 记 0，其中 6 条另有预计金额合计 29,336 元留存备注）；停机 35~477 分钟、合计 17,462 分钟；状态 68/68 已修复；68 行引用 52 台设备（34 行命中既有 23 台 + 34 行补建 29 台）。
- 跨车间同号按「车间优先」化解：`P104B`→环保 `P-104A/B`、`265-P-403B`→硅油 `P-403A/D`、`501一p一01A`→`501-P-01A/B`；多联体位号展开（`P-1504AB`、`P-101B/D/F/H/J`）。
- 安全门禁：备份 `analysis/repair/backup/gva-prod-before-repair-import-20261125155145.sql`（1,297,488 B，sha256 `b7dd193f…e1ad`，含 `Dump completed`，dump 反证导入前 0 单/971 台）；dry-run 零残留；单事务；重复 `--apply` 0 新增；`rollback_repair_import.sql` 事务内试跑恢复 0/971 后 ROLLBACK 无痕。
- 质量链：t4 独立质检 51 项（49 通过 / 2 警告 / 0 失败）、t5 评审 `verdict=pass` findings=0、t6 页面与看板集成验收 **30/30 PASS**（`acceptance_evidence.json`）：列表 68 条、9 列逐行=库（612 项 0 差异）、设备名全可解析、翻页 7 页无重复、日期/状态/设备/关键字筛选与库一致、驾驶舱 faultTop 10 行（次数/停机h/费用/设备名）与库内聚合逐项一致、`totalDevices=1000`。
- 非阻断观察（页面口径，未改源码）：N-01 区间报修 KPI 与 N-02 费用按 `faultTop LIMIT 10` 汇总（24 次 / 78,168 元 ≠ 全量 68 次 / 155,332 元）；N-03 看板默认「近 30 天」而台账为 9~10 月，默认读数 0；N-04 编辑弹窗「故障类别」下拉为内置 5 项、不含台账 6 类（编辑保存会改类别）；N-05 faultTop 无并列兜底排序；N-06 `dev_predict_rule` 0 条导致预测面板为空。另有 O-01 `WX20261002001` fault_desc 空白码位规范化（可见文本零差异）。

## 后续待办

- 等甲方提供「11 月」台账（或 11 月新文件）后按同一套脚本增量导入（按 `code` 幂等）。
- 与甲方确认是否把「故障类别」改为数据字典可维护项（需授权改 `web/src/plugin/energy/view/dev/repair.vue`）。
- 与甲方确认是否需要由维修单反推 `dev_status_log` 与配置 `dev_predict_rule`（影响运开率/故障时长/预测提醒读数）。
- 29 台 `-WX-` 补建设备待与正式设备台账合并（区域兜底 25 台置信低）；如需严格逐字节一致需授权一次 UPDATE（O-01）。
- 交付培训需说明：查看本批数据要把日期切到 2026-09-01~2026-10-31。

## 关键产物

- 交付报告：`business/甲方的数据/analysis/repair/交付报告-维修台账线上导入.md`
- 规范与数据集：同目录 `requirements_spec.md`、`repair_rows.csv`、`device_match_report.csv`、`new_device_plan.csv`、`repair_orders_import.csv`、`new_devices_import.csv`
- 运行与校验：`import_summary.md`、`import_result.json`、`import_run.log`、`validate_repair_import_report.json`
- 质检 / 评审 / 验收：`qa_report.md`、`verify_repair_import_evidence.json`、`review_report.md`、`review_summary.json`、`acceptance_evidence.json`
- 备份与回滚：`backup/gva-prod-before-repair-import-20261125155145.sql`(+`.sha256`)、`rollback_repair_import.sql`
- 导入前快照：`_raw/ent_device_snapshot.csv`

## 更新规则

- 同一需求始终维护在本文件中
- 新信息优先补充到对应段落，不要另起一份重复记录
- 只有需求状态变化时，才在 `active/` 与 `done/` 之间移动文件

---

## 修复记录（2026-11-25，N-04 故障类别下拉）

- 问题：设备维修页编辑弹窗「故障类别」下拉为内置 5 类（机械故障/电气故障/液压故障/控制故障/其他），与台账 6 类不一致；编辑历史维修单时下拉为空，直接保存会改掉故障类别。
- 修复：`web/src/plugin/energy/view/dev/repair.vue`
  - `FAULT_TYPES` 改为 `['磨损老化','电气仪表','操作原因','工艺原因','设备腐蚀','维护保养']`；
  - `faultType` 字段追加 `allowCreate: true`（`masterCrud` 的 select 已内置 `filterable`，支持自定义输入；未改组件/后端/字典）。
- 构建：`cd web && npm run build` exit 0，产物 `web/dist` 完整（新 repair chunk `087AC4D233B64EB0repair.Bf6V6Dhq.js`）。
- 发布：2026-11-25 18:00~18:02 发布到 `129.204.53.183:9005`（`/www/dk_project/dk_app/gva`，compose project `energy`）；仅重建 `energy-web` 容器，server/mysql/compose 配置未动；发布前备份旧静态、旧镜像 tag 与旧 `repair.vue`。
- 自检：首页与 repair/masterCrud/maintainPlan/checkItem chunk 均 200；新 repair chunk 含台账 6 类与 `allowCreate`；`/api/energy/devRepair/list` total=68 且与库内一致；维保计划/检查项列表 API 正常。
- 回滚：见 `business/甲方的数据/analysis/repair/deploy_repair_vue_log.md`（旧镜像 tag `energy-web:before-repair-dropdown-20261125-180040`，静态备份 `backup/web-dist-before-repair-dropdown-20261125-180040.tar.gz`）。
- 结论：N-04 已修复并发布，状态关闭。
