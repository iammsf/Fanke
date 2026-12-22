-- 2-level threaded comments (楼中楼): keep parent_id pointing to root comment,
-- add nullable reply_to_id & reply_to_author to preserve @target inside a thread.
ALTER TABLE comments
  ADD COLUMN IF NOT EXISTS reply_to_id BIGINT REFERENCES comments(id) ON DELETE SET NULL,
  ADD COLUMN IF NOT EXISTS reply_to_author TEXT;

CREATE INDEX IF NOT EXISTS comments_parent_idx ON comments (parent_id) WHERE parent_id IS NOT NULL;
