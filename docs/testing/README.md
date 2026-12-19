# 复现验证

先在仓库根执行 `make setup`，浏览器验证另需 `cd frontend && npx playwright install chromium`。Linux 竞态检查需要 C 工具链。单机开发环境与[原型基线](baseline.md)分别记录。动态测试使用临时目录、密钥、数据库及随机回环端口。测试只对新建实例发写请求。`make verify` 为快速门禁，浏览器和长测分开执行。

| 命令 | 实际验证 |
|---|---|
| `make verify` | 决策与文档、GLB 结构和纹理、Python 编译、Shell 语法、Go 格式、vet 和竞态测试、严格 TS、3 个增量合并用例和 Vite、接口与备份 |
| `make integration` | 真实 SDK 登录、局部视野、回执与拒绝、重复请求、暂停、断线恢复和持久化，在线备份恢复 |
| `make e2e` | Chromium 加载 3D、练习、镜头与拾取、任务和自动化、账号续玩，不保存截图 |
| `make guide` | 从浏览器手册逐步执行 12 项挑战，等待真实结算 |
| `make camp` | Python 客户端采集、进食、工具、营火、储物箱、住所和自动归仓 |
| `make survival` | 100 个种子逐个推进 7 个游戏日，无外部模型 |
| `make benchmark` | 1、10、100 个角色的纯模拟 Step、投影和保存成本 |
| `make soak DURATION=1800` | 默认单角色，附加 `PLAYERS=10` 可做共享世界多策略测试。定期核对 Tick 推进和生命。候选阶段需另外验证 24 小时与资源预算 |
| `make experiment` | [本机决策试验](../../experiments/README.md)，默认固定选择器，无模型费用 |

故障对照还包括校验和错误、事务失败、死亡持久化、同时移动与抢占、存档后续推一致性。模拟中的时间跳转不能替代现实长测。软件 WebGL 仅验证功能，硬件帧率和 Q348 新手目标需单独实测。验证结论见[项目状态](../../PROJECT_STATUS.md)。
