#!/usr/bin/env bash
set -euo pipefail

# Regression guard: Fanke CMS permanently eradicated Markdown authoring,
# storage, import, and export in P2. Forbid content_md, goldmark, and html2md
# in active source code (migrations, docs, changelog, and this script excluded).
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

PATTERN='content_md|goldmark|html2md'

if grep -rnE \
  --include='*.go' \
  --include='*.ts' \
  --include='*.vue' \
  --include='*.js' \
  --include='*.json' \
  --include='go.mod' \
  --include='go.sum' \
  --exclude-dir=node_modules \
  --exclude-dir=.nuxt \
  --exclude-dir=.output \
  --exclude-dir=dist \
  --exclude-dir=migrations \
  "$PATTERN" backend/ frontend-nuxt/ extensions/; then
  echo "ERROR: Forbidden Markdown reference detected (see matches above)." >&2
  exit 1
fi

echo "OK: no forbidden content_md / goldmark / html2md references found."
