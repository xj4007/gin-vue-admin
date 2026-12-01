# 能碳管理平台 — 开发计划

> 本文档是本项目的唯一实施依据。口径变更必须改这里，再改代码。
>
> - 需求来源：`business/2026--能碳管理平台_基础数据模板_v2(2).xlsx`
> - 需求记忆：`aiDoc/memory/business/active/energy-carbon-platform.md`
> - 技术底座：gin-vue-admin 2.9.2（Go 1.22 + Gin + GORM + MySQL / Vue 3 + Vite + Element Plus + ECharts 5.5）

---

## 1. 目标与边界

### 1.1 交付目标

一套可私有化部署的能耗管理平台，覆盖甲方模板的 12 张基础数据表，自动生成能耗/费用统计、报警、报表，并提供 2D 看板与 3D 厂区驾驶舱。

> **范围说明（已确认）**：本项目**不做碳相关业务**——不做碳核算、碳报告、排放范围划分，也不做碳排分析页。`ent_factor` 表只用于承载**折标煤系数**（算「综合能耗 tce」必需）；表里残留的 CO₂ 列与导入的 CO₂ 数值保留但不使用、不展示。

验收标准：甲方拿到的系统，用他们自己填的那份 Excel 导入后，能直接看到有数据的图表和报表。

### 1.2 定位澄清（写给甲方）

本系统是**「填报 + 统计 + 展示」型平台**，不是实时能耗采集系统。当前数据来源为：手工录入 + Excel 导入。预留第三方采集推送接口，但**不做协议对接**。

---

## 2. 已确认决策

| # | 决策项 | 结论 | 后续升级路径 |
| --- | --- | --- | --- |
| 1 | 用量数据颗粒度 | 全厂总量 + **面积占比分摊** | 表已预留 `dept_id/area_id/device_id` 可空列，接入真实维度数据时无需迁移，仅切换统计口径 |
| 2 | 3D 范围 | **A（echarts-gl 3D 图表）+ B（three.js 厂区场景）** | C（BIM 数字孪生）需甲方提供模型，另议 |
| 3 | 设备异常报警 | 只做**配置界面占位**，文档标注「待仪表接入」 | 电压/电流/功率因数进入数据源后开启扫描 |
| 4 | 部署形态 | **Docker Compose 私有化部署** | 上云/HTTPS/域名对外另议 |
| 5 | 基础表（人员/部门/角色） | **复用 GVA 现有能力**：人员 = `sys_users`，角色 = `sys_authorities`；仅自建部门表（GVA 无部门模块，详见 §3.3） | 无。甲方 Excel 中的「人员信息」只作参考，不做独立 CRUD |

### 2.1 设备异常报警的具体处理

模板 `8.报警阈值配置` 中的 4 条设备类规则——功率因数过低、电压异常（上/下限）、电流过载——**当前没有任何数据源**（模板只提供「每日用量」，无电气参数）。

处理方式：
- 规则表正常存储这 4 条，界面可增删改查
- 规则列表标注「未接入数据源」灰条提示
- 扫描任务跳过 `rule_type = 设备异常` 的规则，并在报警中心给出说明文案
- `docs` 交付文档中写明接入条件

---

## 3. 需求口径与假设

### 3.1 甲方模板缺口及本系统的处理

| # | 缺口 | 处理方式 | 风险 |
| --- | --- | --- | --- |
| 1 | `12.每日用量数据` 只有「日期 + 全厂总量」，报表却要分部门/区域/设备排名 | 总量 + 面积占比分摊（见 §7.3） | 排名数据是"算出来的"，甲方若追问需解释口径 |
| 2 | 设备异常 4 条规则无数据源 | 配置界面占位（§2.1） | 无 |
| 3 | 复费率电费无分时电量 | 用量 × **时段加权均价**（§7.2） | 电费为估算值，非实际结算额 |
| 4 | 蒸汽：价格按元/吨，因子按 kgCO₂/kg | 与碳无关，不处理；用量统一按「吨」，费用按价格方案算 | 无 |
| 5 | 模板有「碳排放超标」报警与排放因子配置 | **不导入、不参与扫描**（碳不在范围内），导入时直接跳过这 3 条规则 | 无 |
| 6 | 模板有排放因子与排放范围 | 只取 `coal_factor` 折标煤系数用于算 tce；CO₂ 列保留但不使用 | 无 |

### 3.2 系统自行补充的字段（模板没有但功能必需）

| 表 | 补充字段 | 原因 |
| --- | --- | --- |
| `ent_area` | `floors` 楼层数 | 3D 楼块高度 |
| `ent_area` | `pos_x` / `pos_y` | 3D 厂区平面布局坐标 |
| `ent_factor` | `coal_factor` / `coal_unit` 折标煤系数 | 总能耗折算 tce 需要（CO₂ 列为模板兼容而保留，不使用） |
| `ent_energy_daily` | `dept_id/area_id/device_id` 可空 | 为真实维度数据预留 |
| `ent_kpi_target` | 整表（模板缺 sheet 13） | 仪表板目标进度 |
| `ent_pv_daily` | 整表（模板只有光伏设备，无发电量） | 绿电占比 |

### 3.3 复用 GVA 基础能力（不重复造）

GVA 2.9.2 已提供以下能力，能碳平台**直接复用**，不自建：

| 能力 | GVA 现有实现 | 能碳平台的处理 |
| --- | --- | --- |
| 用户/人员 | `sys_users` + 用户管理页 | 直接用。账号、密码、昵称、手机、邮箱、启用、头像全部不重做 |
| 角色 | `sys_authorities` + API 级 Casbin + 菜单/按钮权限 | 直接用，新建 `energy` 角色并勾选能碳接口 |
| 菜单 / 按钮 | `sys_base_menus` / `sys_menu_btn` | 直接用，插件只负责注册自己的菜单 |
| 字典 | `sys_dictionaries` + 字典管理页 | 直接用，插件注册 7 个业务字典 |
| 参数配置 | `sys_params` | 「系统配置」直接用它，不建表 |
| 操作日志 / 登录日志 | `sys_operation_records` / `sys_login_logs` | 直接用 |
| 文件上传 | `utils/upload` | 直接用，存 Excel 导入文件 |

