from contextlib import closing
from pathlib import Path
import sqlite3
import sys
import unittest

from local_server import LocalServer, ROOT

sys.path.insert(0, str(ROOT / "scripts"))
from world_backup import copy_world, verify


class BackupTests(unittest.TestCase):
    def test_online_backup_and_isolated_restore(self):
        with LocalServer() as server:
            source = server.folder / "test.db"
            saved = server.folder / "backups" / "copy.db"
            restore = server.folder / "restored.db"
            copy_world(source, saved)
            tick = verify(saved)
            copy_world(saved, restore)
            with self.assertRaises(FileExistsError):
                copy_world(saved, source)
            server.stop()
            server.env["DB_PATH"] = str(restore)
            server.start()
            self.assertGreaterEqual(verify(restore), tick)
            with closing(sqlite3.connect(saved)) as conn:
                conn.execute("UPDATE world_checkpoints SET payload = x'7b7d'")
                conn.commit()
            with self.assertRaises((KeyError, ValueError)):
                verify(saved)
