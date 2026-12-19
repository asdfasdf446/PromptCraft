# 验证

对比[原型基线](baseline.md)。快速检查由 `make verify` 组织。真实 HTTP 与 WebSocket 使用 `make integration`，无截图浏览器回归使用 `make e2e`。测试服务使用临时目录、密钥和动态回环端口。对照 Q326～354 记录实际覆盖、性能、人工体验和未验证风险。
