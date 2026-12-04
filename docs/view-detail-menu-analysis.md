# 业务页面「查看详情」按钮改造分析

> 本文档是 T1（需求分析）交付物，也是后续「查看详情」按钮改造任务的**唯一实施依据**。
>
> - 数据基准：`admin_test`（`sys_users.id = 3`，`authority_id = 1000`）
> - 数据库：本地 MySQL `energy-local-mysql`，库 `gva`（只读查询，未写库）
> - 代码基准：`/opt/code/gin-vue-admin` 当前工作区
> - 分析日期：2026-11-30
> - 说明：T1 只做分析与清单，不修改任何业务代码。

---

## 1. 目标与边界

### 1.1 目标

为 gin-vue-admin 能碳平台中**真正具有单条记录详情价值**的业务页面增加只读【查看】按钮，并新增统一的按钮权限点 `key = view`、`desc = 查看`，同步授权给对应菜单当前已授权的角色。

### 1.2 边界

- **只覆盖 `admin_test`（角色 1000）实际可见菜单**；不可见菜单不在本期实施范围（同结构页面的后续扩展见附录 C）。
- **不是所有含【操作】列的页面都加按钮**。必须同时满足第 2 节的 A/B/C/D 四项判定。
- 只做**只读查看**，不新增编辑、保存、审核、下推等写操作。
- 不改 GVA 内核系统页面（角色、菜单、用户、字典、参数、操作历史、登录日志等），理由见第 7 节。
- 按钮权限点只覆盖判定为「需要」的菜单，绝不为不需要的菜单凑数建按钮。

---

## 2. 判定原则（必须遵守）

| 编号 | 原则 | 落地解释 |
| --- | --- | --- |
| **A** | 页面是数据记录列表且有行级操作列 | 包括 `masterCrud` / `docCrud` 共享组件**隐式生成**的【操作】列，以及自定义表格中显式的【操作】列。容器、单页表单、导入页、看板、报表不算。 |
| **B** | 单条记录存在列表字段之外的详情价值 | 包括：更多业务字段（非仅备注）、子表/明细行、处理记录、审计/追溯信息、关联单据等。**仅有 `remark` 备注或 1~2 个静态联系字段不视为独立详情价值**（列表 + 编辑弹窗即可查看）。 |
| **C** | 增加只读查看确实有用，且不重复页面已有的「明细/详情/COA」等入口 | 已有等价入口的页面不再新增，例如：`明细`、`详情`、`COA`、`父子物料`、`配比明细`、`工序步骤`、`分时时段`、`成员`、`状态流水`、GVA `参数管理` 已有「查看详情」。 |
| **D** | 页面不是纯看板、报表、分析页、单页表单、数据导入页或仅需整体配置的页面 | 纯展示/分析/导入/整体布局配置一律不加。 |

**判定规则：A + B 同时成立，且 C、D 同时成立 →「需要查看详情」；否则「不需要」，并逐项写明原因。**

补充口径：

1. `masterCrud` 的【操作】列是组件内固定渲染的（`编辑/删除` + `rowActions` 插槽），即使页面没有写插槽也存在，因此所有 `masterCrud` 页面均视为「有操作列」。
2. `docCrud` 的【操作】列同样是组件内固定渲染的（`编辑/审核/弃审/[下推]/删除` + `rowActions` 插槽），所有单据页均视为「有操作列」。
3. 详情价值按「实质」判断，不能因为表单里还有 1 个备注字段就给每个主数据页加按钮。
4. 已有等价入口的判定以**页面级入口**为准（如配方管理的「配比明细」抽屉已承载配方行详情）。

---

## 3. 数据基线（数据库核对结果）

### 3.1 用户与角色

| 项目 | 值 |
| --- | --- |
| 用户 | `sys_users.id = 3`，`username = admin_test`，`nick_name = 测试管理员`，`enable = 1` |
| 角色 | `sys_authorities.authority_id = 1000`，`authority_name = 能源系统管理员`，`parent_id = 888` |
| 菜单授权 | `sys_authority_menus` 中角色 1000 共 **69 条** |

角色 ID ↔ 名称对照（`sys_authorities`）：

| authority_id | authority_name | 说明 |
| ---: | --- | --- |
| 888 | 管理员 | 超级管理员，拥有全部菜单 |
| 1000 | 能源系统管理员 | 本任务基准角色（admin_test） |
| 1001 | 生产主管 | 仅仪表盘/个人信息 |
| 1002 | 设备工程师 | 设备管理相关菜单 |
| 1003 | 质量工程师 | 质量管理相关菜单 |
| 1004 | 能源分析员 | 能源数据/分析/报警/大屏 |
| 1005 | 只读查看 | 分析/报表/大屏只读角色 |
| 9528 | 测试角色 | 仪表盘/个人信息/关于我们 |

### 3.2 菜单口径

| 指标 | 数量 | 说明 |
| --- | ---: | --- |
| `sys_authority_menus` 授权菜单 | **69** | 含容器和隐藏页 |
| 侧边栏实际可见菜单（`hidden = 0`） | **67** | 其中页面菜单 57 个、容器菜单 10 个 |
| 隐藏但已授权页面 | **2** | `person 个人信息`、`about 关于我们`（GVA 内置，`hidden = 1`） |
| 容器菜单（仅分组/路由容器） | **10** | `chemMdm、chemMfg、qa、energyDev、dev、energyData、energyAnalysis、energyAlarm、energyConfig、superAdmin` |
| 页面菜单（有 component） | **59** | 57 个可见 + 2 个隐藏 |
| 其中 GVA 内置页面菜单 | **10** | `dashboard、authority、menu、user、dictionary、operation、sysParams、loginLog、person、about` |

> 结论：`admin_test` 的「可见菜单」按侧边栏口径为 **67 个**；若按数据库授权口径则为 **69 个**（多出 2 个隐藏页）。两者都已在第 4 节矩阵中逐一覆盖。

### 3.3 现有按钮权限

```sql
SELECT COUNT(*) FROM sys_base_menu_btns;   -- 0
SELECT COUNT(*) FROM sys_authority_btns;   -- 0
```

当前库中**没有任何按钮权限点**，本次新增 `view/查看` 不会与既有按钮冲突。

### 3.4 菜单 → 页面文件核对

角色 1000 授权菜单中所有带 `component` 的 60 条记录（含 `superAdmin` 路由容器）均能在仓库中找到对应 `.vue` 文件，无缺失。菜单 `energyMaster` 容器已被 `menu.go` 的 `consolidateMenus()` 合并进 `chemMdm 主数据`，因此「基础数据」页面实际挂在「主数据」下。

### 3.5 菜单注册机制（`server/plugin/energy/initialize/menu.go`）

- `utils.RegisterMenus` 按 `name` FirstOrCreate：父节点 + 子节点分组注册，容器菜单不写 `Component`，页面菜单写插件内相对路径；
- `restructureMenus()` / `consolidateMenus()` 负责交付版菜单收敛：把「基础数据」并入「主数据」、把能源域挂到「能源与设备」下、隐藏「关于我们」；
- `grantMenusToSuperAdmin()` 只负责 888 超管的菜单授权；角色 1000/1002/1003/1004 的菜单由运维在角色管理中授权（本任务基线即为此结果）；
- `grantMenuLikeSibling("devCheckItem", "devMaintainPlan")` 说明新菜单需跟随兄弟菜单的现有角色授权，本次按钮权限也应采用同样的「按菜单现有 `sys_authority_menus` 角色补齐」原则。

---

## 4. 判定矩阵（全部 69 个授权菜单）

> 说明：
> - 「页面实现」中 `masterCrud` / `docCrud` 均为 `web/src/plugin/energy/components/` 下的共享组件。
> - 「操作列」= 页面是否存在行级操作列；`masterCrud`/`docCrud` 标注为「有（隐式）」。
> - 原因代号：**R1** 列表字段已完整/无列表外详情价值；**R2** 已有等价明细/详情入口；**R3** 纯看板/报表/分析/大屏；**R4** 单页表单/导入页/布局页等非列表页；**R5** 容器菜单（无页面）；**R6** GVA 内置系统页（无业务详情价值或已有详情入口）；**需要** 详见第 5 节。
> - 「角色」为 `sys_authority_menus` 当前实际授权角色 ID（含 888 超级管理员）。

### 4.1 能碳平台业务页面（34 个）

