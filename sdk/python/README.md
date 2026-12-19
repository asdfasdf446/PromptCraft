# Python SDK

Python 3.10+，在虚拟环境中运行 `pip install ./sdk/python`。未传令牌时读取 `PROMPTCRAFT_TOKEN`，都为空时创建游客。练习世界只支持游客。测试账号可用 `Agent(url).login(username, password, register=True)` 后作为上下文管理器使用。

```python
from promptcraft import Agent

with Agent("http://127.0.0.1:8082", practice=True) as player:
    print(player.state["water"], player.inventory())
    if player.gather("apple")["success"]:
        print(player.eat())
    print(player.observe()["tick"])
```

`connect` authenticates, creates a character if needed and waits for the local snapshot. `action` waits for the matching final result. Check `success` and `message`. Rejections raise `GameError`. `events` holds up to 256 observed events. `state` and `inventory()` reflect the last received frame. Call `observe()` for a fresh view. On transport loss or an ambiguous timeout, call `reconnect()` and check progress before retrying. Practice resets on disconnect. Never reuse a real password on a development server.
