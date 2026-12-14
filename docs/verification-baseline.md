# 验证基线

起点为 `2ebd7729ee5955d4028dedb0cd51d1a16c456991`。审查时本地 dev 比 origin/dev 领先 4 个提交，工作区干净。环境为 Windows、Go 1.27.5、pnpm 11.25.0。

| 检查 | 改动前结果 |
| --- | --- |
| Go 构建与 vet | 通过 |
| `go test -count=1 -cover -json ./...` | 38 通过，2 跳过，含子测试 |
| `go test -tags=devdocs -count=1 -cover -json ./...` | 命令成功，同样跳过两个集成测试 |
| 前端 lint | 通过 |
| 根配置 `tsc --noEmit` | 成功，但未加载应用源文件和 Vite 配置 |
| 单独检查应用与 Node 子项目 | 均通过，分别加载 71 个应用源文件和 1 个 Vite 配置文件 |

缺少隔离服务时跳过了 TestAuthenticationFlow 和 TestRedisCacheSharesInvalidation。内存中给 App.tsx 加入字符串赋给 number 的错误后，根配置未报错，应用子项目返回 TS2322。

## 回滚

本次变更只涉及文档和开发工具。未合并时可在干净工作区切回 dev，原始版本可用上面的完整提交号定位。合并后按 `git log --oneline` 核对实际提交，按从新到旧的顺序对相关普通提交执行 `git revert <提交号>`。如使用 squash 合并，仅回退合并后的对应提交。无需回退数据库。
