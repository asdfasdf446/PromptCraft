# PromptCraft 开发入口

这是人类与程序共同参与的生存沙盒。先读 [项目状态](PROJECT_STATUS.md) 和 [任务](docs/roadmap/tasks/README.md)，再按需查 [设计分区](docs/README.md)。Q1 至 Q422 是产品目标，不能据此宣布功能可用。历史文件在 docs/archive。

- 在更改前检查 `git status -sb`。保护现有工作。按职责划分改动，协议、SDK、文档和回归测试同步更新，协作时先约定接口及各自文件范围。
- Go 1.25+、SolidJS、TypeScript、Babylon.js、SQLite。逻辑由 Go 模拟内核决定，网络只提交意图并发布允许观察的信息。渲染、模型服务和网络速度不能决定世界规则。
- 使用 `make verify` 运行本地门禁，相关联调补跑 `make integration` 和 `make e2e`。具体依赖、抽样方法与未覆盖范围见 docs/testing。记录实际结果、已知限制和下一个可验证任务。
- 在独立临时目录运行测试。8081 是旧版服务，8082 是开发服务，数据库和凭据隔离。不要把存档、凭据、日志或构建产物提交到 Git。
- 英文代码与 Conventional Commits，中文设计说明。按 Q365、Q366、Q405 和 Q422 在已授权范围本地提交，不自动推远端、切换正式服、向外发送数据或消费付费额度。
