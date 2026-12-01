# T3 代码审查报告：masterCrud / docCrud 查看详情共享组件

> 审查人：qa（测试与代码审查工程师）
> 审查日期：2026-12-01
> 审查对象：T3 交付物 `web/src/plugin/energy/components/masterCrud/index.vue`、`web/src/plugin/energy/components/docCrud/index.vue`
> 对照依据：`docs/view-detail-menu-analysis.md`（T1）、`docs/view-detail-verification.md`（T5）
> 审查方式：只读代码审查 + 行号证据核对 + T5 独立运行时回归结果复核（不修改代码）

## 1. 审查结论

**Verdict：PASS**

未发现阻塞性 findings，无需修改。查看按钮严格由 `useBtnAuth().view` 控制；两个详情弹窗均为只读且仅调用现有只读接口；`detailExtra` 插槽参数与 T4 页面用法一致；既有新增/编辑/删除/审核/弃审/下推/分页/搜索逻辑未发现被改动；未引入新的写接口或无关依赖。

## 2. masterCrud 审查（`web/src/plugin/energy/components/masterCrud/index.vue`）

### 2.1 查看按钮权限控制

| 检查点 | 行号级证据 | 结论 |
| --- | --- | --- |
| 操作列插入【查看】 | 109-118 行：操作列 `:width="actionWidth"`；113 行 `<el-button v-if="canView" ... @click="openDetail(row)">查看</el-button>` | ✅ |
| 权限来源 | 287 行 `import { useBtnAuth } from '@/utils/btnAuth'`；299 行 `const btnAuth = useBtnAuth()`；`web/src/utils/btnAuth.js:4-5` 返回 `route.meta.btns || reactive({})` | ✅ |
| 无授权不显示 | 300 行 `const canView = computed(() => props.config.view !== false && !!btnAuth?.view)`；无 `view` 时 `!!undefined === false` | ✅ |
| `config.view === false` 可关闭 | 同上，`props.config.view !== false` 优先短路 | ✅ |
| 操作列宽度只随查看按钮增加 | 302 行 `actionWidth = (props.config.actionWidth || 180) + (canView ? 48 : 0)`；无权限时与原 `config.actionWidth || 180` 数值完全一致 | ✅ |

### 2.2 详情弹窗只读性与展示复用

| 检查点 | 行号级证据 | 结论 |
| --- | --- | --- |
| 详情弹窗存在且独立于编辑弹窗 | 238-276 行详情 `el-dialog`（`v-model="detailVisible"`）；编辑弹窗为 135-236 行（`v-model="dialogVisible"`） | ✅ |
| 仅【关闭】按钮 | 273-275 行 footer 仅 `el-button @click="detailVisible = false">关闭</el-button>`，无保存/提交/删除/审核 | ✅ |
| 打开详情不发起请求 | 485-488 行 `openDetail` 仅赋 `detailRow.value = row; detailVisible.value = true`，无 `service()` 调用 | ✅ |
| 基本信息复用列表列 | 247-255 行遍历 `config.columns`；`tagMap` 在 251-253 行渲染为 `el-tag`；其余走 `detailValue(col)` | ✅ |
| 更多信息只展示列表外字段 | 477-482 行 `detailFields`：`config.fields` 中排除 `hidden` 与已出现在 columns 的字段；257-270 行渲染 | ✅ |
| formatter 复用 | 514-521 行 `detailValue` 优先调用 `def.formatter(row)`；例如设备/维保计划 `dueTip` 等 formatter 详情直接复用 | ✅ |
| tagMap 复用 | 251-253 行（columns）与 265-267 行（fields）使用 `col.tagMap[...]`/`f.tagMap[...]` | ✅ |
| dept/area/device 复用 | 522-524 行分别走 `deptMap`/`areaMap`/`deviceMap`；选项加载仍由既有 `loadOptions`（399-424 行）负责 | ✅ |
| remote/select 复用 | 525 行 `remoteLabelOf(def, v)`（492-499 行按 `valueProp` 匹配）；527 行 `optionText(def, v)`（501-506 行）；switch/数组/布尔处理在 526-532 行 | ✅ |
| detailExtra 插槽参数 | 271 行 `<slot name="detailExtra" :row="detailRow" />`；T4 四个 masterCrud 页面均使用 `#detailExtra="{ row }"`（`device.vue:5`、`maintainPlan.vue:45`、`mfgPlan.vue:96`、`mfgWorkOrder.vue:54`），参数名与结构一致 | ✅ |

