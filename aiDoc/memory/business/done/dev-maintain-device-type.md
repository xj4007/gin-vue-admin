# 维保/维修列表增加设备类型、维保记录费用空值与设备台账设备类型字典化

## 基本信息

- 提出日期：2026-12-04
- 当前状态：`done`（已部署线上 129.204.53.183:9005，2026-12-04 10:35–10:42）
- 需求类型：设备管理列表字段与筛选增强（3 个菜单）+ 维保记录费用显示 + 设备台账字段字典化
- 优先级：中（影响设备维保/维修台账的分类查询与观感）
- 需求文件：`aiDoc/memory/business/done/dev-maintain-device-type.md`

## 用户原始意图摘要

1. `维保计划`、`维保记录`、`设备维修` 三个菜单的列表增加【设备类型】字段，并同步增加【设备类型】筛选条件，取值关联字典表的「设备类型」；
2. `维保记录` 列表的【费用】列，**没填**时显示 `-`；填了 0 要如实显示 0（2026-12-07 修正口径，原实现把 0 也当成没填）。
3. （2026-12-04 追加）`设备台账` 菜单页的「设备类型」录入下拉也改成跟字典联动。

## 影响范围

- 后端：`server/plugin/energy/api/dev.go`（三个列表接口增加 `deviceType` 筛选）
- 前端：
  - `web/src/plugin/energy/components/masterCrud/index.vue`（新增 `type: 'deviceType'` 列渲染 / 详情展示，按设备 ID 反查设备台账）
  - `web/src/plugin/energy/composables/useDictOptions.js`（新增，字典下拉通用取值）
  - `web/src/plugin/energy/composables/useDeviceTypes.js`（新增，设备类型 = 字典 `device_type`）
  - `web/src/plugin/energy/composables/useEnergyTypes.js`（改为复用 `useDictOptions`，对外签名不变）
  - `web/src/plugin/energy/view/dev/maintainPlan.vue`、`maintainRecord.vue`、`repair.vue`
  - `web/src/plugin/energy/view/master/device.vue`（设备台账「设备类型」录入/筛选下拉改字典驱动，标签统一为「设备类型」）
- 文档：本记录、`demand-index.md`、`aiDoc/memory/business/active/energy-carbon-platform.md`、`docs/用户使用说明.md`
- 插件 / 模块：`energy`（设备管理）

## 涉及对象

- 模块：设备管理 → 维保计划 / 维保记录 / 设备维修
- 接口：
  - `GET /energy/devMaintainPlan/list?deviceType=`
  - `GET /energy/devMaintainRecord/list?deviceType=`
  - `GET /energy/devRepair/list?deviceType=`
- 页面：`plugin/energy/view/dev/maintainPlan.vue`、`maintainRecord.vue`、`repair.vue`、`plugin/energy/view/master/device.vue`
- 配置：字典 `device_type`（「设备类型」，6 个值：生产设备/检测设备/动力设备/暖通设备/照明设备/光伏设备）
- 表结构：**未改**（三张业务表都不新增列）

## 已确认约束与设计决定

- **设备类型不落库**：维保计划/记录/维修单只存 `device_id`，设备类型是 `ent_device.device_type` 的属性。
  - 后端筛选走 `device_id IN (SELECT id FROM ent_device WHERE device_type = ?)`，设备台账改了类型，三张列表立刻跟着变，不会出现「记录里存了一份旧类型」的失真。
  - 前端列表列写 `{ prop: 'deviceType', label: '设备类型', type: 'deviceType' }`，由 `masterCrud` 用已加载的 `device/all`（ID → deviceType）按 `deviceId` 反查，和现有「设备」列同一套数据，不额外发请求。
  - 查看详情（基本信息）同样展示该列，命中同一套 `detailValue` 规则。
