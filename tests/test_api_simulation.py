import json
import os
import time
import unittest
import uuid

import websocket
from local_server import LocalServer
from promptcraft import Agent, GameError


class SimulationTests(unittest.TestCase):
    def setUp(self):
        os.environ.pop("PROMPTCRAFT_TOKEN", None)
        self.server = LocalServer().start()
        self.addCleanup(self.server.tmp.cleanup)
        self.addCleanup(self.server.stop)

    def player(self, **options):
        agent = Agent(self.server.url, **options)
        self.addCleanup(agent.close)
        return agent.connect()

    def test_local_world_and_visibility(self):
        player = self.player()
        other = self.player()
        world = player.observe()
        self.assertEqual(world["size"], 64)
        self.assertEqual(len(world["tiles"]), 625)
        self.assertTrue({"apple", "tree", "stone", "fiber"}.issubset(
            {u["kind"] for u in world["units"]}))
        for tile in world["tiles"]:
            for key in ("grid_x", "grid_y"):
                self.assertLessEqual(abs(tile[key] - player.state[key]), 12)
        peer = next(u for u in world["units"] if u["id"] == other.unit_id)
        self.assertIsNone(peer.get("inventory"))
        for field in ("action_queue", "satiety", "auto", "uid", "owner"):
            self.assertNotIn(field, peer)
        self.assertEqual(player.action("query_state")["unit"]["id"], player.unit_id)
        self.assertEqual(len(player.action("query_world")["world"]["tiles"]), 625)

    def test_query_and_completion(self):
        a = self.player(practice=True)
        y = a.state["grid_y"]
        a.action("query_state")
        result = a.action('move(direction="up", text="hello")')
        self.assertTrue(result["success"], result)
        self.assertEqual(result["text"], "hello")
        self.assertEqual(a.state["grid_y"], y-1)
        self.assertTrue(a.action("move_down")["success"])
        self.assertEqual(a.state["grid_y"], y)
        self.assertTrue(a.events)

    def test_invalid_and_wrong_unit(self):
        a = self.player()
        with self.assertRaisesRegex(GameError, "invalid_command"):
            a.action("explode_everything")
        for cmd in ["move_up", "query_world", "query_state"]:
            a._send(type="command", command=cmd, unit_id=str(uuid.uuid4()), request_id="wrong")
            result = a._wait(lambda p: p.get("request_id") == "wrong")
            self.assertEqual(result["code"], "unit_mismatch")

    def test_queue_bound_and_deduplication(self):
        a = self.player(practice=True)
        a.action("pause")
        for index, n in enumerate(list(range(10)) + [9, 10]):
            a._send(type="command", command="move_up", unit_id=a.unit_id, request_id=str(n))
            ack = a._wait(lambda p: p.get("type") == "command_result")
            if n == 10:
                self.assertEqual(ack["code"], "queue_full")
            elif index == 10:
                self.assertEqual(ack["code"], "duplicate_request")
            else:
                self.assertEqual(ack["queue_length"], n+1)
        a.action("cancel")
        self.assertEqual(a.state["action_queue"], [])
        self.assertEqual(sum(e.get("message") == "canceled" and not e["success"]
                             for e in a.events), 10)

    def test_disconnect_and_duplicate_login(self):
        a = self.player()
        identity = a.unit_id
        with self.assertRaisesRegex(GameError, "duplicate_login"):
            self.player(token=a.token)
        a.reconnect()
        self.assertEqual(a.unit_id, identity)

    def test_practice_freeze_and_reset(self):
        a = self.player(practice=True)
        a._send(type="practice_pause", paused=True)
        a._wait(lambda p: p["type"] == "practice_paused")
        frozen = a.observe()["tick"]
        time.sleep(0.25)
        self.assertEqual(a.observe()["tick"], frozen)
        with self.assertRaisesRegex(GameError, "practice_paused"):
            a.action("drink")
        old = a.unit_id
        a._send(type="practice_reset")
        a._bind(a._wait(lambda p: p["type"] == "auth_ok"))
        self.assertNotEqual(a.unit_id, old)
        self.assertEqual(a.state["water"], 60)

    def test_old_endpoint_only_shows_local_state(self):
        a = self.player()
        token = a.token
        a.close()
        ws = websocket.create_connection("ws" + self.server.url[4:] + "/ws", timeout=4)
        self.addCleanup(ws.close)
        ws.send(json.dumps(dict(type="auth", token=token)))
        self.assertEqual(json.loads(ws.recv())["type"], "auth_ok")
        self.assertEqual(len(json.loads(ws.recv())["tiles"]), 625)
        ws.send(json.dumps(dict(type="query_state", request_id="legacy")))
        result = json.loads(ws.recv())
        self.assertEqual(result["type"], "query_result")
        self.assertEqual(result["hp"], 100)

    def test_save_and_restart(self):
        with LocalServer() as private:
            with Agent(private.url).login("tester", "local-test", register=True) as player:
                self.assertTrue(player.gather("apple")["success"])
                identity = player.unit_id
                tick = player.world["tick"]
                player.action("pause")
                player._send(type="command", command="eat", unit_id=identity, request_id="later")
                player._wait(lambda p: p.get("request_id") == "later")
            private.stop()
            private.start()
            with Agent(private.url).login("tester", "local-test") as resumed:
                self.assertEqual(identity, resumed.unit_id)
                self.assertGreaterEqual(resumed.world["tick"], tick)
                self.assertEqual(resumed.inventory().get("apple"), 1)
                self.assertEqual(resumed.state["action_queue"], ["eat"])
                resumed.action("resume")
                resumed._wait(lambda p: any(a.get("request_id") == "later" and a["success"]
                                            for a in p.get("actions") or []))
                self.assertNotIn("apple", resumed.inventory())


if __name__ == "__main__":
    unittest.main()
