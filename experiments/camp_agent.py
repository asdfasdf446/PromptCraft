"""Opt-in local planner. Default fixture deliberately guesses wrong once."""
import argparse
import json
import time
from urllib.request import Request, build_opener, ProxyHandler, HTTPRedirectHandler
from urllib.parse import urlsplit

from promptcraft import Agent

TOOLS = ("craft axe", "gather wood 2", "gather stone", "gather fiber", "drink", "eat", "gather apple")


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None


def local_choice(endpoint, model, observation):
    parsed = urlsplit(endpoint)
    if parsed.scheme != "http" or parsed.hostname != "127.0.0.1" or parsed.username is not None:
        raise ValueError("only a local HTTP model endpoint on 127.0.0.1 is supported")
    messages = [
        {"role": "system", "content": "Make an axe with 2 wood, 1 stone and 1 fiber. "
         "Choose one legal tool. Return only the exact command string."},
        {"role": "user", "content": json.dumps(observation)},
    ]
    data = json.dumps(dict(model=model, messages=messages, max_tokens=24, temperature=0)).encode()
    req = Request(endpoint, data, {"Content-Type": "application/json"})
    with build_opener(ProxyHandler({}), NoRedirect()).open(req, timeout=20) as response:
        res = json.loads(response.read(32768))
    return res["choices"][0]["message"]["content"].strip(), res.get("usage", {})


def fixture(observation):
    if not observation["history"]:
        return "craft axe"
    for item, count, command in (("wood", 2, "gather wood 2"),
                                 ("stone", 1, "gather stone"), ("fiber", 1, "gather fiber")):
        if observation["inventory"].get(item, 0) < count:
            return command
    return "craft axe"


def run(player, endpoint=None, model=None):
    history = []
    for turn in range(8):
        player.observe()
        observation = dict(tools=TOOLS, inventory=player.inventory(), history=history[-3:],
                           water=player.state["water"], satiety=player.state["satiety"])
        start = time.monotonic()
        command, usage = local_choice(endpoint, model, observation) if endpoint else (fixture(observation), {})
        decision_ms = round((time.monotonic() - start) * 1000)
        if command in TOOLS:
            result = player.action(command, timeout=45)
            outcome = result["message"]
        else:
            command, outcome = None, "invalid_choice"
        step = dict(command=command, outcome=outcome)
        history.append(step)
        print(json.dumps(dict(turn=turn, tick=player.world["tick"], mode="local" if endpoint else "fixture",
                              decision_ms=decision_ms, usage=usage, **step)), flush=True)
        if player.inventory().get("axe"):
            return
    raise RuntimeError("planner budget exhausted")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--endpoint", help="local OpenAI-compatible chat/completions URL")
    parser.add_argument("--model")
    parser.add_argument("url")
    args = parser.parse_args()
    if bool(args.endpoint) != bool(args.model):
        parser.error("supply both --model and --endpoint or neither")
    with Agent(args.url, practice=True) as agent:
        run(agent, args.endpoint, args.model)
