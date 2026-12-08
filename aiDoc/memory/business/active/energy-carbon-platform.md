# 能碳管理平台

## 基本信息

- 提出日期：2025-10（甲方提供 `business/2026--能碳管理平台_基础数据模板_v2(2).xlsx`）
- 当前状态：`active`
- 需求类型：新建业务平台（基于 gin-vue-admin）
- 优先级：高
- 需求文件：`aiDoc/memory/business/active/energy-carbon-platform.md`

## 用户原始意图摘要

基于 gin-vue-admin 开发一套能碳管理平台，覆盖能源/碳排数据管理、统计分析、报警、报表，并提供 3D 驾驶舱；交付标准是“客户拿到能对上需求、能演示”。

## 工艺路线工序步骤需求（2026-11-21）

- 标准时长、温度和压力可填写区间；客户样例包含「连续」、带单位的区间，温度也可直接输入文字。
- 工序设备类型需要有新增和编辑入口，优先在现有字典管理配置。

## 甲方模板 ↔ 系统模块映射

| 模板 sheet | 业务对象 | 说明 |
| --- | --- | --- |
| 1.企业基本信息 | 企业档案（单条） | 行业/规模/人数/联系人/电压等级/变压器台数/装机容量/面积拆分 |
| 2.部门信息 | 部门树 | 上级部门 → parent_id |
| 3.区域建筑信息 | 区域/建筑 | 归属部门、面积、区域类型；3D 厂区的数据源 |
| 4.人员信息 | 人员/责任人 | 工号、部门、职务；与 sys_users 关联 |
| 5.设备信息 | 设备台账 | 部门、区域、额定功率、设备类型 |
| 6.能源价格方案 | 价格方案 + 分时时段 | 电为复费率（尖/峰/平/谷），其他为单一费率 |
| 7.计量仪表信息 | 仪表台账 | 类型（电/水/气）、绑部门/区域/设备、安装位置 |
| 8.报警阈值配置 | 报警规则 | 用能/碳排（日/月/年上限）、设备（上/下限） |
| 9.排放因子配置 | 排放因子 | 能源类型 → 因子、单位、来源；需按生效日期版本化 |
| 11.光伏设备信息 | 光伏设备 | 仅有容量，缺发电量 |
| 12.每日用量数据 | 能源日用量 | **仅全厂合计 + 日期**，无部门/区域/设备维度 |
| 13.仪表板KPI目标 | KPI 目标 | 模板 `使用说明` 提到但实际缺表 |
| 14.系统配置 | 系统参数 | 同上缺表，可直接用 `sys_params` |

## 已确认约束

- 技术栈沿用 gin-vue-admin：Go(Gin) + Vue3(Vite) + MySQL，分层 `Router -> API -> Service -> Model`
- 统计口径以甲方模板为准，不做额外业务发明
- 3D 场景只做展示与下钻，不做真数字孪生（无 BIM/模型输入）
- **基础表复用 GVA 现有能力**（用户/角色/菜单/字典/参数/操作日志全部不重做）；甲方 Excel 中的人员、部门、角色信息仅作参考，不作为独立 CRUD 需求
- **GVA 2.9.2 没有部门模块**（已核实 `server/model/system/` 无 `sys_department`，`web/src/view/superAdmin/` 无部门页），因此 `ent_department` 是唯一自建的组织类基础表；人员用 `sys_users`，只建 `ent_user_dept`（user_id + dept_id + position）做归属映射
- 用量数据先按“全厂总量 + 面积占比分摊”，表已预留可空的 dept_id/area_id/device_id，升级不需迁移
- 3D 做 echarts-gl 立体图表 + 原生 three.js 厂区场景
- 设备异常报警只做配置界面占位，标注待仪表接入
- 部署形态：Docker Compose 私有化

## 模板存在的关键缺口（需甲方确认后才能定口径）

1. **用量数据颗粒度不足**：`12.每日用量数据` 只有日期 + 4 类能源总量，但报表要求按部门/区域/设备排名与占比。需确认是补录维度数据，还是总量 + 分摊系数。
2. **设备异常报警无数据源**：功率因数、电压、电流在模板中没有任何采集数据，只有“每日用量”。这 4 条阈值目前无法触发。
3. **复费率电费无法精确计算**：只有日总电量，没有分时段电量，尖峰平谷电费只能估算。
4. **蒸汽口径不一致**：价格方案按“元/吨”，排放因子按 `kgCO₂/kg`，用量表无蒸汽数据。
5. **生物质是否计入碳排**：模板给了 1.8 kgCO₂/吨 因子，但生物质常按碳中和处理；影响年度碳排总量口径。
6. **排放范围划分未定义**：需明确范围1（气/油/煤/生物质）、范围2（外购电/蒸汽），水按客户口径单列或归范围3。

## 当前进展