### 2.3 既有行为未改变

| 检查点 | 行号级证据 | 结论 |
| --- | --- | --- |
| 列表/搜索/重置 | 586-611 行：`loadList/onSearch/onReset` 仅使用既有 `requestParams`、`page/pageSize`；`grep 'detail'` 在这些函数体内无引用 | ✅ |
| 新增/编辑 | 618-634 行 `openCreate/openEdit` 仍使用既有 `form/currentId/dialogVisible`，详情使用独立 `detailRow/detailVisible` | ✅ |
| 新增/编辑提交 | 636-677 行 `submit` 未引用 `detailRow/detailVisible/detailHeader/detailLines` | ✅ |
| 删除/批量删除 | 679-723 行 `onDelete/onDeleteSelected` 仅调用既有 `crud.remove/removeByIds`；T5 运行时断言 `/energy/test/delete` 仍被调用 | ✅ |
| 分页 | 121-131 行 `el-pagination` 的 `loadList` 绑定未改（122-129 行） | ✅ |
| 操作列其它按钮 | 114-116 行编辑/删除/`rowActions` 保持原顺序与条件；查看按钮仅插入到首位且受权限控制 | ✅ |
| 无 `detail` 状态污染 | `grep 'detail'` 命中仅在 238-276 行模板、473-534 行详情脚本、784-791 行样式；既有 CRUD 函数（586-723）无命中 | ✅ |
| 暴露接口兼容 | 760 行 `defineExpose({ loadList, openDetail, ref: formRef })`；原 `loadList/ref` 保留，新增 `openDetail` 为增量 | ✅ |

## 3. docCrud 审查（`web/src/plugin/energy/components/docCrud/index.vue`）

### 3.1 查看按钮权限控制

| 检查点 | 行号级证据 | 结论 |
| --- | --- | --- |
| 操作列插入【查看】 | 89-139 行操作列；92 行 `<el-button v-if="canView" ... @click="openDetail(row)">查看</el-button>` | ✅ |
| 权限来源 | 402 行 `import { useBtnAuth }`；449 行 `const btnAuth = useBtnAuth()` | ✅ |
| 无授权不显示 | 450 行 `canView = computed(() => props.config.view !== false && !!btnAuth?.view)` | ✅ |
| `config.view === false` 可关闭 | 同上 | ✅ |
| 操作列宽度只随查看增加 | 452 行 `actionWidth = (props.config.actionWidth || 300) + (canView ? 48 : 0)`；无权限时与原值一致 | ✅ |

### 3.2 详情弹窗只读性与 find 复用

| 检查点 | 行号级证据 | 结论 |
| --- | --- | --- |
| 详情弹窗独立存在 | 340-393 行 `el-dialog v-model="detailVisible"`；编辑弹窗为 155-335 行 `v-model="dialogVisible"` | ✅ |
| 仅【关闭】按钮 | 390-392 行 footer 仅关闭按钮，无保存/提交/删除/审核 | ✅ |
| 只走现有 find 接口 | 641-671 行 `openDetail`：唯一请求为 `GET /energy/${base.value}/find`，`params: { ID: row.ID }`（649-652 行）；与既有 `openEdit`（600-629 行）同一接口 | ✅ |
| 详情状态与编辑状态隔离 | 632-636 行独立 `detailVisible/detailLoading/detailRow/detailHeader/detailLines`；643-644 行清空 `detailHeader/detailLines`；未使用编辑用的 `header/lines/currentId` | ✅ |
| 表头展示 | 347-363 行 `el-descriptions`：单据号 + 状态；`headerFields` 遍历 355-362 行 | ✅ |
| 表头字段格式化 | 674 行 `headerSpan` 按 8/16/24 映射 1/2/3 列；682-695 行 `headerText`：supplier/customer/order→名称，number→`fmt`，select→label，空值→`—` | ✅ |
| 明细展示 | 373-386 行 `el-table :data="detailLines"` 遍历 `config.lineFields`，每单元格仅 `span` 文本；698-705 行 `lineText` 处理 material/warehouse/location→名称，number→精度格式化，空值→`—` | ✅ |
| 合计只读 | 365-371 行 `lineSummary` 显示只读合计；730-744 行 `detailSumQty/detailSumAmount` 基于 `detailLines` 计算，与编辑弹窗 `sumQty/sumAmount`（713-727 行）口径一致 | ✅ |
| detailExtra 插槽参数 | 388 行 `<slot name="detailExtra" :row="detailRow" :header="detailHeader" :lines="detailLines" />`；注释 337-339 行明确参数；当前 T4 未使用 docCrud 的 detailExtra，但参数与文档一致，后续可安全使用 | ✅ |