| 菜单 id | name | title | 页面文件（component） | 父级 | 授权角色 | 页面实现 | 操作列 | 判定与理由 |
| ---: | --- | --- | --- | ---: | --- | --- | --- | --- |
| 53 | energyEnterprise | 企业档案 | plugin/energy/view/master/enterprise.vue | 113 | 888,1000 | 单页表单（全库唯一记录） | 无 | ❌ 不需要：R4，单页表单，无列表/行级操作，全字段在一个表单内 |
| 54 | energyDepartment | 部门管理 | plugin/energy/view/master/department.vue | 113 | 888,1000 | 自定义树表 | 有（成员/新增子部门/编辑/删除） | ❌ 不需要：R2，已有「成员」入口承载成员子表；列表已展示部门全部字段 |
| 55 | energyArea | 区域建筑 | plugin/energy/view/master/area.vue | 113 | 888,1000 | masterCrud | 有（隐式） | ❌ 不需要：R1，列表列与表单字段一一对应，无子表/关联记录 |
| 56 | energyDevice | 设备台账 | plugin/energy/view/master/device.vue | 113 | 888,1000 | masterCrud + 资产字段 | 有（隐式） | ✅ **需要**：列表缺出厂/资产编号、投运日期、默认维保周期、安装位置等资产信息，且设备需聚合维保/维修/状态记录（详见 5.1） |
| 57 | energyMeter | 计量仪表 | plugin/energy/view/master/meter.vue | 113 | 888,1000 | masterCrud | 有（隐式） | ❌ 不需要：R1，列表 8 个字段已覆盖全部仪表信息，无子表 |
| 58 | energyPvDevice | 光伏设备 | plugin/energy/view/master/pvDevice.vue | 113 | 888,1000 | masterCrud | 有（隐式） | ❌ 不需要：R1，列表字段完整，无单条详情价值 |
| 59 | energyImport | 数据导入 | plugin/energy/view/data/import.vue | 113 | 888,1000 | 数据导入页 | 无 | ❌ 不需要：R4，导入/预检页，无记录列表 |
| 60 | energyUsage | 用量录入 | plugin/energy/view/data/usage.vue | 46 | 888,1000,1004 | Tab：批量录入 + masterCrud 数据明细 | 有（隐式，仅数据明细 tab） | ❌ 不需要：R1，数据明细列表已展示日期/能源/用量/单位/来源/备注全部字段 |
| 61 | energyPv | 光伏发电 | plugin/energy/view/data/pv.vue | 46 | 888,1000,1004 | Tab：批量录入 + masterCrud 数据明细 | 有（隐式，仅数据明细 tab） | ❌ 不需要：R1，列表已展示日期/发电量/自用/上网/备注全部字段 |
| 62 | energyAnalysisEnergy | 能耗分析 | plugin/energy/view/analysis/energy.vue | 47 | 888,1000,1004,1005 | 分析页（KPI+图表+明细聚合） | 无 | ❌ 不需要：R3，纯分析报表页，行级明细是聚合结果而非业务记录 |
| 63 | energyAnalysisCost | 费用分析 | plugin/energy/view/analysis/cost.vue | 47 | 888,1000,1004,1005 | 分析页（KPI+图表+明细聚合） | 无 | ❌ 不需要：R3，纯分析报表页 |
| 64 | energyAlarmRecord | 报警记录 | plugin/energy/view/alarm/record.vue | 48 | 888,1000,1004 | 自定义表格 | 有（处理） | ✅ **需要**：列表缺处理时间、处理说明等处理记录/审计信息；「处理」是写操作，不能替代只读查看（详见 5.2） |
| 65 | energyAlarmRule | 报警规则 | plugin/energy/view/alarm/rule.vue | 48 | 888,1000 | masterCrud | 有（隐式） | ❌ 不需要：R1，规则配置项少且列表已展示名称/类型/能源/周期/条件/阈值/单位/级别/启用/说明 |
| 66 | energyPrice | 能源价格 | plugin/energy/view/config/price.vue | 52 | 888,1000 | masterCrud + 分时时段抽屉 | 有（隐式） | ❌ 不需要：R2，已有「分时时段」入口承载复费率子表；列表字段完整 |
| 67 | energyFactor | 能耗折算 | plugin/energy/view/config/factor.vue | 52 | 888,1000 | masterCrud | 有（隐式） | ❌ 不需要：R1，折标煤系数配置项少，列表字段完整 |
| 68 | energyKpiTarget | KPI 目标 | plugin/energy/view/config/kpiTarget.vue | 52 | 888,1000 | masterCrud | 有（隐式） | ❌ 不需要：R1，列表字段完整，无子表 |
| 69 | energyLayout | 厂区布局 | plugin/energy/view/config/layout.vue | 52 | 888,1000 | 网格布局编辑器 | 无 | ❌ 不需要：R4，整体布局配置页，无记录列表 |
| 76 | devStatus | 设备状态 | plugin/energy/view/dev/status.vue | 75 | 888,1000,1002 | 自定义 Tab（设备状态 + 状态流水） | 有（切换状态） | ✅ **需要（2026-12-04 追加）**：按「所有含操作列的列表都要有查看」口径补齐；只读详情展示设备台账全字段，切换记录仍由「状态流水」页签承载（详见 14） |
| 77 | devMaintainPlan | 维保计划 | plugin/energy/view/dev/maintainPlan.vue | 75 | 888,1000,1002 | masterCrud + 检查项明细子表 | 有（隐式；执行） | ✅ **需要**：检查项明细、保养内容、备注不在列表；「执行」是写操作，不能替代只读查看（详见 5.3） |
| 78 | devMaintainRecord | 维保记录 | plugin/energy/view/dev/maintainRecord.vue | 75 | 888,1000,1002 | masterCrud + 检查项结果 | 有（隐式；详情） | ❌ 不需要：R2，已有「详情」按钮展示检查项实际值/判定/备注 |
| 79 | devRepair | 设备维修 | plugin/energy/view/dev/repair.vue | 75 | 888,1000,1002 | masterCrud | 有（隐式） | ✅ **需要**：列表缺故障原因、处理措施、报修人、修复时间、备注等维修档案关键字段（详见 5.4） |
| 80 | devPredictRule | 预测性维护 | plugin/energy/view/dev/predictRule.vue | 75 | 888,1000,1002 | masterCrud | 有（隐式） | ❌ 不需要：R1，规则配置项少，列表已展示规则关键字段 |
| 81 | devDashboard | 设备驾驶舱 | plugin/energy/view/dev/dashboard.vue | 75 | 888,1000,1002 | 看板（KPI+图表） | 无 | ❌ 不需要：R3，纯看板 |
| 466 | devCheckItem | 检查项 | plugin/energy/view/dev/checkItem.vue | 75 | 888,1000,1002 | masterCrud | 有（隐式） | ❌ 不需要：R1，检查项 4 个字段全部在列表展示 |
| 379 | qaIncoming | 来料检验 | plugin/energy/view/qa/incoming.vue（复用 qa/inspection.vue） | 82 | 888,1000 | masterCrud（共享检验单组件，锁定阶段） | 有（隐式；明细/COA） | ❌ 不需要：R2，已有「明细」与「COA」入口 |
| 380 | qaInprocess | 过程检验 | plugin/energy/view/qa/inprocess.vue（复用 qa/inspection.vue） | 82 | 888,1000 | masterCrud（共享检验单组件，锁定阶段） | 有（隐式；明细） | ❌ 不需要：R2，已有「明细」入口 |
| 381 | qaFinal | 成品检验 | plugin/energy/view/qa/final.vue（复用 qa/inspection.vue） | 82 | 888,1000 | masterCrud（共享检验单组件，锁定阶段） | 有（隐式；明细/COA） | ❌ 不需要：R2，已有「明细」与「COA」入口 |
| 83 | qaItem | 检验项配置 | plugin/energy/view/qa/item.vue | 82 | 888,1000,1003 | masterCrud | 有（隐式） | ❌ 不需要：R1，列表已展示编码/名称/物料/阶段/类型/单位/标准值/上下限/方式，仅备注未列 |
| 85 | qaSpc | SPC 分析 | plugin/energy/view/qa/spc.vue | 82 | 888,1000,1003 | 分析页（控制图+过程能力） | 无 | ❌ 不需要：R3，纯分析页 |
| 154 | qaSample | 留样管理 | plugin/energy/view/qa/sample.vue | 82 | 888,1000 | masterCrud | 有（隐式） | ❌ 不需要：R1，列表已展示留样编号/批号/物料/日期/到期/数量/单位/位置/状态，仅备注未列 |
| 49 | energyScreen | 能碳驾驶舱 | plugin/energy/view/screen/index.vue | 146 | 888,1000,1004,1005 | 2D 大屏 | 无 | ❌ 不需要：R3，纯大屏看板 |
| 50 | energyScreen3d | 3D 厂区 | plugin/energy/view/screen3d/index.vue | 146 | 888,1000,1004 | 3D 大屏 | 无 | ❌ 不需要：R3，纯 3D 展示页 |
| 86 | biScreen | BI 驾驶舱 | plugin/energy/view/bi/index.vue | 146 | 888,1000,1004,1005 | BI 大屏 | 无 | ❌ 不需要：R3，纯大屏看板 |
| 51 | energyReport | 报表中心 | plugin/energy/view/report/index.vue | 146 | 888,1000,1004,1005 | 报表页（多类报表+导出） | 无 | ❌ 不需要：R3，纯报表，无单条记录 |

### 4.2 化工业务页面（15 个）

| 菜单 id | name | title | 页面文件（component） | 父级 | 授权角色 | 页面实现 | 操作列 | 判定与理由 |
| ---: | --- | --- | --- | ---: | --- | --- | --- | --- |
| 114 | chemMaterial | 物料主数据 | plugin/energy/view/chem/material.vue | 113 | 888,1000 | masterCrud + 父子物料抽屉 | 有（隐式；父子物料） | ❌ 不需要：R2，已有「父子物料」入口（子项/被谁用到）；其余静态字段编辑弹窗可看 |
| 115 | chemBom | 配方管理 | plugin/energy/view/chem/bom.vue | 113 | 888,1000 | masterCrud + 配比明细抽屉 | 有（隐式；配比明细） | ❌ 不需要：R2，已有「配比明细」入口承载配方行明细 |
| 116 | chemRoute | 工艺路线 | plugin/energy/view/chem/route.vue | 113 | 888,1000 | masterCrud + 工序步骤抽屉 | 有（隐式；工序步骤） | ❌ 不需要：R2，已有「工序步骤」入口承载工序子表 |
| 117 | chemSupplier | 供应商 | plugin/energy/view/chem/supplier.vue | 113 | 888,1000 | masterCrud | 有（隐式） | ❌ 不需要：R1，列表已含编码/名称/简称/联系人/电话/状态；税号/地址/备注属静态联系字段，编辑弹窗可看 |
| 118 | chemCustomer | 客户 | plugin/energy/view/chem/customer.vue | 113 | 888,1000 | masterCrud | 有（隐式） | ❌ 不需要：R1，同供应商，无子表/处理记录 |
| 260 | chemTeam | 班组管理 | plugin/energy/view/chem/team.vue | 113 | 888,1000 | masterCrud | 有（隐式） | ❌ 不需要：R1，列表已含编码/名称/车间/班次/班组长/人数/电话/状态/备注全部字段 |
| 261 | chemUnit | 计量单位配置 | plugin/energy/view/chem/unit.vue | 113 | 888,1000 | masterCrud + 换算关系卡 | 有（隐式） | ❌ 不需要：R1，列表与下方换算关系卡已完整展示单位组/名称/编码/基本单位/换算率/状态/备注 |
| 283 | chemMfgPlan | 生产计划 | plugin/energy/view/chem/mfgPlan.vue | 126 | 888,1000 | masterCrud + 下达工单 | 有（隐式；下达工单） | ✅ **需要**：计划执行进度（已下达/剩余可下达）与关联工单不在列表，「下达」是写操作（详见 5.5） |
| 127 | chemMfgOrder | 生产工单 | plugin/energy/view/chem/mfgWorkOrder.vue | 126 | 888,1000 | masterCrud + 多业务动作 | 有（隐式；启动/领料/报工/送检/入库） | ✅ **需要**：配方/工艺/备注不在列表，且需聚合领料/投料/退料/报工/入库/检验等关联单据（详见 5.6） |
| 404 | chemRequisition | 领料单 | plugin/energy/view/chem/requisition.vue | 126 | 888,1000 | docCrud（表头+明细） | 有（隐式） | ✅ **需要**：列表仅展示日期/批号/领料人，明细行（物料/理论用量/实领/仓库/仓位/原料批号）只能进编辑弹窗（详见 5.7） |
| 128 | chemFeeding | 投料单 | plugin/energy/view/chem/feeding.vue | 126 | 888,1000 | docCrud（表头+明细） | 有（隐式） | ✅ **需要**：列表仅展示日期/批号/计划产出/投料人，明细行（理论用量/实际投料/仓库/仓位/原料批号）不可只读查看（详见 5.7） |
| 284 | chemMfgReturn | 退料单 | plugin/energy/view/chem/mfgReturn.vue | 126 | 888,1000 | docCrud（表头+明细） | 有（隐式） | ✅ **需要**：列表仅有日期/批号/退料人/原因/合计，明细行不可只读查看（详见 5.7） |
| 285 | chemMfgReport | 工单报工 | plugin/energy/view/chem/mfgReport.vue | 126 | 888,1000 | masterCrud | 有（隐式） | ❌ 不需要：R1，列表已展示工单/日期/合格数/不良数/工时/报工人/备注 |
| 129 | chemMfgInbound | 生产入库单 | plugin/energy/view/chem/mfgInbound.vue | 126 | 888,1000 | docCrud（表头+明细） | 有（隐式） | ✅ **需要**：列表仅有入库日期/保管员/合计，明细行（成品/数量/批号/仓库/仓位/辅助属性）不可只读查看（详见 5.7） |
| 130 | chemByproduct | 联副产品 | plugin/energy/view/chem/byproduct.vue | 126 | 888,1000 | masterCrud | 有（隐式） | ❌ 不需要：R1，列表已展示订单/副产品/数量/单位/批号/分摊系数，仅备注未列 |

### 4.3 GVA 内置系统页（10 个）

