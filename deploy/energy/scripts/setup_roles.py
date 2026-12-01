#!/usr/bin/env python3
"""权限收敛：admin_test(1000) 失去角色/菜单管理，业务角色由超管预建。

变更内容：
  1. 角色树重构  888 为根，1000 / 9528 挂到其下
  2. 新建 1001~1005 业务角色（父角色 1000）
  3. 收回 1000 的「角色管理」「菜单管理」菜单 + 对应的写接口
  4. 保留 /authority/getAuthorityList（用户管理页要用它拉角色下拉）

用法：
    MYSQL_CONTAINER=energy-mysql MYSQL_PASS=xxx python3 setup_roles.py

回滚：用执行前的 mysqldump 备份恢复（sys_authorities / sys_authority_menus /
      sys_user_authority / casbin_rule 四张表），再把 use-strict-auth 改回 false。
注意：脚本非幂等，重复执行会因主键冲突失败，恢复备份后再跑。
"""
import os
import subprocess

# 连哪个库：按部署环境改这两个环境变量即可
CONTAINER = os.environ.get("MYSQL_CONTAINER", "energy-local-mysql")
DB_USER = os.environ.get("MYSQL_USER", "root")
DB_PASS = os.environ.get("MYSQL_PASS", "Energy@2026")
DB_NAME = os.environ.get("MYSQL_DB", "gva")

MYSQL = ["docker", "exec", "-i", CONTAINER,
         "mysql", f"-u{DB_USER}", f"-p{DB_PASS}", DB_NAME]

def query(sql):
    p = subprocess.run(MYSQL + ["-N", "-B", "-e", sql],
                       capture_output=True, text=True)
    if p.returncode != 0:
        raise SystemExit("查询失败: " + p.stderr)
    return [l.split("\t") for l in p.stdout.strip().split("\n") if l]

def esc(v):
    return "'" + str(v).replace("\\", "\\\\").replace("'", "''") + "'"

# ---------- 1. 取 1000 现有的能源接口，按模块索引 ----------
energy = {}
for path, method in query(
        "SELECT v1, v2 FROM casbin_rule WHERE ptype='p' AND v0='1000' "
        "AND v1 LIKE '/energy/%';"):
    mod = path.split("/")[2]
    energy.setdefault(mod, []).append((path, method))

# 所有业务角色都要的基础接口
COMMON = [
    ("/user/getUserInfo", "GET"),
    ("/user/setSelfInfo", "PUT"),
    ("/user/setSelfSetting", "PUT"),
    ("/user/changePassword", "POST"),
    ("/menu/getMenu", "POST"),
    ("/jwt/jsonInBlacklist", "POST"),
    ("/energy/dashboard/kpi", "GET"),
    ("/energy/alarmRecord/pendingCount", "GET"),
]

# ---------- 2. 角色定义 ----------
ROLES = {
    1001: ("生产主管", [1, 70, 71, 72, 73, 74, 4],
           ["mfgProduct", "mfgPlan", "mfgWorkOrder", "mfgReport"], None),
    1002: ("设备工程师", [1, 75, 76, 77, 78, 79, 80, 81, 4],
           ["dev", "device", "devRepair", "devPredict", "devPredictRule",
            "devMaintainPlan", "devMaintainRecord", "devStatusLog"], None),
    1003: ("质量工程师", [1, 82, 83, 84, 85, 4],
           ["qa", "qaItem", "qaInspection", "qaInspectionDetail"], None),
    1004: ("能源分析员", [1, 46, 60, 61, 47, 62, 63, 48, 64, 49, 50, 86, 51, 4],
           ["usage", "pvDaily", "analysis", "report", "alarmRecord", "area",
            "enterprise", "device", "dashboard", "meter", "pvDevice"],
           {("/energy/alarmRecord/handle", "PUT")}),  # 只能看报警，不能处理
    1005: ("只读查看", [1, 47, 62, 63, 49, 86, 51, 4],
           ["analysis", "report"], "GET_ONLY"),
}

sql = ["START TRANSACTION;"]

# ---------- 3. 角色树重构：1000 / 9528 挂到 888 下 ----------
sql.append("UPDATE sys_authorities SET parent_id=888 WHERE authority_id IN (1000,9528);")

