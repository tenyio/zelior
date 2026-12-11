# Zelior 统一登录示例

使用 Node.js 24，无需安装第三方依赖。桌面示例用 CLI 模拟原生 App，启动系统浏览器并接收动态端口回调。Web 示例在自己的服务端完成换码和资料查询。两端都申请 `openid profile`。

## 本地联调

先确认 Zelior 发行方正在运行，默认地址是 `http://127.0.0.1:8090`。在应用管理中登记以下客户端。已登记的本地测试应用可以直接使用旁边的 `.env.local`，新环境从 `.env.example` 复制并填写。

| 客户端 | 登记的回调地址 | 配置 |
| --- | --- | --- |
| 桌面 App | `http://127.0.0.1/oauth/callback` | `ZELIOR_DESKTOP_CLIENT_ID` |
| Web 服务端 | `http://127.0.0.1:5181/auth/callback` | `ZELIOR_WEB_CLIENT_ID` 与 `ZELIOR_WEB_CLIENT_SECRET` |

从仓库根目录启动 Web 示例，然后打开 [http://127.0.0.1:5181](http://127.0.0.1:5181) 并点击「使用 Zelior 登录」。

```powershell
node --env-file=examples/open-platform/.env.local examples/open-platform/web.mjs
```

在另一个终端运行桌面示例。程序默认打开系统浏览器，终端也会打印授权地址。用同一个浏览器登录两端，可复用 Zelior 登录会话。首次授权每个客户端时分别确认。两端登录成功后比较显示的 `sub`，同一 Zelior 用户应得到相同的值。

```powershell
node --env-file=examples/open-platform/.env.local examples/open-platform/desktop.mjs
```

如果希望手动复制授权地址，加上 `--no-open`。如需替换 Web 端口，设置 `ZELIOR_EXAMPLE_WEB_PORT`，并同步更新 Web 客户端登记的回调。

## 示例实现

- `desktop.mjs` 在回环接口监听动态端口，打开系统浏览器，并在终端打印用户资料。CLI 展示结果后撤销该次授权。
- `web.mjs` 通过固定回调处理登录，浏览器只有本地会话 Cookie，密钥和令牌由服务端保管。点击退出时撤销当前应用授权。
- `oidc.mjs` 演示发现端点、PKCE、`state` 与 `nonce` 校验、JWKS 签名验证、UserInfo 和令牌撤销。

示例仅监听本地回环地址，Web 会话驻留内存且最多保留 5 分钟。正式应用按平台指南配置 HTTPS、会话持久化、桌面安全凭据存储和令牌轮换。 [开放平台接入指南](../../_docs/开放平台接入指南.md)