**唯一缺口：GVA 2.9.2 没有「部门」模块**（已核实 `server/model/system/` 无 `sys_department`，`web/src/view/superAdmin/` 无部门页）。而「部门能耗排名」是甲方明确要看的核心指标，所以 `ent_department` 必须自建，这也是能碳平台唯一自建的组织类基础表。

结论：基础表方面，自建范围只有 **1 张部门表 + 1 张用户部门归属表**，其余全部复用。

### 3.4 明确不做（P2）

实时采集网关 / Modbus / OPC-UA、能耗预测与优化建议、**碳核算与碳报告**、碳交易与配额、多租户、移动端 App、BIM 数字孪生、AI 分析、用户注册/找回密码。

---

## 4. 数据模型

### 4.1 通用约定

- 所有表继承 `global.GVA_MODEL`：`id / created_at / updated_at / deleted_at`（软删除）
- 业务表统一前缀 `ent_`
- 金额 `DECIMAL(12,4)`，用量 `DECIMAL(14,4)`，面积 `DECIMAL(12,2)`
- 日期用 `DATE`，时刻用 `TIME`
- 能源类型统一字典：`电 / 水 / 天然气 / 蒸汽 / 生物质 / 柴油 / 汽油 / 原煤`

### 4.2 表清单（15 张）

#### 1. `ent_enterprise` 企业档案（单行，`id = 1`）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| name | varchar(200) | 企业名称 ✱ |
| industry | varchar(100) | 所属行业 ✱ |
| scale | varchar(20) | 大/中/小/微型 ✱ |
| employee_count | int | 员工人数 ✱ |
| contact_name / contact_title / contact_phone / contact_email | varchar | 能源管理联系人 |
| voltage_level | decimal(10,2) | 电压等级 kV ✱ |
| transformer_count | int | 变压器台数 ✱ |
| installed_capacity / running_capacity | decimal(12,2) | 装机/运行容量 kW |
| total_area / workshop_area / office_area / storage_area | decimal(12,2) | 面积 m² |

#### 2. `ent_department` 部门

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| code | varchar(50) | 部门编号 ✱ 唯一 |
| name | varchar(100) | 部门名称 ✱ |
| short_code | varchar(50) | 部门代码 |
| parent_id | uint | 上级部门，0 = 顶级 |
| leader_name | varchar(50) | 负责人 |
| sort | int | 排序 |

#### 3. `ent_area` 区域/建筑

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| code | varchar(50) | 区域编号 ✱ 唯一 |
| name | varchar(100) | 区域名称 ✱ |
| dept_id | uint | 所属部门 |
| area_m2 | decimal(12,2) | 面积 ✱（分摊基数、能耗强度分母） |
| area_type | varchar(50) | 生产车间/办公/仓储/动力/实验/后勤 |
| floors | int | 楼层数，默认按类型推导（3D 用） |
| pos_x / pos_y | int | 3D 厂区坐标（布局页拖拽写入） |
| remark | varchar(255) | 备注 |

#### 4. `ent_user_dept` 用户部门归属

人员本身用 GVA 自带的 `sys_users`（账号、密码、角色、手机、邮箱、启用状态都是现成的），本表只补 GVA 没有的两件事：这个人属于哪个业务部门、担任什么职务。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| user_id | uint | 对应 `sys_users.id` ✱ 唯一 |
| dept_id | uint | 所属部门 |
| position | varchar(50) | 职务（GVA 用户表没有这个字段） |
| remark | varchar(255) | 备注 |

#### 5. `ent_device` 设备

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| code | varchar(50) | 设备编号 ✱ 唯一 |
| name | varchar(100) | 设备名称 ✱ |
| device_type | varchar(50) | 生产/检测/动力/暖通/照明设备 |
| dept_id / area_id | uint | 所属部门 / 区域 |
| rated_power | decimal(12,2) | 额定功率 kW |
| remark | varchar(255) | 备注 |

#### 6. `ent_meter` 计量仪表

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| code | varchar(50) | 仪表编号 ✱ 唯一 |
| name | varchar(100) | 仪表名称 ✱ |
| meter_type | varchar(20) | 电表/水表/气表 |
| energy_type | varchar(20) | 对应能源类型（供电/水/天然气/蒸汽等） |
| dept_id / area_id / device_id | uint | 归属与绑定 |
| install_location | varchar(200) | 安装位置 |

> `energy_type` 为补充字段：`meter_type` 只有电/水/气三类，但系统能源类型有 8 种，需要映射。

#### 7. `ent_energy_price` 能源价格方案

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| code | varchar(50) | 方案编号 ✱ 唯一 |
| name | varchar(100) | 方案名称 ✱ |
| energy_type | varchar(20) | 能源类型 ✱ |
| price_type | varchar(20) | 单一费率 / 复费率 |
| price | decimal(12,4) | 单价（单一费率时有效） |
| unit | varchar(20) | 元/kWh、元/吨、元/m³ |
| effective_date | date | 生效日期 |

#### 8. `ent_price_period` 分时价格时段（复费率）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| price_id | uint | 关联价格方案 |
| period_type | varchar(20) | 尖峰/高峰/平段/谷段 |
| start_time / end_time | varchar(5) | `HH:mm`，支持跨零点（23:00-07:00） |
| price | decimal(12,4) | 该时段单价 |

