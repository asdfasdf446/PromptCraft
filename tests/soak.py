"""Exercise a temporary shared world. Fail on stall, disconnect or excessive drift."""
import sys
import time
from concurrent.futures import ThreadPoolExecutor
from urllib.parse import urlsplit

from promptcraft import Agent

seconds, count = int(sys.argv[1]), int(sys.argv[2])
url = sys.argv[3]
if urlsplit(url).hostname != "127.0.0.1" or not 1 <= count <= 10 or seconds <= 0:
    raise ValueError("expect positive duration and 1..10 players in a temporary server")


def exercise(index):
    with Agent(url) as player:
        mode = ("survive", "wood", "apple")[index % 3]
        player.auto(mode)
        start = time.monotonic()
        tick = previous = player.world["tick"]
        while time.monotonic() - start < seconds:
            time.sleep(min(5, seconds))
            now = player.observe()["tick"]
            elapsed = time.monotonic() - start
            if now <= previous or now - tick < elapsed * 9 or player.state["hp"] <= 0:
                raise RuntimeError(f"at {elapsed:.1f}s tick={now} hp={player.state['hp']}")
            previous = now
            if int(elapsed) % 60 < 5:
                print(f"player {index} {mode} {elapsed:.1f}s tick={now} hp={player.state['hp']}", flush=True)
        return (previous - tick) / (time.monotonic() - start)


with ThreadPoolExecutor(max_workers=count) as pool:
    tps = list(pool.map(exercise, range(count)))
    print(f"{count} players, {seconds}s, {min(tps):.2f}–{max(tps):.2f} ticks/s")
