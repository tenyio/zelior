# Zelior Docker 生产部署

当前发布镜像为 `tenyon/zelior:0.0.3`。它包含 Go 服务、前端静态资源和 PostgreSQL 迁移。启动时先在 PostgreSQL 迁移锁下应用待执行的迁移，再由同一个容器在 `8090` 提供首页、同源 API 和健康探针。PostgreSQL 和 Redis 使用现有实例。

## 配置

将 PostgreSQL 和 Redis 接入现有 Docker 网络。首次配置时，将 [`.env.example`](.env.example) 复制为与 `compose.yaml` 同目录的 `.env`，填写下列环境变量。数据库应专用于 Zelior，地址使用中间件在该网络的服务名和容器端口。

| 变量 | 用途 |
| --- | --- |
| `ZELIOR_IMAGE` | 可选，默认 `tenyon/zelior:0.0.3`，也可填写带仓库地址的完整镜像标签 |
| `ZELIOR_DATA_NETWORK` | PostgreSQL 和 Redis 所在的外部 Docker 网络 |
| `ZELIOR_DATABASE_URL` | PostgreSQL 连接串 |
| `ZELIOR_JWT_SECRET` | 至少 32 字节的随机签名密钥，同时用于派生凭据加密密钥，各实例保持一致并单独备份 |
| `ZELIOR_REDIS_ADDR` | Redis 地址，例如 `redis:6379` |
| `ZELIOR_REDIS_DB` | Redis 逻辑库编号，默认 `0`，须在目标 Redis 实例配置的范围内 |
| `ZELIOR_REDIS_PASSWORD` | Redis 密码，按实例配置填写 |
| `ZELIOR_CACHE_BACKEND` | 可缓存的系统设置、自定义参数和字典的缓存后端，默认 `redis`，单实例可选 `memory` |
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

会话、限流和开放平台短期状态使用配置的 Redis 逻辑库。切换逻辑库后，用户需要重新登录。

可缓存的系统设置、自定义参数和数据字典在服务启动后从 PostgreSQL 预热到所选缓存后端，正常值在 27 至 30 秒内随机过期。`memory` 模式每个实例独立持有缓存，`redis` 模式通过同一 Redis 逻辑库共享缓存，对应的键以 `zelior:cache:` 开头。切换后端后需重启服务。

## GitHub 发布

在 `tenyio/zelior` 的 Actions Secrets 中配置 `DOCKERHUB_TOKEN`，使用 Docker Hub 账号 `tenyon` 的专用读写令牌。在 GitHub Releases 从已验证的 main 提交发布正式版或 Beta 版。标题只填版本号，Git 标签保留前缀 `v`。例如标题 `0.0.3` 对应标签 `v0.0.3`，标题 `0.0.3-beta.2` 对应标签 `v0.0.3-beta.2`。

