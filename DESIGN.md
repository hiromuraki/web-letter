# DESIGN

一封信的网页贺卡：前端是一台传真机，输入口令后把信纸吐出来。交付物是单个静态二进制，状态只有数据目录。

## 1. 页面

单页两层：底部传真机（LCD、状态灯、接收 / 重置）与上方出纸口（信纸）。页面文案走 `frontend/i18n/*.lang`，语言取浏览器（`zh` 开头为中文，其余英文）。

| 状态 | 机器 | 信纸 |
| --- | --- | --- |
| `idle` | 屏幕可输入，接收可用 | 完全藏在出纸口下 |
| `capturing` | 屏幕滚动「信号传输」帧，两键禁用，灯黄 | 不动 |
| `ready` | 屏幕滚动频谱帧，灯绿 | 头部升起 15%，1 秒后出现「向上拉动」提示 |
| `error` | 屏幕显示短错误文案，灯红 | 不动 |

解锁流程：点击接收 → 等 1 秒 → `POST /api/auth` → `GET /api/letter` → 等 1 秒 → 渲染信纸并切到 `ready` →
信纸 2 秒升起 → 等 1 秒 → 播放背景音乐。拖动信纸只在 `ready` 后生效，位移限制在 0–85%。

## 2. 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `POST` | `/api/auth` | `{"passCode"}` 换 `{"ok":true,"token"}`；成功与失败都至少 1 秒 + 0–200 ms 抖动 |
| `GET` | `/api/letter` | 需 `Authorization: Bearer <会话>`；返回标题、正文、署名与两个签名链接 |
| `GET` | `/files/<path>?sig=&exp=` | 附件；签名覆盖 `v1|GET|path|exp`，有效期 1 小时 |
| `GET` | `/livez` | 进程活着就 200，不记日志，不设闸门 |
| `GET` | `/readyz` | 信件已载入、数据目录可写、权限正确、入口文件在二进制里；可带 `?token=` |
| `GET` | `/`、其余路径 | 前端静态文件；`assets/` 长缓存，入口 `no-cache`，像导航的路径回退到入口 |

- 错误响应统一 `{"code": "…", "detail": "…"}`；`code` 供前端分支，`detail` 按 `Accept-Language` 渲染，响应头带 `Content-Language` 与 `Vary: Accept-Language`。
- 口令错 `401`（`AUTH_PASSCODE_INVALID`）、没带会话 `401`（`UNAUTHORIZED`）、签名错 `403`（`FILES_SIGNATURE_INVALID`）、
  链接过期 `403`（`FILES_URL_EXPIRED`）、请求体过大 `413`、没有可用信件 `503`（`LETTER_UNAVAILABLE`）。
- `/api/*` 请求体上限 4 KiB（认证是唯一带请求体的接口）；`/api/` 下未注册的路径回 404 JSON，不落到单页回退。
- 静态产物的文件名带内容哈希，`assets/` 下可以长期缓存；入口文件每次回源。

## 3. 数据

~~~text
<DATA_DIR>/
├── letter        # 头部 + 正文；文件即唯一真相
└── files/        # 附件目录，按信件里的相对路径取
~~~

- 头部是 `TITLE:` / `SIGN:` / `AVATAR:` / `MUSIC:` / `PASSCODE:` 五个键，第一个空行之后是正文；
  正文逐行去首尾空白、丢弃空行，用换行拼接。`PASSCODE` 为空视为信件无效。
- 服务每 5 秒读一次信件并比对内容指纹，变了才重新解析；解析失败保留旧内容、`/readyz` 报未就绪，同一份坏内容只记一次日志。
- 无数据库、无其他状态文件；`/readyz` 在数据目录写一个带随机后缀的探针文件再删除，确认目录可写。
- 启动时收紧数据目录为 `0700`；信件文件在每次成功加载时收紧为 `0600`。Unix 上 `/readyz` 持续断言这两项，Windows 跳过。

## 4. 环境变量

见 `README.md` 第 4 节，两处保持同步。

## 5. 安全模型

- **口令**：认证步骤拿请求里的口令与内存中的 Argon2id 摘要比较（`m=19456, t=2, p=1`），摘要之外的明文口令不留在进程里；
  同时最多 4 个摘要计算，避免并发认证把内存打满。
