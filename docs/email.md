# 邮箱注册与账号恢复

## 本地调试

先执行 `go run ./cmd/zelior migrate` 升级到 00041。以下 PowerShell 命令只用于本机调试。已有同名 Mailpit 容器时，直接启动或复用它。

```powershell
docker run -d --name zelior-dev-mailpit --cap-drop ALL --security-opt no-new-privileges -p 127.0.0.1:1025:1025 -p 127.0.0.1:8025:8025 axllent/mailpit@sha256:1f1a10999bb1ff72519f4d2693b1e08d878dd90f3beeb6abb5ecf1889f960721
$env:ZELIOR_ACTIVE="local"
$env:ZELIOR_SMTP_ADDR="127.0.0.1:1025"
$env:ZELIOR_SMTP_FROM="zelior@localhost.test"
$env:ZELIOR_SMTP_MODE="local"
go run -tags devdocs ./cmd/zelior
```

另开终端运行 `pnpm --dir frontend dev`。在[管理端](http://localhost:5173)用超级管理员登录，进入参数管理，将 `sys.user.register.enabled` 改为是。在数据字典中维护 `sys_email_domain`，值填域名，标签可带 @。用隐私窗口访问登录页，选择注册账号，从[本地收件箱](http://127.0.0.1:8025)读取验证码。收件箱会捕获所有发信，本机其他用户也可能读到邮件，仅用于开发账号。不要将此收件箱暴露到公网。调试后可执行 `docker stop zelior-dev-mailpit`。

## 部署

将 SMTP 配置注入进程环境或部署目录的私有 .env。使用包含本次迁移和服务的镜像。全部留空时邮件功能关闭。请勿将凭据提交到仓库或放入系统参数。

| 环境变量 | 用途 |
| --- | --- |
| ZELIOR_SMTP_ADDR | SMTP 主机与端口，例如 smtp.example.org:587 |
| ZELIOR_SMTP_FROM | 允许发信的邮箱地址 |
| ZELIOR_SMTP_MODE | 默认 starttls，要求升级 TLS。隐式 TLS 用 tls，通常为 465 端口。local 仅允许开发环境的回环 IP 且不得带认证凭据 |
| ZELIOR_SMTP_USERNAME、ZELIOR_SMTP_PASSWORD | 同时填写或同时留空。认证使用 SMTP PLAIN，使用邮箱服务商签发的授权码 |

## 业务规则

| 参数 | 默认值 | 约束 |
| --- | --- | --- |
| sys.user.register.enabled | false | 只控制自助注册，关闭后已发送的注册验证码也不能提交 |
| sys.user.register.role | REGISTERED_USER | 仅接受启用、无菜单授权的非超级管理员角色。角色失效时停止注册，不会给历史账号改角色 |
| sys.email.code.ttl | 300 | 有效期 60 到 900 秒 |
| sys.email.code.interval | 60 | 同一邮箱所有用途共用 30 到 300 秒重发间隔 |

只有超级管理员能修改这四项参数。验证码 6 位，最多尝试 5 次。同一小时计数窗口内，按邮箱、来源 IP 和实例共享 Redis 前缀分别限制为 10、60、1000 次。邮件投递失败会撤销本次验证码和冷却，保留限流计数。验证码一经验证即消费，后续写入冲突须重新申请。

- 通过 `GET /api/v1/auth/email-options` 获取可用状态和注册后缀。注册后缀选项使用字典缓存，提交时再检查数据库。注册和找回分别向 `POST /api/v1/auth/email-code` 提交 email 与 purpose（register 或 recover），然后向 `/api/v1/auth/register` 或 `/api/v1/auth/recover` 提交 email、code、password。注册还需 username。成功均返回 204。
- 历史资料邮箱默认未验证，允许保留历史重复值。已验证邮箱按小写唯一。账号登录优先匹配已有同名账号。找回只对启用、已验证、无需激活的用户生效，不受注册开关或后缀停用影响。重置密码会撤销旧会话。
- 个人资料通过 `POST /api/v1/me/email-code` 申请绑定验证码。修改或验证邮箱时向 `PATCH /api/v1/me` 提交 email、email_code 和 current_password。清空时只需 email 为空和当前密码。不要把旧邮箱当作已验证凭据。
- 管理员创建账号可传 invite_email，邮件只传激活码，不自动绑定收件邮箱。重置普通用户密码后向已验证邮箱发送激活码。邮件发送成功时激活码仅交付至收件箱。未使用邮件或发送失败时，管理员可通过私密渠道手动交付。用户在登录页选择激活账号，填写账号、激活码和个人密码。凭证 24 小时内有效，重新签发立即作废旧码。从 00039 或更早版本升级时，旧的未用激活码须由管理员通过重置密码重新签发。
- `internal/mail.Sender` 负责单收件人文本邮件。新增验证码场景通过 `internal/verification.Service` 的 Issue 和 Consume 接口接入，使用独立用途、规范化目标和服务端生成的账号状态标识。Redis 只保存带密钥的摘要、次数和到期时间。验证码与凭据不可写入日志。

升级前备份数据库。需要回退时先停止新服务，恢复迁移前备份并切回配套版本。跨版本混用旧资料写入接口可能破坏已验证邮箱的可信状态。