- 已完成需求与模板分析，输出功能清单、3D 方案选型与工作量估算
- 完整实施计划已落盘：`docs/energy-carbon-platform.md`
- **Phase 1 已完成并验证**：插件骨架、15 张表、部门树 CRUD + 删除保护 + 防成环、部门数据权限、7 个字典、8 条默认因子、三级菜单；后端 `go build` 通过、5 个单测通过、MySQL 8 真实建表通过、`vite build` 通过
- **Phase 2 已完成并验证**：企业档案/部门+成员/区域/设备/仪表/价格方案+分时时段/排放因子/KPI 目标 共 8 模块 CRUD；甲方真实模板一键导入（含预检）实测 126 行全部成功。实现上抽了通用层：后端 `api.MasterRoutes` 同时驱动路由与 Casbin 权限注册，`service/crud.go` 泛型 CRUD，前端 `components/masterCrud` 配置驱动列表页，8 个页面各只有一个 config 对象
- 已知：甲方模板的企业基本信息页「填写值」列是空的（示例在最后一列），导入不会带入企业档案，需在页面填写
- **Phase 3 已完成并验证**：用量批量录入（日期区间 × 能源类型的表格，upsert 覆盖）、用量明细 CRUD、光伏设备台账、光伏发电量批量录入（自用+上网不能超发电量）；新增 6 个单测，共 11 个全过
- 设计决定：原始用量表不套部门数据权限（当前只有一个维度），部门级权限留到 Phase 4 分析层分摊后再生效
- **碳相关业务已确认不做**：无碳核算/碳报告/排放范围/碳排分析页；`ent_factor` 只用于折标煤系数（CO₂ 列保留但不使用）；导入时跳过模板里 3 条「碳排放超标」报警规则；KPI 目标类型去掉碳排
- **Phase 4 已完成并验证**：能耗分析 + 费用分析 2 页（KPI 卡片、趋势双轴、能源构成饼图、部门/区域排名、费用构成、电价时段结构）；后端 5 个只读接口 `analysis/overview|trend|ranking|cost|target`。新增 7 个单测（加权均价 0.476、生物质 kgce/kg→吨 ×1000、聚合 tce/费用、部门分摊含子部门、排名合计等于全厂、同比 +25%、趋势按月分组），共 18 个全过
- 分析层设计：`analysis/tou`（尖峰平谷电量）**不做** —— 只有日总电量，算不出分时电量，不编造数据，只展示电价时段结构与加权均价
- **Phase 5 已完成并验证**：报警规则 CRUD（用能超标/设备异常）、报警记录列表与处理流程（确认/处理/关闭）、手动扫描接口、每天 00:10 的 cron 扫描；新增 7 个单测，共 26 个全过
- 报警范围收窄：只扫「用能超标」；设备异常规则可配但永不触发（列表标「未接入数据源」）；**邮件通知不做**（私有化无 SMTP），通知只做站内；顶部全局铃铛需改 GVA 公共 header，放 P7 大屏里展示
- **Phase 6 已完成并验证**：报表中心（月度能耗按部门/区域、年度能耗、能源审计表）+ Excel 导出；后端 `service/report.go` 用统一的 `ReportTable` 结构，页面与导出共用一份数据；新增 5 个单测（含“导出后重新打开 xlsx 逐层校对标题/表头/数据/合计行”），共 31 个全过
- **Phase 7 已完成并验证**：2D 大屏 `view/screen/index.vue`（1920×1080 定宽 transform 缩放、KPI 2×2、能源构成饼、光伏、超大 tce 数字、趋势双轴、目标进度条、部门排名、报警轮播高亮、30s 自动刷新、screenfull 全屏）；后端 `dashboard/kpi` 一个接口取回全部区块；新增 4 个单测，共 35 个全过
- **Phase 8 已完成并验证**：3D 厂区（原生 three.js，动态 import 隔离成独立 chunk 557KB；楼块由面积÷楼层反推、按区域类型着色、屋顶光伏呼吸、能源流向粒子、点击下钻、WebGL 不可用降级提示）+ 厂区布局页（10×10 网格点击摆放）+ `dashboard/map3d`、`area/saveLayout` 接口；新增 4 个单测，共 39 个全过
- 3D 重要结论：**楼块不能按能耗强度着色** —— 面积占比分摊下强度是常数（=全厂能耗/总面积），会全片同色。改按区域类型着色，强度仅作数字展示；不做 echarts-gl 避免多一套 3D 技术栈
- **Phase 9 已完成并验证**：24 个月演示数据生成器（固定种子可重现 / 周末×0.75 / 夏×1.15 冬×1.10 / 光伏日照曲线 / 3 个故意超阈值日 / 自动补演示光伏与年度 KPI 目标）、Docker Compose 私有化部署（mysql+server+web，`docker compose config` 校验通过）、交接文档 `deploy/energy/README.md`（部署/初始化/导入/演示数据/运维/口径说明/已知限制）；新增 3 个单测，共 42 个全过
- 部署关键约定：`deploy/energy/server/config.docker.yaml` 以**卷挂载**且初始 mysql 段为空，首次启动必须走 GVA 初始化页（填 host=`mysql`），否则不会建表也没有 admin 账号。备份时要连这个文件和 `energy_server-uploads` 卷一起备。
- **P18 已完成并验证（2026-11-08）**：admin 专属「模拟数据」菜单（角色 888 才可见，admin_test 的 68 个菜单/接口授权不变）。页面按任意时间范围（≤24 个月、结束日≤今天）清空并重建业务单据/流水，补齐计划/领料/报工/退料/联副产品、来料检验物料行、光伏、设备状态/维保/维修/预测规则、历史报警和成本；主数据只补不删。后端新增 `simulation/preview|generate`，handler 二次校验 888；生成器按域使用独立随机种子，同一 seed 可复现。实测 6 个月数据约 10 秒生成、0 跳过批次，`go test ./plugin/energy/...` 全过，admin 菜单 114→115、admin_test 68 不变。
- **2026-11-11 现场 bug 修复**：仪表盘「常用功能」生产计划/生产工单/检验单的旧路由名（mfgPlan/mfgWorkOrder/qaInspection）对齐到 chemMfgPlan/chemMfgOrder/qaFinal 并加旧名兜底；工作台待办路由同步；报表中心导出修正 Axios blob 响应取值（之前把 response 对象塞进 Blob，Excel 只有一行 [object Object]）；用量录入新增表单「单位」字段 span 24，提示文字不再被半宽输入框截断。
- **2026-11-11 第二轮 bug 修复**：生产工单编辑表单补 `bom`/`route` 远程选项源（配方/工艺回显名称、下拉有数据）；生产计划下达弹窗增加可编辑的下达数量（后端 genOrders 增加 qty 参数并校验≤剩余量），补 `device` 选项加载器；成品/过程检验列表按阶段隐藏供应商列；检验相关提示统一到「来料检验/过程检验/成品检验」三个实际菜单名，并把三页说明补上「检验结果在本页录入并判定」。
- **2026-11-12 第三轮 bug 修复**：报表中心「能源审计」导出改走 `writeOrExport`（原接口固定返回 JSON，前端把「获取成功」当错误）；能碳驾驶舱左侧 KPI 网格去掉写死的 190px 高度（4 张卡片实际约 220px，第二行溢出压到「能源构成」卡片），改为按内容自适应。
- **2026-11-17 第四轮 bug 修复**：生产工单编辑按物料自动带出启用中的配方/工艺路线（物料变更时重置关联）；联副产品「成本分摊系数」字段改为整行并加宽标签；来料检验采购订单由下拉改为手填单号 `purOrderNo`；报表中心隐藏采购/销售/库存结存三个 tab；维保计划新增车间字段及筛选，状态按上次执行/下次到期自动切换（执行后未到期=已执行，未执行或已到期=待执行），老数据按设备归属回填车间。
- **2026-11-17 第五轮功能完善**：来料检验新增「选择物料」弹框（物料列表 + 关键字/类别筛选，多选回填，替代难找的下拉）；维保计划操作栏新增「执行」跳转维保记录并预选计划；维保计划表单新增检查项明细子表（从检查项主数据列表多选回填）；新增「设备管理 → 检查项」主数据菜单及 `dev_check_item` 表；维保记录新增检查项实际值/是否合格/备注录入与查看，新增 `dev_maintain_plan_item`、`dev_maintain_record_item` 表；新接口与菜单同步授权给 1000/1002 角色。
- **2026-11-23 第六轮功能完善**：配方管理「配比明细」新增「选择物料」弹框（物料列表 + 关键字/类别筛选 + 多选回填，已添加/产出物料禁选），明细表增加「类别」列；配方投料类别从仅「原料」放宽到「原料/辅料/半成品」，成品和副产品仍禁止投料；`material/rawOptions` 支持 `categories` 多类别参数（兼容原 `category`），`bom/lines` 返回物料类别，`saveLines` 校验物料存在/类别合法并兜底单位；新增 4 个单测（物料类别池、辅料/半成品保存、成品/副产品拒绝、产出物/重复拒绝）。
- **2026-11-23 第七轮功能完善**：生产计划新增弹框的「产品」由下拉框改为「选择产品」弹框（产品列表 + 关键字/类别筛选 + 多选），每个勾选产品按行填写计划数量；保存时一个产品拆成一张计划并自动生成 `JH-年月-流水` 计划号（软删除的计划号不复用），编辑仍按单产品维护。新增 `mfgPlan/batchCreate` 接口并授权给计划相关角色，新增 1 个单测覆盖批量创建、整批校验与软删除计划号顺延。
- **九个阶段（P1~P9）全部完成**。本项目后续维护入口：实施计划 `docs/energy-carbon-platform.md`，现场手册 `deploy/energy/README.md`
- **2026-11-23 检查项数据导入**：依据甲方 7 张设备预检单（凉水塔/三效/冰机/压滤机/尾气吸收塔/智能仓库/焚烧）整理「设备管理 → 检查项」主数据，按「设备类型 + 预检部位」归并 38 个有效数据行 / 126 条最小检验内容为 **36 条检查项**（三效 3、冰机 5、凉水塔 6、压滤机 6、尾气吸收塔 5、智能仓库 5、焚烧 6），经 t4 评审 pass 后事务化导入 `gva.dev_check_item`（id 328–363，`attempted=success=36`、`skipped=0`、`failed=0`、无软删除，全程只 INSERT/SELECT）。导入前整库备份 `/opt/energy-local/backup/gva-before-check-item-import-20261123235825.sql`（1,553,504 字节，sha256 `c5d9e7df…d4cb2f`，尾部含 Dump completed）。回滚脚本 `business/甲方的数据/analysis/check_items/rollback_check_item_import.sql`（归档副本 `rollback_check_item_import_20261123235837.sql`）仅按本批 36 个精确 ID 删除，无全表操作。导入后 11/11 SQL 核对通过（name 唯一非空、长度 name≤34/standard_value≤85/remark≤85、逐列与 CSV 一致、remark 与覆盖矩阵一致、无软删除残留），前端 200、菜单 466 对 888/1000/1002 授权不变。完整报告：`business/甲方的数据/analysis/check_items/import_summary.md`
- **2026-11-24 线上检查项远程导入（t5）**：t4 评审 pass 后，对线上生产库 `129.204.53.183:13306/gva.dev_check_item` 执行正式导入。导入前 fresh 整库备份 `/opt/energy-local/backup/gva-remote-before-check-item-import-20261124130828.sql`（1,298,227 字节，sha256 `5adcdd54…6edb9c617`，尾部含 Dump completed，覆盖 108 张表），备份严格早于导入。因外部 `maintenance-import-prod` 任务已于 12:25 将本批 36 条写入（id 617–652，四字段 exact 一致），本次 `import_check_items_remote.py --apply` 仅执行一次，结果为 `newly_inserted=0 / skipped_existing=36 / conflicts=0 / failed=0 / committed=true`（before=after=52），属幂等全量跳过，未新增/未修改任何既有行。导入后核对：36 个 name 全部存在且与 remote CSV 的 name/standard_value/unit/remark 逐字段一致，name 唯一非空，长度合规（name≤34 / standard≤85 / unit=0 / remark≤85），无软删除残留。回滚脚本为 0 个本批新增 ID 的空操作说明（`rollback_check_item_import.sql`；t2 dry-run 回滚文件已归档 `rollback_check_item_import_dryrun_20261124115215.sql`），事务内 DELETE→count=0→ROLLBACK 预演通过；禁止删除 id 617–652（已被 plan_item/record_item 引用），整库回退只能用导入前备份。用户已有数据计数保持 35 部门 / 25 区域 / 50 供应商 / 971 设备 / 81 计划 / 133 计划项 / 83 记录 / 135 记录项不变；前端 `http://129.204.53.183:9005/` 返回 200、菜单 472 对 888/1000/1002 授权 3 行不变。完整报告：`business/甲方的数据/analysis/check_items_remote/import_summary.md`