#### 9. `ent_factor` 折算系数（含模板兼容的因子列）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| energy_type | varchar(20) | 能源类型 ✱ |
| coal_factor | decimal(14,6) | **折标煤系数（本项目实际使用的字段）** |
| coal_unit | varchar(30) | kgce/kWh 等 |
| co2_factor / co2_unit / scope | | 为兼容甲方模板而保留，**不使用** |
| source | varchar(100) | 数据来源 |
| effective_date | date | 生效日期 ✱（历史报表按日期取对应版本） |

默认折标煤系数（GB/T 2589-2020，**可在页面改**）：

| 能源类型 | 折标煤系数 | 系数单位 |
| --- | --- | --- |
| 电 | 0.1229 | kgce/kWh |
| 水 | 0.2571 | kgce/吨 |
| 天然气 | 1.3300 | kgce/m³ |
| 蒸汽 | 0.0985 | kgce/kg（待甲方按焓值确认） |
| 生物质 | 0.5000 | kgce/kg |
| 柴油 | 1.4571 | kgce/kg |
| 汽油 | 1.4714 | kgce/kg |
| 原煤 | 0.7143 | kgce/kg |

#### 10. `ent_energy_daily` 每日用量

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| stat_date | date | 日期 ✱ |
| energy_type | varchar(20) | 能源类型 ✱ |
| usage_amount | decimal(14,4) | 用量 ✱ |
| unit | varchar(20) | 单位 |
| dept_id / area_id / device_id | uint | 可空，0 = 全厂合计（当前默认） |
| data_source | varchar(20) | 手工 / Excel / 采集 |
| remark | varchar(255) | 备注 |

唯一性由应用层保证：`(stat_date, energy_type, dept_id, area_id, device_id)` 不重复。

#### 11. `ent_pv_daily` 光伏发电量

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| stat_date | date | 日期 ✱ |
| pv_device_id | uint | 关联光伏设备，0 = 全场合计 |
| generation | decimal(14,4) | 发电量 kWh |
| self_use | decimal(14,4) | 自发自用 kWh |
| export_amount | decimal(14,4) | 余电上网 kWh |
| remark | varchar(255) | 备注 |

#### 12. `ent_pv_device` 光伏设备

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| code / name | varchar | 编号 ✱ / 名称 ✱ |
| device_type | varchar(50) | 逆变器/箱变/组件 |
| capacity | decimal(12,2) | 装机容量 kW |
| area_id | uint | 所属区域（3D 屋顶挂载位置） |
| remark | varchar(255) | 备注 |

#### 13. `ent_alarm_rule` 报警规则

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| name | varchar(100) | 规则名称 ✱ |
| rule_type | varchar(20) | 用能超标 / 设备异常 |
| energy_type | varchar(20) | 用能超标时指定能源类型 |
| stat_cycle | varchar(10) | 日 / 月 / 年 |
| threshold_type | varchar(10) | 上限 / 下限 |
| threshold_value | decimal(14,4) | 阈值 ✱ |
| unit | varchar(20) | 单位 |
| level | varchar(10) | 紧急/重要/主要/一般 |
| enabled | tinyint | 是否启用 |
| notify_users | varchar(255) | 通知人 `sys_users.id` 逗号分隔 |
| remark | varchar(255) | 说明 |

#### 14. `ent_alarm_record` 报警记录

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| rule_id / rule_name | uint / varchar | 规则快照（规则改名不影响历史） |
| alarm_type / level | varchar | 快照 |
| period_desc | varchar(50) | 触发周期，如 `2025-04-01` / `2025-04` / `2025` |
| actual_value / threshold_value / unit | decimal / varchar | 实际值、阈值 |
| triggered_at | datetime | 触发时间 |
| status | varchar(20) | 待确认 / 已确认 / 已处理 / 已关闭 |
| handle_by / handle_at / handle_remark | | 处理信息 |

#### 15. `ent_kpi_target` KPI 目标

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| year | int | 年份 ✱ |
| month | int | 0 = 全年，1-12 = 月度 |
| target_type | varchar(30) | 总能耗 / 用电量 / 用水量 / 单位面积能耗 |
| target_value | decimal(14,4) | 目标值 ✱ |
| unit | varchar(20) | 单位 |

> 实际 15 张表（`ent_price_period`、`ent_pv_daily`、`ent_alarm_record` 是子表）。

---

## 5. 后端结构

### 5.1 目录（插件形态）

```text
server/plugin/energy/
├── plugin.go                 # 插件注册入口
├── plugin/plugin.go          # 插件配置持有者
├── config/config.go
├── model/                    # 15 个 model
│   └── request/              # 分页/搜索请求
├── api/                      # enter.go + 各模块 api
├── service/                  # enter.go + 各模块 service
├── router/                   # enter.go + 各模块 router
├── initialize/
│   ├── gorm.go               # AutoMigrate 全部表 + 种子数据
│   ├── api.go                # 注册 SysApi
│   ├── menu.go               # 注册 SysBaseMenu
│   ├── dictionary.go         # 注册字典（能源类型/区域类型/设备类型/行业/企业规模/报警级别）
│   └── router.go
└── analysis/                 # 统计聚合（纯函数 + SQL，不依赖 gin.Context）
```

在 `server/plugin/register.go` 追加一行匿名导入。

### 5.2 接口清单

统一响应 `{ code, data, msg }`，分页 `{ page, pageSize, total, list }`。

**基础数据**（`/energy/<模块>/{create|update|delete|deleteByIds|find|list}`，与 GVA 约定一致）

```text
/energy/enterprise     企业档案（find/get + update，单条）
/energy/department     部门（含 /tree）
/energy/area           区域（含 /layout 批量保存坐标）
/energy/userDept       用户部门归属
/energy/device         设备
/energy/meter          仪表
/energy/pvDevice       光伏设备
/energy/price          价格方案（含 /periods 子表 CRUD）
/energy/factor         排放因子
/energy/kpiTarget      KPI 目标
/energy/alarmRule      报警规则
```

**数据**

