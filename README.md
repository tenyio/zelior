# Zelior 开放平台

Zelior 是面向团队的开放平台管理端，提供用户、角色和权限管理，以及附件库、站点菜单、参数、字典、审计日志、服务监控和定时任务。后端使用 Go、Gin、PostgreSQL 与 Redis，前端使用 React、Vite 和 shadcn/ui。

附件默认公开访问，本地和 MinIO 可同时启用。站点菜单与控制台权限分开管理。详见[附件与站点菜单](docs/content.md)。

## 本地开发

短信登录、手机号注册、邮箱注册、密码找回和本地邮件调试见[账号验证与通知设置](docs/email.md)。

安装 Go、Node.js 和 pnpm。版本参考 [Go 模块](go.mod) 和 [Dockerfile](deploy/Dockerfile)。准备专用于 Zelior 的 PostgreSQL 数据库和可用的 Redis，将连接信息和至少 32 字节的随机签名密钥填入 `configs/config.local.toml`。

```toml
active = "local"

[database]
url = "postgres://USER:PASSWORD@127.0.0.1:5432/zelior?sslmode=disable"

[redis]
address = "127.0.0.1:6379"
password = ""
db = 0

[auth]
jwt_secret = ""
```

`[redis].db` 默认是 `0`，也可用 `ZELIOR_REDIS_DB` 覆盖。`configs/config.local.toml` 由 Git 忽略。

可缓存的系统设置、自定义参数和数据字典通过 `[cache].backend` 选择单一缓存后端，默认 `redis`，单实例可显式设为 `memory`。环境变量 `ZELIOR_CACHE_BACKEND` 可覆盖此配置。会话、限流和开放平台短期状态使用 Redis。

新模块接入前请阅读[业务缓存设计与接入](_docs/缓存设计.md)，性能对照和回滚步骤见[缓存对照测试](docs/cache-trials.md)。

```sh
go run ./cmd/zelior migrate
go run -tags devdocs ./cmd/zelior
```

在另一个终端启动前端，再打开 [http://localhost:5173](http://localhost:5173) 完成首次管理员初始化。

```sh
pnpm --dir frontend install --frozen-lockfile
pnpm --dir frontend dev
```

## Docker 部署

镜像 `tenyon/zelior:0.0.2` 在 `8090` 提供前端和同源 API，启动时自动执行迁移。生产环境使用现有 PostgreSQL 和 Redis，并关闭 Swagger。

```sh
docker build -f deploy/Dockerfile --build-arg ZELIOR_VERSION=0.0.2 -t tenyon/zelior:0.0.2 .
cp -n deploy/.env.example deploy/.env
# 编辑 deploy/.env 后准备日志目录并启动。
sudo install -d -m 0750 -o 65532 -g 65532 deploy/logs
docker compose --env-file deploy/.env -f deploy/compose.yaml up --wait --wait-timeout 120
```

环境变量、离线加载和反代配置见 [部署说明](deploy/README.md)。首版使用新建的 Zelior 空库。

## 验证

```sh
node scripts/verify.mjs quick
node scripts/verify.mjs standard
```

日常开发选 quick，提交前选 standard。发布前用 release 验证隔离空库迁移、认证、Redis 与镜像构建。各级检查范围、单项命令和隔离服务启动步骤见[开发验证](docs/development.md)。

## 许可证

Zelior 源代码以 [MIT 许可证](LICENSE) 发布。第三方组件和区划数据保留各自的许可与署名，详见 [第三方声明](THIRD_PARTY_NOTICES.md)。
