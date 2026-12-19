# PromptCraft · 首个营地

一款可以亲自操作、也能用 Python 控制角色的 3D 生存沙盒。在河边采食、喝水、制作石斧，建好营地后让角色自己采集、回家、入库。开发预览版 `0.2.0-dev`，无需外部模型。

## 第一次玩

打开服务首页。选择「练习营地」进入可暂停、可重新开始的单人教学。选择「游客进入世界」直接加入多人世界。游客是临时身份，长期游玩请先注册独立的测试账号。游客进度不会转到新账号。

1. 用 WASD 平移，滚轮缩放，按住中键拖动旋转，空格回到角色。
2. 左键选中目标，右键点击空地移动，右键资源或水面可自动靠近并交互。Shift 追加行动。触屏可以点选后操作。
3. 按 G 打开手册，跟着 12 个目标建起自己的营地。B 看背包，C 制作，R 自动化，Q 看任务。Esc 关闭面板或取消行动。
4. Enter 打开命令行。试试 `gather apple 3; eat; drink`，再用 `gather wood 2; gather stone; gather fiber; craft axe`。造好储物箱后试 `auto wood`，在箱子附近查看库存增长。

## 本机运行

需要 Go 1.25+、Node 22.6+、npm、Python 3.10+、uv 和 Make。首次运行安装依赖。当前目录为仓库根目录。

```sh
make setup
make build
mkdir -p build/local
cd build/local
umask 077
test -f secret || openssl rand -hex 32 >secret
JWT_SECRET="$(cat secret)" STATIC_DIR=../../frontend/dist ../promptcraft
```

访问 [本机 8082](http://127.0.0.1:8082/)。默认只监听回环。开发热更新和局域网部署见[部署说明](docs/deployment/README.md)。现有 8081 原型独立运行，两个环境不共享账号。

## English

Start with **Practice camp** for a private, resettable lesson. Choose **Play as guest** to join the shared world or register for a persistent character. Select English on the title screen. Use WASD to pan, Space to recenter and right-click to walk or interact. Press G for the guide, C to craft, R to automate and Enter to submit commands. Follow the shell commands above to run the server locally. No model account is required.

[当前状态](PROJECT_STATUS.md) · [文档](docs/README.md) · [协议](docs/api/README.md) · [Python SDK](sdk/python/README.md) · [验证](docs/testing/README.md) · [参与开发](CONTRIBUTING.md) · [MIT](LICENSE)
