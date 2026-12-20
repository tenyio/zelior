import type { ReactNode } from "react"
import { cn } from "@/lib/utils"

const tones = {
  success:
    "bg-emerald-50 text-emerald-800 dark:bg-emerald-950 dark:text-emerald-300",
  warning: "bg-amber-50 text-amber-800 dark:bg-amber-950 dark:text-amber-300",
  failure: "bg-destructive/10 text-destructive",
  neutral: "bg-muted text-muted-foreground",
}

export function StatusLabel({
  tone,
  children,
}: {
  tone: keyof typeof tones
  children: ReactNode
}) {
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1.5 rounded-md px-2 py-0.5 text-xs font-medium whitespace-nowrap",
        tones[tone]
      )}
    >
      <span aria-hidden="true" className="size-1.5 rounded-full bg-current" />
      {children}
    </span>
  )
}
