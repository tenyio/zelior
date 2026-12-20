import { useId, useState } from "react"
import { Eye, EyeOff } from "lucide-react"

import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { cn } from "@/lib/utils"

export function AuthField({
  label,
  name,
  password,
  autocomplete,
  minLength,
  maxLength,
}: {
  label: string
  name: string
  password?: boolean
  autocomplete?: string
  minLength?: number
  maxLength: number
}) {
  const id = useId()
  const [visible, setVisible] = useState(false)
  const showLength = password && minLength && name !== "confirm_password"
  return (
    <div className="grid min-w-0 gap-2 text-sm">
      <div className="flex flex-wrap items-center justify-between gap-1">
        <label htmlFor={id} className="font-medium">
          {label}
        </label>
        {showLength && (
          <span id={id + "-hint"} className="text-xs text-muted-foreground">
            {minLength}–{maxLength} 个字符
          </span>
        )}
      </div>
      <div className="relative">
        <Input
          id={id}
          className={cn("h-10 px-3", password && "pr-11")}
          aria-describedby={showLength ? id + "-hint" : undefined}
          name={name}
          type={password && !visible ? "password" : "text"}
          autoComplete={autocomplete}
          required
          minLength={minLength}
          maxLength={maxLength}
        />
        {password && (
          <Button
            type="button"
            variant="ghost"
            size="icon"
            className="absolute top-1/2 right-1 -translate-y-1/2 text-muted-foreground"
            aria-label={(visible ? "隐藏" : "显示") + label}
            aria-controls={id}
            onClick={() => setVisible(!visible)}
          >
            {visible ? (
              <EyeOff aria-hidden="true" />
            ) : (
              <Eye aria-hidden="true" />
            )}
          </Button>
        )}
      </div>
    </div>
  )
}
