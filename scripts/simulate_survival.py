import socket
import base64
import struct
import json
import logging
import random
import uuid
import time
import threading
from urllib import request

# Configure logging
logging.basicConfig(
    level=logging.INFO,
    format='%(asctime)s [%(levelname)s] %(name)s: %(message)s'
)

BASE_URL = "http://localhost:8082"
HOST = "127.0.0.1"
PORT = 8082

def post_json(path, payload):
    req = request.Request(
        f"{BASE_URL}{path}",
        data=json.dumps(payload).encode("utf-8"),
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    try:
        with request.urlopen(req, timeout=10) as response:
            return json.loads(response.read().decode("utf-8"))
    except Exception as e:
        if "409" in str(e):
            return {"message": "already exists"}
        raise e

class SimpleWS:
    def __init__(self, host, port, path):
        self.sock = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
        self.sock.connect((host, port))
        key = base64.b64encode(uuid.uuid4().bytes).decode()
        handshake = (f"GET {path} HTTP/1.1\r\n"
                     f"Host: {host}:{port}\r\n"
                     "Upgrade: websocket\r\n"
                     "Connection: Upgrade\r\n"
                     f"Sec-WebSocket-Key: {key}\r\n"
                     "Sec-WebSocket-Version: 13\r\n\r\n")
        self.sock.send(handshake.encode())
        resp = self.sock.recv(1024)
        if b"101 Switching Protocols" not in resp:
            raise Exception("Handshake failed")

    def send(self, data):
        data = data.encode()
        header = bytearray([0x81])
        length = len(data)
        if length <= 125:
            header.append(length | 0x80)
        elif length <= 65535:
            header.append(126 | 0x80)
            header.extend(struct.pack("!H", length))
        else:
            header.append(127 | 0x80)
            header.extend(struct.pack("!Q", length))
        
        mask = [random.randint(0, 255) for _ in range(4)]
        header.extend(mask)
        masked_data = bytes([data[i] ^ mask[i % 4] for i in range(len(data))])
        self.sock.send(header + masked_data)

    def recv(self):
        try:
            header = self.sock.recv(2)
            if not header: return None
            second_byte = header[1]
            length = second_byte & 127
            if length == 126:
                length = struct.unpack("!H", self.sock.recv(2))[0]
            elif length == 127:
                length = struct.unpack("!Q", self.sock.recv(8))[0]
            
            data = b""
            while len(data) < length:
                chunk = self.sock.recv(min(length - len(data), 4096))
                if not chunk: break
                data += chunk
            return data.decode()
        except:
            return None

class PromptCraftPlayer:
    def __init__(self, name):
        self.name = name
        self.token = None
        self.unit_id = None
        self.ws = None
        self.my_state = None
        self.world_units = []
        self.logger = logging.getLogger(f"Player-{name}")

    def run(self):
        while True:
            try:
                try:
                    post_json("/register", {"username": self.name, "password": "password123"})
                except: pass
                
                login_data = post_json("/login", {"username": self.name, "password": "password123"})
                self.token = login_data["token"]
                
                self.ws = SimpleWS(HOST, PORT, "/ws")
                self.ws.send(json.dumps({"type": "auth", "token": self.token}))
                
                while True:
                    msg = self.ws.recv()
                    if not msg: break
                    data = json.loads(msg)
                    
                    if data.get("type") == "auth_ok":
                        self.unit_id = data["unit_id"]
                        self.logger.info(f"Unit ID: {self.unit_id}")
                    elif data.get("type") == "need_character":
                        self.ws.send(json.dumps({"type": "create_character", "model": "animals/animal-bunny.glb"}))
                    elif "units" in data:
                        self.world_units = data["units"]
                        self.my_state = next((u for u in self.world_units if u["id"] == self.unit_id), None)
                        if self.my_state:
                            self.decide_action()
            except Exception as e:
                self.logger.error(f"Error: {e}")
                time.sleep(5)

    def decide_action(self):
        hp = self.my_state.get("hp", 0)
        satiety = self.my_state.get("satiety", 0)
        qi = self.my_state.get("qi", 0)
        x, y = self.my_state["grid_x"], self.my_state["grid_y"]
        
        self.logger.info(f"HP={hp}, Satiety={satiety}, Qi={qi}, Pos=({x},{y})")
        if hp <= 0:
            self.logger.warning("Dead. Waiting for respawn...")
            return

        # Survival AI
        if satiety < 9 and qi >= 2:
            # Check adjacent
            for u in self.world_units:
                if u["id"] != self.unit_id and u["kind"] == "food":
                    ux, uy = u["grid_x"], u["grid_y"]
                    if abs(ux - x) + abs(uy - y) == 1:
                        d = "north" if uy < y else "south" if uy > y else "west" if ux < x else "east"
                        self.send_command(f'bite(dir="{d}", text="Yum!")')
                        return
            
            # Find nearest food
            best_food = None
            min_dist = 100
            for u in self.world_units:
                if u["kind"] == "food":
                    dist = abs(u["grid_x"] - x) + abs(u["grid_y"] - y)
                    if dist < min_dist:
                        min_dist = dist
                        best_food = u
            
            if best_food:
                tx, ty = best_food["grid_x"], best_food["grid_y"]
                d = "west" if tx < x else "east" if tx > x else "north" if ty < y else "south"
                self.send_command(f'move(dir="{d}", text="To food!")')
                return
        
        if qi >= 1:
            move_dir = random.choice(["north", "south", "west", "east"])
            self.send_command(f'move(dir="{move_dir}", text="Roaming...")')

    def send_command(self, cmd):
        self.ws.send(json.dumps({
            "type": "command", 
            "command": cmd, 
            "unit_id": self.unit_id
        }))

if __name__ == "__main__":
    u1 = f"Survivor1_{uuid.uuid4().hex[:4]}"
    u2 = f"Survivor2_{uuid.uuid4().hex[:4]}"
    t1 = threading.Thread(target=lambda: PromptCraftPlayer(u1).run(), daemon=True)
    t2 = threading.Thread(target=lambda: PromptCraftPlayer(u2).run(), daemon=True)
    t1.start()
    t2.start()
    while True: time.sleep(1)
