# 前后端边界说明

## 归属边界

- 后端负责路由、参数校验、业务逻辑和响应结构
- 前端负责页面流程、交互体验、本地状态和展示层
- 共同行为通过明确的 API 契约协作，不通过隐式约定耦合

## 契约规则

- 保持统一响应结构：`{ code, data, msg }`
- 保持统一分页结构：`{ page, pageSize, total, list }`
- 字段名不要随意漂移
- 前后端字段类型必须保持一致
- 后端必须提供完整而准确的 Swagger 接口说明
- 前端接口调用应以实际 Swagger 与后端实现为准

## 变更规则

- 涉及破坏性接口调整时，要先写清楚变更范围
- Swagger 或其他接口说明必须与真实实现一致
- 前端接口封装应继续放在 `web/src/api/` 或 `web/src/plugin/<name>/api/`
- 可复用逻辑优先复用 `web/src/utils/` 现有能力

## 工艺路线工序步骤

- `GET /energy/route/steps?routeId=…` 返回 `data.list` 和 `data.deviceClassOptions`。后者来自字典管理中的 `route_device_class`（工序设备类型），仅返回启用项，选项格式为 `{ label, value }`。
- `POST /energy/route/saveSteps` 以 `{ routeId, steps }` 整批替换工序步骤。`stdHours`、`temperature`、`pressure` 按原文保存，支持单值、区间、单位和文字，每项最多 120 字符；读取时返回字符串，写入时兼容旧版 JSON 数字。未明确写单位时沿用原口径：h、℃、MPa，不自动换算。
- `deviceClass` 保存已有字典值，使用中的旧值在字典停用或移除后仍可回显和保留。新增可选项在字典管理的「工序设备类型」下配置，不使用设备台账的 `device_type` 字典。

## 设备状态列表

- `GET /energy/device/list` 使用统一分页参数 `page` / `pageSize`；筛选参数：`keyword`（设备编号/名称）、`deviceType`（设备类型）、`location`（安装位置，模糊匹配）、`status`（设备状态）。
- `GET /energy/devStatusLog/list` 使用同一分页结构，支持 `deviceId`、`toStatus`、`startDate` / `endDate` 筛选。
- 「设备状态」页两个页签均使用分页：设备状态默认 10 条/页；状态流水的设备下拉固定使用 `GET /energy/device/all` 的全量选项，不能复用分页后的列表数据，否则非当前页的设备无法选择、流水中的设备名无法回显。
- `GET /energy/device/export` 同样接受 `location` 模糊筛选参数。

## 物料主数据与设备台账 Excel

- `GET /energy/{material|device}/importTemplate` 下载空白 `.xlsx`；`GET /energy/{material|device}/export` 导出符合当前列表筛选的所有行，不受分页限制。两者列名与列表业务列一致。
- `POST /energy/{material|device}/import` 使用 `multipart/form-data` 的 `file` 字段上传 `.xlsx`，限 5 MB、5000 行。读取首个工作表，第 1 行是表头；仅新增，不覆盖已有数据。
- 导入结果的 `data` 为 `{ total, imported, issues: [{ row, code, message }] }`。行校验失败时 `code` 非 0，`imported` 为 0；文件格式错误通过 `msg` 返回。
- 导入和导出接口沿用 Casbin 授权。设备导入、导出同时受部门数据范围限制。普通角色需分配新增接口权限。

## 配方明细

- `GET /energy/material/rawOptions` 支持 `category=原料`（单类别，兼容旧调用）和 `categories=原料,辅料,半成品`（逗号分隔多类别）；不传类别时返回全部启用物料。配方「选择物料」弹框使用 `categories` 一次取回原料/辅料/半成品。
- `GET /energy/bom/lines?bomId=…` 返回 `data.list`，每行在 `BomLine` 字段外附带 `code`、`name`、`category`、`spec`，前端据此显示类别、避免再查物料表。
- `POST /energy/bom/saveLines` 以 `{ bomId, lines }` 整批替换配方明细；`lines` 为空表示清空明细。每行必须有 `materialId` 且 `qty > 0`，物料必须存在、不能是产出物料、不能重复，类别必须是原料/辅料/半成品（成品和副产品是产出物，拒绝投料）；`unit` 为空时按物料基本单位兜底，`seq` 为空时按行序补 1..n。
- 配方物料候选池的类别口径与后端 `model.BomInputCategories()` 一致；前端常量在 `web/src/plugin/energy/constants.js` 的 `BOM_INPUT_CATEGORIES`。

## 完成前检查

跨前后端改动结束前，至少确认以下几点：

1. 后端响应结构仍然满足前端预期
2. 前端仍在使用正确的字段名和数据类型
3. 若契约发生了长期变化，对应说明已经补到 `aiDoc/`
