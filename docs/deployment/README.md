# 运行与本地恢复

[本机快速开始](../../README.md)默认绑定 127.0.0.1:8082。设置 SERVER_ADDR、DB_PATH、STATIC_DIR、JWT_SECRET（至少 32 字节）、SEED（默认 42，仅建图使用）。Vite 从 frontend 目录运行 `npm run dev`，代理到 `VITE_BACKEND_HOST` 与 `VITE_BACKEND_PORT` 指定的开发服务。生产构建与 Go 使用同一端口。

## 局域网开发实例

在具备 systemd 用户会话、openssl、curl、Python 和构建工具的 Linux 主机执行 `make setup` 后，执行 `make deploy-dev DEV_HOST=192.168.1.38`。其他主机将地址换为实际的私网接口。脚本只管理 8082 的用户服务。首次创建的签名密钥持久保存在独立配置文件。已有配置与 DEV_HOST 不匹配时停止，避免意外改网段。

| 用途 | 位置 |
|---|---|
| 配置 | `~/.config/promptcraft-dev/server.env` |
| 版本与入口 | `~/.local/share/promptcraft-dev/releases`，`current` 指向当前版本 |
| 账号和世界 | `~/.local/share/promptcraft-dev/data/world.db` |
| 备份 | `~/.local/share/promptcraft-dev/backups` |
| 服务 | `promptcraft-dev.service` 与 `promptcraft-dev-backup.timer` |

- `systemctl --user status promptcraft-dev.service` 查看进程。`journalctl --user -u promptcraft-dev.service -n 30` 查看模拟耗时、连接数与错误。
- `/health/live` 表示进程运行。`/health/ready` 检查最近 3 秒有无推进。存档写入失败会停止模拟，检查磁盘、日志和存档后再恢复。
- 开发服使用 HTTP，请只在可信局域网使用测试账号，不复用真实密码。不向公网转发。正式服 8081 不与开发版共享凭据、镜像目录或存档，禁止直接套用本脚本。
- 更新时先备份，切换 current 并重启用户服务。健康检查失败时尝试恢复原链接。跨存档格式的回退需通过兼容性检查并使用已验证的数据副本。

## 在线备份与恢复演练

每小时在线备份，保留最近 24 个小时、7 个日期、4 个 ISO 周的自动副本。同一文件可同时满足多档保留规则。首次部署、更新前和手动备份独立保留。目录和备份含敏感数据。监测手动备份与构建目录占用，默认不发送到其他主机。

```sh
cd ~/.local/share/promptcraft-dev
python3 current/world_backup.py create data/world.db backups
python3 current/world_backup.py list backups
python3 current/world_backup.py verify "backups/$NAME"
python3 current/world_backup.py restore "backups/$NAME" data/restore-test.db
```

将 NAME 设为列出的文件名。restore 只创建新文件，拒绝覆盖已有数据库。先在副本校验 SQLite、版本、Tick、校验和，再以独立密钥在临时回环端口试启动并核对角色、营地与库存。实际切换时停止目标服务，保留旧库及 WAL，确认兼容后再改 DB_PATH。原型数据迁移及正式切换需要单独授权。
