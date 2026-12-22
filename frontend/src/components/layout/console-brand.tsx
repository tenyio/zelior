import { createElement, useMemo, type ReactNode } from "react"
import { BrandIcon, BrandImage } from "@/components/shared/brand-icon"
import { consoleLogos, validLogo, type BrandSettings } from "@/lib/brand"
import { useTheme } from "@/providers/theme-provider"

export function ConsoleBrand({
  brand,
  appName,
  area,
  compact = false,
}: {
  brand?: BrandSettings
  appName: string
  area?: string
  compact?: boolean
}) {
  const { theme, systemMode } = useTheme()
  const dark = (theme === "system" ? systemMode : theme) === "dark"
  const sources = consoleLogos(brand, dark, compact)
  const size = brand?.logo_size ?? 100
  return (
    <BrandImage
      sources={sources}
      alt={appName}
      className={
        area
          ? "h-auto w-full max-w-56 shrink-0"
          : compact
            ? "size-8 object-contain"
            : "h-9 w-48 max-w-full object-contain"
      }
      style={
        compact && !area ? undefined : { transform: `scale(${size / 100})` }
      }
    >
      {area && !compact ? (
        <span className="flex w-full min-w-0 items-center gap-2 px-4">
          <BrandIcon />
          <span className="grid min-w-0 text-left text-sm leading-tight">
            <span className="truncate font-semibold">{appName}</span>
            <span className="truncate text-xs">{area}</span>
          </span>
        </span>
      ) : (
        <>
          <BrandIcon />
          {!compact && <span className="truncate">{appName}</span>}
        </>
      )}
    </BrandImage>
  )
}

// Parse in inert template content, then build fresh React elements. Never
// insert the supplied markup, attributes or styles into the live document.
const inlineTags = new Set([
  "span",
  "b",
  "strong",
  "i",
  "em",
  "u",
  "small",
  "code",
  "a",
])
function footerNodes(parent: ParentNode, depth = 0): ReactNode {
  if (depth > 12) return parent.textContent
  return Array.from(parent.childNodes, (node, i) => {
    if (node.nodeType === Node.TEXT_NODE) return node.textContent
    if (!(node instanceof HTMLElement)) return null
    const tag = node.localName
    if (tag === "br") return <br key={i} />
    if (!inlineTags.has(tag))
      return ["p", "div"].includes(tag) ? (
        <div key={i}>{footerNodes(node, depth + 1)}</div>
      ) : null
    const content = footerNodes(node, depth + 1)
    if (tag === "a") {
      const href = node.getAttribute("href")
      return href && validLogo(href) ? (
        <a
          key={i}
          className="underline underline-offset-2"
          href={href}
          target="_blank"
          rel="noopener noreferrer"
        >
          {content}
        </a>
      ) : (
        <span key={i}>{content}</span>
      )
    }
    const size = node.style.fontSize
    const style = /^(1[0-9]|2[0-4])px$/.test(size)
      ? { fontSize: size }
      : undefined
    return createElement(
      tag,
      { key: i, title: node.title || undefined, style },
      content
    )
  })
}

export function ConsoleFooter({ text }: { text: string }) {
  const content = useMemo(() => {
    if (!text.trim()) return "© Zelior"
    const template = document.createElement("template")
    template.innerHTML = text
    return footerNodes(template.content)
  }, [text])
  return (
    <footer className="max-h-24 shrink-0 overflow-auto px-4 pb-3 text-center text-xs leading-relaxed wrap-anywhere whitespace-pre-wrap text-muted-foreground">
      {content}
    </footer>
  )
}
