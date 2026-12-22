import { useId, useState, type ComponentProps } from "react"
import { Eye, EyeOff } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"

type SecretFieldProps = Omit<ComponentProps<"input">, "type" | "id"> & {
  label: string
}

export function SecretField({ label, ...props }: SecretFieldProps) {
  const id = useId()
  const [shown, setShown] = useState(false)
  return (
    <div className="grid min-w-0 gap-2 text-sm font-medium">
      <label htmlFor={id}>{label}</label>
      <div className="relative">
        <Input
          {...props}
          id={id}
          type={shown ? "text" : "password"}
          autoComplete="new-password"
          autoCapitalize="none"
          spellCheck={false}
          className="pr-10"
        />
        <Button
          type="button"
          aria-label={(shown ? "隐藏" : "显示") + label}
          aria-controls={id}
          disabled={props.disabled}
          size="icon"
          variant="ghost"
          className="absolute inset-y-0 right-0 text-muted-foreground"
          onClick={() => setShown((current) => !current)}
        >
          {shown ? <EyeOff /> : <Eye />}
        </Button>
      </div>
    </div>
  )
}