[Build](https://github.com/tenyio/zelior/actions/workflows/docker.yml) 在发布和手动检查时构建 Linux amd64 镜像，检查非 root 用户并用 Trivy 扫描。发现高危、严重漏洞或扫描失败时停止发布。

| GitHub Release | Docker Hub 标签 | 更新 `latest` |
| --- | --- | --- |
| 正式版 `vX.Y.Z` | `tenyon/zelior:X.Y.Z` | 仅 GitHub 最新正式版 |
| 标记为预发布的 `vX.Y.Z-beta.N` | `tenyon/zelior:X.Y.Z-beta.N` | 否 |

`main` 的 Verify 也会调用同一工作流，只构建并检查镜像运行用户，不登录 Docker Hub。镜像构建共用 BuildKit 的 GitHub Actions 层缓存。

其他预发布版跳过。测试 Beta 时请显式指定版本，例如 `docker pull tenyon/zelior:0.0.3-beta.1`。Compose 部署可设置 `ZELIOR_IMAGE=tenyon/zelior:0.0.3-beta.1`，默认仍使用稳定版。

需要补发已发布的 Beta 镜像时，在 Build 的 **Run workflow** 中选择 `main`，在 `beta_tag` 填写完整标签，例如 `v0.0.3-beta.1`。工作流核对 GitHub 预发布状态，从该标签重新构建和检查，只推送对应版本。留空则仅构建和检查 main，不推送镜像。

发布前记录原镜像摘要。回滚时将 `ZELIOR_IMAGE` 设为 `tenyon/zelior@sha256:原摘要` 并重新部署，先确认数据库迁移向后兼容。重跑正式版工作流会重新推送版本标签。

## 构建与启动

在构建机的仓库根目录执行以下命令。示例使用 `0.0.3`，自行构建其他版本时请同时修改镜像标签和 `ZELIOR_VERSION` 构建参数。构建目标架构需要与服务器匹配。运行镜像使用 `scratch`，Docker 健康检查通过 `zelior healthcheck` 请求本机 `/health/ready`。

Go 和 Node 构建阶段固定了基础镜像摘要，已有相同内容时可复用本地缓存。升级构建环境时同步核对版本与镜像摘要。发布前对实际目标平台运行 `govulncheck ./cmd/zelior`、`pnpm --dir frontend audit` 和下方镜像扫描。扫描失败或无法连接漏洞库时先核实原因。

```sh
docker build -f deploy/Dockerfile --build-arg ZELIOR_VERSION=0.0.3 -t tenyon/zelior:0.0.3 .
mkdir -p deploy/artifacts
docker scout cves local://tenyon/zelior:0.0.3 --exit-code
docker save --output deploy/artifacts/tenyon-zelior-0.0.3-linux-amd64.tar tenyon/zelior:0.0.3
```

将镜像归档、`deploy/compose.yaml` 和填好的 `deploy/.env` 放到服务器对应位置。升级时，将已有 `.env` 的 `ZELIOR_IMAGE` 更新为新镜像标签。如需改用其他配置文件，调整 `--env-file` 参数。在 Linux 服务器上先创建日志目录，并让容器的 UID 65532 拥有写权限。

```sh
docker load --input tenyon-zelior-0.0.3-linux-amd64.tar
sudo install -d -m 0750 -o 65532 -g 65532 deploy/logs
docker compose --env-file deploy/.env -f deploy/compose.yaml up --wait --wait-timeout 120
docker compose --env-file deploy/.env --file deploy/compose.yaml ps -a
```

基线 `00065_baseinit.sql` 支持空库、00033 至 00059 及 00061 至 00064 的升级。首次部署时，先在受限访问范围内完成超级管理员初始化，再开放域名。重启容器时，Go 会检查待执行的迁移并保留现有业务数据。

升级前核对[迁移历史与备份要求](../migrations/README.md)。Compose 使用只读根文件系统、移除所有 Linux capabilities 并禁止提权。`/app/logs` 必须单独挂载可写目录，部署前检查 UID 65532 的写权限。已有 `.env` 指定的镜像优先于默认标签。

Zelior 容器应处于 `healthy`。通过域名验证首页、`/console` 和 `/uc/messages` 刷新、`/api/v1/setup/status` 和 `/health/ready`。访问 `/swagger/index.html` 与 `/swagger/doc.json` 均应返回 `404`。

生产镜像默认使用 `ZELIOR_ACTIVE=prod`，标准 Go 构建排除了 Swagger。前端页面回退也保留 `/swagger/` 的 `404` 行为。本地接口联调使用带 `devdocs` 标签的宿主机开发进程，并设置 `active = "local"` 或 `active = "dev"`。

### 0.0.3 页面地址变更

控制台使用 `/console`，个人中心使用 `/uc`。旧页面地址不再跳转，请更新收藏夹、站点菜单、快捷导航和底部链接。升级前核对 `site_attachment.public_path` 中与新页面同名的无扩展名附件。图片和下载请求仍能按原路径读取。在浏览器地址栏直接访问同名地址会进入页面，需重新复制附件分享链接或在站内附件地址加上 `?attachment=1`。新上传不能占用这些页面地址。

### 00065 系统设置与自定义参数升级及回退

1. 停止所有旧版实例的写入，备份 PostgreSQL（例如 `pg_dump -Fc`）、附件和配置密钥。保留旧镜像与备份，在隔离空库中试恢复并核对设置。新旧版本的配置和凭据存储不同，不能混跑。所有实例沿用原 `ZELIOR_JWT_SECRET`。使用过独立存储密钥的部署请先按[凭据升级说明](../docs/email.md)处理旧密文，再移除旧环境变量 `ZELIOR_STORAGE_KEY` 和 TOML 的 `attachments.storage_key`。遗留的 TOML 字段会导致配置校验失败。
2. 启动新版执行迁移。核对 `sys_config` 中的 `site/home_enabled`、`theme` 和 `console` 各组，以及访客首页、登录页和主题编辑器。未保存过的主题沿用内置默认值。检查 `attachment/upload`、`notification`、`user/registration`、`auth` 和 `console/basic` 的设置，验证上传、注册、通知渠道的密钥状态以及设置保存后的缓存更新。确认 `/console/parameters` 只显示自定义参数，普通参数管理员无法访问 `/console/system-settings`。依赖旧参数接口读取内置项的客户端需改用超级管理员设置接口。
3. 如需回退，停新版，另存升级后的数据。将升级前备份用 `pg_restore --exit-on-error` 恢复到另一个空库，配套原附件、密钥和干净的独立 Redis，再用旧镜像指向恢复库。检查登录、角色、主题和附件后切换流量。恢复点之后的写入需另行核对和补录。禁止直接将旧镜像接到 00065 库或修改 Goose 版本号。

### 仅限 00062 同基线的 0.0.2 与 0.0.3 Beta 版首页兼容性

`0.0.2`、`0.0.3-beta.1` 和 `0.0.3-beta.2` 均使用基线 `00062`。升级前备份数据库、附件和配置密钥，另存 `ui.home_theme` 的当前值。升级时沿用数据库、Redis、密钥和附件目录，仅切换应用镜像。旧主题没有 `enabled`，升级后首页默认关闭，配色、导航和底部信息仍会保留。需要公开首页时，在「外观 → 主题」开启并保存。

**回退到 0.0.2 前，确保 `ui.home_theme` 不包含顶层 `enabled` 字段。** 旧版不识别该字段，即使值是 `false`，也会显示默认配色并导致主题编辑器无法加载。旧版始终展示公开首页，如需保持关闭，请先限制公开访问。

1. 使用已发布的 `0.0.3-beta.1` 时，单纯关闭开关仍会写入 `enabled: false`。请用超级管理员在「参数管理」查找 `ui.home_theme`，备份当前值后仅移除顶层 `enabled` 键值及相应逗号，保留其余 JSON 并保存。没有该参数或字段时无需修改。如果已退回 `0.0.2`，也可在旧版参数管理中完成同样的修复。
2. 使用 `0.0.3-beta.2` 的「外观 → 主题」编辑器时，关闭首页并保存即可。若已处于关闭状态且“保存”按钮可用，直接保存一次。请勿用“恢复默认”代替此操作。
3. 在受限访问下启动 `0.0.2`，检查健康状态、访客首页、主题编辑器、主菜单和附件链接。重新升级后，如需恢复原先开启的状态，请再次打开开关。不要为恢复单个设置而覆盖升级后的其他业务数据。

## 系统日志

系统日志按北京时间归档为 `logs/server-YYYY-MM-DD.log` 和 `logs/error-YYYY-MM-DD.log`，采用 JSON 行格式。普通运行和访问日志写入 `server`，错误级别和 HTTP 5xx 写入 `error`。服务启动及跨日写入时清理超过保留天数的归档。

宿主机直跑时可在 `configs/config.local.toml` 的 `[log]` 下设置 `retention_days`。Docker Compose 将 `/app/logs` 挂载到 `compose.yaml` 同目录的 `logs/`，重建容器后日志仍保留。两类日志也继续输出到容器控制台，可用 `docker compose logs zelior` 查看。

## 附件和通知

生产 Compose 只启动 Zelior，使用已有 PostgreSQL 和 Redis。本地附件无需对象存储。需要 S3 时在「附件库 → 存储策略」配置，需要发邮件时在「设置 → 通知设置」配置外部 SMTP。旧部署如果沿用服务器邮件配置，应在切换 Compose 前将发信设置保存至控制台并测试，否则新容器将无法发信。


Compose 将本地附件持久化到 attachments 卷，并为大文件上传提供临时空间。S3 策略必须在控制台配置连接。无需预先登记 Endpoint，请单独备份用于派生凭据密钥的 `ZELIOR_JWT_SECRET`，详见[存储配置](../docs/content.md)。所有附件均可公开下载，桶保持私有。备份数据库时同步备份本地卷和桶内对象。详见[附件与站点菜单](../docs/content.md)。
