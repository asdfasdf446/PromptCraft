"""Create consistent local SQLite backups. Restore only into a new path."""
import argparse
from contextlib import closing
from datetime import datetime, timezone
import json
import os
from pathlib import Path
import sqlite3
from tempfile import TemporaryDirectory
import zlib


def read_only(path):
    return sqlite3.connect(path.resolve().as_uri() + "?mode=ro", uri=True, timeout=10)


def verify(path):
    with closing(read_only(path)) as conn:
        if conn.execute("PRAGMA integrity_check").fetchone() != ("ok",):
            raise ValueError("SQLite integrity check failed")
        row = conn.execute("SELECT tick,payload FROM world_checkpoints WHERE slot=0").fetchone()
        if row is None:
            raise ValueError("no world")
        tick, data = row
        envelope = json.loads(data)
        raw = data.partition(b',"world":')[2][:-1]
        if envelope["version"] != 1 or tick != envelope["world"]["Tick"] or zlib.crc32(raw) != envelope["crc32"]:
            raise ValueError("invalid snapshot")
        conn.execute("SELECT id,username,password_hash FROM users LIMIT 1")
        return tick


def copy_world(source, destination):
    destination.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
    if destination.exists():
        raise FileExistsError(destination)
    with TemporaryDirectory(dir=destination.parent) as folder:
        tmp = Path(folder) / "save.db"
        with closing(read_only(source)) as src, closing(sqlite3.connect(tmp)) as dst:
            src.backup(dst)
            dst.execute("PRAGMA journal_mode=DELETE")
        tick = verify(tmp)
        tmp.chmod(0o600)
        os.link(tmp, destination)
        print(destination, "tick", tick)


def rotate(folder):
    # Retain 24 hourly, 7 daily and 4 weekly automatic generations.
    groups = [set(), set(), set()]
    for path in sorted(folder.glob("auto-*.db"), reverse=True):
        try:
            date = datetime.strptime(path.name, "auto-%Y%m%dT%H%M%S%fZ.db")
        except ValueError:
            continue
        keep = False
        for seen, limit, fmt in zip(groups, (24, 7, 4), ("%Y%j%H", "%Y%j", "%G%V")):
            key = date.strftime(fmt)
            if key not in seen and len(seen) < limit:
                seen.add(key)
                keep = True
        if not keep:
            path.unlink()


def main():
    os.umask(0o077)
    parser = argparse.ArgumentParser()
    parser.add_argument("operation", choices=("create", "verify", "list", "restore", "rotate"))
    parser.add_argument("source", type=Path)
    parser.add_argument("destination", type=Path, nargs="?")
    args = parser.parse_args()
    if args.operation == "list":
        for path in sorted(args.source.glob("*.db")):
            print(path, path.stat().st_size)
    elif args.operation == "verify":
        print(args.source, "tick", verify(args.source))
    elif not args.destination:
        parser.error("a destination is required")
    elif args.operation == "restore":
        verify(args.source)
        copy_world(args.source, args.destination)
    else:
        mode = "auto" if args.operation == "rotate" else "manual"
        timestamp = datetime.now(timezone.utc).strftime("%Y%m%dT%H%M%S%fZ")
        copy_world(args.source, args.destination / f"{mode}-{timestamp}.db")
        if mode == "auto":
            rotate(args.destination)


if __name__ == "__main__":
    main()