- **2026-11-27 用量录入保存缺陷修复并上线**：修复「能源与设备 → 能源数据 → 用量录入」批量保存把既有行 `data_source` 覆盖为「手工」、氮气/空气单位清空的问题。`server/plugin/energy/service/usage.go` 改为空 `unit`/`data_source` 沿用原值（新增行才回退默认值），`server/plugin/energy/model/consts.go` 补 `EnergyAir`/`EnergyNitrogen` 且 `DefaultUnit` 返回 `m³`；新增 3 个回归单测，`go test ./plugin/energy/service` 与 `go build` 通过。2026-11-27 17:56–17:59 同步 2 个文件到线上 `/www/dk_project/dk_app/gva/server/plugin/energy/`，`docker compose build server` 重建 `energy-server`（镜像 `c416f81346b1`）并仅重启 server；`energy-mysql`/`energy-web`/数据未动，`ent_energy_daily` 522 行复核不变。部署前备份：全库 `backup/gva-before-usage-fix-20261127-1805.sql.gz`、旧源码/配置/`.env`、旧镜像 `energy-server:before-usage-fix-20261127-1805`。线上验证：容器 Up、`router register success`、首页/验证码 200；页面级保存回归因验证码策略未完成，需用户页面保存一次确认。完整记录 `business/甲方的数据/energy_usage_import/修复与部署记录_用量录入保存_20261127.md`。

