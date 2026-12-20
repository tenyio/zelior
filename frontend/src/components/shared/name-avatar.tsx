import { Avatar, AvatarImage, AvatarFallback } from "@/components/ui/avatar"
import { cn } from "@/lib/utils"

export function NameAvatar({
  name,
  large,
  src,
}: {
  name: string
  src?: string
  large?: boolean
}) {
  return (
    <Avatar aria-hidden="true" className={cn("shrink-0", large && "size-16")}>
      {src && <AvatarImage src={src} alt="" className="object-cover" />}
      <AvatarFallback
        className={cn(
          "bg-primary/10 font-semibold text-primary",
          large && "text-2xl"
        )}
      >
        {Array.from(name.trim())[0]?.toLocaleUpperCase() ?? "?"}
      </AvatarFallback>
    </Avatar>
  )
}
