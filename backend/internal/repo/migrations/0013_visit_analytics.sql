-- 访问统计事件表（供 visit-analytics 插件使用，不存明文 IP，visitor_hash 为单向哈希）
CREATE TABLE IF NOT EXISTS visit_events (
  id            BIGSERIAL PRIMARY KEY,
  post_id       BIGINT NOT NULL DEFAULT 0,
  slug          TEXT NOT NULL DEFAULT '',
  path          TEXT NOT NULL,
  title         TEXT NOT NULL DEFAULT '',
  visitor_hash  TEXT NOT NULL,
  referrer_host TEXT NOT NULL DEFAULT '',
  device_type   TEXT NOT NULL DEFAULT 'desktop',
  created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_visit_events_created_at
  ON visit_events (created_at);

CREATE INDEX IF NOT EXISTS idx_visit_events_post_created
  ON visit_events (post_id, created_at);

CREATE INDEX IF NOT EXISTS idx_visit_events_visitor_path_created
  ON visit_events (visitor_hash, path, created_at);
