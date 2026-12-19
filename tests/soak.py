"""Continuously exercise a temporary server, fail on stall, loss or excessive drift."""
import sys
import time
from promptcraft import Agent

seconds = int(sys.argv[1])
with Agent(sys.argv[2]) as player:
    player.auto("survive")
    start = time.monotonic()
    tick = player.world["tick"]
    previous = tick
    while time.monotonic() - start < seconds:
        time.sleep(5)
        now = player.observe()["tick"]
        elapsed = time.monotonic() - start
        if now <= previous or now - tick < elapsed * 9 or player.state["hp"] <= 0:
            raise RuntimeError(f"at {elapsed:.1f}s tick={now} hp={player.state['hp']}")
        previous = now
        if int(elapsed) % 60 < 5:
            print(f"{elapsed:.1f}s tick={now} hp={player.state['hp']}", flush=True)
    print("soak complete", seconds, "seconds")
