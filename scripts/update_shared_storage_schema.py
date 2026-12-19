#!/usr/bin/env python3
"""Generate the cross-platform SQLite contract from StorageManager.migrate()."""
from pathlib import Path
import re
import sys

root = Path(__file__).resolve().parents[1]
source = (root / "Dayflow/Dayflow/Core/Recording/StorageManager.swift").read_text()
blocks = re.findall(r'sql:\s*"""(.*?)"""', source, re.S)
if len(blocks) < 6:
    raise SystemExit("StorageManager.migrate SQL blocks not found")
body = "\n".join(blocks[:6]).strip() + "\n"
old = """video_summary_url TEXT,    -- Link to video summary on filesystem
                  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP"""
new = old + ",\n                  is_deleted INTEGER NOT NULL DEFAULT 0"
if old not in body:
    raise SystemExit("timeline_cards baseline schema changed, update generator")
body = body.replace(old, new, 1)
body += """
CREATE INDEX IF NOT EXISTS idx_timeline_cards_active_start_ts
ON timeline_cards(start_ts) WHERE is_deleted = 0;
CREATE INDEX IF NOT EXISTS idx_timeline_cards_active_batch
ON timeline_cards(batch_id) WHERE is_deleted = 0;
"""
header = """-- Generated from Dayflow/Dayflow/Core/Recording/StorageManager.swift migrate().
-- Shared SQLite contract for Dayflow macOS 2.6.0 and Windows builds in this fork.
-- Regenerate with: python3 scripts/update_shared_storage_schema.py
"""
expected = header + body
paths = [root / "shared/storage/schema.sql", root / "windows/schema.sql"]
if "--check" in sys.argv:
    failures = [str(path.relative_to(root)) for path in paths if not path.exists() or path.read_text() != expected]
    if failures:
        raise SystemExit("Shared schema files are stale: " + ", ".join(failures))
else:
    for path in paths:
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(expected)