| 菜单 id | name | title | 页面文件（component） | 父级 | 授权角色 | 页面实现 | 操作列 | 判定与理由 |
| ---: | --- | --- | --- | ---: | --- | --- | --- | --- |
| 1 | dashboard | 仪表盘 | view/dashboard/index.vue | 0 | 888,1000,1001,1002,1003,1004,1005,9528 | 定制工作台（待办+KPI+图表） | 无 | ❌ 不纳入：R3，看板/工作台，无单条记录 |
| 10 | authority | 角色管理 | view/superAdmin/authority/authority.vue | 3 | 888,1000 | 自定义树表 | 有（设置权限/分配给用户/新增子角色/拷贝/编辑/删除） | ❌ 不纳入：R6，角色无业务详情字段；「设置权限」已承载完整配置 |
| 11 | menu | 菜单管理 | view/superAdmin/menu/menu.vue | 3 | 888,1000 | 自定义树表 | 有（添加子菜单/编辑/分配角色/删除） | ❌ 不纳入：R6，菜单配置页，编辑抽屉已完整展示/维护全部字段 |
| 13 | user | 用户管理 | view/superAdmin/user/user.vue | 3 | 888,1000 | 自定义表格 | 有（删除/编辑/重置密码） | ❌ 不纳入：R6，列表已展示头像/ID/用户名/昵称/手机/邮箱/角色/启用；编辑弹窗完整 |
| 14 | dictionary | 字典管理 | view/superAdmin/dictionary/sysDictionary.vue | 3 | 888,1000 | 主从分栏（左字典列表 + 右字典详情） | 无行级操作列（已有右侧详情） | ❌ 不纳入：R6，页面本身就是主从详情结构，无需再加查看 |
| 15 | operation | 操作历史 | view/superAdmin/operation/sysOperationRecord.vue | 3 | 888,1000 | 自定义表格 | 有（删除） | ❌ 不纳入：R6，请求/响应已用 popover 展示，列表已含操作人/日期/模块/动作/对象/IP/状态/接口 |
| 16 | sysParams | 参数管理 | view/superAdmin/params/sysParams.vue | 3 | 888,1000 | 自定义表格 | 有（查看详情/变更/删除） | ❌ 不纳入：R6，**已有「查看详情」按钮**，属于第 2 节 C 条的等价入口 |
| 19 | loginLog | 登录日志 | view/systemTools/loginLog/index.vue | 3 | 888,1000 | 自定义表格 | 有（删除） | ❌ 不纳入：R6，列表已展示用户名/IP/状态/详情/浏览器/登录时间 |
| 4 | person | 个人信息 | view/person/person.vue | 0 | 888,1000,1001,1002,1003,1004,1005,9528 | 单页表单（隐藏菜单） | 无 | ❌ 不纳入：R4，个人信息页，无列表 |
| 2 | about | 关于我们 | view/about/index.vue | 0 | 888,1000,9528 | 静态页（隐藏菜单） | 无 | ❌ 不纳入：R4，静态关于页 |

### 4.4 容器菜单（10 个，无页面）

| 菜单 id | name | title | component | 父级 | 授权角色 | 判定与理由 |
| ---: | --- | --- | --- | ---: | --- | --- |
| 113 | chemMdm | 主数据 | — | 0 | 888,1000 | ❌ 不需要：R5，容器菜单，无页面/操作列 |
| 126 | chemMfg | 生产管理 | — | 0 | 888,1000 | ❌ 不需要：R5，容器菜单 |
| 82 | qa | 质量管理 | — | 0 | 888,1000,1003 | ❌ 不需要：R5，容器菜单 |
| 146 | energyDev | 能源与设备 | — | 0 | 888,1000 | ❌ 不需要：R5，容器菜单 |
| 75 | dev | 设备管理 | — | 146 | 888,1000,1002 | ❌ 不需要：R5，容器菜单 |
| 46 | energyData | 能源数据 | — | 146 | 888,1000,1004 | ❌ 不需要：R5，容器菜单 |
| 47 | energyAnalysis | 分析报表 | — | 146 | 888,1000,1004,1005 | ❌ 不需要：R5，容器菜单 |
| 48 | energyAlarm | 报警中心 | — | 146 | 888,1000,1004 | ❌ 不需要：R5，容器菜单 |
| 52 | energyConfig | 系统配置 | — | 146 | 888,1000 | ❌ 不需要：R5，容器菜单 |
| 3 | superAdmin | 系统管理 | view/superAdmin/index.vue | 0 | 888,1000 | ❌ 不需要：R5，路由容器（仅 `router-view`），无自身页面 |

### 4.5 汇总

| 分类 | 数量 |
| --- | ---: |
| 授权菜单总数 | 69 |
| 其中：容器菜单 | 10 |
| 其中：页面菜单 | 59（可见 57 + 隐藏 2） |
| **需要查看详情（需改造）** | **10** |
| 不需要（全部授权口径，含容器/隐藏页） | 59 |
| 不需要（侧边栏可见口径 67 - 10） | 57 |

---

## 5. 清单 A：需要改造的 10 个菜单（含详情内容建议）

> 统一要求：按钮文案【查看】，只读弹窗/抽屉，**不出现保存/提交/审核等写操作**；权限点统一 `name = view`、`desc = 查看`。

### 5.1 设备台账（menu id 56 / `energyDevice`）

- 页面：`web/src/plugin/energy/view/master/device.vue`（`masterCrud`）
- 当前列表未展示字段：`serialNo`（出厂/资产编号）、`commissionDate`（投运日期）、`maintainCycle`（默认维保周期）、`location`（安装位置）
- 详情应展示：
  1. **基本信息**：设备编号、设备名称、设备分类、用途类型、设备状态、所属部门、所属区域、厂商、型号、备注；
  2. **资产信息**：出厂/资产编号、投运日期、默认维保周期（天）、安装位置；
  3. **能耗参数**：能耗类型、额定功率(kW)、负载系数、日运行小时；
  4. **关联记录（建议一期做只读列表，可后置）**：维保计划（`/energy/devMaintainPlan/list?deviceId=`）、维修单（`/energy/devRepair/list?deviceId=`）、状态流水（`/energy/devStatusLog/list?deviceId=`）。
- 权限点：`view / 查看`；授权角色：888、1000。

### 5.2 报警记录（menu id 64 / `energyAlarmRecord`）

- 页面：`web/src/plugin/energy/view/alarm/record.vue`（自定义表格）
- 当前列表未展示字段：`handleAt`（处理时间）、`handleRemark`（处理说明）；列表只有处理人
- 详情应展示：
  1. **报警快照**：规则名称、报警类型、级别、周期、实际值/阈值/单位、触发时间、状态；
  2. **处理信息**：处理人、处理时间、处理说明；
  3. **规则快照说明**：规则 ID / 规则名称（历史快照，规则后续修改不影响本记录）。
- 权限点：`view / 查看`；授权角色：888、1000、1004。

### 5.3 维保计划（menu id 77 / `devMaintainPlan`）

- 页面：`web/src/plugin/energy/view/dev/maintainPlan.vue`（`masterCrud` + `formExtra` 检查项明细）
- 当前列表未展示内容：检查项明细子表、保养内容、备注
- 详情应展示：
  1. **计划基本信息**：计划号、计划名称、设备、车间、维保周期、上次执行、下次到期、负责人、状态、保养内容、备注；
  2. **检查项明细子表**：检查项名称、标准值/参考标准、单位、备注（来自 `/energy/devMaintainPlan/items?planId=`）；
  3. **执行记录（可选后置）**：按 `planId` 查询维保记录的日期/执行人/结果/费用。
- 权限点：`view / 查看`；授权角色：888、1000、1002。

### 5.4 设备维修（menu id 79 / `devRepair`）

- 页面：`web/src/plugin/energy/view/dev/repair.vue`（`masterCrud`）
- 当前列表未展示字段：`reporter`（报修人）、`faultCause`（故障原因）、`solution`（处理措施）、`fixedAt`（修复时间）、`remark`（备注）
- 详情应展示：
  1. **维修单信息**：维修单号、设备、报修时间、报修人、故障类别、故障现象、故障原因、处理措施、维修人、修复时间、停机时长、维修费用、状态、备注；
  2. 可附设备编号/名称的只读回显（避免只显示设备 ID）。
- 权限点：`view / 查看`；授权角色：888、1000、1002。

### 5.5 生产计划（menu id 283 / `chemMfgPlan`）

- 页面：`web/src/plugin/energy/view/chem/mfgPlan.vue`（`masterCrud` + 下达工单）
- 当前列表未展示内容：计划执行进度、已生成工单
- 详情应展示：
  1. **计划基本信息**：计划号、产品、计划数量、开始日、完成日、负责车间、状态、备注；
  2. **执行进度**：计划数量、已下达数量、剩余可下达数量、是否可继续下达、不可下达原因（`GET /energy/mfgPlan/progress?id=`）；
  3. **关联工单列表**：工单号、生产批号、计划数量、状态（`GET /energy/mfgWorkOrder/list?planId=`，已有 `planId` 过滤）。
- 权限点：`view / 查看`；授权角色：888、1000。

### 5.6 生产工单（menu id 127 / `chemMfgOrder`）

- 页面：`web/src/plugin/energy/view/chem/mfgWorkOrder.vue`（`masterCrud` + 启动/领料/报工/送检/入库）
- 当前列表未展示字段：`bomId`（配方）、`routeId`（工艺路线）、`remark`（备注）；且关联单据不可见
- 详情应展示：
  1. **工单基本信息**：工单号、生产批号、物料、计划产量、累计报工、不良数、收率、领料状态、班组、生产车间、主设备、开工日、交期、业务状态、配方、工艺路线、备注；
  2. **生产进度**：计划量/已报工/合格产出/收率；
  3. **关联单据（只读列表）**：领料单、投料单、退料单、报工记录、生产入库单、成品检验单（至少展示单号、日期、数量、状态）。
- 权限点：`view / 查看`；授权角色：888、1000。

### 5.7 生产单据四页（领料单 / 投料单 / 退料单 / 生产入库单）

四个页面均使用 `docCrud`，列表只展示表头摘要，**表头其余字段与全部明细行只在编辑弹窗可见**，因此统一需要只读查看。

| 菜单 id | name | title | 详情应展示（表头 + 明细） | 授权角色 |
| ---: | --- | --- | --- | --- |
| 404 | chemRequisition | 领料单 | 表头：单据号、状态、生产工单、生产批号、领料日期、领料人、备注；明细：原料、类别、规格、理论用量、领料数量、单位、来源仓库、仓位、剩余库存、原料批号 | 888,1000 |
| 128 | chemFeeding | 投料单 | 表头：单据号、状态、生产工单、生产批号、投料日期、计划产出量、投料人、备注；明细：原料、类别、规格、理论用量、实际投料、单位、仓库、仓位、库存、原料批号 | 888,1000 |
| 284 | chemMfgReturn | 退料单 | 表头：单据号、状态、生产工单、生产批号、退料日期、退料人、退料原因、备注；明细：物料、退料数量、单位、退回仓库、退回仓位、原料批号 | 888,1000 |
| 129 | chemMfgInbound | 生产入库单 | 表头：单据号、状态、生产工单、入库日期、保管员、备注；明细：成品、入库数量、单位、批号、仓库、仓位、辅助属性 | 888,1000 |

统一实现建议：`docCrud` 增加只读【查看】按钮 + 只读详情弹窗；数据直接复用现有 `GET /energy/{base}/find?ID=`（返回 `reData` 表头 + `lines` 明细），按 `config.headerFields`/`config.lineFields` 渲染，明细只读、禁用输入。权限点统一 `view / 查看`。

### 5.8 需改造清单汇总

