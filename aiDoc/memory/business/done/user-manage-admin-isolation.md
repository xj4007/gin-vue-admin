# 超管账号 admin 在用户管理中的可见性与操作隔离

## 基本信息

- 提出日期：2026-12-03
- 当前状态：`done`（2026-12-03 本地测试 + 线上 129.204.53.183 页面/接口验证通过）
- 需求类型：安全加固（用户管理可见性 + 越权操作拦截）
- 优先级：高（其他管理员误改/删除超管账号会造成账号与角色数据错乱）
- 需求文件：`aiDoc/memory/business/done/user-manage-admin-isolation.md`

## 用户原始意图摘要

超管账号 `admin` 只允许 `admin` 本人在「用户管理」页看到；其他管理员（如 `admin_test`）不能看到该账号，更不能修改，否则数据会乱。

## 影响范围

- 后端：
  - `server/model/system/sys_user.go`：新增超管账号常量 `SuperAdminUsername = "admin"`
  - `server/service/system/sys_user.go`：新增 `IsSuperAdminUser`、`CheckUserManageable`、`ErrSuperAdminProtected`；`GetUserInfoList` 按操作者过滤超管账号；编辑资料、改角色、删除、重置密码在 service 层统一校验
  - `server/api/v1/system/sys_user.go`：从 JWT 取操作者 ID 传入 service；超管保护错误返回明确提示
  - 新增测试：`server/service/system/sys_user_test.go`、`server/api/v1/system/sys_user_test.go`
- 前端：无代码改动。用户管理页仍走 `/user/getUserList`，后端过滤后 `admin_test` 的列表与搜索结果都不再出现 `admin`
- 数据库：无表结构、无数据迁移
- 文档：本业务记忆 + `demand-index.md`

## 涉及对象

- 模块：系统管理 → 用户管理
- 接口：
  - `POST /user/getUserList`（列表/搜索过滤超管账号）
  - `PUT /user/setUserInfo`（编辑资料、启用/冻结、角色变更）
  - `POST /user/setUserAuthorities`（角色变更）
  - `DELETE /user/deleteUser`（删除）
  - `POST /user/resetPassword`（重置密码）
- 页面：`web/src/view/superAdmin/user/user.vue`（无需改代码）
- 配置：无

## 已确认约束

- 判定依据是**账号本身**（`sys_users.username = 'admin'`），不是角色 888。本地库中 `perm_probe` 也持有角色 888，但仍不能查看或操作 `admin` 账号。
- `admin` 本人（按 JWT 用户 ID 与目标用户 ID 相同）仍可查看、编辑、重置自己的信息；操作其他用户不受影响。
- 过滤在 `GetUserInfoList` 的查询层完成，`total` 与分页结果一致；按用户名 `admin` 搜索也不会泄漏。
- 保护在 service 层兜底，绕过前端直接调接口同样会被拒绝，返回「超级管理员账号仅允许本人操作」。
- 复用 `getUserList` 的其他页面（API Token 选择用户、部门成员选择、角色用户选择）对非超管也不再出现 `admin`，属预期收敛。
- 不修改 `admin` 账号的密码、手机号、邮箱等任何现有数据。

## 当前进展

- 2026-12-03：后端实现完成。
  - `GetUserInfoList` 对非超管追加 `username <> 'admin'`。
  - `SetUserInfo` / `SetUserAuthorities` / `DeleteUser` / `ResetPassword` 统一调用 `CheckUserManageable`，目标为超管且操作者不是本人时返回 `ErrSuperAdminProtected`。
  - API 层把 JWT 操作者 ID 传入 service，并将保护错误透出为明确提示。
- 本地验证：
  - `go test ./service/system/ ./api/v1/system/ -count=1` 通过（含新增 10 个用例：列表隐藏、搜索不泄漏、角色 888 的非 admin 账号同样不可见/不可改、保护判定、四类修改拦截、超管本人可操作、普通用户仍可被管理）。
  - 本地 MySQL（`gva` 库）只读冒烟：`admin`（id=1）列表 total=4 且包含自己；`admin_test`（id=3）列表 total=3 且不含 admin。
  - `go build ./...`（server）通过。
- 2026-12-03 线上部署后验证（129.204.53.183:9005，页面 + 接口）：
  - `admin_test`（id=3）用户管理页 6 行（ID 11/10/9/8/7/3），无 admin；接口 `getUserList` total=6 且不含 admin；按用户名搜索 `admin` 只命中 `admin_test`。
  - `admin`（id=1）用户管理页 7 行，包含 ID=1 的 `admin`；接口 `getUserList` total=7 且包含 admin。
  - 安全探针：`admin_test` 对 admin 调 `setUserInfo` 返回 `code=7 / 超级管理员账号仅允许本人操作`；`deleteUser` 与 `resetPassword` 传不存在 ID 均返回 `code=7`（证明线上已是新 service 保护逻辑）；`setUserAuthorities` 返回明确失败。
  - 探针后复核：admin 账号仍存在且唯一，`nick_name=管理员`、`enable=1`、`authority_id=888`、角色绑定 1 条，`updated_at` 仍为 2026-11-18 17:23:11，未被修改。
  - 页面级 Playwright 验收截图：`admin_test` 与 `admin` 的用户管理表格行数分别为 6/7，与接口一致。
  - 附带发现（未改动线上配置/密码，已单独报告）：线上 JWT `signing-key` 仍为模板默认 `qmPlus`（可伪造任意用户 token）；`admin` / `admin_test` 仍为默认密码 `Admin@123456`；MySQL 13306 对公网开放且存在 `root@'%'`。验证报告与截图见 `business/甲方的数据/analysis/user_admin_isolation_20261203/`。

## 后续待办

- 无（前端未改代码，无需重新构建；线上 MySQL 无表结构/数据迁移）。