- **取值来源统一为字典**：筛选下拉取「系统管理 → 字典管理 → 设备类型(`device_type`)」的明细；字典不可用时退回 `constants.js` 的 `DEVICE_TYPES`，避免下拉直接空掉。为此新增 `useDictOptions(type, fallback)`，`useEnergyTypes` 改为复用它（行为不变）。
- **只读展示**：设备类型不进维保/维修单表单，不允许在维保/维修单上手工改；要改请改设备台账。筛选项与列都是「从设备带出来」的派生信息，和维保计划已有的「车间按设备归属带出」一脉相承。
- **设备台账下拉字典化**（2026-12-04 追加）：`master/device.vue` 的「设备类型」表单下拉与筛选下拉改用 `useDeviceTypes()`（字典 `device_type`），不再用 `constants.js` 的 `DEVICE_TYPES` 内置数组；表格列/表单/筛选标签统一为「设备类型」（原表单与筛选标签叫「用途类型」，与列表列不一致）。`useDictOptions` 补充「字典无可用值时保留兜底值」，避免字典异常时录入下拉为空。历史设备上不在字典里的旧类型值仍会原样回显，保存不动即保留。
- **维保记录费用（2026-12-07 修正）**：`dev_maintain_record.cost` 改为可空 `*float64`，**NULL = 没填**（列表/详情显示 `-`），**0.00 = 确实 0 元**（显示 0），两者语义不同必须能区分。原实现用 `Number(row.cost) ? row.cost : '-'`，会把用户填的 0 也吞掉，已改。设备维修的费用列按原需求未改。
  - 后端：`model/dev.go` 的 `Cost *float64`；`service/dev.go` 的负值校验改为 `rec.Cost != nil && *rec.Cost < 0`；新增 `float64Ptr()` 辅助函数供模拟数据赋值。
  - 前端：`masterCrud` 新增字段级开关 `nullable: true`（`el-input-number` 的 `value-on-clear="null"`，`emptyForm` 默认 `null`）；维保记录费用字段配置 `nullable: true`，列表 `costText` 只在 `null/undefined/空串` 时返回 `-`。
  - 历史数据：2026-11-24 导入的 83 条维保记录 `cost` 全为 0.00，是「源表无完成信息」的占位值，语义上属于没填，迁移为 NULL（脚本 `docs/migrate-maintain-cost-null-20261207.sql`，只改 `cost = 0.00` 的行）。
  - 单测：`service/dev_test.go::TestMaintainRecordCostNullVsZero` 覆盖「不填→NULL / 填 0→0 / 填 320.5→320.5 / 负数拒绝」以及重查回写。
- **列宽微调**：三个列表新增一列后，1920×1080 下维保计划/设备维修会横向溢出（费用、状态被右侧固定操作列遮住），因此把计划名称 160→150、设备 150→140、车间 130→120、设备类型统一 100px，三页在 1920 宽度下内容宽 = 可视宽，无横向滚动。

## 当前进展

- 后端：`api/dev.go` 新增 `applyDeviceType(db, c)`（子查询过滤，空值不生效），接入维保计划、维保记录、设备维修三个 `list` 的过滤函数。
- 后端单测：新增 `api/dev_test.go` 的 `TestDevListFilterByDeviceType`，用 sqlite 内存库造 3 台设备（生产设备/动力设备/未维护类型）与 3 条计划/记录/维修单，验证：
  1. 不带筛选返回全部 3 条；
  2. 按「生产设备」「动力设备」各命中 1 条且是预期的记录；
  3. 台账没有该类型（光伏设备）返回 0 而不是报错；
  4. `deviceType` + `deviceId` 组合筛选同时生效，矛盾时为 0。
- 前端：`masterCrud` 增加 `deviceType` 列类型（列表 + 查看详情）、`device/all` 加载条件放宽为「有 device 或 deviceType 列」；三个页面加列与筛选，维保记录加费用 formatter。
- 验证：
  - `go build ./...`、`go test ./plugin/energy/...` 全过（api / initialize / service）；
  - `npx eslint` 改动文件无告警；`npm run build` 通过；
  - 本地 8891（隔离库 `gva_verify`，源库整库克隆）+ Playwright 实测 1920×1080：
    - 三页表头都有「设备类型」，筛选下拉均为字典 6 个值；
    - 选「动力设备」点查询，请求 URL 带 `deviceType=动力设备`，三页各返回 6 条且设备类型列全部为「动力设备」，重置后回到原列表；
    - 维保记录 97 条记录中 85 条费用为 0 显示 `-`、12 条非 0 正常显示数字，页面无 0 / 0.00；
    - 维保计划、设备维修的「查看」详情都带【设备类型】（维修单显示「生产设备」，计划显示「—」因其设备未维护类型）；维保记录原「详情」（检查项）不受影响；
    - 三页均无 JS 报错；1920 下无横向溢出（1700 等窄屏仍会横向滚动，属宽表正常表现）。
  - 截图：`docs/screenshots/dev-maintain-plan-20261204.png`、`dev-maintain-record-20261204.png`、`dev-repair-20261204.png`。

