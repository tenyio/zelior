# 开发验证

[Verify](https://github.com/tenyio/zelior/actions/workflows/verify.yml) 在 `dev` 和 `main` 上并行执行以下检查，最后由 `verify` 汇总所需任务的结果。分支验证不推送镜像。

- `backend` 运行 `node scripts/verify.mjs backend`。每次新建隔离的 PostgreSQL、Redis 和 MinIO，执行 Go 构建、vet、全部测试、迁移及 devdocs 路由契约。保留发布级必测用例和零跳过要求。
- `frontend` 运行 `node scripts/verify.mjs frontend`。执行工作流复用测试、前端行为测试、类型检查回归、lint 和生产构建，包含类型检查与分包大小检查。
- `main` 还并行调用 [Build](../.github/workflows/docker.yml) 构建 Linux amd64 镜像并检查非 root 用户。BuildKit 通过 GitHub Actions 缓存复用构建层。正式版、Beta 版和手动检查继续执行[发布流程](../deploy/README.md#github-发布)的镜像扫描。

两个分支推送相同提交时，按提交和任务串行核对前后端结果。仅当另一个分支的 Verify 推送记录具有相同 SHA 且对应任务和实际检查步骤均成功，才复用该结果。复用记录链接到原始任务，不再作为下一次复用依据。查询失败时本地执行该任务。手动重跑会重新执行所选任务。镜像构建独立于测试结果复用。

在仓库根目录运行。先按 [README](../README.md) 安装 Go、Node.js、pnpm 和前端依赖。历史对照见[验证基线](verification-baseline.md)。

| 命令 | 范围 |
| --- | --- |
| `node scripts/verify.mjs quick` | 默认 Go 测试、前端行为测试和类型检查 |
| `node scripts/verify.mjs standard` | Go 构建、vet、默认测试、devdocs 路由契约、前端行为测试、类型检查回归、lint、含类型检查的生产构建 |
| `node scripts/verify.mjs release` | standard 加隔离服务集成测试、空库迁移和 Docker 镜像构建，不推送或部署 |

quick 和 standard 会从子进程环境中移除 `ZELIOR_TEST_*`，列出跳过的测试。release 要求默认测试中的认证流程、开放平台、参数、字典、监控与任务、Redis 跨实例失效、生产 Swagger 排除测试及 devdocs 契约测试都有明确通过记录，遇到跳过的测试即失败。各级遇到失败即停止，退出码 0 表示该级完成，1 表示失败，2 表示命令用法错误。

## 单项检查

`pnpm --dir frontend build` 在打包后检查 `dist/assets` 下的每个 JavaScript 分包。缺少 JS 产物或单个文件超过 500,000 字节（未 gzip 压缩）都会使构建失败。分支验证和正式发布的 Docker 构建共用这条命令。

```sh
go build ./...
go vet ./...
go test -count=1 ./...
go test -tags=devdocs -count=1 -run '^TestSwaggerRouteCoverage$' ./internal/httpapi
pnpm --dir frontend test
pnpm --dir frontend typecheck
pnpm --dir frontend test:typecheck
pnpm --dir frontend lint
pnpm --dir frontend build
```

直接调用 go test 会继承测试环境变量。集成测试会迁移和初始化数据库，每轮须使用新的隔离空库。测试账号需要在测试库内创建 schema 的权限。每个 HTTP 集成用例使用随机 schema 和 Redis 前缀，结束时删除自己创建的 schema。带 devdocs 的命令只执行管理 API 契约检查，避免重复初始化同一数据库。改动管理 API 注解时可执行 `go generate ./internal/httpapi` 并核对生成差异。

在隔离环境中可单独运行 `go test -count=1 -run ^TestParameters$ ./internal/httpapi`。其余独立入口为 `TestAuthenticationFlow`、`TestOpenApplicationCascade`、`TestOpenAuthorizationCodeRedis`、`TestDictionaries` 和 `TestMonitorAndJobs`。用 `go test -shuffle=on -count=1 ./internal/httpapi ./internal/core/cache` 检查顺序依赖。

前端行为测试使用 Node 24 自带的测试运行器和 TypeScript 类型擦除，模拟 fetch 验证开放平台请求。前端根 tsconfig 引用应用和 Vite 两个子项目。typecheck 通过构建模式遍历引用，test:typecheck 在临时目录为两个子项目各写入一处类型错误，要求当前检查命令同时报告两处 TS2322。

## 隔离发布验证

release 和 backend 需要临时 PostgreSQL、Redis 和 MinIO，MinIO 仅用于附件集成测试。测试 Compose 默认使用阿里云上的 `tenyon/minio`，可用 `ZELIOR_TEST_MINIO_IMAGE` 覆盖。按下方示例设置测试地址、桶名与临时凭据。按需配置 `ZELIOR_TEST_REDIS_PASSWORD`。仅使用可丢弃的隔离服务，脚本无法自动判断地址所属环境。

也可使用以下 PowerShell 示例。需要 Docker 引擎、Compose 和镜像访问权限。每次创建随机项目、临时存储和本机随机端口。请在新的 PowerShell 窗口执行，结束后关闭窗口。

```powershell
$ErrorActionPreference = 'Stop'
$project = 'zelior-test-' + [guid]::NewGuid().ToString('N')
$env:ZELIOR_TEST_PG_PASSWORD = [guid]::NewGuid().ToString('N')
$env:ZELIOR_TEST_MINIO_ACCESS_KEY = 'zelior-test'
$env:ZELIOR_TEST_MINIO_SECRET_KEY = [guid]::NewGuid().ToString('N')
$env:ZELIOR_TEST_MINIO_BUCKET = 'zelior-test'
$compose = @('compose', '-p', $project, '-f', 'scripts/compose.test.yaml', '-f', 'scripts/compose.minio-test.yaml')
try {
    docker @compose up -d --wait
    if ($LASTEXITCODE) { throw 'Cannot start test services' }
    $pg = docker @compose port postgres 5432
    $redis = docker @compose port redis 6379
    if (!$pg -or !$redis) { throw 'Missing test ports' }
    $env:ZELIOR_TEST_DATABASE_URL = "postgres://postgres:$($env:ZELIOR_TEST_PG_PASSWORD)@$pg/zelior_test?sslmode=disable"
    $env:ZELIOR_TEST_REDIS_ADDR = $redis
    $env:ZELIOR_TEST_REDIS_PASSWORD = ''
    $env:ZELIOR_TEST_MINIO_ENDPOINT = "http://$(docker @compose port minio 9000)"
    node scripts/verify.mjs release
    if ($LASTEXITCODE) { throw 'Release verification failed' }
} finally {
    docker @compose down
}
```

镜像构建验证仅使用本地 Docker 构建器，不验证线上部署、已有数据库升级或完整 OIDC 互操作性。
