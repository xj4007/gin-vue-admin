-- 维保记录「费用」历史占位值迁移（2026-12-07）
--
-- 背景：2026-11-24 导入维保记录时，源表（润滑应做清单/年度预检计划）没有完成信息，
--       脚本统一把 cost 写成 0.00 作为占位。业务语义上这些记录「没有填费用」，
--       应为 NULL，列表才显示「-」。
--
-- 口径：只把 cost = 0.00 的历史行改为 NULL；非 0 金额一律不动。
--       迁移后用户新填的 0 元仍是 0（前端提交 0 → 存 0 → 列表显示 0）。
--
-- 执行前请先备份：mysqldump gva dev_maintain_record > backup/xxx.sql

UPDATE dev_maintain_record SET cost = NULL WHERE deleted_at IS NULL AND cost = 0.00;

-- 核对：应看到 NULL = 83（导入批次）、无残留 0.00
SELECT IFNULL(CAST(cost AS CHAR),'NULL') AS cost, COUNT(*) AS n
FROM dev_maintain_record WHERE deleted_at IS NULL GROUP BY cost ORDER BY cost IS NULL, cost;
