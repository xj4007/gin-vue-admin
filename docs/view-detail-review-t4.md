# T4 代码审查报告：页面级查看与 detailExtra 实现

> 审查人：qa（测试与代码审查工程师）
> 审查日期：2026-12-01
> 审查对象：T4 的 5 个页面改动
> - `web/src/plugin/energy/view/alarm/record.vue`
> - `web/src/plugin/energy/view/master/device.vue`
> - `web/src/plugin/energy/view/dev/maintainPlan.vue`
> - `web/src/plugin/energy/view/chem/mfgPlan.vue`
> - `web/src/plugin/energy/view/chem/mfgWorkOrder.vue`
> 对照依据：`docs/view-detail-menu-analysis.md`（T1 第 5 节）、`docs/view-detail-verification.md`（T5）
> 审查方式：只读代码审查 + 行号级证据核对 + 文件修改时间/静态扫描（不修改代码）

## 1. 审查结论

**Verdict：PASS**

未发现阻塞性 findings，无需修改。5 个页面的查看入口/详情实现均满足 T1 第 5 节与 T9 验收要求：报警记录详情只读且包含报警快照与处理信息；设备台账补资产字段与 3 类关联记录；维保计划补检查项明细；生产计划补执行进度与关联工单；生产工单补生产进度与 5 类关联单据。T1 判定不需要的页面未被添加查看按钮/详情；shared components、`server/`、`deploy/`、GVA 系统页均未在 T4 时间窗内修改。

## 2. 逐页审查

### 2.1 报警记录 `web/src/plugin/energy/view/alarm/record.vue`

| 检查点 | 行号级证据 | 结论 |
| --- | --- | --- |
| 查看按钮受 `useBtnAuth().view` 控制 | 177 行 import `useBtnAuth`；185 行 `const btnAuth = useBtnAuth()`；186 行 `canView = computed(() => !!btnAuth?.view)`；81 行 `<el-button v-if="canView" ...>查看</el-button>` | ✅ |
| 操作列宽度 | 78 行 `:width="canView ? 150 : 110"`；未授权时保持原 110 | ✅ |
| 详情包含报警快照 | 128-148 行：规则名称/报警类型/级别/周期/实际值/阈值/触发时间/状态；实际值/阈值取 `detailRow.actualValue/thresholdValue/unit`（139-142 行） | ✅ |
| 详情包含处理信息 | 150-157 行：处理人 `handleBy`、处理时间 `handleAt`、处理说明 `handleRemark`（154-156 行 textarea 换行样式） | ✅ |
| 规则快照说明 | 159-163 行：`ruleId` + “历史快照：规则后续修改不影响本条记录” | ✅ |
| 详情仅【关闭】、无写操作 | 166 行 footer 只有 `<el-button @click="detailVisible = false">关闭</el-button>`；`openDetail`（218-221 行）只赋值 `detailRow/detailVisible`，不发请求 | ✅ |
| 原「处理」逻辑保留 | 100-124 行原处理弹窗、292-310 行 `submitHandle` 未被详情逻辑引用/改动；列表 82 行「处理」按钮仍在 | ✅ |
| 详情数据来源 | 直接使用 `alarmRecord/list` 返回的行对象（`detailRow`），无新增接口；`api/alarm.go:31-48` 的 `CrudList[model.AlarmRecord]` 返回完整模型（含 `handleAt/handleRemark/ruleId`） | ✅ |

### 2.2 设备台账 `web/src/plugin/energy/view/master/device.vue`