- **2026-12-01 仪表盘数据修复并上线**：首页「生产计划达成率」原实现分子取区间内**全部**已审核生产入库产出、分母只取区间内**开工工单**的计划量，上月开工工单本月入库的产出被算进分子，线上显示 265%（按 11/1–11/30 为 258.2%，区间含 10/31 时 264.6%）。`server/plugin/energy/service/bi.go` 新增 `achieveQty`：分子改为经 `mfg_inbound.order_id` 关联工单、`achieveRate = achieveQty / planQty`；`outputQty` 保留为区间全部入库产出，供 BI「合格产出」和收率使用。另修月初边界：当前区间（end≥今天）把「区间内开工工单 + 当前在产工单」一起圈定，12/1 线上显示 33.6%（9 张在产，达成 2,320.34 / 计划 6,900），不再因为 11/1 开工工单掉出 11/2–12/1 区间而变成 0%；历史区间仍只按开工日圈定。首页「生产工单进度」产品列原查 `/energy/mfgProduct/all`，而化工改造后产品主数据已并入 `mdm_material`、`mfg_product` 为空表，故整列显示 `—`；改为查 `/energy/material/all` 并按 `ID` 映射 `name`，物料接口失败单独兜底不影响整页。新增 3 个回归单测（上月工单本月入库不计入、当前在产工单并入、历史区间不并入当前在产），`go test ./plugin/energy/service`、`go build ./plugin/energy/...`、`pnpm build` 通过。2026-12-01 09:03–09:24 部署线上 129.204.53.183：备份 `backup/gva-before-dashboard-fix-20261201-090312.sql.gz`（376K，Dump completed）、两份源码与 `.env`/config、旧镜像 tag `energy-server/web:before-dashboard-fix-20261201-090312`、二次修复前 `backup/bi.go-before-active-order-fix-20261201-092104`；重建 `energy-server`（最终镜像 `401cc28aaf9b`）与 `energy-web`，`energy-mysql` 未动。线上复核：11/2–12/1 为 0.3363、11/1–11/30 为 0.3189、9 月历史区间为 1.0；`/energy/material/all` 162 条，ID 131/128/52/2 对应 盐酸/正硅酸乙酯A/三甲A/精制硅油；headless 浏览器首页 KPI 33.6%、产品列全部有值。BI「平均收率」154.9% 是同一窗口错配的另一处表现，本次未改口径。

- **2026-12-01 大屏样式修复并上线**：`web/src/plugin/energy/view/screen/index.vue` 的「部门能耗排名」grid 改为 `left:8, right:56, top:16, bottom:8, containLabel:true`，长部门名「湖北隆桥硅材料有限公司」不再被画布左缘截断，x 轴数字也不再只露上半截；`web/src/plugin/energy/view/bi/index.vue` 的「设备状态」饼图半径 `40%/64% → 36%/58%`、圆心 `42% → 48%`、`labelLine 10/8`，顶部「待机」标签不再被画布上沿裁剪。仅重建 `energy-web`（`docker compose build web && docker compose up -d --no-deps web`），server/mysql 未动；发布前备份 `backup/web-dist-before-style-fix-20261201-002003.tar.gz`、旧镜像 tag `energy-web:before-style-fix-20261201-002003` 及两份旧源码 `.bak`。线上 1920×1080 截图复核两处均正常，首页/验证码 200。

