import { useState, type ReactNode, type CSSProperties } from "react"

export function BrandImage({
  sources,
  alt,
  className,
  style,
  children,
}: {
  sources: string[]
  alt: string
  className: string
  style?: CSSProperties
  children: ReactNode
}) {
  return (
    <ImageFallback
      key={JSON.stringify(sources)}
      sources={sources}
      alt={alt}
      className={className}
      style={style}
    >
      {children}
    </ImageFallback>
  )
}

function ImageFallback({
  sources,
  children,
  ...props
}: Parameters<typeof BrandImage>[0]) {
  const [index, setIndex] = useState(0)
  const src = sources[index]
  if (!src) return children
  return (
    <img
      {...props}
      key={src}
      src={src}
      referrerPolicy="no-referrer"
      onError={() => setIndex(index + 1)}
    />
  )
}

export function BrandIcon() {
  return (
    <span
      aria-hidden="true"
      data-slot="zelior-brand-mark"
      className="grid size-8 shrink-0 place-items-center rounded-[10px] bg-sidebar-primary text-sidebar-primary-foreground shadow-xs"
    >
      <span className="size-[17px] bg-current [clip-path:polygon(13%_8%,94%_8%,94%_25%,35%_73%,94%_73%,84%_92%,6%_92%,6%_75%,65%_27%,6%_27%)]" />
    </span>
  )
}