| 序号 | 菜单 id | name | 页面实现 | 权限点 | 角色数 |
| ---: | ---: | --- | --- | --- | ---: |
| 1 | 56 | energyDevice | masterCrud | view / 查看 | 2（888,1000） |
| 2 | 64 | energyAlarmRecord | 自定义表格 | view / 查看 | 3（888,1000,1004） |
| 3 | 77 | devMaintainPlan | masterCrud + 子表 | view / 查看 | 3（888,1000,1002） |
| 4 | 79 | devRepair | masterCrud | view / 查看 | 3（888,1000,1002） |
| 5 | 283 | chemMfgPlan | masterCrud | view / 查看 | 2（888,1000） |
| 6 | 127 | chemMfgOrder | masterCrud | view / 查看 | 2（888,1000） |
| 7 | 404 | chemRequisition | docCrud | view / 查看 | 2（888,1000） |
| 8 | 128 | chemFeeding | docCrud | view / 查看 | 2（888,1000） |
| 9 | 284 | chemMfgReturn | docCrud | view / 查看 | 2（888,1000） |
| 10 | 129 | chemMfgInbound | docCrud | view / 查看 | 2（888,1000） |
| 11 | 76 | devStatus | 自定义表格 | view / 查看 | 3（888,1000,1002） |

> 初始 10 个菜单合计按钮权限关联应为 **23 条**（2+3+3+3+2×6 = 23）；
> 2026-12-04 追加设备状态后为 **11 个菜单、26 条**（+3）；同日再按「所有含操作列」口径追加
> 33 个共享组件菜单，最终白名单 **44 个**，详见第 14 节。

### 5.9 详情数据来源建议（复用现有只读接口，不新增写接口）

| 页面 | 详情数据来源 | 说明 |
| --- | --- | --- |
| 设备台账 | `GET /energy/device/find?ID=` | 返回 `reData` 全字段；关联记录可选：`/energy/devMaintainPlan/list?deviceId=`、`/energy/devRepair/list?deviceId=`、`/energy/devStatusLog/list?deviceId=` |
| 报警记录 | 列表行对象（`alarmRecord/list` 已返回全字段） | 可直接用行内 `handleAt/handleRemark`；无需新增 find 接口 |
| 维保计划 | `GET /energy/devMaintainPlan/find?ID=` + `GET /energy/devMaintainPlan/items?planId=` | `items` 返回检查项明细；执行记录可选 `/energy/devMaintainRecord/list?planId=` |
| 设备维修 | `GET /energy/devRepair/find?ID=` | 返回 `reData` 全字段 |
| 生产计划 | `GET /energy/mfgPlan/find?ID=` + `GET /energy/mfgPlan/progress?id=` + `GET /energy/mfgWorkOrder/list?planId=` | 进度接口已存在；工单列表已支持 `planId` 过滤 |
| 生产工单 | `GET /energy/mfgWorkOrder/find?ID=` | 关联单据：领料/投料/退料/报工/入库列表均支持 `orderId` 过滤；成品检验可按批号或使用 `POST /energy/mfgWorkOrder/inspections` 汇总 |
| 领料单 / 投料单 / 退料单 / 生产入库单 | `GET /energy/{path}/find?ID=` | 统一返回 `reData`（表头）+ `lines`（明细）；`path` 分别为 `mfgRequisition / mfgFeeding / mfgReturn / mfgInbound` |

> 结论：本期**不需要新增后端查询接口**，全部可复用现有只读接口；T2 仅做按钮权限初始化。

---

## 6. 清单 B：不需要改造的菜单（含原因）

> 完整逐项判定见第 4 节矩阵；这里按原因归类，便于后续检查「没有为凑数加按钮」。

### 6.1 R1：列表字段已完整 / 无列表外详情价值（18 个页面菜单）

`energyArea(55)`、`energyMeter(57)`、`energyPvDevice(58)`、`energyUsage(60)`、`energyPv(61)`、`energyAlarmRule(65)`、`energyFactor(67)`、`energyKpiTarget(68)`、`devPredictRule(80)`、`devCheckItem(466)`、`qaItem(83)`、`qaSample(154)`、`chemSupplier(117)`、`chemCustomer(118)`、`chemTeam(260)`、`chemUnit(261)`、`chemMfgReport(285)`、`chemByproduct(130)` — 共 18 个（其中 `energyUsage`/`energyPv` 为数据明细 tab）。

### 6.2 R2：已有等价明细/详情入口（10 个页面菜单）

`energyDepartment(54)`（成员）、`energyPrice(66)`（分时时段）、`devStatus(76)`（状态流水）、`devMaintainRecord(78)`（详情）、`qaIncoming(379)`、`qaInprocess(380)`、`qaFinal(381)`（明细/COA）、`chemMaterial(114)`（父子物料）、`chemBom(115)`（配比明细）、`chemRoute(116)`（工序步骤）。

### 6.3 R3：纯看板 / 报表 / 分析 / 大屏（8 个页面菜单）

`energyAnalysisEnergy(62)`、`energyAnalysisCost(63)`、`devDashboard(81)`、`qaSpc(85)`、`energyScreen(49)`、`energyScreen3d(50)`、`biScreen(86)`、`energyReport(51)`。

### 6.4 R4：单页表单 / 导入页 / 布局页等非列表页（3 个页面菜单）

`energyEnterprise(53)`、`energyImport(59)`、`energyLayout(69)`；另有隐藏内置页 `person(4)`、`about(2)`。

### 6.5 R5：容器菜单（10 个）

`chemMdm(113)`、`chemMfg(126)`、`qa(82)`、`energyDev(146)`、`dev(75)`、`energyData(46)`、`energyAnalysis(47)`、`energyAlarm(48)`、`energyConfig(52)`、`superAdmin(3)`。

### 6.6 R6：GVA 内置系统页（8 个）

`dashboard(1)`、`authority(10)`、`menu(11)`、`user(13)`、`dictionary(14)`、`operation(15)`、`sysParams(16)`、`loginLog(19)` — 均不纳入，理由见第 7 节。

> 数量核对：R1 18 + R2 10 + R3 8 + R4 3 = 39 个可见业务页面不需要；加 R6 8 个 GVA 内置页面 = 47 个页面；加 R5 10 个容器 = 57 个可见菜单不需要（与 67-10 一致）；再加 2 个隐藏页（person/about 已在 R4 列出，合计页面菜单 49 个不需要）= 59 个授权菜单不需要。**与第 4.5 节一致。**

---

## 7. 清单 C：GVA 内置系统页判定与纳入建议

| 菜单 | 页面 | 操作列 | 判定 | 原因与建议 |
| --- | --- | --- | --- | --- |
| 仪表盘 `dashboard` | `view/dashboard/index.vue` 定制工作台 | 无 | **不纳入** | 看板/待办/图表页，无单条记录；改动属于 GVA 内核，收益低、风险高 |
| 角色管理 `authority` | `view/superAdmin/authority/authority.vue` | 有（设置权限/分配给用户/新增子角色/拷贝/编辑/删除） | **不纳入** | 角色只有 ID/名称/父级，无业务详情；「设置权限」已是完整权限配置入口 |
| 菜单管理 `menu` | `view/superAdmin/menu/menu.vue` | 有（添加子菜单/编辑/分配角色/删除） | **不纳入** | 配置页，编辑抽屉已是完整详情；且本期按钮权限就在此维护 |
| 用户管理 `user` | `view/superAdmin/user/user.vue` | 有（删除/编辑/重置密码） | **不纳入** | 列表已展示用户主要字段（头像/ID/用户名/昵称/手机/邮箱/角色/启用），编辑弹窗完整 |
| 字典管理 `dictionary` | `view/superAdmin/dictionary/sysDictionary.vue` | 无行级操作列（左列表+右详情） | **不纳入** | 页面本身即主从详情结构 |
| 操作历史 `operation` | `view/superAdmin/operation/sysOperationRecord.vue` | 有（删除） | **不纳入** | 请求/响应已有 popover 展示，审计信息已完整 |
| 参数管理 `sysParams` | `view/superAdmin/params/sysParams.vue` | 有（查看详情/变更/删除） | **不纳入** | **已有「查看详情」按钮**，是「不重复既有入口」的直接样板 |
| 登录日志 `loginLog` | `view/systemTools/loginLog/index.vue` | 有（删除） | **不纳入** | 列表已展示用户名/登录IP/状态/详情/浏览器/登录时间 |
| 个人信息 `person` | `view/person/person.vue` | 无 | **不纳入** | 单页表单，隐藏菜单 |
| 关于我们 `about` | `view/about/index.vue` | 无 | **不纳入** | 静态页，隐藏菜单 |

**统一建议**：GVA 内置系统页不纳入本期改造。原因有三：
1. 这些页面没有能碳业务单据/档案的单条详情价值；
2. 修改 GVA 内核页面会影响所有角色与后续升级；
3. 系统页已有完整编辑/权限配置入口，`sysParams` 甚至已有「查看详情」，再加按钮违反 C 条。

---

## 8. 权限点与角色同步方案（只覆盖 10 个需要菜单）

### 8.1 目标按钮权限点

统一规则：每个目标菜单在 `sys_base_menu_btns` 建一条 `name = 'view'`、`desc = '查看'`、`sys_base_menu_id = 菜单 id`。

| 菜单 id | name | title | 当前授权角色（`sys_authority_menus`） | 预期 `sys_authority_btns` 行数 |
| ---: | --- | --- | --- | ---: |
| 56 | energyDevice | 设备台账 | 888,1000 | 2 |
| 64 | energyAlarmRecord | 报警记录 | 888,1000,1004 | 3 |
| 77 | devMaintainPlan | 维保计划 | 888,1000,1002 | 3 |
| 79 | devRepair | 设备维修 | 888,1000,1002 | 3 |
| 283 | chemMfgPlan | 生产计划 | 888,1000 | 2 |
| 127 | chemMfgOrder | 生产工单 | 888,1000 | 2 |
| 404 | chemRequisition | 领料单 | 888,1000 | 2 |
| 128 | chemFeeding | 投料单 | 888,1000 | 2 |
| 284 | chemMfgReturn | 退料单 | 888,1000 | 2 |
| 129 | chemMfgInbound | 生产入库单 | 888,1000 | 2 |
| **合计** | | | | **23** |

> **重要**：表中的菜单 id 是本地库快照。实现脚本/Go 初始化必须按 `sys_base_menus.name` 查实际 id（如 `WHERE name='energyDevice'`），禁止在代码或生产脚本中硬编码本地 id。

### 8.2 GVA 按钮权限读取链路（已核对代码）

1. `server/service/system/sys_menu.go::getMenuTreeMap`：按 `authority_id` 查 `sys_authority_btns`，再按 `SysBaseMenuBtn.Name` 组装 `Btns map[string]uint`，挂到每个菜单节点；
2. 前端 `web/src/pinia/modules/router.js`：`item.meta.btns = item.btns`；
3. 前端 `web/src/utils/btnAuth.js::useBtnAuth()`：返回 `route.meta.btns || {}`。

因此：
- 按钮 key 必须是 `view`，页面用 `btnAuth.view` 判断是否显示【查看】；
- `sys_authority_btns` 必须同时写 `authority_id`、`sys_menu_id`（菜单 id）、`sys_base_menu_btn_id`（按钮行 id），三者缺一不可；
- 角色缺少按钮授权时，页面不能显示【查看】（不能只在菜单级控制）；
- 赋权后前端需刷新/重新登录以重新拉取动态路由。

### 8.3 幂等 SQL 方案（存量库执行 / 验收用）

