# 0.2 开发协议

## 建立连接

HTTP 与 WS 同源。请求体用 JSON，身份端点只接受 POST。`/register` 和 `/login` 传 `{"username":"…","password":"…"}`。创建成功后再登录。`/guest` 传随机 UUID 字符串字段 `uid`，服务端另行分配身份。登录或游客接口返回 `token`，用于首次登录和断线恢复，令牌不放进 URL。账号令牌 7 天，游客 24 小时。游客角色断开 120 秒后清理，服务重启也会清理。

连接 `/api/v1/ws` 后 8 秒内发送 `{"type":"auth","token":"…"}`。可选 `practice:true` 限游客，开启独立内存世界，断开即重置。注册角色首次进入收到 `need_character`，发送 `{"type":"create_character","model":"animals/animal-cat.glb"}`。死亡收到 `dead`、`cause` 与自己的末次动作结果，可重新建角。新生命有新 ID。一个身份只允许一个连接，重复连接收到 `duplicate_login`。网关错误格式为 `{type:"error",code,message}`。

`auth_ok` 返回 `unit_id`，随后第一帧为 `snapshot`。每个连接独立编号，后续 `delta` 携带 `seq,tick,size,tiles,units,removed,actions,deaths`。每秒 10 Tick，空闲时稀疏发送。地块数组非空时整体替换，单位按 ID 更新，移出视野时按 removed 删除。数组允许为 null。事件只属于当前帧，不能从上次继承。序号中断时发送 `{"type":"sync"}` 获取新快照。`/ws` 保留局部全量帧，支持旧指令如 `move_up`。旧版全图和气属性已移除。

## 提交与结算

```json
{"type":"command","unit_id":"当前角色 ID","request_id":"唯一请求 ID","command":"gather apple 3"}
```

收到 `command_result`，检查 status、code、queue_length、queue_limit。accepted 表示入队，每次最多 10 个普通动作。最终结果在 `actions` 中，匹配 request_id，检查 success、message 及库存。途中移动不携带最终 ID。拒绝原因包括 unit_mismatch、invalid_command、queue_full 和 duplicate_request。每个角色保留最近 128 个已接收动作 ID。断线后先重新观察，避免重试有副作用的指令。每条 WS 消息最多 4096 字节。一般请求初始 40，恢复每秒 20，查询另有预算。

`query_state` 直接返回 `query_result.unit`，`query_world` 返回 `query_world_result.world`，均跳过队列。也支持同名 type。只允许当前角色的局部观察。坐标范围 0～63，向右 x 增大，向下 y 增大。视野半径 12 格。其他角色无私有生理字段或队列，其他人的箱子不显示内容。禁止依赖全局地图或直接读取数据库。练习用 `{"type":"practice_pause","paused":true}` 暂停，false 恢复，`{"type":"practice_reset"}` 重置，等待新的 auth_ok。

| 命令 | 用法 |
|---|---|
| `move north`、`goto X Y`、`interact X Y` | 八向一步、行走、自动接近并交互 |
| `gather apple 3`、`eat`、`drink` | 按数量采集、吃苹果、去水边饮水 |
| `gather wood`、`gather stone`、`gather fiber` | 拾木、砍树、采石和纤维。一次可能获得多份 |
| `craft axe`、`equip spear`、`attack X Y` | 制造斧或矛、装备、近战。斧令砍树从 8 秒缩短为 4 秒 |
| `build chest [X Y]` | 建造 campfire、chest、workbench、shelter 或 farm，省略坐标自动选址 |
| `plan shelter [X Y]`、`contribute X Y` | 发起住所或工作台共建，贡献缺少的材料 |
| `dismantle X Y`、`home` | 拆自己的建筑、回营 |
| `store`、`take wood`、`drop apple` | 向自己的箱子存放、取出、丢弃 |
| `auto survive`、`auto wood`、`auto apple`、`auto off` | 开启生存、伐木、采果或关闭。普通手动指令优先。采集可加目标数量 1～100，如 `auto wood 8`，完成后停止 |
| `pause`、`resume`、`remove 0`、`cancel` | 暂停队列、继续、按零起始索引删除、取消并关闭自动化 |

语法表中方括号表示可选参数。分号批量输入由浏览器逐条发送。SDK 用法见 [Python 客户端](../../sdk/python/README.md)。
