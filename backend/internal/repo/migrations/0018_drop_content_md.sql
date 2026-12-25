-- P2: 永久移除 Markdown，正文以 content_html 为唯一真实来源。
-- 1) 重建全文搜索 GIN trigram 索引到 content_html；
-- 2) 删除遗留的 posts.content_md 列。
DROP INDEX IF EXISTS posts_content_trgm_idx;
ALTER TABLE posts DROP COLUMN IF EXISTS content_md;
CREATE INDEX IF NOT EXISTS posts_content_html_trgm_idx ON posts USING gin (content_html gin_trgm_ops);
