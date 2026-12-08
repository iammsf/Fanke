-- 访问事件表增加单次访问标识、有效停留秒数与最大阅读进度占比
ALTER TABLE visit_events
  ADD COLUMN IF NOT EXISTS visit_id TEXT NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS duration_sec INT NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS scroll_pct SMALLINT NOT NULL DEFAULT 0;

CREATE INDEX IF NOT EXISTS idx_visit_events_visitor_visit
  ON visit_events (visitor_hash, visit_id)
  WHERE visit_id <> '';