| 检查点 | 行号级证据 | 结论 |
| --- | --- | --- |
| 查看入口 | 使用 `master-crud`（2 行）；共享组件 `masterCrud/index.vue:113/300` 负责权限控制；页面未重复写查看按钮 | ✅ |
| 资产字段 | `config.fields` 含 `serialNo`（241 行）、`commissionDate`（242 行）、`maintainCycle`（243 行）、`location`（244 行）；将被 T3 通用详情的「更多信息」展示（不在 columns 中） | ✅ |
| 3 类关联记录 | `#detailExtra` 第 5-80 行；3 个页签：维保计划（9 行）、维修单（34 行）、状态流水（59 行），均为只读 `el-table`/文本列 | ✅ |
| 关联数据来源为现有只读接口 | `fetchList`（110-113 行）统一 GET，`loadRelated`（115-135 行）调用 `/energy/devMaintainPlan/list`、`/energy/devRepair/list`、`/energy/devStatusLog/list`（120-122 行），都带 `deviceId`；对应后端 `api/dev.go` 的 `devStatusLog/list`（50-69 行）、`devMaintainPlan` filter（89-95 行）、`devRepair` filter（248-255 行）均支持 `deviceId` | ✅ |
| 详情无写操作 | detailExtra 内无 `el-button`；无 `method: 'post/put/delete'`（仅 `fetchList` 的 GET）；无保存/处理/删除入口 | ✅ |
| detailWidth | 153 行 `detailWidth: '980px'` | ✅ |
| 既有页面逻辑 | 其余 config/CRUD 逻辑未在 T4 时间窗内改动（mtime 01:11，且差异集中在 detailExtra 块与 detailWidth） | ✅ |

### 2.3 维保计划 `web/src/plugin/energy/view/dev/maintainPlan.vue`

| 检查点 | 行号级证据 | 结论 |
| --- | --- | --- |
| 查看入口 | 使用 `master-crud`（3 行）；共享组件 `masterCrud/index.vue:113/300` 控制 | ✅ |
| 检查项明细子表 | `#detailExtra` 第 45-63 行：只读 `el-table` 四列（检查项名称/标准值/单位/备注），无输入框/删除按钮 | ✅ |
| 数据来源 | `loadDetailItems`（149-165 行）GET `/energy/devMaintainPlan/items?planId=`；后端 `api/dev.go:106-117` 路由返回 `{list}`，与编辑用 `planItems`/`loadPlanItems`（132-141 行）完全隔离 | ✅ |
| 保养内容/备注 | `config.fields` 的 `content`（265 行）、`remark`（266 行）由 T3 通用详情「更多信息」展示 | ✅ |
| 详情无写操作 | detailExtra 无 `el-button`；`loadDetailItems` 仅 GET；原「执行」按钮（6 行）仍只在列表 `rowActions`，不在详情 | ✅ |
| detailWidth | 237 行 `detailWidth: '900px'` | ✅ |
| 既有逻辑 | `planItems` 编辑/保存流程（132-141、203-224、284-290 行）未被 detail 状态引用；mtime 01:11，T4 差异集中在 detailExtra/detail 状态 | ✅ |

### 2.4 生产计划 `web/src/plugin/energy/view/chem/mfgPlan.vue`

| 检查点 | 行号级证据 | 结论 |
| --- | --- | --- |
| 查看入口 | 使用 `master-crud`（3 行）；共享组件 `masterCrud/index.vue:113/300` 控制 | ✅ |
| 执行进度 | `#detailExtra` 96-110 行：计划数量 `row.planQty`、已下达 `detailProgress.orderedQty`、剩余可下达 `remainQty`、已生成工单 `orderCount`、可继续下达 `canGenerate`、不可下达原因 `blockReasons`（319-322 行） | ✅ |
| 关联工单 | 112-131 行只读 `el-table`：工单号/生产批号/计划数量/状态/开工日 | ✅ |
| 数据来源为现有只读接口 | `loadDetail`（324-346 行）并行 GET `/energy/mfgPlan/progress?id=` 与 `/energy/mfgWorkOrder/list?planId=`；后端 `api/mfg.go:242-262`（progress）与 `api/mfg.go:132-134`（planId filter）均存在 | ✅ |
| 详情无写操作 | detailExtra 无 `el-button`；`loadDetail` 仅 GET；原「下达工单」仍由 `openRelease`（609 行起）/`doRelease`（675 行起）在原弹窗中执行，详情不引用 | ✅ |
| 产品名称 formatter | `createFields` 的 `products` 字段 401-403 行 `formatter: (row) => productOf(row.productId) ? productLabel(row.productId) : '—'`；`onMounted` 375-377 行预热 `ensureProducts()`（`loadOption('material')` 缓存） | ✅ |
| detailWidth | 581 行 `detailWidth: '980px'` | ✅ |

### 2.5 生产工单 `web/src/plugin/energy/view/chem/mfgWorkOrder.vue`

