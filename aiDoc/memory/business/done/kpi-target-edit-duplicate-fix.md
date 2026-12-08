# KPI 目标编辑保存报「目标已存在」修复（通用主数据更新 ID 未回填）

## 基本信息

- 提出日期：2026-12-07
- 当前状态：`done`（修复 + 单测/接口/页面验证通过；2026-12-08 09:30 随全量部署上线 129.204.53.183:9005，11:45 再次重建复核）
- 需求类型：缺陷修复（能碳平台 / 系统配置 · 通用主数据更新接口）
- 优先级：高（KPI 目标/折算系数任何一条已有记录都无法编辑保存）
- 需求文件：`aiDoc/memory/business/done/kpi-target-edit-duplicate-fix.md`

## 用户原始意图摘要

> 线上环境 `KPI目标`菜单中，点击编辑某条 11 月的记录的表单，点击 `确定` 保存会出现错误提示 `2026年11月的用电量目标已存在`。

## 影响范围

- 后端：
  - `server/plugin/energy/api/crud.go`（通用主数据更新接口，回填路径 ID）
  - `server/plugin/energy/api/doc.go`（新增 `setHeaderID` 反射辅助，与既有 `headerID` 并列）
  - `server/plugin/energy/api/crud_test.go`（新增，回归测试）
- 前端：无改动（`makeCrudApi.update` 的既有契约：ID 走 query）
- 数据库：无结构/数据变更
- 插件 / 模块：`energy` 全部 `crudModule` 主数据页（本次实际受影响：KPI 目标、折算系数/排放因子）

## 涉及对象

- 页面：`KPI 目标`（`plugin/energy/view/config/kpiTarget.vue`）、`折算系数`（`plugin/energy/view/config/factor.vue`）
- 接口：`PUT /energy/kpiTarget/update?ID=`、`PUT /energy/factor/update?ID=`（同类唯一性校验的 `prepare`）
- 线上数据：`ent_kpi_target` 2026-11 用电量（id=3，2026-12-07 17:09 创建，单位为空）

## 根因

1. 前端 `web/src/plugin/energy/api/crud.js` 的 `makeCrudApi.update` 把 ID 从 body 摘出来放到 query：
   `update: ({ ID, ...data }) => service({ url, method: 'put', params: { ID }, data })`。
2. 后端通用更新处理器 `api/crud.go` 用 `c.ShouldBindJSON(&m)` 绑定请求体，请求体里没有 ID，
   于是 `m.ID == 0`；它当时只把 ID 放进 context（`c.Set("crudID", id)`），没有写回模型。
3. `service.PrepareKpiTarget`（以及 `GuardFactorUnique`）用 `WHERE ... AND id <> ?` 排除记录自身，
   传的是 `m.ID == 0`，等于不排除任何行——包括正在编辑的这条。于是编辑 KPI 目标必报
   `%d 年 %s 的%s目标已存在`（线上即 `2026 年 11 月 的用电量目标已存在`），与表单是否改值无关。
4. 同类隐患：`折算系数` 编辑任意一条也会报 `X 在 Y 已配置过排放因子`。
   其他用了 `service.RecordID(c, m.ID)` 的模块（用量/物料/班组/单位/工单等）不受影响。

## 修复

`server/plugin/energy/api/doc.go` 新增与 `headerID` 对称的写回辅助：

```go
// setHeaderID 把路径上的 ID 写回请求体结构。
// 前端更新接口约定 ID 走 query（?ID=），请求体里不带 ID；
// prepare 里的「排除记录自身」唯一性校验要读模型 ID，不写回就会读到 0，
// 把这条记录自己当成重复数据拒绝掉（编辑保存必报「已存在」）。
func setHeaderID[H any](h *H, id uint) {
	rv := reflect.Indirect(reflect.ValueOf(h))
	f := rv.FieldByName("ID")
	if !f.IsValid() || !f.CanSet() || !f.CanUint() {
		return
	}
	f.SetUint(uint64(id))
}
```

`server/plugin/energy/api/crud.go` 更新分支在 `runPrepare` 之前调用：

```go
setHeaderID(&m, id)
c.Set("crudID", id)
```