- **2026-12-03 大屏统计区间修复并上线**：解决「能耗监控中心」「BI 数据驾驶舱」月初当月无数据时整屏全空、且 BI 头部写死近 30 天与能耗面板「本月」口径不一致的问题。后端 `dashboard/kpi` 新增 `latest=1`（不传仍按当月，首页工作台行为不变；`GetDashboardLatest` 取全厂总表最近有数据月份，一条数据都没有才回退当月），`service/dashboard.go` 新增 `latestEnergyMonth()` 并补 2 个单测。前端两个大屏头部加月份选择器（`el-date-picker type="month"`，深色样式 + 弹层 z-index 3000 高于大屏遮罩 2500）：`screen/index.vue` 未手动选月份时带 `latest=1`，默认显示 2026-11，可切到 2026-10 等；`bi/index.vue` 改为整屏月度口径，生产/质量/设备/能耗统一按所选月份统计，头部显示月份起止日，能耗面板标题显示所选月份。仅重建 `energy-server` 与 `energy-web`（以发布时容器镜像为准），mysql/数据未动；发布前备份 `backup/*-before-range-fix2-20261203-120502.*` 与旧镜像 tag。线上验证：`kpi?latest=1`→2026-11、`kpi`→2026-12（首页保持本月）、`kpi?month=2026-10`→10 月；两个大屏 1920×1080 截图与月份切换实测通过，首页「本月综合能耗」仍为 0.00tce（未被回退逻辑影响）。

- **2026-12-03 仪表盘完工/设备运开率与「报警→提醒」修复并上线**：首页「已完工 0 张」是因为工单只按开工日圈定，上月开工、本月完工的工单被排除；`service/bi.go` 改为「区间内开工 + 当前在产 + 区间内完工」同一批工单，完工按每张工单最后一张已审核入库日期判断，完成单的计划和产出一起进入达成率。线上 11/4–12/3 为 18 张、在产 7、已完工 11、计划 14,650、达成 10,070.34、达成率 68.74%（此前 0 张/31.7%）。`service/dev.go` 对没有状态流水的设备按当前状态视为区间内不变，运开率从 0% 恢复为 99.4%（1000 台，994 运行/6 待机）。首页「常用功能」的「用量录入」入口替换为「能碳驾驶舱」（路由 `energyScreen`）。全站用户可见「报警」改为「提醒」：首页/BI/2D/3D 大屏/提醒记录/提醒规则/模拟数据页文案，菜单/字典/API 描述/历史操作记录由新增 `initialize/alarm_wording.go` 幂等迁移；`sys_apis` 在注册前先改组名，alarm 路径仍为 11 条、无重复接口；Excel 导入模板 sheet 名 `8.报警阈值配置` 与表头 `报警类型` 保留不动，避免甲方原模板无法导入。新增达成率 4 个单测（在产/完工/历史区间）与设备兜底 1 个单测，补齐测试库 `mfg_inbound` 迁移；`go build ./plugin/energy/...` 通过。2026-12-03 12:08–12:15 部署线上：备份 `backup/gva-before-reminder-20261203-120822.sql.gz`（385K，Dump completed）、`source-before-reminder-20261203-120822.tar.gz`、`.env`/`config.docker.yaml`、旧镜像 tag；重建 `energy-server`（image `ada6410e6e8d`）与 `energy-web`（image `b38fe4d2495d`），mysql 未动。线上验证：首页 200；production 接口返回 18/7/11/14,650/10,070.34/0.6874；device 接口 `runningRate=0.994`；`sys_apis`/字典/菜单/16 条历史操作记录无「报警」；headless 浏览器首页 68.7%/99.4%/待处理提醒/能碳驾驶舱，提醒规则弹窗显示「新增提醒规则 / 提醒级别」，页面无「报警」。

- **2026-12-03 生产计划状态与工单计划号/入库状态**：`mfg_work_order` 新增 `plan_code`（来源计划号冗余，按 `plan_id` 回填）与 `inbound_status`（未入库/部分入库/完全入库）；`mfg_plan.status` 改为按计划下工单自动推导——所有工单都达到「完全入库」（有报工的还需报满）自动变「已完成」，入库/报工弃审后自动退回「已下达」，已取消保持人工终态。入库状态分母优先取累计报工良品数（无报工取计划产量），生产入库单审核/弃审、报工新增/删除都会触发重算；启动时 `BackfillMfgStatuses` 回填历史计划号/入库状态并重算计划状态。生产计划与生产工单页面补充计划号列、入库状态列/筛选/详情，工单表单可选择来源计划。新增 `mfg_status_test.go` 5 组单测（状态推导、部分/完全入库、计划完成与回退、计划号回填、历史数据回填），`go test ./plugin/energy/...` 全过；同时修复 `energyTypeValues()` 在导入事务内使用 `global.GVA_DB` 导致单连接测试库死锁（改为复用事务连接）。本地 9005 已部署并用 API 跑通两条链路：「建计划→建工单→报工→入库审核」工单「已完成 + 完全入库」、计划自动「已完成」；「建计划→建工单→直接入库」无报工但入库满时计划同样自动「已完成」。测试数据已软删除。**2026-12-03 15:32–15:37 已全量重新部署线上 129.204.53.183**：同步当前工作区 server/web 全量源码（合并其他会话改动），重建 energy-server（image `f44a69ce8e98`）与 energy-web（image `675e4cc9a0c7`），energy-mysql 未动；备份 `backup/gva-before-full-deploy-20261203-153235.sql.gz`（388K）、`backup/source-before-full-deploy-20261203-153235.tar.gz`（3.1M）及旧镜像 tag；线上 30 张工单计划号全部回填、入库状态 21 完全/9 部分/0 未入库、计划 21 已完成/9 已下达，接口与前端 chunk 验证通过，详见线上 `DEPLOYMENT.md`。