### 3.3 既有行为未改变

| 检查点 | 行号级证据 | 结论 |
| --- | --- | --- |
| 列表/搜索/重置 | 544-568 行 `loadList/onSearch/onReset` 仍走 `/energy/{path}/list` 与 `buildParams`，无 detail 状态引用 | ✅ |
| 新建/编辑 | 584-629 行 `openCreate/openEdit` 仍使用 `header/lines/currentId/dialogVisible`；详情使用独立状态 | ✅ |
| 保存 | 779-808 行 `submit` 仍使用既有 `header/lines/currentId` 调用 create/update，未引用详情状态 | ✅ |
| 审核/弃审/下推/删除 | 813-900 行 `onAudit/onUnaudit/onDelete/onPush` 原样保留：audit/unaudit/delete/push 方法、`busy`、`loadList` 刷新逻辑未改 | ✅ |
| 分页 | 141-151 行 `el-pagination` 的 `loadList` 绑定未改（148-149 行） | ✅ |
| 操作列其它按钮 | 93-136 行编辑/审核/弃审/下推/删除/rowActions 条件与顺序未改；查看按钮仅插到首位 | ✅ |
| 无 `detail` 状态污染 | `grep 'detail'` 命中仅在 337-393 行模板、631-744 行详情脚本/合计、956-960 行样式；既有 CRUD 函数（544-629、779-900）无命中 | ✅ |
| 暴露接口兼容 | 933 行 `defineExpose({ loadList, reload: loadList, openDetail })`；原 `loadList/reload` 保留，新增 `openDetail` 为增量 | ✅ |

补充证据：与 `/tmp/gva-department-build.iZ1y9Q/src/plugin/energy/components/docCrud/index.vue`（2026-11-06 基线副本）执行 diff，docCrud 全部差异均为 T3 范围内新增（操作列查看按钮、详情弹窗、detail 状态/方法、`actionWidth` 计算、defineExpose、详情 CSS），没有触碰既有 submit/audit/unaudit/delete/push 函数体。

## 4. 跨文件核对（与 T4 页面 / 接口）

| 检查点 | 证据 | 结论 |
| --- | --- | --- |
| masterCrud detailExtra 与 T4 使用一致 | 组件 271 行 `:row="detailRow"`；T4 `device.vue:5`、`maintainPlan.vue:45`、`mfgPlan.vue:96`、`mfgWorkOrder.vue:54` 均 `#detailExtra="{ row }"` | ✅ |
| docCrud detailExtra 参数 | 组件 388 行 `:row/:header/:lines`；当前无 T4 页面使用，参数与组件注释 337-339 行一致，无冲突 | ✅ |
| 无新增写接口 | masterCrud 详情无请求；docCrud 详情仅 `GET /find`；两文件新增 import 仅 `useBtnAuth`，无新网络库/副作用 | ✅ |
| 无无关依赖 | `masterCrud` imports（281-288 行）：原有 vue/element-plus/vue-router/crud API/request/MasterExcel + `useBtnAuth`；`docCrud` imports（397-403 行）：原有 vue/vue-router/element-plus/request/options + `useBtnAuth` | ✅ |
| 回归运行时不变量 | T5 独立复跑 T3 运行时挂载：22/22 通过；含 `masterCrud[无 view] 不出现「查看」`、`masterCrud[config.view=false] 不出现「查看」`、`docCrud[无 view] 不出现「查看」`、`masterCrud 删除仍调用原接口`、`docCrud 审核仍调用原接口` 等 | ✅ |

## 5. Findings

无阻塞 findings；无需修改项。

非阻塞说明：`docCrud.openDetail` 在极端情况下（快速连续点击不同行且前一次 `/find` 请求晚于后一次返回）可能出现旧响应覆盖新详情显示；该场景只影响只读展示顺序，不涉及写操作或数据变更，不影响本次验收，后续如需可加请求序号防护。

## 6. 结论

**PASS**。T3 的 `masterCrud`/`docCrud` 查看详情实现满足 T1 与 T5 的验收要求，未发现需要返工的问题。建议 T6 直接纳入定稿，无需回退 T3。
