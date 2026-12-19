"""Check decision numbers, per-round boundaries and the human-readable index."""
from pathlib import Path
import re
import sys

root = Path(__file__).resolve().parents[1] / 'docs' / 'decisions'
ends = [6, 15, 28, 43, 61, 79, 103, 127, 151, 177, 205, 226, 250, 272, 298, 325, 354, 385, 405, 422]
start = 1
lines = ['# 设计决策索引', '', '20 轮共 422 项均已批准。按原始编号检索，后续裁决细化早期方案，尤其参见第 19～20 轮。阶段表示规划范围，实际情况见[任务表](../roadmap/tasks/README.md)。', '', '| 轮次与主题 | 范围 |', '|---|---|']
for number, end in enumerate(ends, 1):
    path = root / f'round-{number:02d}.md'
    body = path.read_text()
    ids = list(map(int, re.findall(r'^\| Q(\d+) \|', body, re.M)))
    if ids != list(range(start, end + 1)):
        sys.exit(f'{path}: expected Q{start}..Q{end} in order')
    for row in body.splitlines():
        if row.startswith('| Q') and (len(row.split('|')) != 6 or not all(s.strip() for s in row.split('|')[1:-1])):
            sys.exit(f'{path}: malformed table row {row}')
    lines.append(f'| [{body.splitlines()[0][2:]}]({path.name}) | Q{start}～Q{end} |')
    start = end + 1
index = root / 'index.md'
content = '\n'.join(lines) + '\n'
if '--write' in sys.argv:
    index.write_text(content)
if index.read_text() != content:
    sys.exit('Regenerate the index with python3 tools/check_decisions.py --write')
print('20 rounds, Q1..Q422 in order')