```sql
-- ① 按菜单 name 建 view/查看 按钮（幂等；不硬编码 id）
INSERT INTO `sys_base_menu_btns` (`created_at`, `updated_at`, `name`, `desc`, `sys_base_menu_id`)
SELECT NOW(3), NOW(3), 'view', '查看', m.id
FROM `sys_base_menus` m
WHERE m.`deleted_at` IS NULL
  AND m.`name` IN (
    'energyDevice', 'energyAlarmRecord', 'devMaintainPlan', 'devRepair',
    'chemMfgPlan', 'chemMfgOrder', 'chemRequisition', 'chemFeeding',
    'chemMfgReturn', 'chemMfgInbound'
  )
  AND NOT EXISTS (
    SELECT 1 FROM `sys_base_menu_btns` b
    WHERE b.`sys_base_menu_id` = m.id
      AND b.`name` = 'view'
      AND b.`deleted_at` IS NULL
  );

-- ①-补 如果历史上有被软删的 view 按钮，恢复而不是重复建
UPDATE `sys_base_menu_btns` b
JOIN `sys_base_menus` m ON m.id = b.`sys_base_menu_id` AND m.`deleted_at` IS NULL
SET b.`deleted_at` = NULL, b.`updated_at` = NOW(3), b.`desc` = '查看'
WHERE b.`name` = 'view' AND b.`deleted_at` IS NOT NULL
  AND m.`name` IN (
    'energyDevice', 'energyAlarmRecord', 'devMaintainPlan', 'devRepair',
    'chemMfgPlan', 'chemMfgOrder', 'chemRequisition', 'chemFeeding',
    'chemMfgReturn', 'chemMfgInbound'
  );

-- ② 按菜单当前已授权的所有角色补齐 sys_authority_btns（幂等，只增不删）
INSERT INTO `sys_authority_btns` (`authority_id`, `sys_menu_id`, `sys_base_menu_btn_id`)
SELECT am.`sys_authority_authority_id`, b.`sys_base_menu_id`, b.`id`
FROM `sys_base_menu_btns` b
JOIN `sys_base_menus` m ON m.id = b.`sys_base_menu_id` AND m.`deleted_at` IS NULL
JOIN `sys_authority_menus` am ON am.`sys_base_menu_id` = b.`sys_base_menu_id`
WHERE b.`name` = 'view' AND b.`deleted_at` IS NULL
  AND m.`name` IN (
    'energyDevice', 'energyAlarmRecord', 'devMaintainPlan', 'devRepair',
    'chemMfgPlan', 'chemMfgOrder', 'chemRequisition', 'chemFeeding',
    'chemMfgReturn', 'chemMfgInbound'
  )
  AND NOT EXISTS (
    SELECT 1 FROM `sys_authority_btns` ab
    WHERE ab.`authority_id` = am.`sys_authority_authority_id`
      AND ab.`sys_menu_id` = b.`sys_base_menu_id`
      AND ab.`sys_base_menu_btn_id` = b.`id`
  );
```

### 8.4 Go 初始化建议（与现有 `menu.go` 风格一致，推荐）

在 `server/plugin/energy/initialize/menu.go` 增加 `ensureViewButtons()`，由 `Menu()` 末尾调用，逻辑与 SQL 等价：

1. 按 `name` 查 10 个菜单（`First`，不存在则记录错误并跳过）；
2. `FirstOrCreate` 每个菜单的 `(sys_base_menu_id, name='view')` 按钮，若已软删则 `Unscoped().Update("deleted_at", nil)` 并更新 `desc='查看'`；
3. 查该菜单在 `sys_authority_menus` 的所有角色，逐角色 `FirstOrCreate` `(authority_id, sys_menu_id, sys_base_menu_btn_id)` 关联；
4. 全部操作包在事务中，重复启动行数不增加。

> 推荐原因：新环境、Docker 重建、生产发布只要启动服务就会自动补齐，避免漏跑 SQL；一次性 SQL 用于存量库立即验收。

### 8.5 验证 SQL（执行后核对）

```sql
-- 应为 10 行，每行 cnt = 1
SELECT m.`name`, COUNT(*) AS cnt
FROM `sys_base_menu_btns` b
JOIN `sys_base_menus` m ON m.`id` = b.`sys_base_menu_id` AND m.`deleted_at` IS NULL
WHERE b.`name` = 'view' AND b.`deleted_at` IS NULL
GROUP BY m.`name` ORDER BY m.`name`;

-- 应为 23 行（每个菜单 × 当前授权角色）
SELECT m.`name`, ab.`authority_id`, COUNT(*) AS cnt
FROM `sys_authority_btns` ab
JOIN `sys_base_menu_btns` b ON b.`id` = ab.`sys_base_menu_btn_id`
JOIN `sys_base_menus` m ON m.`id` = b.`sys_base_menu_id` AND m.`deleted_at` IS NULL
WHERE b.`name` = 'view' AND b.`deleted_at` IS NULL
GROUP BY m.`name`, ab.`authority_id` ORDER BY m.`name`, ab.`authority_id`;

-- 不应存在其它菜单的 view 按钮：应为 0
SELECT COUNT(*)
FROM `sys_base_menu_btns` b
JOIN `sys_base_menus` m ON m.`id` = b.`sys_base_menu_id`
WHERE b.`name` = 'view' AND b.`deleted_at` IS NULL
  AND m.`name` NOT IN (
    'energyDevice', 'energyAlarmRecord', 'devMaintainPlan', 'devRepair',
    'chemMfgPlan', 'chemMfgOrder', 'chemRequisition', 'chemFeeding',
    'chemMfgReturn', 'chemMfgInbound'
  );
```

### 8.6 注意事项

1. `sys_base_menu_btns` 有 `deleted_at`（GVA 软删除），幂等判断必须带 `deleted_at IS NULL`；
2. `sys_authority_btns` 无 `deleted_at`，只按三元组 `(authority_id, sys_menu_id, sys_base_menu_btn_id)` 判重；
3. 本方案是**只增不删**：菜单后续被撤销某角色时，历史按钮授权不会自动删除，需在「角色管理 → 设置权限」手工取消（符合验收要求「补齐」而非强同步）；
4. `888` 是超级管理员，也按 `sys_authority_menus` 实际授权同步（本批 10 个菜单均含 888）；
5. 生产环境执行前备份 `sys_base_menu_btns` / `sys_authority_btns`，本分析未写库；
6. 当前本地库两表均为 0 条；若执行环境已有历史重复的 `view` 按钮，先保留最小 `id` 的有效行、清理其余重复后再执行本方案，保证「有且仅有一条」。

---

## 9. 实施拆分建议

> 与团队任务编号对齐：T2 后端、T3 前端共享组件、T4 前端定制页、T5 独立验证、T6 复核与文档定稿。T1 只出分析，不参与实现。

| 任务 | 子任务 | 范围 | 交付物 | 依赖 | 验收要点 |
| --- | --- | --- | --- | --- | --- |
| **T2** | 按钮权限点与角色同步 | 在 `server/plugin/energy/initialize/menu.go` 增加幂等 `ensureViewButtons()`，在 `Menu(ctx)` 菜单注册与角色授权完成后调用 | 10 个 `sys_base_menu_btns` + 23 个 `sys_authority_btns` + 单元测试 | T1 | 第 8.5 节 SQL 三项通过；重复执行行数不变；只覆盖 10 个菜单 |
| **T3** | 前端共享组件通用查看 | `masterCrud`：操作列增加受 `useBtnAuth().view` 控制的【查看】，只读展示 `config.columns/config.fields`，支持 `#detailExtra` 插槽；`docCrud`：同样增加受控【查看】，复用 `/energy/{path}/find` 只读展示表头+明细 | 两个共享组件改动 | T1 | 只有配置了 `view` 按钮权限的菜单显示按钮；不需要页面不因共用组件自动出按钮；原编辑/删除/审核/下推行为不变 |
| **T4** | 前端定制页 / 页面级详情扩展 | 只对「需要」清单中共享组件不能完整表达详情的页面补：`view/alarm/record.vue`（自定义表格），`view/dev/maintainPlan.vue`、`view/chem/mfgPlan.vue`、`view/chem/mfgWorkOrder.vue`、`view/master/device.vue` 的 `#detailExtra`（检查项明细/进度/关联单据/关联记录）；GVA 系统页按第 7 节全部跳过 | 页面级改动 | T3 | 第 5 节详情内容逐项核对；只读；未列入页面不得新增按钮 |
| **T5** | 独立验证 | 按第 10 节双向核验：需改造页面有合格按钮；不需要页面无多余按钮/无权限点；后端单测与前端构建 | 验证报告 | T2、T3、T4 | 第 10 节全部 checkbox 通过 |
| **T6** | 复核与文档定稿 | 对照 git diff 与 T5 报告复核范围，在本文档补充「实施结果」；同步业务记忆与索引 | 定稿文档 + 记忆 | T5 | 通过/不通过结论明确；无构建产物/无关文件变更 |

**建议改动文件（供实施任务参考，T1 未改动）：**

- 后端：`server/plugin/energy/initialize/menu.go`（按钮初始化）
- 前端共享组件：`web/src/plugin/energy/components/docCrud/index.vue`、`web/src/plugin/energy/components/masterCrud/index.vue`
- 前端页面：`web/src/plugin/energy/view/alarm/record.vue`、`view/dev/maintainPlan.vue`、`view/chem/mfgPlan.vue`、`view/chem/mfgWorkOrder.vue`、`view/master/device.vue`、`view/dev/repair.vue`（如通用详情已覆盖则仅补 `detailExtra`）
- 文档：本文件、`aiDoc/memory/business/active/view-detail-buttons.md`、`aiDoc/memory/business/demand-index.md`

**实施禁区（不得改动）：**

- 第 4 节所有判定「不需要」的页面不得添加【查看】按钮；
- GVA 内核系统页不得改动；
- 不得给不需要的菜单建 `sys_base_menu_btns`；
- 不得改变现有 `sys_authority_menus` 授权关系。

---

## 10. 验收清单（可执行、逐条打勾）

### 10.1 数据与权限验收（SQL）

- [ ] `SELECT COUNT(*) FROM sys_authority_menus WHERE sys_authority_authority_id = 1000;` = **69**（与第 3 节基线一致）
- [ ] `SELECT COUNT(*) FROM sys_authority_menus am JOIN sys_base_menus m ON m.id=am.sys_base_menu_id WHERE am.sys_authority_authority_id=1000 AND m.hidden=0 AND m.deleted_at IS NULL;` = **67**
- [ ] 第 8.5 节「10 行 view 按钮」SQL 返回 10 行且每行 `cnt=1`
- [ ] 第 8.5 节「23 行角色关联」SQL 返回 23 行且每行 `cnt=1`
- [ ] 第 8.5 节「其它菜单 view 按钮」SQL 返回 **0**
- [ ] 重复执行第 8.3 节 SQL 后，上述两个计数仍为 **10 / 23**（幂等）
- [ ] 10 个按钮的 `name='view'`、`desc='查看'`、`sys_base_menu_id` 与第 8.1 节清单逐项一致
- [ ] 10 个按钮的角色关联与第 8.1 节「当前授权角色」逐项一致（`sys_authority_menus` 实际角色为准）

### 10.2 页面验收（10 个需改造菜单逐条）

对每个菜单执行：登录 `admin_test`（角色 1000）→ 打开菜单 → 列表每行【操作】列出现【查看】→ 点击打开只读详情 → 核对字段 → 关闭页面无数据变更。

