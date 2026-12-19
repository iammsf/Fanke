-- 访问事件表增加可选的访客 IP 与 IP 归属地字段（默认空字符串，受插件开关控制）
ALTER TABLE visit_events
  ADD COLUMN IF NOT EXISTS client_ip TEXT NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS ip_region TEXT NOT NULL DEFAULT '';