- **2026-12-04 检验单「单位/规格」拆列**：来料/过程/成品检验共用弹框（`web/src/plugin/energy/view/qa/inspection.vue`，由 incoming/inprocess/final 三个菜单复用）的「检验结果」表把原「单位 / 规格」一列拆成「单位」+「标准范围」两列：数值项显示检验项主数据的 `unit` 与 `lower_limit ~ upper_limit`，外观项（无上下限）单位显示「—」、标准范围显示「目检」。纯前端展示层改动，`itemHint` 拆为 `itemUnit`/`itemRange`；判定（前端 rowJudge 与后端 AddInspectionDetail/SaveInspectionDetails）、COA「单位/标准要求」、SPC、检验单/明细接口与表结构、导入导出、菜单权限均未改。`npx eslint` 与 `npm run build` 通过；本地 9005 用 admin 登录实际打开来料/成品编辑弹框验证两列显示正确（截图 `docs/screenshots/qa-incoming-edit-20261204.png`、`qa-final-edit-20261204.png`）。注意同一共享组件也会让「过程检验」菜单看到该拆分（预期的一致性）；线上 129.204.53.183 未部署。

- **2026-12-04 生产入库单仓库/仓位改手填**：生产入库明细的「仓库/仓位」字段本来就是文本框，但保存时后端 `PrepareMfgInbound` 会用成品物料 `default_warehouse` + 该仓库第一个仓位补 `warehouseId/locationId`，审核过账按这两个 ID 写库存，导致「单据写硅油成品罐B、库存却进 A 罐」；且物料主数据页面已不维护默认仓库，新成品物料会直接报「没有配置默认仓库/仓位」。修复：保存只校验手填名称、不再读物料默认仓库；审核事务内 `resolveInboundStorage` 按名称解析仓库/仓位主数据（已存在则引用，不存在自动补档并备注「生产入库单手填自动创建」，同名仓位属于别的仓库则报错），回写明细 ID 后再过账；弃审仍按审核落库 ID 冲回并增加缺 ID 保护；工单「入库」预填去掉未使用的 warehouseId/locationId。不影响到收率/入库状态/计划完成/BI/成本（只按数量物料），库存台账与销售出库会看到手填对应的仓位。新增 `mfg_inbound_storage_test.go` 6 组单测；`go test ./plugin/energy/...`、`go build ./...`、ESLint 全过；本地重启 9005 后端后用 API 复现：修复前填 B 罐过账到 91（A 罐），修复后保存 ID=0、审核落 92（B 罐）且库存台账一致，测试单据与自动补档主数据已清理。线上 129.204.53.183 未部署。

- **2026-12-04 BI 驾驶舱生产指标修复并上线**：`平均收率` 原为「区间内全部入库产出 ÷ 区间内全部投料」，跨月批次不是同一批货（11 月入库 10,070.34 t 多为 9/10 月开工批次，11 月投料 6,500.90 t 对应 11 月新批），线上算出 154.9% 的不可能值；改为按「区间内已完工工单」同批汇总：`Σ工单 output_qty ÷ Σ工单全生命周期投料量`，11 月由 154.9% → 33.0%，与「已完工批次」口径一致。`已完工批次` 线上 11 月为 11，不再为 0（此前 0 是当月无数据/默认月份问题，随 2026-12-03 月份选择器修复已消除）。BI 生产图表「合格产出」更名为「日产出」，legend/series/tooltip 字段同步改名；生产统计标题增加「平均收率 = 已完工批次的合格产出合计 ÷ 投料总量合计」黄字提示，KPI 标签补充 tooltip 说明。新增回归单测 `TestProductionAvgYieldUsesCompletedOrderCohort`（已完工批次 40/100=0.4，不能被在产批 30/50 混入）。仅重建 `energy-server`、`energy-web`，mysql/数据未动；发布前备份 `backup/*-before-bi-yield-20261204-003818.*` 与旧镜像 tag。线上 API 复核：2026-11 `orderFinished=11 / avgYield=0.3297 / outputQty=10070.34`，2026-10 `avgYield=0.3417`；1920×1080 截图 chart legend 为「日产出」、平均收率 33.0%。

