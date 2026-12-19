"""Finite practice exercise. Never flood the command queue."""
import argparse
from promptcraft import Agent


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--url", default="http://127.0.0.1:8082")
    args = parser.parse_args()
    with Agent(args.url, practice=True) as player:
        for command in ("gather apple 3", "eat", "drink", "gather wood 2",
                        "gather stone", "gather fiber", "craft axe", "auto survive"):
            result = player.action(command)
            print(player.world["tick"], command, result["message"], player.inventory(), flush=True)
            if not result["success"]:
                raise SystemExit(1)


if __name__ == "__main__":
    main()
