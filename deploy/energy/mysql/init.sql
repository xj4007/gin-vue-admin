-- 能碳管理平台初始化脚本
--
-- MYSQL_DATABASE 环境变量已经会建库，这里只是把字符集显式钉死，
-- 避免某些 MySQL 镜像默认字符集导致中文乱码。

CREATE DATABASE IF NOT EXISTS `gva`
  DEFAULT CHARACTER SET utf8mb4
  DEFAULT COLLATE utf8mb4_unicode_ci;

-- 表结构由 GVA 在「系统初始化」时自动迁移，这里不建表。
-- 能碳平台的 15 张业务表由插件在数据库就绪后 AutoMigrate 创建。