### 补充：设备台账「设备类型」录入下拉字典化（2026-12-04）

- `master/device.vue`：`import { DEVICE_CLASSES, toOptions }`（移除 `DEVICE_TYPES`），新增 `useDeviceTypes()`；搜索区与表单的「用途类型」改为「设备类型」，`options: deviceTypeOptions.value`，表单 tip 说明取值来自字典 `device_type`、加值需到字典管理维护。
- `useDictOptions.js`：字典返回空列表时保留兜底值（原来会被空数组覆盖），避免表单下拉整体消失。
- 验证（隔离库 `gva_verify` + 8891 + 9017，Playwright 1920×1080）：
  - 在隔离库字典 `device_type` 新增临时项「试验设备」后，设备台账搜索区与新增弹窗的「设备类型」下拉都出现 7 个选项（含「试验设备」）——证明下拉来自字典而非内置常量；
  - 新增设备选「试验设备」保存成功（接口 code 0），库中 `ent_device.device_type = 试验设备`，列表该行显示「试验设备」；
  - 编辑已有设备 RF-001（生产设备）时，表单「设备类型」正确回显「生产设备」；表单标签已无「用途类型」；
  - 搜索区按「设备类型=生产设备」筛选，请求带 `deviceType=生产设备`，接口返回 5 台（隔离库口径）；页面无 JS 报错。
  - 截图：`docs/screenshots/device-type-dict-20261204.png`。
  - 备注：测试中发现的「新增设备不选所属部门/区域时提示 `cannot unmarshal string into Go struct field Device.deptId of type uint`」为既有问题（`masterCrud` 空表单把 dept/area 置为空字符串、后端 uint 无法解析），与本次字典化无关，按范围未修。

## 后续待办

- **数据前提**：
  - **本地开发库**：设备台账 983 台设备中 971 台 `device_type` 为空（历史导入口径），因此本地维保计划/记录多数行显示「—」，需补录类型才会有值。
  - **线上生产库（2026-12-04 核对）**：1000 台设备均有类型（生产设备 988 / 动力设备 10 / 暖通设备 1 / 检测设备 1），不存在「971 台为空」的问题；其中 11-24 导入批次 970 台为生产设备 962 / 动力设备 7 / 暖通设备 1（导入时批量默认「生产设备」，泵、储罐、塔类也归入生产设备）。如需按设备类别精确分类（泵/风机/压缩机→动力设备、照明→照明设备、光伏→光伏设备等），需业务确认规则后再批量调整。
- **2026-12-08 09:30–09:36 费用口径修正已上线**（energy-server `f1b6942d25d6` / energy-web `6601fdeeb1d3`；energy-mysql 未动）：全量部署当前工作区代码（含其他会话改动），并执行 `docs/migrate-maintain-cost-null-20261207.sql` 把线上 83 条导入占位 `cost=0.00` 迁移为 NULL；线上验证 83 条 `cost` 返回 null（列表显示「-」），临时把 1 条改 0 后接口返回 0（已还原），页面无 JS 报错。备份：`backup/gva-before-costfix-20261208-0930.sql.gz`、`backup/dev_maintain_record-before-costfix-20261208-0930.sql.gz`、`backup/source-before-costfix-20261208-0930.tar.gz`；旧镜像 tag `energy-server:before-costfix-20261208-0930`（c638a69845c1）/ `energy-web:before-costfix-20261208-0930`（7e675b741dad）。
- **2026-12-04 10:35–10:42 已随全量部署上线**（energy-server `b9b2438d7388` / energy-web 先 `d6427f6daac7`，10:51 又换 deptId 修复版 `3c87ab1b1d4e`；energy-mysql 未动，表结构无变化）。线上验证：三个列表均有「设备类型」列且筛选生效（维修按动力设备=4、检测设备=1、不存在类型=0），维保记录费用 0 显示「-」，设备台账「设备类型」下拉为字典 6 值，详见生产 `DEPLOYMENT.md` 2026-12-04 条目。
- 设备台账页的设备类型下拉已字典化；如字典新增/改名设备类型，设备台账录入与三个列表的筛选会同步变化（无需发版）。
- 若后续希望设备类型可人工覆盖（例如台账类型不准），需要在三张表加 `device_type` 冗余列并改成本页可编辑，届时筛选逻辑要改成「优先取单据字段，空则回退设备台账」——目前按「设备台账说了算」实现。