```text
POST   /energy/daily/create            单条录入
POST   /energy/daily/batch             批量录入（多能源类型 × 多日期）
GET    /energy/daily/list              列表
DELETE /energy/daily/deleteByIds       批量删除
POST   /energy/pvDaily/create|batch    光伏发电量
GET    /energy/pvDaily/list
POST   /energy/import/usage            上传 Excel 导入用量
POST   /energy/import/master           上传甲方模板 Excel 一次性导入全部基础数据
GET    /energy/import/template         下载导入模板
```

**分析**（只读，全部支持 `startDate/endDate/deptId/areaId/energyType` 过滤）

```text
GET /energy/analysis/overview          总览 KPI（综合能耗 tce / 费用 / 强度 / 同比环比 / 能源构成）
GET /energy/analysis/trend             趋势（granularity=day|month|year）
GET /energy/analysis/ranking           排名（dim=dept|area，含占比，标记 estimated）
GET /energy/analysis/cost              费用构成 + 电价时段结构 + 加权均价
GET /energy/analysis/target            目标完成进度（year + month）
```

**报警**

```text
GET  /energy/alarmRecord/list
PUT  /energy/alarmRecord/handle        确认/处理/关闭
GET  /energy/alarmRecord/pendingCount  未处理数（顶部铃铛）
POST /energy/alarm/scan                手动触发扫描（调试 + 定时任务共用）
```

**报表**

```text
GET /energy/report/energyMonth         月度能耗报表（按部门）
GET /energy/report/energyYear          年度能耗报表
GET /energy/report/audit               能源审计表
GET /energy/report/export              导出 Excel（按 type + 参数）
```

**大屏**

```text
GET /energy/dashboard/kpi              大屏所有 KPI 一次取回
GET /energy/dashboard/map3d            3D 场景数据（区域列表 + 能耗强度 + 光伏 + 报警）
```

### 5.3 权限

- 复用 GVA JWT + Casbin（接口级）+ 菜单/按钮级权限
- 新增 `energy` 角色并绑定全部 energy 接口
- **部门数据权限**（自建，GVA 无此能力）：
  - `ent_user_dept.user_id` → `sys_users.id` 建立用户-部门关系（该表由「部门管理 → 成员」维护）
  - 实现位置：`service` 层统一注入 `scopeDeptIds`，在查询上加 `dept_id IN (...)`

---

## 6. 前端结构

### 6.1 目录

```text
web/src/plugin/energy/
├── api/                    # 每模块一个 js
├── view/
│   ├── overview/index.vue        概览看板（2D 首页）
│   ├── screen/index.vue          能碳驾驶舱（全屏 2D 大屏）
│   ├── screen3d/index.vue        3D 厂区
│   ├── master/{enterprise,department,area,staff,device,meter,pvDevice}.vue
│   ├── data/{usage,pv,import}.vue
│   ├── analysis/{energy,cost,carbon,compare}.vue
│   ├── alarm/{rule,record}.vue
│   ├── report/index.vue
│   └── config/{price,factor,kpiTarget,layout}.vue
├── components/             # KPI 卡、图表容器、报警铃铛
└── three/                  # 3D 引擎（见 §8）
```

### 6.2 菜单结构（`initialize/menu.go` 注册）

```text
能碳管理平台
├─ 概览看板        /energy/overview
├─ 能碳驾驶舱      /energy/screen           （新窗口全屏）
├─ 3D 厂区         /energy/screen3d
├─ 基础数据
│   ├─ 企业档案 / 部门管理（含成员）/ 区域建筑 / 设备台账 / 计量仪表 / 光伏设备 / 数据导入
├─ 能源数据
│   ├─ 用量录入 / 光伏发电
├─ 分析报表
│   ├─ 能耗分析 / 费用分析          ← Phase 4 已完成
├─ 报警中心
│   ├─ 报警规则 / 报警记录
└─ 系统配置
    ├─ 能源价格 / 能耗折算（折标煤系数）/ KPI 目标 / 厂区布局
```

---

## 7. 统计口径（唯一真源）

### 7.1 基础聚合

```text
某能源用量         = SUM(ent_energy_daily.usage_amount) WHERE energy_type = ? AND stat_date BETWEEN ?
总能耗(tce)        = Σ (用量 × coal_factor × 单位换算) / 1000
总费用             = Σ (用量 × 单价)          // 复费率见 §7.2
```

单位换算：`coal_unit` 的分母与用量单位不一致时先对齐。典型情况是生物质（用量按吨，系数按 kgce/kg）需要 ×1000。实现见 `service/analysis.go` 的 `unitScale()`。

### 7.2 电费（复费率估算）

```text
加权均价 = Σ(时段时长h × 时段单价) / 24
电费     = 当日电量 × 加权均价
```

- 时段长度按 `start_time/end_time` 计算，跨零点（谷段 23:00-07:00）按 24 - 已占用时长处理
- **这是估算**：真实复费率结算需要分时电量。前端在电费旁固定显示「按时段加权均价估算」
- 单一费率能源：`用量 × price`

### 7.3 部门/区域分摊（占比法）

```text
区域分摊比 = ent_area.area_m2 / Σ 全部 ent_area.area_m2
部门分摊比 = Σ 该部门及其子部门下的区域面积 / Σ 全部区域面积
分摊用量   = 全厂用量 × 分摊比
```

- 分母不含 `area_m2 = 0` 的区域
- 若存在真实维度数据（`dept_id/area_id` 非空），该能源类型的统计**优先用真实数据，不再分摊**
- 前端在分摊数据旁固定显示「按面积占比估算」

### 7.4 折算系数说明

碳相关口径（排放范围 1/2/3、排放因子）**本项目不做**。`ent_factor` 只使用 `coal_factor` 与 `coal_unit` 两个字段把用量折算成吨标煤。

### 7.5 同比 / 环比

```text
同比 = (本期 - 去年同期) / 去年同期 × 100%
环比 = (本期 - 上一周期) / 上一周期 × 100%
分母为 0 时返回 null，前端显示 `—`
```

