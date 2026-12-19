"""Real-time solo challenge using exclusively the public SDK."""
import sys
from promptcraft import Agent


def exercise(player):
    for task in ["move north", "gather apple 3", "eat", "drink", "gather wood 2",
                 "gather stone", "gather fiber", "craft axe", "gather wood 3",
                 "gather stone 2", "build campfire", "gather wood 4", "home",
                 "build chest", "gather wood 6", "gather fiber 2", "home",
                 "build shelter", "auto wood"]:
        result = player.action(task)
        print(player.world["tick"], task, result["message"], player.inventory(), flush=True)
        if not result["success"]:
            raise RuntimeError(task)
    player.wait_for(lambda p: "auto_store" in p.state["completed"], timeout=90)
    chest = next(u for u in player.world["units"] if u["kind"] == "chest")
    if chest["inventory"].get("wood", 0) < 1:
        raise RuntimeError("no wood deposited")
    print("Delivery verified", chest["inventory"], player.state["completed"])
    player.auto("off")


if __name__ == "__main__":
    with Agent(sys.argv[1], practice=True) as solo:
        exercise(solo)
