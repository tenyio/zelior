import { StatusLabel } from "@/components/shared/status-label"

export function AuditResult({
  result,
}: {
  result: "SUCCESS" | "FAILURE" | "RATE_LIMITED"
}) {
  return (
    <StatusLabel
      tone={
        result === "SUCCESS"
          ? "success"
          : result === "RATE_LIMITED"
            ? "warning"
            : "failure"
      }
    >
      {result === "SUCCESS"
        ? "成功"
        : result === "RATE_LIMITED"
          ? "限流"
          : "失败"}
    </StatusLabel>
  )
}