### 7.6 强度指标

```text
单位面积能耗 = 总能耗(tce) × 1000 / ent_enterprise.total_area      // kgce/m²
人均能耗     = 总能耗(tce) × 1000 / ent_enterprise.employee_count  // kgce/人
```

### 7.7 目标完成进度

```text
进度 = 已完成量 / ent_kpi_target.target_value × 100%
```

月份按自然月，年度按年；无目标数据时返回 null，前端显示「未设置目标」。

---

## 8. 3D 方案

### 8.1 分层

| 层 | 技术 | 用于 | 依赖 |
| --- | --- | --- | --- |
| A. 3D 图表 | `echarts-gl` | 部门能耗立体柱状图、3D 散点 | 与现有 echarts 5.5 兼容 |
| B. 3D 厂区 | 原生 `three.js` | 厂区楼块场景、点击下钻、光伏屋顶 | 动态 import，不进主包 |

不使用 TresJS（IceGL 文档那套）——场景只有一个，多一层抽象不划算，排查链路长。

### 8.2 厂区场景构成

```text
scene
├─ 地面          半透明 PlaneGeometry + GridHelper
├─ 楼块 × N      BoxGeometry
│                 宽 = sqrt(area_m2 / floors)，深 = 同上，高 = floors × 3.5
│                 材质 MeshStandardMaterial，emissive 随能耗强度变化
│                 颜色映射：kWh/m² → 蓝(#2b6cb0) → 黄(#f6ad55) → 红(#e53e3e)
│                 位置 = (pos_x, pos_y) × gridUnit
├─ 屋顶光伏      楼顶半透明蓝色薄板 + 呼吸动画（该区域有光伏设备时）
├─ 标签          CSS2DRenderer：区域名 / 当日能耗 / 能耗强度
├─ 能源流向      Curve + Points 粒子，从动力站流向各区域
└─ 交互          OrbitControls + Raycaster → 右侧抽屉展示该区域详情
```

### 8.3 关键约束

| 项 | 要求 |
| --- | --- |
| 布局坐标来源 | `系统配置 → 厂区布局` 页面 2D 网格拖拽写入 `ent_area.pos_x/pos_y` |
| 打包 | three.js 仅在 `screen3d` 路由内 `import()` |
| 降级 | `WebGLRenderingContext` 检测失败 → 自动切 2D 大屏并提示 |
| 资源 | 全部程序化几何体，零外部模型/贴图 |
| 适配 | 1920×1080 定宽 + `transform: scale()` |
| 帧率 | `requestAnimationFrame` 上限 30fps，页面不可见时暂停 |
| 卸载 | 路由离开必须 `dispose()` 几何体/材质/纹理/renderer |

---

## 9. Excel 导入规格

### 9.1 主入口：一键导入甲方模板

`POST /energy/import/master`，上传甲方那份 `能碳计量平台_基础数据模板_v2.xlsx`，按 **sheet 名称**定位：

| Sheet | 入库表 | 冲突策略 |
| --- | --- | --- |
| 1.企业基本信息 | `ent_enterprise` | 覆盖（单行） |
| 2.部门信息 | `ent_department` | 按 `code` upsert |
| 3.区域建筑信息 | `ent_area` | 按 `code` upsert |
| 4.人员信息 | `ent_user_dept` | 按 `sys_users.username` 匹配系统用户，匹配不到则跳过并记入告警清单 |
| 5.设备信息 | `ent_device` | 按 `code` upsert |
| 6.能源价格方案 | `ent_energy_price` + `ent_price_period` | 按 `code` upsert |
| 7.计量仪表信息 | `ent_meter` | 按 `code` upsert |
| 8.报警阈值配置 | `ent_alarm_rule` | 全部重建 |
| 9.排放因子配置 | `ent_factor` | 按 `energy_type` upsert |
| 11.光伏设备信息 | `ent_pv_device` | 按 `code` upsert |
| 12.每日用量数据 | `ent_energy_daily` | 按 `(stat_date, energy_type)` upsert |

实现要点：
- 按表头文字定位列，**不按列序号**（甲方可能插列）
- 名称型外键（如「生产车间A」）先查字典/表得到 ID，查不到记入告警清单，不阻塞
- 单事务 + 逐行校验，返回 `{ success, failed, errors: [{sheet, row, msg}] }`
- 导入前跑一次预览（dry-run）返回统计数字，供实施确认

### 9.2 导出

| 出口 | 内容 |
| --- | --- |
| 用量导入模板 | 空模板，可直接下载填写 |
| 月度/年度能耗报表 | 多 sheet：汇总 / 分部门 / 分区域 / 明细 |
| 碳排报告 | 范围1/2/3 分列 + 强度 |
| 能源审计表 | 按能源类型 × 月份 |

实现用已有依赖 `excelize/v2`（`server/go.mod` 已含 v2.9.0）。

---

## 10. 报警引擎

### 10.1 执行方式

- GVA `timer` 定时任务，每日 00:10 扫描
- 也可手工 `POST /energy/alarm/scan` 触发（带 `date` 参数，便于补算历史）
- 幂等：同一 `(rule_id, period_desc)` 已存在记录则跳过

### 10.2 判定逻辑

| rule_type | 统计周期 | 取值 | 判定 |
| --- | --- | --- | --- |
| 用能超标 | 日/月/年 | 该周期内该能源类型用量合计 | > 上限 |
| 碳排超标 | 日/月/年 | 该周期内碳排合计 (tCO₂) | > 上限 |
| 设备异常 | — | 无数据源 | 跳过，记录「未接入」日志 |

### 10.3 通知

- 站内：顶部铃铛 `pendingCount` + 报警列表
- 邮件：复用 GVA email 插件（`notify_users` → `sys_users.email`），邮件服务未配置时静默跳过

---

## 11. 部署

### 11.1 Docker Compose