- [ ] **设备台账**：查看按钮存在；详情含基本/资产/能耗参数，`serialNo、commissionDate、maintainCycle、location` 可见；无保存按钮
- [ ] **报警记录**：查看按钮存在；详情含 `handleAt、handleRemark` 及报警快照字段；无「处理」以外的写操作
- [ ] **维保计划**：查看按钮存在；详情含检查项明细子表、`content、remark`；检查项行数与列表对应计划一致
- [ ] **设备维修**：查看按钮存在；详情含 `reporter、faultCause、solution、fixedAt、remark`；无保存按钮
- [ ] **生产计划**：查看按钮存在；详情含计划基本信息、执行进度（已下达/剩余）、关联工单列表；无下达按钮
- [ ] **生产工单**：查看按钮存在；详情含配方/工艺/备注及关联单据；无启动/领料/报工/送检/入库按钮
- [ ] **领料单**：查看按钮存在；详情表头+明细行字段与 5.7 表一致；明细只读
- [ ] **投料单**：同上
- [ ] **退料单**：同上
- [ ] **生产入库单**：同上

### 10.3 权限可见性验收

- [ ] 角色 1000（admin_test）在 10 个页面均可见【查看】
- [ ] 角色 888（超级管理员）在 10 个页面均可见【查看】
- [ ] 角色 1002（设备工程师）在 `devMaintainPlan`、`devRepair` 可见【查看】；在 `energyDevice` 无菜单/无按钮（未授权菜单）
- [ ] 角色 1004（能源分析员）在 `energyAlarmRecord` 可见【查看】；其它非其菜单不显示
- [ ] 角色 1003（质量工程师）在全部页面无新增【查看】（本批未包含 QA 菜单）
- [ ] 无按钮授权的角色即使有菜单也不显示【查看】（前端用 `btnAuth.view` 控制）

### 10.4 回归验收（不需要页面不得出现按钮）

- [ ] `物料主数据`、`配方管理`、`工艺路线`、`能源价格`、`维保记录`、`成品检验`、`来料检验`、`参数管理` 均无新增【查看】按钮
- [ ] `sys_base_menu_btns` 中不存在第 8.1 节 10 个菜单以外的 `view` 按钮
- [ ] `sys_authority_menus` 授权关系未发生变化（执行前后 `COUNT(*)` 相同）
- [ ] `npm run build`（或项目当前使用的 `vite build`）通过
- [ ] 若改动 Go 初始化：`go build ./...` 通过，`go test ./plugin/energy/...` 通过

### 10.5 文档与记忆验收

- [ ] `docs/view-detail-menu-analysis.md` 覆盖 69 个授权菜单（10 容器 + 59 页面），含 id/name/title/component/父级/角色/操作列/结论/理由
- [ ] `aiDoc/memory/business/active/view-detail-buttons.md` 已按模板创建，状态 `active`
- [ ] `aiDoc/memory/business/demand-index.md` 已新增本需求索引行，链接相对项目根路径
- [ ] 本文件中的 10 个需改造菜单与第 8.1 节按钮清单一一对应，无多无少

---

## 11. 附录

### 11.1 附录 A：数据核对 SQL（只读执行记录）

```sql
-- 用户与角色
SELECT id, username, nick_name, authority_id, enable FROM sys_users WHERE username = 'admin_test';
SELECT authority_id, authority_name, parent_id FROM sys_authorities WHERE authority_id = 1000;

-- 角色 1000 的菜单（69 行）
SELECT m.id, m.parent_id, m.name, m.title, m.component, m.hidden, m.sort
FROM sys_base_menus m
JOIN sys_authority_menus am ON am.sys_base_menu_id = m.id
WHERE am.sys_authority_authority_id = 1000 AND m.deleted_at IS NULL
ORDER BY m.parent_id, m.sort, m.id;

-- 每个菜单的角色授权（用于第 8.1 节）
SELECT m.id, m.name, GROUP_CONCAT(DISTINCT am.sys_authority_authority_id ORDER BY am.sys_authority_authority_id) AS roles
FROM sys_base_menus m
JOIN sys_authority_menus am ON am.sys_base_menu_id = m.id
WHERE m.deleted_at IS NULL
GROUP BY m.id, m.name ORDER BY m.id;

-- 现有按钮权限（当前均为 0）
SELECT COUNT(*) FROM sys_base_menu_btns;
SELECT COUNT(*) FROM sys_authority_btns;
```

### 11.2 附录 B：共享组件对操作列的隐式生成证据

- `web/src/plugin/energy/components/masterCrud/index.vue` 第 109–115 行：固定的【操作】列，包含 `编辑`（`config.edit !== false`）、`删除`（`config.delete !== false`）和 `rowActions` 插槽；
- `web/src/plugin/energy/components/docCrud/index.vue` 第 89–136 行：固定的【操作】列，包含 `编辑/审核/弃审/[下推]/删除` 和 `rowActions` 插槽；
- 因此「页面配置里没有写操作列」不等于没有操作列；本矩阵已按组件实际渲染口径标注。

### 11.3 附录 C：admin_test 不可见但同结构页面（后续扩展参考，不纳入本期）

以下菜单在 `sys_base_menus` 中存在，但未授权给角色 1000；本期不改造、不建权限点。若后续授权给相关角色，可复用同一判定标准与 `docCrud` 通用查看能力：

- 采购：`chemPurOrder(122)`、`chemPurNotice(123)`、`chemPurInbound(124)`、`chemPurReturn(125)` — 均为 `docCrud`，有表头+明细，按 B 条需要详情；届时再补按钮权限。
- 销售：`chemSalOrder(132)`、`chemSalNotice(133)`、`chemSalOutbound(134)`、`chemSalReturn(135)` — 同上。
- 仓储：`chemStock(137)` 库存台账（自定义表格，无行级操作列）、`chemStockLog(138)` 库存流水（审计流水，字段已全）、`chemWeighbridge(139)` 过磅管理（列表无操作列，仅新建）；`chemWarehouse(119)`、`chemLocation(120)` 为主数据（masterCrud，字段少）。
- 成本：`chemCost(140)` 为成本分析/试算页（R3）。
- 模拟数据：`simulate` 仅超级管理员，单页生成器（R4）。

> 结论：未来若把采购/销售单据授权给业务角色，应优先复用 `docCrud` 的通用【查看】实现，但仍需为对应菜单单独建 `view` 按钮权限；本期不得提前建。

### 11.4 附录 D：页面实现口径速查（仅辅助阅读）

| 页面类型 | admin_test 可见页面（举例） |
| --- | --- |
| `masterCrud` | 区域建筑、设备台账、计量仪表、光伏设备、报警规则、能耗折算、KPI 目标、维保计划、维保记录、设备维修、检查项、检验项配置、留样、物料、配方、工艺路线、供应商、客户、班组、计量单位、生产计划、生产工单、工单报工、联副产品、来料/过程/成品检验（共享 `qa/inspection.vue`）、用量录入/光伏发电的「数据明细」tab |
| `docCrud` | 领料单、投料单、退料单、生产入库单（admin_test 可见的 4 个）；采购/销售单据未授权，不在本期范围 |
| 自定义表格/树表 | 部门管理、报警记录、设备状态、角色管理、菜单管理、用户管理、操作历史、参数管理、登录日志 |
| 看板/报表/分析/大屏 | 仪表盘、能耗分析、费用分析、设备驾驶舱、SPC 分析、能碳驾驶舱、3D 厂区、BI 驾驶舱、报表中心 |
| 单页表单/导入/布局/静态页 | 企业档案、数据导入、厂区布局、个人信息、关于我们 |

> 注：本表仅作阅读辅助；具体到每个菜单的判定以第 4 节矩阵为准。

---

## 12. 结论

1. **admin_test（角色 1000）授权菜单 69 个，侧边栏实际可见 67 个**（另有 2 个隐藏的内置页）。
2. 逐项判定后，**只有 10 个菜单需要「查看详情」**：设备台账、报警记录、维保计划、设备维修、生产计划、生产工单、领料单、投料单、退料单、生产入库单。
3. 其余 **59 个授权菜单不需要改造**：其中 39 个业务页面分别因为列表字段已完整、已有等价入口、纯看板/报表/分析/大屏、单页表单/导入/布局页；10 个容器菜单无页面；10 个 GVA 内置系统页不纳入。
4. 权限点统一为 `view / 查看`，只覆盖上述 10 个菜单；按菜单当前授权角色补齐 `sys_authority_btns` 共 23 条，脚本幂等、重复执行不增行。
5. 本文件即为后续实施与验收的唯一依据；未确认前不得给任何「不需要」页面添加按钮或权限点。

> 实施结果、实际改动文件、共享组件覆盖范围、权限点落库状态、复核结论与遗留见第 13 节（T2~T5 已完成，T6 复核 PASS）。

---

## 13. 实施结果（T2~T5，2026-12-01）

### 13.1 复核结论

**PASS（通过）**。T1 的「需要 / 不需要」判定被严格尊重：

- T1 清单 A 的 **10 个需改造菜单**全部具备受 `useBtnAuth().view` 控制的【查看】入口，且后端白名单为且仅为这 10 个菜单（`view/查看`）；
- T1 清单 B 的 **59 个不需要菜单**没有新增任何【查看】按钮或 `view` 按钮权限点；
- T2 后端按钮权限初始化、T3 前端共享组件、T4 前端定制页均按 T1 范围实施；
- T5 独立验证报告 `docs/view-detail-verification.md` 结论为 **PASS**；T6 再次独立复核代码、静态扫描、后端单测与 git 改动范围，未发现本次改造引入的失败项。

### 13.2 实际改动文件（T2~T4）

| 范围 | 文件 | 改动摘要 |
| --- | --- | --- |
| T2 后端 | `server/plugin/energy/initialize/view_button.go` | 新增 `ensureViewButtons()` / `syncViewButtons()`：白名单 10 个菜单，幂等创建 `sys_base_menu_btns(name=view, desc=查看)`（含软删恢复、desc 纠正、历史重复清理），并按 `sys_authority_menus` 当前角色补齐 `sys_authority_btns`（只增不删、三元组判重），单事务 |
| T2 后端 | `server/plugin/energy/initialize/view_button_test.go` | 新增 5 个单测：创建 + 23 条角色授权、幂等重复执行、菜单缺失跳过、软删/重复按钮修复、nil DB 防御 |
| T2 后端 | `server/plugin/energy/initialize/menu.go` | 在 `Menu(ctx)` 末尾（`restructureMenus` / `grantMenusToSuperAdmin` / `grantMenuLikeSibling` / `ensureSimulationMenuOnlySuperAdmin` 之后）调用 `ensureViewButtons()`（第 116 行），确保菜单与角色授权已建立 |
| T3 共享组件 | `web/src/plugin/energy/components/masterCrud/index.vue` | 操作列新增受 `btnAuth.view` 控制的【查看】；只读详情展示 `config.columns` + `config.fields` 未覆盖字段，支持 `#detailExtra`；仅【关闭】；操作列宽按 `canView` +48px；既有编辑/删除逻辑未改 |
| T3 共享组件 | `web/src/plugin/energy/components/docCrud/index.vue` | 操作列新增受 `btnAuth.view` 控制的【查看】；通过现有 `GET /energy/{path}/find?ID=` 加载 `reData` + `lines`，用独立 `detailHeader/detailLines` 只读展示表头+明细，支持 `#detailExtra`；仅【关闭】；既有审核/弃审/下推/删除逻辑未改 |
| T4 页面 | `web/src/plugin/energy/view/alarm/record.vue` | 自定义表格新增受 `btnAuth.view` 控制的【查看】；只读报警快照 + 处理信息（处理人/处理时间/处理说明）+ 规则快照，仅【关闭】 |
| T4 页面 | `web/src/plugin/energy/view/master/device.vue` | `#detailExtra` 增加 3 个只读关联记录页签（维保计划 / 维修单 / 状态流水，均按 `deviceId` 走现有只读 list）；资产字段由 masterCrud「更多信息」展示 |
| T4 页面 | `web/src/plugin/energy/view/dev/maintainPlan.vue` | `#detailExtra` 增加检查项明细只读子表（`GET /energy/devMaintainPlan/items?planId=`）；保养内容/备注由通用详情展示 |
| T4 页面 | `web/src/plugin/energy/view/chem/mfgPlan.vue` | `#detailExtra` 增加执行进度（`GET /energy/mfgPlan/progress?id=`）与关联工单只读列表（`GET /energy/mfgWorkOrder/list?planId=`）；`products` 详情 formatter + 产品选项预热 |
| T4 页面 | `web/src/plugin/energy/view/chem/mfgWorkOrder.vue` | `#detailExtra` 增加生产进度与 5 个只读关联单据页签（领料/投料/退料/报工/入库，按 `orderId`/`workOrderId` 走现有只读 list） |

