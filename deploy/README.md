# Zelior Docker 生产部署

`compose.yaml` 构建一个 `zelior:local` 镜像。Compose 用同一个镜像执行一次 PostgreSQL 迁移，随后启动 Zelior 服务。Go 在 `8090` 提供首页、前端静态资源、同源 API 和健康探针。

## 配置

将 PostgreSQL 和 Redis 接入现有 Docker 网络。在 `deploy/` 下创建 `.env.production`，填写下列环境变量。数据库应专用于 Zelior，地址使用中间件在该网络的服务名和容器端口。

| 变量 | 用途 |
| --- | --- |
| `ZELIOR_DATA_NETWORK` | PostgreSQL 和 Redis 所在的外部 Docker 网络 |
| `ZELIOR_DATABASE_URL` | PostgreSQL 连接串 |
| `ZELIOR_JWT_SECRET` | 至少 32 字节的随机签名密钥，重启时保持一致 |
| `ZELIOR_REDIS_ADDR` | Redis 地址，例如 `redis:6379` |
| `ZELIOR_REDIS_PASSWORD` | Redis 密码，按实例配置填写 |
| `ZELIOR_PUBLIC_ORIGIN` | 浏览器实际访问的完整源，例如 `https://admin.example.com` |
| `ZELIOR_HTTP_BIND`、`ZELIOR_HTTP_PORT` | 宿主机映射地址和端口，默认 `0.0.0.0:8090` |
| `ZELIOR_TRUSTED_PROXIES` | 可选。Go 服务实际看到的可信反代地址或网段，多个值用逗号分隔 |
| `ZELIOR_AUDIT_LOGIN_RETENTION_DAYS` | 登录日志保留天数，默认 90，设为 0 停止清理 |
| `ZELIOR_AUDIT_OPERATION_RETENTION_DAYS` | 操作日志保留天数，默认 180，设为 0 停止清理 |
| `ZELIOR_LOG_RETENTION_DAYS` | 系统日志保留天数，包含当天，默认 7，设为 0 停止自动清理 |
| `ZELIOR_API_RATE_WINDOW` | 通用 API 配额窗口，默认 `1m` |
| `ZELIOR_API_RATE_IP_LIMIT` | 每个来源 IP 在窗口内的总请求配额，默认 600 |
| `ZELIOR_API_RATE_USER_ROUTE_LIMIT` | 每个登录用户在同一方法和路由模板上的窗口配额，默认 120 |

在现有反向代理中把 `xx.com` 对应的整个站点转发到 `http://服务器IP:8090`，保留原始请求路径。若域名通过 HTTPS 访问，设置 `ZELIOR_PUBLIC_ORIGIN=https://xx.com`。反向代理负责 TLS，并提供可信的客户端地址转发头。

## 构建与启动

在仓库根目录执行以下命令。启动脚本默认读取 `deploy/.env.production`，也可以通过第一个参数指定配置文件路径。

```sh
sh deploy/scripts/up.sh
docker compose --env-file deploy/.env.production --file deploy/compose.yaml ps -a
```

迁移容器应正常退出，Zelior 服务应处于 `healthy`。通过域名验证首页、`/workspace` 刷新、`/api/v1/setup/status` 和 `/health/ready`。访问 `/swagger/index.html` 与 `/swagger/doc.json` 均应返回 `404`。

生产镜像默认使用 `ZELIOR_ACTIVE=prod`，标准 Go 构建排除了 Swagger。前端页面回退也保留 `/swagger/` 的 `404` 行为。本地接口联调使用带 `devdocs` 标签的宿主机开发进程，并设置 `active = "local"` 或 `active = "dev"`。

## 系统日志

系统日志按北京时间归档为 `logs/server-YYYY-MM-DD.log` 和 `logs/error-YYYY-MM-DD.log`，采用 JSON 行格式。普通运行和访问日志写入 `server`，错误级别和 HTTP 5xx 写入 `error`。服务启动及跨日写入时清理超过保留天数的归档。

宿主机直跑时可在 `configs/config.local.toml` 的 `[log]` 下设置 `retention_days`。Docker Compose 将 `/app/logs` 挂载到命名卷 `zelior_logs`，重建容器后日志仍保留。两类日志也继续输出到容器控制台，可用 `docker compose logs zelior` 查看。