以路径上的 ID 为准（请求体里塞别人的 ID 也覆盖掉），从根上修掉「编辑已有记录被自己判重」这一类问题，
而不是逐个去改 `PrepareKpiTarget` / `GuardFactorUnique`。

## 验证

### 复现（修复前，本地 8888 真实接口）

```text
PUT /energy/kpiTarget/update?ID=2 body {"year":2026,"month":10,"targetType":"用电量","targetValue":1000000,"unit":"kWh"}
→ {"code":7,"msg":"2026 年 10 月 的用电量目标已存在"}   # 编辑自己也被判重

PUT /energy/factor/update?ID=1 body {"energyType":"电","coalFactor":0.1229,"effectiveDate":"1970-01-01"}
→ {"code":7,"msg":"电 在 1970-01-01 已配置过排放因子"}   # 同一类缺陷
```

### 回归测试（`server/plugin/energy/api/crud_test.go`，4 个用例）

- `TestKpiTargetEditSucceedsWithoutBodyID`：ID 只在 query 上，编辑 11 月记录 → 成功且新值落库；
- `TestKpiTargetEditRejectsRealDuplicate`：把 10 月记录改成 11 月的键 → 仍拒绝且不写库；
- `TestKpiTargetUpdateIgnoresBodyID`：请求体里塞另一条记录的 ID，也不能绕过查重（以 URL ID 为准）；
- `TestKpiTargetCreateRejectsDuplicate`：新建查重不受影响；
- `TestFactorEditSucceedsWithoutBodyID`：折算系数编辑自身放行。

移除 `setHeaderID` 调用后运行上述用例，报错与线上完全一致：
`2026 年 11 月 的用电量目标已存在` / `电 在 1970-01-01 已配置过排放因子`，（与线上提示同一条消息，仅空格排版差异），证明用例真实覆盖该缺陷。
恢复后 `go test ./plugin/energy/...` 全过、`go build ./...`、`go vet ./plugin/energy/...` 通过。

### 本地页面验证（Playwright，127.0.0.1:9005 + 8888，admin）

本地库造出与线上同形的记录（2026-11 用电量）：KPI 目标列表 → 该行【编辑】→ 直接【确定】
→ 顶部提示「更新成功」，`PUT /energy/kpiTarget/update?ID=3` 返回 `code:0`，列表刷新为新值，弹框关闭。
截图仅本地留存（按仓库约定截图不入库）；验证后本地测试数据已清理回原始 2 条记录。

## 部署记录

- 2026-12-08 09:30–09:36：随「维保费用口径修正」全量部署合并上线（energy-server f1b6942d25d6 / energy-web 6601fdeeb1d3），线上源码 `api/crud.go`、`api/doc.go` 与本记录 sha256 一致。
- 2026-12-08 11:45–11:48：待提交工作区全量复核后再次重建部署（energy-server 156a86289f5c / energy-web 2005b9cc9e4e，energy-mysql 未动）；线上页面实际编辑 KPI 目标 2026-11 记录并【确定】，提示「更新成功」，`PUT /api/energy/kpiTarget/update?ID=3` 返回 0。备份见 `backup/*-before-redeploy-20261208-1145.*`。

## 顺带发现（本次未改，建议排期）

`ent_kpi_target` 及 `ent_factor` 等表是「唯一索引 + GORM 软删除」组合：唯一键不含 `deleted_at`，
记录被删除（`deleted_at` 置位）后仍占着唯一键。实测：删除 2026-12 用电量目标后再新建同键记录，
业务查重（按未删除行统计）通过、数据库唯一索引报冲突，页面只显示笼统的「创建失败」。
如需修复，需要定删除策略（该表改硬删除 / 唯一键加生成列），属产品口径，本次未动。

## 后续待办

- 线上复核已完成（2026-12-08 11:45–11:48，见「部署记录」）；生产 `DEPLOYMENT.md` 已记录镜像 tag 与时间。
- 上述「软删除 + 唯一索引」问题按产品口径单独排期（KPI 目标、折算系数、以及其它带唯一索引的主数据表同此风险）。
