import { cn } from "@/lib/utils"

export function AuditResult({
  result,
}: {
  result: "SUCCESS" | "FAILURE" | "RATE_LIMITED"
}) {
  return (
    <span
      className={cn(
        "inline-flex rounded-md border px-2 py-0.5 text-xs font-medium",
        result === "SUCCESS"
          ? "border-emerald-300/80 bg-emerald-100/65 text-emerald-800 dark:border-emerald-500/25 dark:bg-emerald-950/55 dark:text-emerald-300"
          : result === "RATE_LIMITED"
            ? "border-amber-300/70 bg-amber-100/60 text-amber-800 dark:border-amber-500/25 dark:bg-amber-950/55 dark:text-amber-300"
            : "border-destructive/25 bg-destructive/10 text-destructive"
      )}
    >
      {result === "SUCCESS"
        ? "成功"
        : result === "RATE_LIMITED"
          ? "限流"
          : "失败"}
    </span>
  )
}
