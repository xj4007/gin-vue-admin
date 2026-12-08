# 领料单/投料单编辑弹框字段修复

## 基本信息

- 提出日期：2026-12-03
- 当前状态：`done`（本地 9005 验证通过；2026-12-04 线上 129.204.53.183:9005 复核已生效）
- 需求类型：生产单据编辑弹框字段修复
- 优先级：普通
- 需求文件：`aiDoc/memory/business/done/requisition-feeding-edit-dialog-fix.md`

## 用户原始意图摘要

「生产管理 → 领料单 / 投料单」对某条记录点【编辑】后，弹框明细表有两个问题：

1. 「类别」「规格」两列没有显示数据（未从物料主数据带出）。
2. 需要隐藏 4 个字段：领料单为「来源仓库 / 仓位 / 剩余库存 / 原料批号」，
   投料单为「仓库 / 仓位 / 库存 / 原料批号」。

## 影响范围

- 前端通用单据组件：`web/src/plugin/energy/components/docCrud/index.vue`
- 前端页面配置：`web/src/plugin/energy/view/chem/requisition.vue`、`web/src/plugin/energy/view/chem/feeding.vue`
- 后端通用单据接口：`server/plugin/energy/api/doc.go`（验证过程中发现并修复的编辑保存缺陷）
- 页面：`生产管理 → 领料单`、`生产管理 → 投料单`
- 接口：`/energy/mfgRequisition/*`、`/energy/mfgFeeding/*`（契约不变）
- 数据库：未改表结构、未迁移数据

## 原因分析

- `mfg_requisition_line` / `mfg_feeding_line` 没有 `category`、`spec` 列（类别和规格属于物料主数据
  `mdm_material`，不是单据数据），`/find` 返回的明细里自然没有这两个字段；前端编辑回显时按
  `lineFields` 逐字段取值，取不到就显示「—」。
- 4 个待隐藏字段里，仓库/仓位/原料批号是明细表真实列，编辑时必须继续提交回后端；
  如果直接从 `lineFields` 删除配置，编辑保存会把它们重置为 0/空，后端校验会报
  「请选择仓库和仓位」。因此需要「只隐藏、不丢值」。
- 验证编辑保存时发现通用更新接口的既有缺陷：`docModule` 的 update 分支用
  `req.Header` 调 `saveLines`，而前端不传表头 ID，导致任何单据编辑保存都返回
  「表头ID为空，无法写入明细」。

## 实现约定

- `docCrud` 新增 `editHidden: true` 字段标记：
  - 只在【编辑】弹框的明细表里过滤该列（`currentId` 非 0 时生效）；
  - 【新增】弹框仍显示，保证首次开单能选来源仓库/仓位和原料批号；
  - 【查看】只读详情也保留，便于追溯；值仍参与回显与保存。
- `docCrud` 新增 `fillFromMaterial`：按 `materialId` 从已加载的物料选项补
  `unit` / `category` / `spec`，编辑回显、查看详情、手工选料三处共用；
  只补配置里存在的字段，已手工改过的类别/规格不覆盖回显值。
- 领料单/投料单把「类别」「规格」继续保留为只读文本列，数据取物料主数据。
- 领料单隐藏 `warehouseId` / `locationId` / `stockQty` / `batchNo`；投料单同样隐藏
  `warehouseId` / `locationId` / `stockQty` / `batchNo`（`editHidden: true`）。
- 后端 update 分支改用已加载的 `cur`（真实表头 ID）写明细，修复通用编辑保存。

## 当前进展

- 2026-12-03：完成前端配置与通用组件改造；`npm run build`、ESLint 通过。
- 2026-12-03：修复 `doc.go` 更新明细使用空表头 ID 的问题，`go build` 与
  `go test ./plugin/energy/...`（api / initialize / service）全过；本地重启
  `energy-local-backend` 生效。
