export const operationLogsHref = "/operation-logs"
export const operationLogDetailParam = "detail"

export function operationLogDetailHref(id: string) {
  return `${operationLogsHref}?${new URLSearchParams({ [operationLogDetailParam]: id })}`
}