未改动：`web/src/plugin/energy/view/dev/repair.vue`（由 masterCrud 通用详情覆盖报修人/故障原因/处理措施/修复时间/备注）、`chemRequisition.vue`、`chemFeeding.vue`、`chemMfgReturn.vue`、`chemMfgInbound.vue`（由 docCrud 通用详情覆盖表头+明细）；T1 判定不需要的页面、GVA 内核系统页、`server/plugin/energy/api|service|model|router`、`deploy/` 均未改。

### 13.3 T1 清单 A（10 个需改造菜单）实现对照

| # | 菜单（id/name） | 实际实现 | 页面文件改动 | 状态 |
| ---: | --- | --- | --- | --- |
| 1 | 56 `energyDevice` 设备台账 | `masterCrud` 通用详情 + `device.vue` 的 `#detailExtra` 关联记录 3 页签 | `view/master/device.vue` | ✅ 已实现 |
| 2 | 64 `energyAlarmRecord` 报警记录 | `alarm/record.vue` 自定义只读详情 | `view/alarm/record.vue` | ✅ 已实现 |
| 3 | 77 `devMaintainPlan` 维保计划 | `masterCrud` 通用详情 + 检查项明细 `#detailExtra` | `view/dev/maintainPlan.vue` | ✅ 已实现 |
| 4 | 79 `devRepair` 设备维修 | `masterCrud` 通用详情（字段覆盖） | **无页面文件改动**（`masterCrud` 自动展示） | ✅ 已实现 |
| 5 | 283 `chemMfgPlan` 生产计划 | `masterCrud` 通用详情 + 进度/关联工单 `#detailExtra` | `view/chem/mfgPlan.vue` | ✅ 已实现 |
| 6 | 127 `chemMfgOrder` 生产工单 | `masterCrud` 通用详情 + 生产进度/5 类关联单据 `#detailExtra` | `view/chem/mfgWorkOrder.vue` | ✅ 已实现 |
| 7 | 404 `chemRequisition` 领料单 | `docCrud` 通用详情（表头+明细） | **无页面文件改动**（`docCrud` 自动展示） | ✅ 已实现 |
| 8 | 128 `chemFeeding` 投料单 | `docCrud` 通用详情（表头+明细） | **无页面文件改动**（`docCrud` 自动展示） | ✅ 已实现 |
| 9 | 284 `chemMfgReturn` 退料单 | `docCrud` 通用详情（表头+明细） | **无页面文件改动**（`docCrud` 自动展示） | ✅ 已实现 |
| 10 | 129 `chemMfgInbound` 生产入库单 | `docCrud` 通用详情（表头+明细） | **无页面文件改动**（`docCrud` 自动展示） | ✅ 已实现 |

### 13.4 共享组件覆盖范围与反向保护

- `masterCrud` 覆盖 5 个清单 A 页面：设备台账、维保计划、设备维修、生产计划、生产工单（页面可通过 `#detailExtra` 补充关联内容）。
- `docCrud` 覆盖 4 个清单 A 单据页：领料单、投料单、退料单、生产入库单。
- `alarm/record.vue` 为清单 A 中唯一的自定义表格页面，单独实现【查看】。
- 三个实现入口（`masterCrud`、`docCrud`、`alarm/record.vue`）均以 `useBtnAuth().view` 作为显示前提；全仓库无 `view: false` 配置。因此**不需要的页面虽然继续使用共享组件，但不会被写入 `view` 按钮，也不会显示【查看】**。
- T5 静态扫描确认全仓库 `web/src/plugin/energy` 内实际渲染【查看】的位置只有上述 3 个文件（`masterCrud:113`、`docCrud:92`、`alarm/record:81`），无其它页面级重复实现。

### 13.5 权限点落库方案与当前状态

- 后端白名单（`viewDetailMenuNames`）与 T1 第 5.8 节逐项一致，共 **10 个**菜单（2026-12-04 已扩到 44 个，见第 14 节）；
- `Menu(ctx)` 在菜单注册与角色授权完成后调用 `ensureViewButtons()`，因此正常启动后：
  - `sys_base_menu_btns`：**10 条**有效 `name=view / desc=查看`；
  - `sys_authority_btns`：按 `sys_authority_menus` 当前角色补齐 **23 条**（设备/报警/维保/维修 2/3/3/3 + 化工单据 2×6）；
- 幂等与脏数据修复已由 `view_button_test.go` 覆盖：重复执行不增行；软删恢复；历史重复按钮清理；缺失菜单跳过；
- **当前本地 MySQL 状态**：`sys_base_menu_btns = 0`、`sys_authority_btns = 0`（T2 按任务要求未写库）；这是「代码已就绪、等待服务启动落库」的正常状态，不是失败。下次服务启动会自动写入 10 + 23 条；生产环境同样只需重启服务（或执行 T1 第 8.3 节幂等 SQL）。
- 落库后验证请执行 T1 第 8.5 节 SQL，预期：10 行按钮（每行 1 条）、23 行角色关联、非清单菜单 view 按钮 0。

### 13.6 验证结果与遗留

- **T5 报告**：`docs/view-detail-verification.md`（338 行），总体 PASS；10 个需改造菜单逐项核验通过，59 个不需要菜单反向核验通过；后端 5 个按钮权限单测 PASS；`go test -count=1 -skip '^TestDeviceMasterExcel$' ./plugin/energy/...` exit=0；`npm run build` exit=0（2805 modules，✓ built in 23.11s）。
- **T6 独立复核**：重新运行 `go test -count=1 -run 'TestSyncViewButtons' -v ./plugin/energy/initialize` → 5/5 PASS；重新运行 `go test -count=1 -skip '^TestDeviceMasterExcel$' ./plugin/energy/...` → exit=0；静态扫描确认查看渲染仅 3 处、后端白名单 10 个、本地 MySQL 基线 69/67/0/0 无污染。
- **遗留 1（预先存在，不阻塞）**：`TestDeviceMasterExcel` 在 sqlite 单连接测试下死锁，根因见 T5 第 3.3 节（`service/energy_types.go:20` 事务内使用 `global.GVA_DB`）；属 out-of-scope 既有问题，T2/T3/T4 未触碰相关文件，留待后续单独立项；复现命令：`cd server && go test -count=1 -run '^TestDeviceMasterExcel$' ./plugin/energy/api -timeout 90s -v`。
- **遗留 2（部署动作）**：本地/生产服务尚未重启，按钮权限表尚未实际落库；部署时按 T1 第 8.5 节验证即可。

### 13.7 Git 改动范围核对

- 本次任务相关实际改动文件（按修改时间/内容核对）：
  - 后端：`server/plugin/energy/initialize/menu.go`、`view_button.go`、`view_button_test.go`；
  - 前端：`web/src/plugin/energy/components/masterCrud/index.vue`、`docCrud/index.vue`、`view/alarm/record.vue`、`view/master/device.vue`、`view/dev/maintainPlan.vue`、`view/chem/mfgPlan.vue`、`view/chem/mfgWorkOrder.vue`；
  - 文档：本文件、`docs/view-detail-verification.md`、`aiDoc/memory/business/active/view-detail-buttons.md`、`aiDoc/memory/business/demand-index.md`。
- 未发现本次任务引入的依赖、配置或构建产物变更：`web/package.json`（修改时间 2026-10-26）、`web/package-lock.json`（2026-10-26）、`web/vite.config.js`（2026-10-26）均早于任务窗口且未被 T2~T4 修改；`web/dist/` 为 `.gitignore` 忽略的构建输出，未进入 git status。
- 仓库工作区在任务开始前已存在大量与本次无关的未提交改动（示例：`web/src/view/dashboard/index.vue`、`web/src/view/login/index.vue`、`web/src/core/config.js`、`AGENT.MD`、`README.md` 及部分 `server/` 文件；`web/src/plugin/energy/view/dev/status.vue` 的 00:25 修改早于 T2 开工）；这些均不属于 T2/T3/T4/T6 改动，T6 未触碰。

### 13.8 最终结论

**复核通过（PASS）**。T1 判定矩阵保持完整并保留所有「不需要」原因；T2~T4 实际实现与 T1 清单 A 一一对应，T1 清单 B 无越界；权限点方案（10 个按钮 + 23 条角色授权、幂等、按菜单现有角色补齐）与后端实现一致；验证报告、构建与测试证据齐全。仅有 2 项已知遗留：预先存在的 `TestDeviceMasterExcel` 死锁与「服务重启后按钮权限落库」的部署动作，均不影响本次改造验收。

### 13.9 线上部署（2026-12-03）

- **目标**：`http://129.204.53.183:9005`，项目目录 `/www/dk_project/dk_app/gva`，compose 项目 `energy`。
- **部署前备份**（`/www/dk_project/dk_app/gva/backup/view-detail-20261203-094223/`）：
  - `gva-before-view-detail.sql.gz`（全库，384K，`gzip -t` 通过）；
  - `button-tables-before.sql.gz`（`sys_base_menu_btns` / `sys_authority_btns` 两表，906B）；
  - `src-before-view-detail.tar.gz`（8 个待改源文件）；
  - 旧镜像 tag：`energy-server:before-view-detail-20261203-094223`（`401cc28aaf9b`）、`energy-web:before-view-detail-20261203-094223`（`5f38af3e9e0e`）。
- **部署内容**：仅同步 T2/T3/T4 的 10 个源码文件（`server/plugin/energy/initialize/{menu.go,view_button.go,view_button_test.go}` + 2 个共享组件 + 5 个页面），`docker compose build server web` 成功，`docker compose up -d --no-deps server web` 仅重建 `energy-server` / `energy-web`，`energy-mysql` 未动。新镜像：`energy-server` `b7fd6c693b1e`、`energy-web` `d3cdb4cc5c91`。
- **线上核验**：
  - `sys_base_menu_btns`：**10 条**有效 `name=view/desc=查看`，仅命中 T1 清单 A，无清单外按钮、无重复；
  - `sys_authority_btns`：按线上实际角色补齐 **33 条**（线上 `admin_test` 实际授权菜单为 62 条、目标 10 菜单角色数与本地快照不同：设备/报警/维保/维修为 5/4/3/3，化工单据各 3；角色含 888/1000/1001/1002/1004，均按 `sys_authority_menus` 现有关系生成）；
  - 前端新构建 chunk 已包含 `detailExtra` / `查看`（`masterCrud` 19,607B、`docCrud` 22,517B、`record` 10,432B、`device` 7,779B）；
  - `POST /api/menu/getMenu` 以 `admin_test` 登录返回的 10 个目标菜单均带 `btns: {view: 1000}`，页面可见【查看】；
  - 首页 `GET /` 200，服务日志 `服务已启动，监听 :8888`、无 panic / 初始化失败。
