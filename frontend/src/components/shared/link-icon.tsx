import { Paperclip } from "lucide-react"
import { useEffect, useState } from "react"
import { shortcutFavicon } from "@/lib/home-theme"
import { MenuIcon } from "@/features/content/menu-icons"

function WebsiteIcon({ src }: { src: string }) {
  const [ready, setReady] = useState(src)
  const [failed, setFailed] = useState("")
  // Avoid requesting a new host on every keystroke while editing a URL.
  useEffect(() => {
    if (src === ready) return
    const timer = window.setTimeout(() => setReady(src), 400)
    return () => window.clearTimeout(timer)
  }, [src, ready])
  if (ready !== src || failed === src)
    return <Paperclip className="size-4 shrink-0" aria-hidden="true" />
  return (
    <img
      key={src}
      src={src}
      alt=""
      referrerPolicy="no-referrer"
      className="size-4 shrink-0 object-contain"
      onError={() => setFailed(src)}
    />
  )
}

export function LinkIcon({
  icon,
  faviconFor,
}: {
  icon?: string
  faviconFor?: string
}) {
  const [broken, setBroken] = useState("")
  const favicon =
    !icon && faviconFor
      ? shortcutFavicon(faviconFor, window.location.origin)
      : undefined
  if (favicon) return <WebsiteIcon src={favicon} />
  if (!icon || icon === broken)
    return <Paperclip className="size-4 shrink-0" aria-hidden="true" />
  if (icon.startsWith("/") && !icon.startsWith("//"))
    return (
      <img
        src={icon}
        alt=""
        className="size-4 shrink-0 object-contain"
        onError={() => setBroken(icon)}
      />
    )
  return <MenuIcon name={icon} />
}