- **2026-12-04 维保/维修列表增加设备类型 + 维保记录费用空值显示**：`维保计划`/`维保记录`/`设备维修` 三个列表新增【设备类型】列与筛选，取值走字典 `device_type`（新增 `composables/useDictOptions.js` 通用字典取值 + `useDeviceTypes.js`，`useEnergyTypes` 改为复用它，对外签名不变）。设备类型**不落库**：三张业务表只存 `device_id`，后端 `api/dev.go` 新增 `applyDeviceType(db, c)`，用 `device_id IN (SELECT id FROM ent_device WHERE device_type = ?)` 过滤，设备台账改类型后三个列表立刻跟着变；前端列写 `{ type: 'deviceType' }`，由 `masterCrud` 用已加载的 `device/all`（ID→deviceType）按 `deviceId` 反查（与现有「设备」列同一套数据，不额外请求），列表与「查看」详情共用同一套渲染；设备类型只读，不进口单表单。维保记录【费用】为 0/空时列表与详情显示 `-`（设备维修费用按原样未改）。列宽微调（计划名称 160→150、设备 150→140、车间 130→120、设备类型统一 100）后 1920×1080 三页内容宽=可视宽、无横向溢出。新增 `api/dev_test.go::TestDevListFilterByDeviceType`（sqlite 造 3 台不同设备类型 + 3 条计划/记录/维修单，验证不筛选/按类型/无匹配/类型+设备组合 4 类断言）；`go build ./...`、`go test ./plugin/energy/...`、ESLint、`npm run build` 全过；本地隔离库（`gva_verify`，源库整库克隆）+ 8891 后端 + Playwright 1920×1080 实测：三页筛选下拉均为字典 6 值，选「动力设备」各返回 6 条且列值全为「动力设备」、请求带 `deviceType`，维保记录 97 条中 85 条费用为 0 显示 `-`、12 条非 0 正常，维保计划/设备维修详情含【设备类型】，页面无报错；截图 `docs/screenshots/dev-maintain-plan-20261204.png`、`dev-maintain-record-20261204.png`、`dev-repair-20261204.png`。注意设备台账 971 台导入设备未维护设备类型，故多数行暂显示「—」，需业务补录类型后才有值；线上 129.204.53.183 未部署本次改动（表结构无变化）。**2026-12-04 追加**：`设备台账` 页（`master/device.vue`）的「设备类型」录入/筛选下拉也改为字典驱动（`useDeviceTypes()`，移除 `DEVICE_TYPES` 内置数组），表单与筛选标签由「用途类型」统一为「设备类型」，`useDictOptions` 在字典无可用值时保留兜底；隔离库字典新增临时项「试验设备」后，搜索区与新增弹窗下拉均出现 7 项，新建设备选「试验设备」保存成功且库中 `device_type=试验设备`，编辑 RF-001 回显「生产设备」，按设备类型筛选请求带 `deviceType`，页面无报错；截图 `docs/screenshots/device-type-dict-20261204.png`。顺带发现并已修复：新增设备不选所属部门/区域时后端报 `cannot unmarshal string into Go struct field Device.deptId of type uint`，根因是 `masterCrud` 空表单把部门/区域/设备/远程源 ID 置为空字符串提交给 Go uint；提交前统一归一为 0（不改后端模型），见 `done/device-create-deptid-unmarshal-fix.md`。**2026-12-04 10:35–10:51 已全量部署线上 129.204.53.183:9005**：同步当前工作区 `server/` + `web/` 全量源码（合并其他会话改动），备份 `backup/gva-before-full-deploy-20261204-1035.sql.gz`（376K）、`backup/source-before-full-deploy-20261204-1035.tar.gz`（2.3M）、`.env`/`config.docker.yaml`，旧镜像 tag `energy-server:before-full-deploy-20261204-1035`（b41a8ac2b9f7）/ `energy-web:before-full-deploy-20261204-1035`（76f4a1a2d3a7）；新镜像 `energy-server` b9b2438d7388、`energy-web` d6427f6daac7（10:47–10:51 又重建为 deptId 修复版 3c87ab1b1d4e）；energy-mysql 未动。线上验证：首页 200、验证码 200；三个列表设备类型筛选生效（计划 81/记录 83/维修 63；维修按动力设备=4、检测设备=1、不存在类型=0）；维保记录费用 0 显示「-」；设备台账设备类型下拉为字典 6 值；设备台账新增不选部门/区域保存成功（测试设备 id=7849 已删除，列表 total 1000）。**设备类型数据核对（2026-12-04）**：线上 1000 台设备均有类型（生产设备 988 / 动力设备 10 / 暖通设备 1 / 检测设备 1），不存在「971 台未维护」问题；11-24 导入批次 970 台为生产设备 962 / 动力设备 7 / 暖通设备 1，系导入时批量默认「生产设备」，泵/储罐/塔类也归入生产设备，如需精确分类需业务确认规则。本地开发库仍有 971 台 `device_type` 为空（历史导入），本地演示时多数维保/维修行显示「—」。详见生产 `DEPLOYMENT.md` 2026-12-04 两条发布记录。

- **2026-12-04 设备状态按钮权限修复 + 查看按钮扩面并上线**：设备状态菜单的【切换状态】原为硬编码按钮，未读取 `route.meta.btns`；角色取消 `POST /energy/dev/switchStatus` 接口权限后按钮仍显示，点开表单提交才报「权限不足」。修复：`status.vue` 改为 `btnAuth.switchStatus` 控制按钮，后端新增 `switchStatus/切换状态` 按钮权限点，首次创建时按 casbin 中该接口的授权角色 ∩ 菜单角色播种（隆桥/1000 无接口权限 → 无按钮授权），之后由角色管理「分配按钮」维护；同时设备状态补只读【查看】。另按用户确认的「所有含操作列列表都要查看」口径，`viewDetailMenuNames` 从 11 个扩到 44 个（新增 33 个 `masterCrud`/`docCrud` 共享组件页面，通用只读详情自动生效；部门管理、来料/过程/成品检验 4 个自定义表格暂缓）。`go build`、`go test ./plugin/energy/...`（跳过既有 `TestDeviceMasterExcel`）、`npm run build`、ESLint 全过；本地隔离后端 + Playwright 验证角色 1000 只有【查看】、888 有【查看】+【切换状态】。**2026-12-04 08:43 已部署线上 129.204.53.183**：同步 6 个文件、重建 `energy-server b41a8ac2b9f7` / `energy-web 76f4a1a2d3a7`，`energy-mysql` 未动；备份 `backup/devstatus-perm-20261204-0840/`；线上 `sys_base_menu_btns` 44 条 view + devStatus 1 条 switchStatus，`sys_authority_btns` view 132 条 / switchStatus 2 条（888/1002）；admin_test 菜单 `devStatus.btns={"view":1000}`，Playwright 页面只有【查看】；admin 为 `{"switchStatus":888,"view":888}` 两按钮均出现；共享组件页「计量仪表」查看正常；首页 200、无 panic。
- **2026-12-07 能耗监控中心单位面积能耗与提醒说明修复**：线上「单位面积能耗」显示 0，原因是 `ent_enterprise.total_area=0`（企业档案未填总建筑面积），而 `GetOverview`/`GetTargetProgress` 只认该字段；新增 `totalAreaForIntensity()`，企业总面积为 0 时回退 `ent_area.area_m2` 合计（线上 25 个区域合计 9,974 m²），2026-11 单位面积能耗由 0 → 46.975 kgce/m²；新增回归单测 `TestOverviewAreaIntensityFallsBackToAreaMaster`。另「提醒动态」实际是用能超标提醒记录，线上 `ent_alarm_record` 0 条（历史数据导入后没有回溯扫描，cron 只扫前一天），已在面板标题加「按提醒规则自动生成 · 每日 00:10 扫描」说明、空态改为「暂无触发的提醒记录」，避免误解为前端故障。仅重建 `energy-server` 与 `energy-web`，mysql/数据未动；发布前备份 `backup/*-before-area-reminder-20261207-201500.*` 与旧镜像 tag。线上 API 复核 `areaIntensity=46.975`、`personIntensity=2028.27`。