- **回滚**：恢复 `src-before-view-detail.tar.gz` 后 `docker tag` 旧镜像 tag 回 `latest`，再 `docker compose up -d --no-deps server web`；按钮权限可用备份的 `button-tables-before.sql.gz` 恢复（部署前两表均为 0 行）。

---

## 14. 2026-12-04 追加：设备状态【查看】与【切换状态】按钮权限

> 本节是第 13 节之后的最新变更记录；第 13 节的 10 个菜单 / 23 条授权为 2026-12-01 初始口径，
> 追加设备状态后为 **11 个菜单 / 26 条授权**（本地快照；线上按实际角色补齐）。

### 14.1 缺陷与根因

- 缺陷 1：线上取消 [隆桥]（`admin_test`，角色 1000）的【切换状态】权限后，页面仍显示按钮，
  点开表单提交才提示「权限不足」。
  - 根因 A：`web/src/plugin/energy/view/dev/status.vue` 的操作列直接渲染按钮，未读取
    `useBtnAuth()`（`route.meta.btns`）。
  - 根因 B：`devStatus` 菜单原本没有 `switchStatus` 按钮权限点；用户实际取消的是
    「接口权限」里的 `POST /energy/dev/switchStatus`（casbin），页面无从感知。
- 缺陷 2：按「所有含【操作】列的列表都要有【查看】」口径，`devStatus` 原先没有【查看】。
  T1 曾以「已有状态流水页签」为由判定不需要，现按最新口径追加。

### 14.2 实现

| 层 | 文件 | 变更 |
| --- | --- | --- |
| 后端 | `server/plugin/energy/initialize/view_button.go` | `viewDetailMenuNames` 追加 `devStatus`；抽出通用 `ensureMenuButton`（软删恢复/重复清理），供查看与操作按钮复用 |
| 后端 | `server/plugin/energy/initialize/action_button.go`（新增） | 幂等创建 `switchStatus/切换状态` 按钮；仅在首次创建或按钮无授权时，按 `casbin_rule` 中 `POST /energy/dev/switchStatus` 的角色 ∩ 菜单角色播种；之后尊重角色管理「分配按钮」的人工选择 |
| 后端 | `server/plugin/energy/initialize/menu.go` | `Menu(ctx)` 末尾追加 `ensureActionButtons()` |
| 前端 | `web/src/plugin/energy/view/dev/status.vue` | 操作列按 `btnAuth.view` / `btnAuth.switchStatus` 渲染【查看】【切换状态】；两者都无权限时整列隐藏；新增只读设备详情弹窗（部门/区域名称映射，无写操作） |
| 测试 | `server/plugin/energy/initialize/{view_button_test.go,action_button_test.go}` | view 白名单扩到 44 个（新增 33 个共享组件用例 33 按钮/66 授权）；action button 6 个用例（按接口权限播种、无菜单权限不授、尊重人工取消、幂等、菜单缺失跳过、nil DB） |

### 14.3 本地验证（2026-12-04）

- 模拟线上：删除角色 1000 的 `switchStatus` casbin 策略后重启隔离后端（8890）。
  - `sys_base_menu_btns`：`devStatus` 生成 `view/查看` + `switchStatus/切换状态`；
  - `sys_authority_btns`：`view` 授 888/1000/1002；`switchStatus` 只授 888/1002，角色 1000 无授权；
  - `admin_test` 的 `POST /menu/getMenu`：`devStatus.btns = {"view":1000}`（无 `switchStatus`）；
  - `POST /energy/dev/switchStatus` 仍返回 `{"code":7,"msg":"权限不足"}`（接口保护不变）；
  - Playwright：角色 1000 操作列只有【查看】，点击弹出完整「设备详情」；角色 888 操作列有
    【查看】+【切换状态】，切换弹窗正常。截图：
    `docs/screenshots/dev-status-role1000-buttons-20261204.png`、
    `docs/screenshots/dev-status-role1000-detail-20261204.png`、
    `docs/screenshots/dev-status-admin-buttons-20261204.png`。
- 单测：`go test -count=1 ./plugin/energy/initialize/` PASS；
  `go test -count=1 -skip '^TestDeviceMasterExcel$' ./plugin/energy/...` PASS；`go build ./...` PASS；
  前端 `npm run build` PASS、ESLint 无告警。

### 14.4 全量【查看】按钮审计（2026-12-04）

口径：能碳平台业务菜单中的「数据记录列表 + 有行级操作列」。2026-12-04 部署后线上共 44 个菜单具备
`view/查看`（初始 10 个 + 设备状态 + 33 个共享组件页面）。

**A. 本次已纳入【查看】、主列表使用 `masterCrud` / `docCrud` 共享组件的列表（33 个）**
已加入后端 `viewDetailMenuNames`，启动后自动创建 `view/查看` 并按菜单现有角色补齐授权；
通用只读详情自动生效，无需逐页改代码：

`energyArea`、`energyMeter`、`energyPvDevice`、`energyUsage`、`energyPv`、`energyAlarmRule`、
`energyPrice`、`energyFactor`、`energyKpiTarget`、`devMaintainRecord`、`devPredictRule`、
`devCheckItem`、`chemMaterial`、`chemBom`、`chemRoute`、`chemSupplier`、`chemCustomer`、
`chemWarehouse`、`chemLocation`、`chemTeam`、`chemUnit`、`chemByproduct`、`chemPurOrder`、
`chemPurNotice`、`chemPurInbound`、`chemPurReturn`、`chemSalOrder`、`chemSalNotice`、
`chemSalOutbound`、`chemSalReturn`、`chemMfgReport`、`qaItem`、`qaSample`
（`chemMaterial`/`chemBom`/`chemRoute`/`energyPrice` 的「父子物料/配比明细/工序步骤/分时时段」
抽屉是二级子表入口，主列表本身仍走共享组件；`chemMfgReport` 等个别页面列表字段已较完整，
详情价值需产品确认）。

**B. 仍缺【查看】的自定义表格（4 个菜单，按用户确认暂缓）**
需要单独加只读弹窗或复用既有明细入口：

`energyDepartment`（部门管理，已有成员入口）、
`qaIncoming` / `qaInprocess` / `qaFinal`（共用 `qa/inspection.vue`，已有明细/COA 入口）。

**C. 不含行级操作列、无需【查看】的页面**
驾驶舱/分析/报表/大屏/单页表单/导入/布局/库存台账/库存流水/过磅/成本核算等，按原判定原则不纳入。

> 结论：A 组 33 个已按用户确认批量补齐并上线（线上 44 条 view / 132 条授权）；B 组 4 个
> （部门管理、来料/过程/成品检验）本次暂缓，后续需逐页确认是否复用既有明细入口，
> 避免与「明细/详情/COA/成员」等入口重复。

### 14.5 线上部署（2026-12-04 08:43）

- 备份：`/www/dk_project/dk_app/gva/backup/devstatus-perm-20261204-0840/`
  - `gva-before-devstatus-perm.sql.gz`（全库 373K，`gzip -t` 通过）；
  - `button-tables-before.sql.gz`（两表，1.2K）；
  - `src-before.tar.gz`（3 个旧源文件）；
  - 旧镜像 tag：`energy-server:before-devstatus-perm-20261204-0840`（`e6c332b40a84`）、
    `energy-web:before-devstatus-perm-20261204-0840`（`b6fc16bdf6cb`）。
- 同步文件：`server/plugin/energy/initialize/{action_button.go,action_button_test.go,menu.go,view_button.go,view_button_test.go}`、
  `web/src/plugin/energy/view/dev/status.vue`；`docker compose build server web` 成功，
  `up -d --no-deps server web` 仅重建 `energy-server` / `energy-web`，`energy-mysql` 未动。
  新镜像：`energy-server b41a8ac2b9f7`、`energy-web 76f4a1a2d3a7`。
- 线上核验：
  - `sys_base_menu_btns`：44 条有效 `view/查看`，`devStatus` 另有 1 条 `switchStatus/切换状态`；
  - `sys_authority_btns`：view 授权 132 条、switchStatus 授权 2 条（888/1002，1000 无）；
  - `admin_test` 的 `POST /api/menu/getMenu`：`devStatus.btns = {"view":1000}`，无 switchStatus；
  - `admin`：`devStatus.btns = {"switchStatus":888,"view":888}`；
  - Playwright：admin_test 设备状态操作列只有【查看】，详情正常；admin 两个按钮均出现且切换弹窗正常；
    共享组件页「计量仪表」出现【查看】并正常打开详情；
  - 首页 200，服务日志无 panic / 初始化失败。
- 回滚：恢复 `src-before.tar.gz`，把旧镜像 tag 回 `latest` 后 `up -d --no-deps server web`；
  按钮两表可用 `button-tables-before.sql.gz` 恢复（部署前线上为 10 条 view）。

### 13.10 追加：部门管理与三个检验页（2026-12-04）

- **背景**：2026-12-04 按「所有含【操作】列的列表都要有【查看】」口径，线上已先扩展到 44 个共享组件菜单（10 个初始清单 + `devStatus` + 33 个 masterCrud/docCrud 页面）。`部门管理`、`来料检验`、`过程检验`、`成品检验` 因属自定义页面，未在该批白名单内。
- **本次追加**：后端白名单新增 `energyDepartment`、`qaIncoming`、`qaInprocess`、`qaFinal`；前端 `master/department.vue` 新增受 `useBtnAuth().view` 控制的【查看】+ 只读部门信息/成员列表；`qa/inspection.vue` 通过 masterCrud 通用【查看】+ `#detailExtra` 只读展示检验结果，来料检验额外展示物料检验行。
- **测试**：`go test -count=1 ./plugin/energy/initialize/` 通过（新增 `TestSyncViewButtonsCoversCustomPages`，覆盖 4 菜单、13 条角色授权）；`go test -skip '^TestDeviceMasterExcel$' ./plugin/energy/...` 通过；`npm run build` 通过。
- **线上部署（2026-12-04 15:21–15:25）**：备份 `/www/dk_project/dk_app/gva/backup/view-detail-plus4-20261204-152127/`（全库 + 按钮两表 + 源文件 + 旧镜像 tag）；重建 `energy-server` / `energy-web`，MySQL 未动。
- **线上结果**：`sys_base_menu_btns` 由 44 增至 **48**，`sys_authority_btns` 由 132 增至 **145**；4 个菜单分别授权：
  - `energyDepartment`：888,1000,1001,1002,1004（5）
  - `qaIncoming`：888,1000（2）
  - `qaInprocess`：888,1000,1001（3）
  - `qaFinal`：888,1000,1001（3）
- **验证**：`admin_test` 的 `/api/menu/getMenu` 返回 4 个菜单均带 `btns: {view: 1000}`；线上新 chunk `department.B6DFR2kd.js` 含「查看部门/部门成员」，`inspection.BWI5olJE.js` 含 `detailExtra/检验结果`；首页 200，服务无 panic。