# ---------- 4. 收回 1000 的菜单 ----------
sql.append("DELETE FROM sys_authority_menus "
           "WHERE sys_authority_authority_id=1000 AND sys_base_menu_id IN (10,11);")

# ---------- 5. 收回 1000 的写接口（保留 getAuthorityList） ----------
REVOKE_PATHS = [
    "/authority/createAuthority", "/authority/deleteAuthority",
    "/authority/copyAuthority", "/authority/setDataAuthority",
    "/authority/setRoleUsers", "/authority/updateAuthority",
    "/authorityBtn/canRemoveAuthorityBtn", "/authorityBtn/getAuthorityBtn",
    "/authorityBtn/setAuthorityBtn",
    "/casbin/getPolicyPathByAuthorityId", "/casbin/updateCasbin",
    "/menu/addBaseMenu", "/menu/addMenuAuthority", "/menu/deleteBaseMenu",
    "/menu/getBaseMenuById", "/menu/getBaseMenuTree",
    "/menu/getMenuAuthority", "/menu/getMenuList", "/menu/getMenuRoles",
    "/menu/setMenuRoles",
    "/menu/updateBaseMenu",
]
sql.append("DELETE FROM casbin_rule WHERE ptype='p' AND v0='1000' AND v1 IN ("
           + ",".join(esc(p) for p in REVOKE_PATHS) + ");")

# ---------- 6. 新建业务角色 ----------
for aid, (name, menus, mods, excl) in ROLES.items():
    sql.append(
        "INSERT INTO sys_authorities "
        "(authority_id, created_at, updated_at, authority_name, parent_id, default_router) "
        f"VALUES ({aid}, NOW(3), NOW(3), {esc(name)}, 1000, 'dashboard');")
    for mid in menus:
        sql.append("INSERT INTO sys_authority_menus "
                   f"(sys_base_menu_id, sys_authority_authority_id) VALUES ({mid},{aid});")

    # 接口集合 = 模块接口 + 公共接口
    apis = set(COMMON)
    for m in mods:
        apis.update(energy.get(m, []))
    if excl == "GET_ONLY":
        apis = {a for a in apis if a[1] == "GET"}
    elif excl:
        apis -= excl

    for path, method in sorted(apis):
        sql.append("INSERT INTO casbin_rule (ptype,v0,v1,v2) "
                   f"VALUES ('p',{esc(aid)},{esc(path)},{esc(method)});")

sql.append("COMMIT;")

out = "\n".join(sql)
print(f"-- 共 {len(sql)} 条语句")
for aid, (name, menus, mods, _) in ROLES.items():
    print(f"--   {aid} {name}: {len(menus)} 菜单 / 模块 {','.join(mods)}")

p = subprocess.run(MYSQL, input=out, capture_output=True, text=True)
if p.returncode != 0:
    raise SystemExit("执行失败: " + p.stderr)
print("✅ 已提交")

# ---------- 7. 复核 ----------
print("\n=== 复核 ===")
for aid, label in [(1000, "admin_test"), (1001, "生产主管"), (1002, "设备工程师"),
                   (1003, "质量工程师"), (1004, "能源分析员"), (1005, "只读查看")]:
    n_menu = query(f"SELECT COUNT(*) FROM sys_authority_menus "
                   f"WHERE sys_authority_authority_id={aid};")[0][0]
    n_api = query(f"SELECT COUNT(*) FROM casbin_rule WHERE ptype='p' "
                  f"AND v0='{aid}';")[0][0]
    has_menu_adm = query(
        f"SELECT COUNT(*) FROM sys_authority_menus WHERE sys_authority_authority_id={aid} "
        f"AND sys_base_menu_id IN (10,11);")[0][0]
    print(f"  {aid} {label:<12} 菜单={n_menu:>3}  接口={n_api:>3}  "
          f"角色/菜单管理={'有 ⚠' if has_menu_adm != '0' else '无 ✓'}")

print("\n=== 角色树 ===")
for aid, name, pid in query(
        "SELECT authority_id, authority_name, parent_id "
        "FROM sys_authorities ORDER BY parent_id, authority_id;"):
    print(f"  {aid:>5} {name:<14} parent={pid}")
