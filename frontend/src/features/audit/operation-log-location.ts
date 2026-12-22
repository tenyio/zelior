export const operationLogsHref = "/console/operation-logs"
export const operationLogDetailParam = "detail"

export function operationLogDetailHref(id: string) {
  return `${operationLogsHref}?${new URLSearchParams({ [operationLogDetailParam]: id })}`
}

// Sidebar, search and the two log tabs use the same routes and list grants.
export const logPages = [
  {
    id: "operation-logs",
    label: "操作日志",
    href: operationLogsHref,
    permission: "system:operation-log:list",
  },
  {
    id: "login-logs",
    label: "登录日志",
    href: "/console/login-logs",
    permission: "system:login-log:list",
  },
] as const
