import type { CleanupResult, JobRun } from "@/lib/api"

export const jobRunStatuses = { SUCCEEDED: "成功", FAILED: "失败", SKIPPED: "跳过" }
export const jobRunSources = { SCHEDULED: "定时", MANUAL: "手动" }

const runReasons: Record<string, string> = {
  RETENTION_DISABLED: "保留天数为 0，已关闭清理",
  CLEANUP_FAILED: "本批清理失败，详情见服务端日志",
}

const scheduledTime = new Intl.DateTimeFormat("zh-CN", {
  dateStyle: "medium",
  timeStyle: "medium",
  timeZone: "Asia/Shanghai",
})

export function jobDate(value: string | null) {
  return value ? scheduledTime.format(new Date(value)) : "—"
}

export function jobRunReason(run: JobRun) {
  return run.result_code ? (runReasons[run.result_code] ?? run.result_code) : "—"
}

export function cleanupResultText(run: CleanupResult) {
  if (!run.last_status) return "等待首次执行"
  if (run.last_status === "SUCCEEDED") return `成功 · 删除 ${run.last_deleted} 条`
  return jobRunStatuses[run.last_status]
}
