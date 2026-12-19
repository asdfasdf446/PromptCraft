import json
import os
import time
import uuid
from collections import deque
from urllib.parse import urlsplit
from urllib.request import Request, urlopen

import websocket


class GameError(RuntimeError):
    """Rejected input, failed action, lost session or ambiguous delivery."""


class Agent:
    """Wait for outcomes, not merely queue acknowledgements. No blind retries."""

    def __init__(self, url="http://127.0.0.1:8082", token=None, *, practice=False):
        parsed = urlsplit(url)
        if parsed.scheme not in {"http", "https"} or not parsed.netloc:
            raise ValueError("HTTP(S) origin required")
        self.url = url.rstrip("/")
        self.token = token
        self.practice = practice
        self.unit_id = None
        self.world = {}
        self.events = deque(maxlen=256)
        self._ws = None
        self._seq = None
        self._model = "animals/animal-bunny.glb"

    def _post(self, path, payload):
        req = Request(self.url + "/" + path, json.dumps(payload).encode(),
                      {"Content-Type": "application/json"})
        with urlopen(req, timeout=10) as response:
            return json.load(response)

    def login(self, username, password, *, register=False):
        self.close()
        account = {"username": username, "password": password}
        if register:
            self._post("register", account)
        self.token = self._post("login", account)["token"]
        return self

    def connect(self, model="animals/animal-bunny.glb"):
        """Use an explicit token, PROMPTCRAFT_TOKEN, or a new guest."""
        self.close()
        self._model = model
        if not self.token:
            self.token = os.getenv("PROMPTCRAFT_TOKEN")
        if not self.token:
            self.token = self._post("guest", {"uid": str(uuid.uuid4())})["token"]
        self._ws = websocket.create_connection(
            "ws" + self.url[4:] + "/api/v1/ws", timeout=10, suppress_origin=True)
        try:
            self._send(type="auth", token=self.token, practice=self.practice)
            response = self._wait(lambda p: p["type"] in ("auth_ok", "need_character"))
            if response["type"] == "need_character":
                return self.respawn()
            self._bind(response)
            return self
        except BaseException:
            self.close()
            raise

    def _bind(self, response):
        self.unit_id = response["unit_id"]
        self._wait(lambda p: p["type"] == "snapshot")

    def respawn(self):
        self._send(type="create_character", model=self._model)
        self._bind(self._wait(lambda p: p["type"] == "auth_ok"))
        return self

    def reconnect(self):
        """Re-observe after transport loss. Check inventory before resubmitting."""
        return self.connect(self._model)

    def close(self):
        if self._ws:
            self._ws.close(timeout=1)
        self._ws = None
        self._seq = None
        self.unit_id = None
        self.world = {}
        self.events.clear()

    def __enter__(self):
        return self.connect(self._model)

    def __exit__(self, *_):
        self.close()

    def _send(self, **packet):
        if self._ws is None:
            raise GameError("disconnected")
        self._ws.send(json.dumps(packet))

    def _receive(self, timeout):
        if self._ws is None:
            raise GameError("disconnected")
        self._ws.settimeout(timeout)
        raw = self._ws.recv()
        if not raw:
            raise GameError("disconnected")
        packet = json.loads(raw)
        kind = packet["type"]
        if kind == "error":
            raise GameError(packet["code"])
        if kind == "dead":
            self.unit_id = None
            self.world = {}
            self.events.append(packet)
            raise GameError("dead: " + packet["cause"])
        if kind not in ("snapshot", "delta"):
            return packet
        if kind == "delta" and (self._seq is None or packet["seq"] != self._seq + 1):
            self._send(type="sync")
            raise GameError("sequence_gap")
        self._seq = packet["seq"]
        base = self.world if kind == "delta" else {}
        units = {u["id"]: u for u in base.get("units", [])}
        for removed in packet.get("removed") or []:
            units.pop(removed, None)
        units.update((u["id"], u) for u in packet.get("units") or [])
        self.world = dict(tick=packet["tick"], size=packet["size"],
                          tiles=packet["tiles"] if packet.get("tiles") is not None else base.get("tiles", []),
                          units=list(units.values()))
        for key in ("actions", "deaths"):
            self.events.extend(packet.get(key) or [])
        return packet

    def _wait(self, match, timeout=10):
        end = time.monotonic() + timeout
        while (left := end - time.monotonic()) > 0:
            packet = self._receive(left)
            if match(packet):
                return packet
        raise TimeoutError("result unknown, observe before retrying")

    def observe(self):
        """Request a fresh local snapshot and return it."""
        self._send(type="sync")
        self._wait(lambda p: p["type"] == "snapshot")
        return self.world

    @property
    def state(self):
        for unit in self.world.get("units", []):
            if unit["id"] == self.unit_id:
                return unit
        raise GameError("unit_not_found")

    def inventory(self):
        return self.state["inventory"].copy()

    def action(self, command, *, timeout=120):
        """Return the matching final action, including failure reasons."""
        rid = str(uuid.uuid4())
        self._send(type="command", command=command, unit_id=self.unit_id, request_id=rid)
        ack = self._wait(lambda p: p.get("request_id") == rid)
        if ack["type"] != "command_result":
            return ack
        if ack["status"] != "accepted":
            raise GameError(ack["code"])

        def matches(p):
            return any(a.get("request_id") == rid for a in p.get("actions") or [])

        frame = self._wait(matches, timeout)
        return next(a for a in frame["actions"] if a.get("request_id") == rid)

    def move_to(self, x, y):
        return self.action(f"goto {x} {y}")

    def interact(self, x, y):
        return self.action(f"interact {x} {y}")

    def gather(self, item, count=1):
        return self.action(f"gather {item} {count}")

    def eat(self):
        return self.action("eat apple")

    def drink(self):
        return self.action("drink")

    def craft(self, item):
        return self.action(f"craft {item}")

    def build(self, building):
        return self.action(f"build {building}")

    def store(self):
        return self.action("store")

    def auto(self, mode, count=None):
        quantity = "" if count is None else f" {count}"
        return self.action(f"auto {mode}{quantity}")

    def wait_for(self, predicate, timeout=120):
        """Read frames until predicate(agent) is true, including the current frame."""
        if not predicate(self):
            self._wait(lambda _: predicate(self), timeout)
        return self.state