```text
deploy/energy/
├── docker-compose.yml
├── .env.example
├── mysql/init.sql           # 建库 + 时区
├── server/Dockerfile        # 多阶段：golang:1.22 → alpine
└── web/Dockerfile           # node 构建 → nginx
```

服务：`mysql:8.0` / `server` / `web(nginx)`，数据卷挂 MySQL 与上传目录。

- 时区统一 `Asia/Shanghai`
- `web/nginx.conf` 反代 `/api` 到 server，`try_files` 兜底 SPA 路由
- 首次启动走 GVA 初始化页建库建管理员，或由 `init.sql` 预置

### 11.2 交付物

1. `docker compose up -d` 一键起
2. 环境变量说明（`.env.example`）
3. 管理员初始账号 + 初始化步骤
4. 数据导入操作手册（对着甲方 Excel 讲）
5. 口径说明文档（§7 单独抽出给甲方）

---

## 12. 实施阶段与验收

| 阶段 | 内容 | 人天 | 验收标准 |
| --- | --- | --- | --- |
| **P1** | 插件骨架、15 张表、部门树、权限、菜单/API/字典注册 | 5 | 后端起得来，菜单出现，部门能增删改查，Casbin 生效 |
| **P2** | 基础数据 8 模块 CRUD（企业档案/部门+成员/区域/设备/仪表/价格方案/因子/KPI 目标）+ 甲方模板一键导入 | 7 | 甲方 Excel 上传后基础表都有数据，每张表都能查改 |
| **P3** | 用量录入（单条/批量）、光伏发电、KPI 目标 | 4 | 能录一个月电水气数据并在列表看到 |
| **P4** | 分析接口 5 个 + 能耗/费用 2 个分析页（碳排不做） | 10 | 趋势/构成/排名/费用/强度/目标全部出图，数字与 §7 公式一致 |
| **P5** | 报警规则 + 记录 + 扫描 + 处理流程 + 铃铛 | 3 | 造一条超阈值数据能自动生成报警并可处理 |
| **P6** | 报表中心 4 张报表 + Excel 导出 | 4 | 导出文件能用 Excel 打开、数字对得上 |
| **P7** | 2D 大屏（1920×1080、轮播、告警弹窗） | 4 | 全屏投屏无留白、无滚动条，刷新 30s 自动更新 |
| **P8** | 3D 厂区 + 布局页 + echarts-gl 立体柱状 + 降级 | 5 | 楼块可拖转、颜色随能耗变化、点击下钻、WebGL 关闭时自动降级 |
| **P9** | 演示数据（24 个月）、Docker Compose、交接文档 | 5 | 新机器 `compose up` 后 10 分钟内能演示 |
| | **合计** | **47** | |

### 12.1 演示数据

甲方模板只给 10 天数据，做不出同比环比。需要脚本生成 **24 个月**数据：

- 工作日 / 周末区分（周末 ×0.75）
- 夏季（6-9 月）×1.15，冬季（12-2 月）×1.1
- 光伏发电量与日照季节正相关，夜间为 0
- 保留 2-3 处故意超阈值数据，用于演示报警

生成器放 `server/plugin/energy/initialize/seed.go`，通过 `POST /energy/import/demo` 触发（默认关闭，需 `system.env=dev`）。

---

## 13. 风险清单

| 风险 | 影响 | 应对 |
| --- | --- | --- |
| 甲方后期要求实时采集 | 数据模型缺分钟级表 | 预留 `ent_energy_daily.data_source = 采集`；分钟级表待定，不提前建 |
| 甲方质疑分摊排名不真实 | 验收争议 | 前端固定标注「按面积占比估算」，交付文档写明 |
| 电费与甲方实际账单不符 | 验收争议 | 标注「按时段加权均价估算」，不承诺等于结算额 |
| 生物质碳排口径 | — | 碳不在范围内，不涉及 |
| 现场机器无 WebGL | 3D 白屏 | 自动降级 2D 大屏 + 提示 |
| 折标煤系数/蒸汽因子不确定 | 计算结果偏差 | 系数全部可在「排放因子」页改，交付前与甲方核对一次 |
| 甲方 Excel 格式变动 | 导入失败 | 按表头文字定位列；错误清单精确到 sheet + 行号 |

---

## 14. 实施进度