- **2026-12-07 KPI 目标/折算系数编辑保存报「已存在」修复**：线上编辑 2026-11 用电量目标（`ent_kpi_target` id=3）点确定必报「2026 年 11 月 的用电量目标已存在」；根因是通用主数据更新接口把 ID 放在 query（`?ID=`），请求体不带 ID，而 `PrepareKpiTarget`/`GuardFactorUnique` 的「排除记录自身」校验读模型 ID 读到 0，把记录自己算成重复。修复在 `api/crud.go` 更新分支 `runPrepare` 前统一 `setHeaderID(&m, id)`（新增于 `api/doc.go`，以 URL ID 为准，请求体里塞别人 ID 也覆盖），不再逐个改业务 prepare。新增 `api/crud_test.go` 5 个回归用例：编辑自身放行、真撞唯一键仍拒绝且不写库、请求体 ID 不能绕过查重、新建查重不变、折算系数编辑放行；移除修复时用例报错与线上提示同一条消息。本地 8888 接口复现并验证，本地 9005 Playwright 打开 KPI 目标 2026-11 行【编辑】→【确定】提示「更新成功」、`PUT /energy/kpiTarget/update?ID=3` 返回 0。`go test ./plugin/energy/...`、`go build ./...`、`go vet` 全过。线上已于 2026-12-08 09:30 随全量部署上线（energy-server f1b6942d25d6），11:45 再次重建复核（energy-server 156a86289f5c）；线上 KPI 目标 2026-11 记录编辑保存「更新成功」。顺带发现「唯一索引 + 软删除」潜在问题：KPI 目标软删除后重建同键记录会被数据库唯一索引挡住、页面只显示「创建失败」，本次未改（待产品口径）。详见 `done/kpi-target-edit-duplicate-fix.md`。

- **2026-12-08 维保记录费用口径修正并上线**：原实现把 `cost = 0` 也当成「没填」显示「-」，用户明确要求「填了 0 要显示 0，只有没填才显示 -」。改法：`dev_maintain_record.cost` 由 `float64` 改为可空 `*float64`（NULL=没填、0.00=确实 0 元）；`service/dev.go` 负值校验改 `rec.Cost != nil && *rec.Cost < 0`，新增 `float64Ptr()` 供模拟数据赋值；前端 `masterCrud` 新增字段级 `nullable: true`（`el-input-number` 的 `value-on-clear="null"`、`emptyForm` 默认 null），维保记录费用字段启用，列表 `costText` 只在 null/undefined/空串时返回「-」。数据：线上 83 条 2026-11-24 导入记录的 `cost` 全是 0.00（源表无完成信息、脚本占位），按语义迁移为 NULL（`docs/migrate-maintain-cost-null-20261207.sql`，只改 `cost = 0.00` 的行）。新增单测 `TestMaintainRecordCostNullVsZero`（不填→NULL / 填 0→0 / 填 320.5→320.5 / 负数拒绝 + 重查回写）。**2026-12-08 09:30–09:36 已全量部署线上**（合并当前工作区全部会话改动）：备份 `backup/gva-before-costfix-20261208-0930.sql.gz`（496K）、`backup/dev_maintain_record-before-costfix-20261208-0930.sql.gz`（4.0K）、`backup/source-before-costfix-20261208-0930.tar.gz`（2.3M）；旧镜像 tag `energy-server:before-costfix-20261208-0930`（c638a69845c1）/ `energy-web:before-costfix-20261208-0930`（7e675b741dad）；新镜像 `energy-server` f1b6942d25d6、`energy-web` 6601fdeeb1d3；energy-mysql 未动。线上验证：83 条 `cost` 返回 null、列表费用列全部「-」且无 0；临时把 1 条改 0 后接口返回 0（已还原）；设备台账/首页正常，无 JS 报错。详见生产 `DEPLOYMENT.md` 2026-12-08 条目。**2026-12-08 11:45–11:48 再次全量重建部署复核**：待提交的 14 个运行时文件与线上 sha256 全部一致，重建 `energy-server` 156a86289f5c / `energy-web` 2005b9cc9e4e（energy-mysql 未动），备份 `backup/*-before-redeploy-20261208-1145.*`；首页 200、KPI 目标 2026-11 记录页面编辑保存「更新成功」、83 条维保费用 `cost: null` 显示「-」。

## 后续待办

- Phase 2：基础数据 8 模块 CRUD（企业档案/部门+成员/区域/设备/仪表/价格方案/因子/KPI 目标）+ 甲方模板 Excel 一键导入
- Phase 3~9：见 `docs/energy-carbon-platform.md` §12
- 与甲方敲定模板 6 个口径问题（不阻塞开发，按文档默认值先做）

## 更新规则

- 同一需求始终维护在同一个文件中
- 新信息优先补充到对应段落，不要另起一份重复记录
- 只有需求状态变化时，才在 `active/` 与 `done/` 之间移动文件
