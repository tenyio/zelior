import {
  useRef,
  useState,
  type Dispatch,
  type SetStateAction,
  type PointerEvent,
} from "react"
import { GripVertical, Plus, X } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { cn } from "@/lib/utils"
import { LinkIconPicker } from "./link-icon-picker"
const maxLinks = 10
type Row = { id: number; value: string; icon: string }
export function ProfileLinks({
  links,
  setLinks,
  token,
  onExpired,
  canUpload,
}: {
  links: Row[]
  setLinks: Dispatch<SetStateAction<Row[]>>
  token: string
  onExpired: (token: string) => void
  canUpload: boolean
}) {
  const nextLinkID = useRef(links.length)
  const [drag, setDrag] = useState<{ from: number; to: number }>()
  const list = useRef<HTMLFieldSetElement>(null)
  function move(from: number, to: number) {
    if (from === to || to < 0 || to >= links.length) return
    const next = [...links]
    const [row] = next.splice(from, 1)
    next.splice(to, 0, row)
    setLinks(next)
  }
  function target(e: PointerEvent<HTMLButtonElement>) {
    const rows = list.current!.querySelectorAll<HTMLElement>("[data-link-row]")
    const scroll = list.current!.closest<HTMLElement>(".overflow-y-auto")
    if (scroll) {
      const rect = scroll.getBoundingClientRect()
      if (e.clientY < rect.top + 24) scroll.scrollBy(0, -12)
      if (e.clientY > rect.bottom - 24) scroll.scrollBy(0, 12)
    }
    let nearest = 0,
      distance = Infinity
    rows.forEach((row, index) => {
      const rect = row.getBoundingClientRect()
      const delta = Math.abs(e.clientY - rect.top - rect.height / 2)
      if (delta < distance) {
        nearest = index
        distance = delta
      }
    })
    return nearest
  }
  return (
    <fieldset ref={list} className="grid w-full min-w-0 gap-2">
      <legend className="mb-1 text-sm font-medium">个人链接</legend>
      <p className="text-xs text-muted-foreground">
        可添加最多 {maxLinks} 条 HTTP 或 HTTPS 链接，拖动左侧手柄排序。
      </p>
      {links.map(({ id, value, icon }, index) => (
        <div
          key={id}
          data-link-row
          className={cn(
            "relative flex min-w-0 items-center gap-1 sm:gap-2",
            drag?.from === index && "opacity-50",
            drag?.to === index &&
              drag.from !== index &&
              "after:absolute after:inset-x-0 after:h-0.5 after:bg-primary",
            drag?.to === index &&
              (drag.from < index ? "after:-bottom-1" : "after:-top-1")
          )}
        >
          <Button
            type="button"
            size="icon-sm"
            variant="ghost"
            className="w-6 cursor-grab touch-none text-muted-foreground active:cursor-grabbing"
            disabled={links.length < 2}
            aria-label={"移动个人链接 " + (index + 1)}
            title="拖动排序，或按上下方向键移动"
            onKeyDown={(e) => {
              if (e.key === "ArrowUp" || e.key === "ArrowDown") {
                e.preventDefault()
                move(index, index + (e.key === "ArrowUp" ? -1 : 1))
              }
            }}
            onPointerDown={(e) => {
              if (e.isPrimary && e.button === 0) {
                e.currentTarget.setPointerCapture(e.pointerId)
                setDrag({ from: index, to: index })
              }
            }}
            onPointerMove={(e) => {
              if (e.currentTarget.hasPointerCapture(e.pointerId))
                setDrag({ from: index, to: target(e) })
            }}
            onPointerUp={(e) => {
              if (e.currentTarget.hasPointerCapture(e.pointerId)) {
                move(index, target(e))
                setDrag(undefined)
              }
            }}
            onLostPointerCapture={() => setDrag(undefined)}
          >
            <GripVertical />
          </Button>
          <LinkIconPicker
            value={icon}
            url={value.trim()}
            index={index}
            token={token}
            onExpired={onExpired}
            canUpload={canUpload}
            onChange={(next) =>
              setLinks((rows) =>
                rows.map((row) =>
                  row.id === id ? { ...row, icon: next } : row
                )
              )
            }
          />
          <Input
            type="url"
            aria-label={`个人链接 ${index + 1}`}
            value={value}
            maxLength={512}
            placeholder="https://example.com"
            onChange={(event) => {
              const nextValue = event.target.value
              setLinks((current) =>
                current.map((link) =>
                  link.id === id ? { ...link, value: nextValue } : link
                )
              )
            }}
          />
          <Button
            type="button"
            size="icon"
            variant="ghost"
            aria-label={`移除个人链接 ${index + 1}`}
            onClick={() => {
              setLinks((current) => current.filter((link) => link.id !== id))
            }}
          >
            <X />
          </Button>
        </div>
      ))}
      <Button
        type="button"
        variant="outline"
        className="justify-self-start"
        disabled={links.length >= maxLinks}
        onClick={() => {
          const id = nextLinkID.current++
          setLinks((current) => [...current, { id, value: "", icon: "" }])
        }}
      >
        <Plus /> 添加链接
      </Button>
    </fieldset>
  )
}
