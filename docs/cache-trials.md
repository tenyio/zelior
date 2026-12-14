# 缓存对照测试与回滚

2026-12-14，在 Windows 本机使用 Go 1.27.5、Docker Desktop 内的独立 PostgreSQL 18.7 Alpine 与 Redis 8.12.1。旧实现基于 `6e142ba`，`2c04fce` 仅增加测量程序。新版采用 `427012a` 的缓存与读取代码。完整记录见 [90 行数据](cache-benchmark.csv)。

## 方法

按[开发验证](development.md)设置专用的 `ZELIOR_TEST_DATABASE_URL` 和 `ZELIOR_TEST_REDIS_ADDR`。使用新库与隔离 Redis，禁止指向日常开发或生产服务。两版分别执行以下命令。

```sh
go test -run '^$' -bench '^BenchmarkBusinessCache$' -benchtime=256x -count=1 ./internal/httpapi
go test -count=1 -shuffle=on ./internal/httpapi ./internal/core/cache
go test -race -count=3 ./internal/core/cache
```

每版对 PostgreSQL 直读、Memory、Redis，分别测系统名称、分页条数、是否、邮箱后缀和所在地，并发为 1、32、128。每组共 256 次业务读取，从空缓存开始，随后复用同一键。连接池上限 24。直读对照复用同等查询字段、过滤、排序和字典可重复读事务，不含缓存校验。两版均采用迁移种子数据。每组只有一次采样，不能据此承诺生产延迟。

CSV 中 ns_per_op 为并发总耗时除以读取数，吞吐量约为 10⁹ / ns_per_op。分位数来自各次业务读取耗时，低于本机计时分辨率可能记为零。selects 统计 GORM 查询回调，不含事务控制命令。redis_pool_checkouts 为客户端连接池取用次数，不能精确代表 Redis 服务端命令条数。json_bytes 是对单次结果包装 data 后的未压缩 JSON 字节，未计入请求耗时。参数样本只是单个值，不能当成完整菜单响应。未测 HTTP 网络传输、鉴权和浏览器渲染。

## 结果

所在地字典，128 并发。一次源加载需要查类型和明细两次。

| 后端 | SELECT 旧 → 新 | P50 毫秒 | P95 毫秒 | P99 毫秒 | 每次分配字节 |
| --- | ---: | ---: | ---: | ---: | ---: |
| 直读 | 512 → 512 | 66.64 → 66.87 | 200.91 → 194.95 | 231.69 → 217.41 | 876721 → 876767 |
| Memory | 256 → 2 | 1.05 → 2.55 | 123.11 → 9.33 | 128.94 → 9.33 | 554718 → 118737 |
| Redis | 258 → 2 | 38.76 → 13.04 | 212.47 → 122.60 | 224.74 → 124.77 | 1046627 → 503203 |

新版全部 30 组缓存样本各执行一次源加载。合并请求让等待者共同承担首读延迟，Memory 在表中 P50 上升。Redis 单并发默认分页 P95 从 611 增至 765 微秒，所在地从 3.39 增至 3.67 毫秒。单轮波动无法归因于某个改动。保留单机 Memory 默认值，跨实例共享失效时使用 Redis。所在地结果约 164,125 字节，缓存不会减少前端传输量。

`TestTTLAndWarmupTradeoff` 使用模拟时钟，先空闲一分钟，再每秒读一次共 600 次。30 秒 TTL 按需加载 20 次、预热后共 21 次，5 分钟 TTL 分别为 2、3 次。延长 TTL 降低回源，也扩大失效失败时的旧值窗口。现有业务保留 30 秒和异步预热，兼容启动任务监控。该实验没有证明生产预热收益，新模块先按需读取。

## 验收与回滚

- 最终 `node scripts/verify.mjs release` 通过，Go 63 项、devdocs 1 项，均无跳过。前端产物中主 JS 为 726.38 kB，保留现有体积警告。未做浏览器交互验证。
- 本机未配置 C 编译器，缓存包在项目 Go 1.27.5 Bookworm 镜像内以 `go test -race -c` 编译，连接临时 Redis 运行三轮。覆盖同键并发、旧读晚返回、取消、过期、容量、缺失、损坏值和共享失效。关闭客户端模拟 Redis 不可用，未注入生产网络分区或数据库宕机。
- 原分支 `codex/verification-baseline` 保持在 `6e142ba`。未合并时在干净工作区执行 `git switch codex/verification-baseline` 即可切回。需要保留基准时使用 `2c04fce`。如已合并，按新到旧顺序 revert 本次提交，先撤销监控与业务接入再撤销组件。没有数据库迁移，现有两类 Redis 键和值格式兼容，不清库。