- **认证延迟**：`/api/auth` 无论成败都补足到 1 秒 + 0–200 ms 抖动，快慢里读不出口令对错；审计日志只记客户端 IP 与结果。
- **会话**：无状态 HMAC token `<base64url(exp|nonce)>.<base64url(HMAC-SHA256(key, "v1|" + 口令绑定值 + "|" + 前段))>`，有效期 30 天；
  先验签再看过期。绑定值是口令的 HMAC，改口令即让旧会话全部失效；服务端不存会话，因此没有逐条吊销或登出，
  换 `SESSION_SIGNING_KEY` 等于让所有会话同时失效。
- **附件**：只有签名覆盖的 `/files/` 路径可读；签名校验通过后才碰文件系统。头像、音乐不需要再带会话，链接到期即失效。
- **响应头**：默认 `X-Content-Type-Options: nosniff`、`Referrer-Policy: no-referrer`、`X-Frame-Options: DENY`，
  以及一条收紧的 CSP：脚本与样式只允许同源，`style-src` 保留 `'unsafe-inline'` 供信纸的动态 `transform`，
  `img-src` 放行同源、`data:` 与外部 `https:`，`media-src` 放行同源与外部 `https:`，以支持信件里写外部头像或音乐地址。
- **并发闸门**：四组独立信号量——认证 32、业务接口 128、静态与附件 64、`/readyz` 固定 4；满了立刻 503 + `Retry-After`，不排队。
- **凭据不落日志**：访问日志只记 path，不记 query；口令、会话与签名参数都不进日志；`SESSION_SIGNING_KEY` / `URL_SIGNATURE_KEY` / `READYZ_TOKEN` 读进内存后立刻从环境变量里抹掉。

## 6. i18n

- 后端文案在 `i18n/zh-cn.lang`、`i18n/en-us.lang`，前端在 `frontend/i18n/zh-cn.lang`、`frontend/i18n/en-us.lang`；都是 JSON，键是点号分层符号名。
- 语言由 `?lang=` 或 `Accept-Language` 按 q 值协商，`zh` 前缀归 `zh-cn`、`en` 前缀归 `en-us`，都不认识就用 `zh-cn`。
- 未配置的键原样返回键名，没有回退；前端在构建期检查两张表键集合一致。
- 前端把错误码映射成 LCD 上的短文案（`AUTH_PASSCODE_INVALID` → 口令无效），未知错误退回到截断后的 `detail`。

## 7. 构建、测试与发版

- 工具链固定：Go 1.27.5（`go.mod` 与镜像）、Node 26.15.0、pnpm 12.28.0（`package.json` 的 `packageManager`、镜像与 CI 三处一致）。
- 新增依赖只有 `golang.org/x/crypto/argon2`。
- 前端 `pnpm build` 产物 `frontend/dist` 由 `go:embed` 编进二进制；镜像在 Node 阶段构建前端，`COPY --from` 交给 Go 阶段。
- 静态检查：`gofmt -l .`、`go vet`、`go test`，前端 `typecheck` / `lint` / `format:check`；push 到 main 只跑这些检查，不构镜像。
- 发版：tag 推送触发 Release，构建四端二进制（`CGO_ENABLED=0`、`-trimpath`、`-ldflags "-w -s -X main.version=…"`）与多架构镜像（版本 tag + `latest`，推 GHCR 与 ACR），最后创建 GitHub Release。
- 版本号 `vYYYY.MM.DD-x` 只来自 tag 或手动输入；本地构建为 `dev`，启动日志里的 `version` 可见。

## 8. 部署

- `web-letter.container` 是 Quadlet 单元：只读根文件系统、`NoNewPrivileges`、丢弃全部 capabilities、`Memory=256M`，
  变量与 Secret 从 `~/.env.web-letter` 读取，数据挂 `web-letter-data` 卷到 `/data`。
- 运行时是 `gcr.io/distroless/static-debian13`，没有 shell 与探针命令；`/livez`、`/readyz` 由编排层用 HTTP 打。
- `TZ` 不设默认值：容器内没有 `/etc/localtime` 就是 UTC，需要本地时间就在环境文件里显式给 `Asia/Shanghai`；
  名字写错会拒绝启动，避免日志时间悄悄变成 UTC。