| 阶段 | 状态 | 验证方式 |
| --- | --- | --- |
| P1 插件骨架 + 15 表 + 部门/权限 | ✅ 完成 | `go build`、5 个单测、MySQL 8 真实建表、`vite build` |
| P2 基础数据 8 模块 + Excel 导入 | ✅ 完成 | 甲方真实模板导入测试：126 行成功 / 0 失败（人员 8 行因测试库无账号按设计跳过）；`vite build` 通过 |
| P3 用量录入 + 光伏 + 目标 | ✅ 完成 | 6 个新单测（重复校验、字段校验、upsert 覆盖、事务回滚、光伏自用上限）；KPI 目标已在 P2 完成 |
| P4 能耗/费用分析 | ✅ 完成 | 7 个新单测（加权均价、单位换算、聚合、部门分摊、排名合计、同比环比、趋势分组），共 18 个全过 |
| P5 报警引擎 | ✅ 完成 | 7 个新单测（日/月阈值、幂等不刷屏、未超标不报、设备类与停用规则不参与扫描、规则校验、处理流程），共 26 个全过 |
| P6 报表中心 | ✅ 完成 | 5 个新单测（月报部门/区域分摊、部门权限折算、年报 12 行、审计表、**导出 xlsx 后重开逐层校对**），共 31 个全过 |
| P7 2D 大屏 | ✅ 完成 | 4 个新单测（大屏聚合、绿电占比、目标回退全年、空库不白屏），共 35 个全过 |
| P8 3D 厂区 | ✅ 完成 | 4 个新单测（自动布局、分摊与光伏识别、手工布局持久化、空库不白屏），共 39 个全过；three.js 已隔离到独立 chunk（557KB），3D 页自身仅 7KB |
| **P10 生产域闭环（MES 扩展）** | ✅ 完成 | 4 张表（产品/计划/工单/报工）+ 4 个页面；6 个单测（报工累加与状态流转、超量拒绝、已关闭拒绝、删除回滚、编辑不清零、基础校验）；实测闭环：建产品→计划→工单→报工 30→报工 70 完工→超量被拒→删报工回退 |
| **P11 设备域** | ✅ 完成 | 5 张表（状态流水/维保计划/维保记录/维修单/预测规则）+ 设备台账扩 7 字段 + 6 个页面；实测：状态切换写流水且重复切换被拒、维保执行后到期日顺延 30 天、维修单录入、按故障次数规则命中并在驾驶舱显示、驾驶舱运开率/状态分布/到期提醒/故障 TOP 全部有数 |
| **P12 质量域** | ✅ 完成 | 3 张表（检验项/检验单/检验明细）+ 3 个页面；SPC 四种控制图（X̄-R / X̄-S / I-MR / P）+ Cp/Cpk/Pp/Ppk + 三条判异规则；13 个单测固定公式（含手工可验算的 CL/UCL/σ/Cpk），实测四图全部出数且判定/公式与手算一致 |
| **P13 BI 驾驶舱** | ✅ 完成 | 新增 `dashboard/production` 生产统计聚合（工单状态/达成率/不良率/日产量/产品 TOP），复用已有质量、设备、能耗聚合接口；四分屏暗色大屏一页呈现；实测四分区全部有数并能通过 9005 访问 |
| P9 演示数据 + 部署 | ✅ 完成 | 3 个新单测（24个月生成/固定种子可重现/参数校验）；`docker compose config` 校验通过；交接文档 `deploy/energy/README.md` |
| **P18 admin 模拟数据菜单** | ✅ 完成并验证 | 超管专属菜单 + `simulation/preview`、`simulation/generate`；按任意区间（≤24个月）重建全流程，主数据只补不删；同 seed 可复现；6 个月实测约 10s、0 跳过；`go test ./plugin/energy/...`、`npm run build` 通过；admin 菜单 114→115、admin_test 68 不变 |

## 15. 计划变更记录