| 检查点 | 行号级证据 | 结论 |
| --- | --- | --- |
| 查看入口 | 使用 `master-crud`（3 行）；共享组件 `masterCrud/index.vue:113/300` 控制 | ✅ |
| 生产进度 | `#detailExtra` 57-64 行：计划产量 `row.planQty`、累计报工 `row.doneQty`、合格产出 `row.outputQty`、不良数 `row.badQty`、收率 `row.yieldRate`、领料状态 `row.feedStatus` | ✅ |
| 5 类关联单据 | 67-171 行五个只读页签：领料单（68 行）、投料单（87 行）、退料单（109 行）、报工（131 行）、入库单（151 行）；各表仅文本/`el-tag`，无操作按钮 | ✅ |
| 数据来源为现有只读接口 | `fetchList`（220-222 行）统一 GET；`loadDetail`（225-251 行）调用 `/energy/mfgRequisition/list?orderId=`、`mfgFeeding/list?orderId=`、`mfgReturn/list?orderId=`、`mfgReport/list?workOrderId=`、`mfgInbound/list?orderId=`；后端 `api/production.go:46/82/122/158`、`api/mfg_flow.go:59`、`api/mfg.go:151` 均支持对应过滤 | ✅ |
| 详情无写操作 | detailExtra 内无 `el-button`；`loadDetail` 仅 GET；列表动作（启动/领料/报工/送检/入库）仍在 5-51 行 `rowActions` 与原 `onStart`（393-410 行）/`go`（420-424 行），详情不引用 | ✅ |
| 基本字段 | `config.fields` 含 `bomId`（352 行）、`routeId`（353 行）、`remark`（382 行），由 T3 通用详情展示；其余基本字段在 `columns` 333-382 行 | ✅ |
| detailWidth | 292 行 `detailWidth: '1000px'` | ✅ |

## 3. 跨页面与范围核验

| 检查点 | 证据 | 结论 |
| --- | --- | --- |
| 5 个页面均未重复写查看按钮 | 4 个 masterCrud 页面只通过 `<master-crud>` 使用共享查看入口；仅报警记录自定义页面在 `record.vue:81` 写查看按钮。`grep 'el-button.*查看' web/src/plugin/energy/view` 仅命中 `alarm/record.vue:81` | ✅ |
| 共享组件未被 T4 改动 | `find web/src/plugin/energy/components -newermt '2026-12-01 00:40'` 无结果；组件 mtime 仍为 T3 的 00:34/00:36 | ✅ |
| server/deploy 未被 T4 改动 | `find server/plugin/energy -newermt '2026-12-01 00:40'` 无结果；`find deploy -newermt '2026-12-01 00:40'` 无结果 | ✅ |
| GVA 系统页未被改 | `find web/src/view/superAdmin web/src/view/systemTools -newermt '2026-12-01 00:40'` 无结果 | ✅ |
| 未误改 T1 不需要页面 | T4 时间窗（00:40 后）`web/src/plugin/energy/view` 仅 5 个目标页面有 mtime 变化：alarm/record.vue、master/device.vue、dev/maintainPlan.vue、chem/mfgPlan.vue、chem/mfgWorkOrder.vue；`dev/repair.vue`（11-25）、四张 docCrud 单据页（11-04~11-06）未被动过 | ✅ |
| 详情接口均为现有只读接口 | 所有 detailExtra 的 `service()` 调用均为 `method: 'get'`（device:111、maintainPlan:153-157、mfgPlan:330-335、mfgWorkOrder:221）；报警详情无请求；未新增 API 路由 | ✅ |
| 构建回归 | T5 报告记录 `cd web && npm run build` exit=0，2805 modules，✓ built in 23.11s；T4 文件在 T5 后未再变化 | ✅ |

## 4. Findings

无阻塞 findings；无需修改项。

范围说明（非阻塞）：T9 验收口径明确为“生产工单补进度与 5 类关联单据”，本审查按该口径核验通过。T1 §5.6 的关联单据清单另提到成品检验单，若后续要严格按 T1 原文扩展，可在 T6 之后作为增量需求补充（不属于本次 T9 验收的阻塞项）。

## 5. 结论

**PASS**。T4 的 5 个页面改动符合 T1 第 5 节与 T9 验收要求，无写操作、无新增接口、未越界修改；建议 T6 直接纳入定稿。
