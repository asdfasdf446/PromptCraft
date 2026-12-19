"""Check in-repository glTF binary containers and referenced external textures."""
import json
import struct
from pathlib import Path
from urllib.parse import unquote

root = Path(__file__).resolve().parents[1]
models = root / 'frontend/public/assets/models'
paths = sorted(models.rglob('*.glb'))
animals = sorted((models / 'animals').glob('animal-*.glb'))
if len(animals) != 15:
    raise SystemExit(f'Expected 15 playable models, found {len(animals)}')
for path in paths:
    data = path.read_bytes()
    magic, version, size, n, chunk = struct.unpack('<4sIII4s', data[:20])
    if (magic, version, size, chunk) != (b'glTF', 2, len(data), b'JSON'):
        raise SystemExit(f'Invalid GLB header in {path}')
    meta = json.loads(data[20:20+n])
    for info in meta.get('images', []) + meta.get('buffers', []):
        uri = info.get('uri', '')
        if uri and not uri.startswith('data:'):
            target = (path.parent / unquote(uri)).resolve()
            if not target.is_relative_to(models.resolve()) or not target.is_file():
                raise SystemExit(f'{path}: invalid dependency {uri}')
print(f'{len(paths)} GLB files, {len(animals)} player models')