| 日期 | 变更 |
| --- | --- |
| 初期 | 建立文档，确认 §2 四项决策 |
| P2 期间 | 确认基础表复用 GVA（用户/角色/菜单/字典/参数），仅自建部门；`ent_staff` 改为 `ent_user_dept` 归属表，不做人员 CRUD |
| P2 期间 | 路由与接口权限统一从 `api.MasterRoutes` 派生；接口路径统一为 `/energy/<模块>/<动作>` |
| P2 期间 | 实测发现：甲方模板的「企业基本信息」页 `填写值` 列是空的（示例写在最后一列），因此企业档案不会被导入，需实施时在页面填写 |
| P3 期间 | 原始用量表**不套部门数据权限**：当前数据形态是全厂合计，只有一个维度；部门级数字在第 P4 层按面积分摊算出来后再套权限 |
| P3 期间 | `CrudList` 的 pageSize 上限从 100 放宽到 1000，供批量录入表格一次拉回整段区间 |
| P4 期间 | **确认碳相关业务不做**：不做碳核算/碳报告/排放范围，不做碳排分析页；`ent_factor` 只用于承载折标煤系数，CO₂ 列为模板兼容而保留但不使用；导入时跳过模板里的 3 条「碳排放超标」报警规则；KPI 目标类型去掉「碳排」 |
| P4 期间 | 分析接口从计划的 9 个精简到 5 个：`composition`/`intensity` 合并进 `overview`，`analysis/tou`（尖峰平谷电量接口）**删除** —— 只有日总电量，算不出分时电量，不能编造 |
| P5 期间 | 报警只扫「用能超标」；设备异常类规则可配但永久不触发（列表标注「未接入数据源」） |
| P5 期间 | **邮件通知不做**：私有化环境没有 SMTP，写了就是死代码；通知只做站内（报警记录页 + 待确认计数）。顶部全局铃铛需要改 GVA 公共 header，性价比低，放到 P7 大屏里展示 |
| P6 期间 | 报表统一用 `ReportTable` 结构，页面与 Excel 导出共用同一份数据；tce 在报表里统一保留 3 位小数，合计行用未舍入的总量算（避免逐行舍入误差累积） |
| P7 期间 | 大屏用 `position: fixed` 盖在 GVA 布局之上，**不改共享路由**，避免动菜单/权限体系；全屏用已有的 `screenfull` 依赖 |
| P7 期间 | 大屏一个接口取回全部区块（`dashboard/kpi`），不做 8 个并行请求；单次请求失败不弹窗，等下一轮 30s 刷新 |
| P7 期间 | KPI 目标回退规则：当月没配目标就用年度目标，此时实际值取**全年累计**（拿一个月的用量比全年预算没意义） |
| P8 期间 | **不做 echarts-gl 的 3D 柱状图**：为一个图表引入一套新依赖与 API，视觉收益低于成本，3D 只保留 three.js 厂区一个技术栈 |
| P8 期间 | **楼块颜色改按区域类型，不按能耗强度**。实测发现：面积占比分摊下 `强度 = 全厂能耗/总面积` 是常数，按强度着色会让所有楼块同一个颜色且都落在色阶最高端（全片红）。区域类型是模板真实字段，用它着色既真实又有辨识度；强度数字照常展示 |
| P8 期间 | 楼块尺寸由「面积 ÷ 楼层」反推边长，位置来自「厂区布局」页；一条都没摆过时后端自动给一版网格布局，避免首次打开是空白 |
| P9 期间 | 部署采用 GVA 官方「初始化页」流程：`config.docker.yaml` 以卷挂载且初始 mysql 段为空，首次启动必须走初始化页建表建管理员。**不预填配置**，否则会跳过初始化导致没有表和 admin 账号 |
| P9 期间 | 演示数据接口需 `confirm=yes` 才执行（会覆盖区间用量），且使用固定随机种子保证可重现 |
| P9 期间 | web 镜像用 `npm ci` + 自有 nginx.conf（`/api/` 反代到 `server:8888/`，用服务名而非硬编码 IP）；server 镜像不跑 `go mod tidy`，避免构建期改依赖 |
| P9 验证期间 | **修复严重缺陷**：能碳接口没有任何 casbin 策略。GVA 在初始化时按当时的 `sys_apis` 生成策略，插件在数据库就绪后才注册接口，时序决定能碳接口永远不会被授权 —— 新部署完点进能碳平台每个页面都是「权限不足」。修法：插件注册接口后显式授予角色 888（幂等）。实测策略数 0 → 104 |
| P9 验证期间 | **同类缺陷（更严重）**：能碳菜单没有挂到角色，`sys_authority_menus` 里 0 条关联 → 侧边栏看不到「能碳管理平台」，用户反馈「登录后没看到菜单」。修法：注册菜单后显式关联角色 888（幂等）。实测 0 → 26 条，`/menu/getMenu` 返回正确菜单树 |
| P9 验证期间 | 演示数据补齐「组织 + 价格方案」：否则装完直接演示时费用全是 0、部门排名为空。已实测生成后 totalCost=125405 元、4 个部门排名、KPI 目标进度正常 |
| P9 验证期间 | Excel 导出改为把默认 `Sheet1` 直接改名，不再「新建再删除」，避免客户拿到的文件里留下 `sheet2.xml` 痕迹 |
| P10 期间 | **需求范围扩大**：客户补充 7 大项（生产计划/工单/报工、设备维保/维修/预测性维护、质量来料/完工检验/SPC、BI 四屏）。原「能碳平台」只覆盖其中的能源部分，现扩展为 MES + 设备 + 质量 + BI |
| P10 期间 | **不新建 `mes` 插件**，在 `energy` 插件内加模块：可直接复用 masterCrud 配置驱动组件、EChart 封装、泛型 CRUD、统计层，零迁移风险。代价只是 API 路径前缀是 `/energy/mfg*`，用户不可见 |
| P10 期间 | 报工**不支持编辑**，改错就删掉重录：编辑会让工单累计数量反复回滚，容易出错。删除时用 SUM 重算而非做减法，历史数据有偏差也能自我修正 |
| P10 期间 | 工单的 `done_qty`/`bad_qty` 只由报工维护；`PrepareWorkOrder` 在编辑时强制还原系统值，否则表单保存一次就会把进度清零 |
| P10 期间 | 通用组件新增 `remote` 下拉机制（页面写 `{type:'remote', source:'mfgProduct'}` 即可）与 `edit:false` 开关，后续单据页仍可只写 config |
| P11 期间 | **设备状态只由人工切换**（客户确认），维修单/维保记录都不自动改设备状态；每次切换写一条 `dev_status_log`，设备驾驶舱的运开率完全依赖这份流水 |
| P11 期间 | 运开率 = 区间内「运行」状态时长 ÷ 区间总时长，按状态流水切分计算；状态流水是唯一数据源，没切过状态就没有运开率 |
| P11 期间 | 「设备预测性维护」是**规则提醒**不是机器学习：按周期（距上次维保 N 天）/ 按故障次数（近 N 天报修数）/ 按累计运行天数，三者都可解释、不依赖传感器 |
| P11 期间 | 维保记录登记后自动把计划的下次到期日顺延一个周期；删除记录时按剩余记录重算到期日（与报工一致的重算策略） |
| P12 期间 | **来料检验与完工检验合并成一张表**，用 `stage` 区分（供应商 / 工单号为并集字段）：省两张表，明细与 SPC 的数据源只有一份 |
| P12 期间 | 检验明细的「合格/不合格」由**后端**按检验项的规格上下限判定，不信任前端传值；超规格时自动写备注说明 |
| P12 期间 | SPC 只读 `qa_inspection_detail` 的实测值：X̄-R/X̄-S 按连续 N 个值切子组，I-MR 按单值，P 图按检验批次；单次查询上限 500 个实测值 / 300 个批次 |
| P12 期间 | 判异规则只做三条（超控制限、连续 7 点同侧、连续 7 点单调），不做完整的 Western Electric 八条，避免客户看不懂术语 |
| P13 期间 | BI 做成**四分屏单页**（生产/质量/设备/能耗 各占一格）而不是四个菜单四个大屏：投屏时一屏看全，不用点切换 |
| P13 期间 | 只新增生产统计一个聚合接口，质量/设备/能耗直接复用 `qa/statistics`、`dashboard/device`、`dashboard/kpi`，不重复写查询 |
| P13 期间 | 菜单自动授权的 LIKE 匹配补上了 `bi%`：之前只匹配 `energy/mfg/dev/qa`，BI 菜单名是 `biScreen` 会漏掉 |
| P18 期间 | **模拟数据只给超管**：菜单 `simulate` + 角色 888 关联；`ensureSimulationMenuOnlySuperAdmin` 每次启动清理非 888 关联，admin_test 的 68 个菜单不动 |
| P18 期间 | 生成前**只清业务单据/流水**，主数据缺失才补；不做「只清区间」——期初库存/成本/报警需要整段重建才能勾稽 |
| P18 期间 | 生成器按业务域拆独立随机种子（生产/质量/设备/能源/光伏/退料），避免某个批次因库存跳过导致后面能源数字整体错位 |
| P18 期间 | 旧 `import/demo`、`import/chemDemo` 接口保留兼容，不在本次页面使用；新页面接口只授予 888 |
| P18 期间 | 修复工作台「待处理报警」写死字面量导致永远为 0：改用 `model.AlarmPending`，待确认报警能进首页待办 |
