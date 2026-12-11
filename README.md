# web-letter（网页贺卡）

一封装在「传真机」里的信：输入口令，机器把信纸吐出来，向上拉即可读完。
前端产物内嵌进二进制，运行状态只在 `DATA_DIR`。

## 1. 功能

| 能力 | 说明 |
| --- | --- |
| 单文件交付 | 前端构建产物由 `go:embed` 编进二进制，部署只需要二进制与数据目录 |
| 口令解锁 | 口令写在信件文件里，`POST /api/auth` 通过后签发 30 天无状态会话；改口令会让旧会话立刻失效 |
| 热加载 | 每 5 秒比对一次信件内容指纹，改完保存即生效，无需重启 |
| 附件保护 | 头像与音乐以 1 小时有效的签名链接下发，猜到文件名也取不到 |
| 交互 | LCD 信号与频谱动效、出纸与拖动、背景音乐、移动端震动 |
| 双语 | 界面与接口文案跟随浏览器语言，`Accept-Language` 同步到后端 |

## 2. 目录

~~~text
web-letter/
├── main.go                 # 环境变量 → 应用容器 → 路由 → 监听与停机
├── web.go                  # //go:embed all:frontend/dist
├── api/                    # HTTP 层：路由、中间件、探针、认证与信件接口
├── app/                    # 用例层：热加载、口令校验、签名链接
├── core/                   # 纯逻辑：信件解析、Argon2id 摘要、会话、签名 URL
├── httpx/                  # JSON 响应、错误渲染、客户端 IP
├── i18n/                   # 后端文案 zh-cn / en-us
├── internal/testenv/       # 临时 DATA_DIR 与现成测试服务
├── frontend/               # Vue 3 + Vite + TypeScript，产物 frontend/dist
├── docs/                   # 截图
├── Dockerfile
└── web-letter.container    # Quadlet 单元
~~~

## 3. 数据目录

`DATA_DIR`（默认 `/data`）就是全部状态：

~~~text
<DATA_DIR>/
├── letter        # 信件：头部 + 正文
└── files/        # 头像、音乐等附件
~~~

`letter` 的格式：

~~~text
TITLE:给未来的信
SIGN:一个路人
AVATAR:avatar.jpg
MUSIC:music.mp3
PASSCODE:换成你自己的口令

第一段正文。

第二段正文。
~~~

- 第一个空行之前是头部，之后是正文；正文逐行去掉首尾空白、丢弃空行。
- `AVATAR` 与 `MUSIC` 相对 `files/`；`AVATAR` 还可写 `data:`，两者都可写外部 `https://…`；留空则不显示、不播放。
- `PASSCODE` 必填，缺了它整封信会被拒绝加载。
- 数据目录在启动时收紧为 `0700`；信件文件每次成功加载时收紧为 `0600`。

## 4. 环境变量

| 变量名 | 默认值 | 说明 |
| --- | --- | --- |
| `HOST` | `0.0.0.0` | 监听地址，必须是合法 IP |
| `PORT` | `8080` | 监听端口，1–65535 |
| `DATA_DIR` | `/data` | 数据目录；必须已存在且可写 |
| `TZ` | 空（运行环境时区） | 设了必须是合法 IANA 地名，否则拒绝启动 |
| `TRUSTED_PROXIES` | `127.0.0.1/32,::1/128` | 可信反代段，决定是否采信 `X-Forwarded-For` |
| `MAX_AUTH_CONCURRENCY` | `32` | `/api/auth` 在途请求上限，1–4096 |
| `MAX_API_CONCURRENCY` | `128` | 其余 `/api/*` 在途上限，1–4096 |
| `MAX_STATIC_CONCURRENCY` | `64` | 页面与附件在途上限，1–4096 |
| `SESSION_SIGNING_KEY` | 随机生成 | 会话 HMAC 密钥，32–64 位字母数字下划线；不设置则重启后旧会话全部失效 |
| `URL_SIGNATURE_KEY` | 随机生成 | 附件链接签名密钥，32–64 位字母数字下划线；不设置则重启后旧链接失效 |
| `READYZ_TOKEN` | 空 | 非空时 `/readyz` 必须带 `?token=` |
| `GOMEMLIMIT` | 空 | Go 运行时直接读取，应用不解析 |

密钥只放在部署侧的 `~/.env.web-letter`，不进仓库。

## 5. 本地运行

~~~bash
# 数据目录必须已经存在
DATA_DIR=./sample-data PORT=18080 go run .

# 另开一个终端跑前端；Vite 把 /api 与 /files 代理到 127.0.0.1:8080
cd frontend && pnpm install && pnpm dev
~~~

## 6. 检查与构建

~~~bash
gofmt -l . && go vet ./... && go test ./...
(cd frontend && pnpm typecheck && pnpm lint && pnpm format:check && pnpm build)

CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
  go build -ldflags "-w -s -X main.version=v2026.12.11-1" -trimpath \
  -o dist/web-letter-v2026.12.11-1-linux-amd64 .
~~~

四端产物为 `linux` / `windows` × `amd64` / `arm64`，均静态链接。

## 7. 部署

`web-letter.container` 是 Quadlet 单元：镜像 `ghcr.io/hm-service/web-letter`，变量与 Secret 从 `~/.env.web-letter` 读取，
数据在 `web-letter-data` 卷的 `/data`。运行时是 distroless，容器内没有健康检查命令，
探针由编排层用 HTTP 打 `/livez` 与 `/readyz`。

## 8. 截图

![信封界面](docs/screenshot-idle.png)

![信纸内容](docs/screenshot-letter.png)
