# 新增设备不选部门/区域报 deptId 反序列化错误修复

## 基本信息

- 提出日期：2026-12-04
- 当前状态：`done`（已部署线上 129.204.53.183:9005 并验证）
- 需求类型：缺陷修复（设备台账 / 通用主数据表单）
- 优先级：高（新增设备主流程被阻塞）
- 需求文件：`aiDoc/memory/business/done/device-create-deptid-unmarshal-fix.md`

## 用户原始意图摘要

排查线上是否存在 `cannot unmarshal string into Go struct field Device.deptId of type uint` 报错，如存在则修复。

## 影响范围

- 前端：`web/src/plugin/energy/components/masterCrud/index.vue`（提交前数值 ID 归一）
- 后端：**无改动**（未改模型/接口）
- 文档：本记录、`demand-index.md`、`energy-carbon-platform.md`、生产 `DEPLOYMENT.md`
- 插件 / 模块：`energy`（设备台账及所有使用 `masterCrud` 的主数据页）

## 涉及对象

- 页面：设备台账（`plugin/energy/view/master/device.vue`），以及其他使用 `masterCrud` 的主数据页
- 接口：`POST /energy/device/create`（复现与验证）
- 配置：无

## 根因

`masterCrud` 的 `emptyForm()` 把 `type: 'dept' / 'area' / 'device'` 字段的初始值设为空字符串 `''`；用户新增设备时不选「所属部门 / 所属区域」，提交的 JSON 里就是 `deptId: ""` / `areaId: ""`。后端 `model.Device.DeptID / AreaID` 是 Go `uint`，JSON 反序列化空字符串会直接失败，返回：

```
json: cannot unmarshal string into Go struct field Device.deptId of type uint
```

线上复现（2026-12-04 10:36）：`POST /api/energy/device/create` 带 `"deptId":""` 返回 `code:7` 与上述报错；去掉 `deptId` 字段则进入业务校验（返回「设备编号和设备名称不能为空」），证明是绑定层问题。该问题同样影响所有把部门/区域/设备/远程源 ID 留空提交的 `masterCrud` 表单。

## 修复

`web/src/plugin/energy/components/masterCrud/index.vue`：

- 新增 `isNumericIdField(f)`：命中 `dept` / `area` / `device`，以及没有 `valueProp` 的 `remote` 字段（这些值都是后端 uint ID；`valueProp: 'code'` 的单位等字符串编码不在此列）。
- 新增 `normalizePayload(payload)`：提交前把上述字段的 `'' / null / undefined` 统一归一为 `0`（后端按「未选择」处理）。
- `submit()` 改为 `const payload = normalizePayload({ ...form })`；编辑保存同样生效。

选择前端修而不是改后端 `uint` 模型：改动面最小、不改变接口契约，且这些字段本来就是数值 ID。

## 验证

- 本地隔离库（`gva_verify`，源库整库克隆）+ 8891 后端 + 9017 静态服务 + Playwright：新增设备只填编号/名称、不选部门/区域，保存成功（`code:0`，id=2094），列表可查到，部门/区域显示「—」，页面无 JS 报错。
- 线上（129.204.53.183:9005）：设备台账新增弹窗不选部门/区域保存成功（测试设备 id=7849，已通过接口删除，`deleted_at` 已置位，设备列表 total 回到 1000）；空表单提交不再出现 `cannot unmarshal` 报错；设备台账/维保记录页面正常，无 JS 报错。
- `npx eslint`、`npm run build` 通过。

## 部署记录

- 时间：2026-12-04 10:47–10:51；只重建 `energy-web`（新镜像 `3c87ab1b1d4e`），`energy-server` / `energy-mysql` 未动。
- 旧镜像 tag：`energy-web:before-deptfix-20261204-1047`（`d6427f6daac7`）；源码备份：`backup/masterCrud-index.vue-before-deptfix-20261204-1047`。
- 详见生产 `DEPLOYMENT.md` 同日条目。

## 后续待办

- `docCrud`（单据类页面）如出现同类「空字符串提交给 uint 字段」问题，可按同一思路在提交前归一（当前排查未发现同类线上报错）。
