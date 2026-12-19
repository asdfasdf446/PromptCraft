"""Validate repository-relative links outside historical documentation."""
from pathlib import Path
import re

root = Path(__file__).resolve().parents[1]
paths = [*root.glob("*.md"), *(root / "docs").rglob("*.md"), *(root / "sdk").rglob("*.md")]
count = 0
for path in paths:
    if "archive" in path.parts:
        continue
    for href in re.findall(r'\]\(([^)]+)\)', path.read_text()):
        target = href.split('#', 1)[0]
        if not target or '://' in target:
            continue
        count += 1
        if not (path.parent / target).exists():
            raise SystemExit(f"{path}: broken link {href}")
print(f"{count} active documentation links checked")
