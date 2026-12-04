import type { ComponentProps } from "react"

import { navigateToPage } from "@/lib/page-location"

export function PageLink({
  onClick,
  newWindow,
  ...props
}: ComponentProps<"a"> & { newWindow?: boolean }) {
  return (
    <a
      {...props}
      {...(newWindow && { target: "_blank", rel: "noopener noreferrer" })}
      onClick={(event) => {
        onClick?.(event)
        const link = event.currentTarget
        if (
          event.defaultPrevented ||
          event.button !== 0 ||
          event.metaKey ||
          event.ctrlKey ||
          event.shiftKey ||
          event.altKey ||
          (link.target && link.target !== "_self") ||
          link.hasAttribute("download") ||
          link.origin !== window.location.origin
        )
          return
        event.preventDefault()
        navigateToPage(link.pathname + link.search + link.hash)
      }}
    />
  )
}