- 2026-12-03：本地 9005 用 Playwright + 临时单据验证：
  - 编辑领料单/投料单：表头只保留 原料/类别/规格/理论用量/数量/单位/操作，
    类别显示「原料」、规格显示「兴瑞高沸物」「隆桥采购兴瑞」；
  - 新增弹框仍显示 4 个字段；查看弹框仍显示全部字段；
  - 修改数量后保存返回「更新成功」，重新查看仓库=原料仓、仓位=高沸物罐I、
    原料批号仍保留，证明隐藏字段未丢失；
  - 临时单据（LL20261203001 / TL20261203001）验证后已删除，本地库恢复原状。
  - 截图：`docs/screenshots/requisition-edit-20261203.png`、`docs/screenshots/feeding-edit-20261203.png`。
- 2026-12-04 15:27–15:31：线上 129.204.53.183:9005 复核。当天 15:22–15:24 已由全量部署重建
  `energy-web` / `energy-server`（线上源码 `server/plugin/energy/api/doc.go` 与
  `web/src/plugin/energy/...` 均已是修复版，页面资源 Last-Modified 2026-12-04 15:22，
  server 镜像构建 15:24），**无需重复部署**。用 Playwright 登录线上打开「生产管理 → 领料单」，
  搜索待审核单据 LL20260902001 点【编辑】：
  - 明细列只剩 原料/类别/规格/理论用量/领料数量/单位/操作；「类别」「规格」正常显示
    （原料 / 东岳分离单体I 等），「来源仓库/仓位/剩余库存/原料批号」4 列均已隐藏；
  - 线上「新增领料单」仍显示这 4 列（证明确实只隐藏编辑态）；
  - 线上投料单当前 117 条全部已审核、无待审核单据，编辑按钮不可见；其页面 chunk
    `feeding.1c8NPnBa.js` 已含 4 处 `editHidden:!0`，与领料单共用同一 `docCrud` 组件逻辑。
  - 线上截图：`docs/screenshots/requisition-edit-prod-20261204.png`。
  - 提示：若浏览器在 15:24 部署前已打开页面，需刷新（Ctrl+F5）后才会加载新的 hash 资源。
- 2026-12-07 19:55–20:00：再次复核线上两个菜单的编辑弹框。线上当前无待审核单据
  （领料单 29 条、投料单 117 条全部已审核），编辑按钮本不可见；为不写生产数据，用
  Playwright 仅在浏览器内把列表响应的第一条状态改为「待审核」（未写库），使【编辑】
  按钮出现后打开真实 `/find` 数据，核对两个菜单：
  - 领料单（LL20261106002）编辑列：原料/类别/规格/理论用量/领料数量/单位/操作，
    「来源仓库/仓位/剩余库存/原料批号」4 列已隐藏，类别/规格正常显示；
  - 投料单（TL20261114001）编辑列：原料/类别/规格/理论用量/实际投料/单位/操作，
    「仓库/仓位/库存/原料批号」4 列已隐藏，类别/规格正常显示；
  - 两个菜单的新增弹框均仍显示对应 4 列（只隐藏编辑态）；
  - 线上当前镜像：energy-web 构建于 2026-12-04 15:59、energy-server 构建于 16:01，
    页面 chunk `requisition.DgFMCATp.js` / `feeding.a2tVM3p8.js` 各含 4 处
    `editHidden:!0`，源码 `doc.go` 仍是修复版。
  - 截图：`docs/screenshots/requisition-edit-prod-20261207.png`、
    `docs/screenshots/feeding-edit-prod-20261207.png`。

## 后续待办

- 线上当前没有待审核单据，本次用「仅前端 mock 列表状态」方式显示编辑按钮；如需用真实待审核
  单据走一遍保存，可等业务产生单据或临时建单后删除。
- 上线时需重建 `energy-server`（后端 doc.go 修复）与 `energy-web`（前端改动）；本次线上
  已是修复版，无需再次部署。
