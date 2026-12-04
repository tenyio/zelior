# Zelior 管理端

## 源码目录

| 目录 | 职责 |
| --- | --- |
| `src/features/<feature>/` | 业务页面及模块专属组件和 Hooks |
| `src/components/ui/` | shadcn/ui 基础组件 |
| `src/components/layout/` | 后台外壳、侧栏、顶栏工具和嵌入页 |
| `src/components/shared/` | 跨模块复用的列表、搜索、表单和授权弹窗 |
| `src/routes/` | 前端路由与菜单权限对应关系 |
| `src/providers/` | 应用级 Context Provider |
| `src/hooks/`、`src/lib/` | 通用 Hooks、API 客户端和工具 |

新增管理页面时，将页面和专属弹窗放在同一个功能目录，再在 `src/routes/admin-routes.ts` 注册页面路径和权限标识。业务列表复用 `src/components/shared/admin-list.tsx`。

## 添加 shadcn/ui 组件

在 `frontend/` 目录运行以下命令。

```bash
pnpm exec shadcn add button
```

基础组件安装在 `src/components/ui/`。

```tsx
import { Button } from "@/components/ui/button"
```
