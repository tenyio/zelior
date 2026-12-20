import { useEffect, useRef, useState, Suspense } from "react"
import { Check, Search, Shapes, X } from "lucide-react"
import { PageHeader } from "@/components/shared/page-header"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { extraIcons } from "./more-icons"
import { menuIcons, menuIcon, MenuIcon } from "./menu-icons"

const library = [
  ...menuIcons,
  ...extraIcons.filter((item) => !menuIcon(item.id)),
]
const groups = ["全部", ...new Set(library.map((item) => item.group))]
export function IconGrid({
  selected,
  onPick,
  picker = false,
}: {
  selected?: string
  onPick: (key: string) => void
  picker?: boolean
}) {
  const [query, setQuery] = useState("")
  const [category, setCategory] = useState(groups[0])
  const keyword = query.trim().toLowerCase()
  const [limit, setLimit] = useState(72)
  const more = useRef<HTMLButtonElement>(null)
  useEffect(() => {
    const node = more.current
    if (!node) return
    const observer = new IntersectionObserver(
      ([entry]) => {
        if (entry.isIntersecting) setLimit((n) => n + 72)
      },
      { rootMargin: "200px" }
    )
    observer.observe(node)
    return () => observer.disconnect()
  }, [limit, category, keyword])
  const items = library.filter(
    ({ id, label, group, keywords }) =>
      (category === "全部" || category === group) &&
      [label, id, id.replaceAll("-", ""), keywords, group].some((text) =>
        text?.includes(keyword)
      )
  )
  return (
    <div className="flex min-h-0 min-w-0 flex-col gap-3">
      <div className="relative min-w-0">
        <Search className="absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
        <Input
          className="h-9 pl-9"
          type="search"
          aria-label="搜索图标"
          placeholder="搜索图标名称或英文标识"
          value={query}
          onChange={(e) => {
            setQuery(e.target.value)
            setLimit(72)
          }}
        />
      </div>
      <div className="flex flex-wrap gap-1" role="group" aria-label="图标分类">
        {groups.map((g) => (
          <Button
            key={g}
            type="button"
            variant="ghost"
            size="sm"
            aria-pressed={category === g}
            className="aria-pressed:bg-muted"
            onClick={() => {
              setCategory(g)
              setLimit(72)
            }}
          >
            {g}
          </Button>
        ))}
      </div>
      <div
        key={category + keyword}
        className={
          picker ? "min-h-0 overflow-y-auto overscroll-contain pr-1" : "min-w-0"
        }
      >
        <div className="grid grid-cols-[repeat(auto-fill,minmax(4.8rem,1fr))] gap-2">
          {items.slice(0, limit).map(({ id, label, Icon }) => (
            <button
              key={id}
              type="button"
              title={label + " · " + id}
              aria-label={label + " " + id}
              aria-pressed={selected === id}
              onClick={() => onPick(id)}
              className="relative flex min-h-20 cursor-pointer flex-col items-center justify-center gap-2 rounded-lg border text-xs hover:bg-muted focus-visible:outline-2 focus-visible:-outline-offset-2 aria-pressed:border-primary aria-pressed:bg-muted"
            >
              <Suspense fallback={<span className="size-5" />}>
                <Icon className="size-5" strokeWidth={1.7} />
              </Suspense>
              <span className="w-full truncate px-1">{label}</span>
              {id === selected && (
                <Check className="absolute top-1 right-1 size-3.5" />
              )}
            </button>
          ))}
        </div>
        {items.length > limit && (
          <Button
            type="button"
            variant="outline"
            ref={more}
            className="my-3 w-full"
            onClick={() => setLimit((n) => n + 72)}
          >
            加载更多（{limit} / {items.length}）
          </Button>
        )}
        {!items.length && (
          <p
            role="status"
            className="py-8 text-center text-sm text-muted-foreground"
          >
            没有找到匹配的图标
          </p>
        )}
      </div>
    </div>
  )
}

export function IconField({
  value,
  onChange,
}: {
  value: string
  onChange: (value: string) => void
}) {
  const [open, setOpen] = useState(false)
  return (
    <div className="grid gap-2 text-sm">
      <span className="font-medium">图标</span>
      <div className="flex gap-2">
        <Dialog open={open} onOpenChange={setOpen}>
          <DialogTrigger asChild>
            <Button
              type="button"
              variant="outline"
              className="min-w-0 flex-1 justify-start"
              aria-label="选择图标"
            >
              {value ? (
                <>
                  <MenuIcon name={value} />
                  <span className="truncate">
                    {library.find((item) => item.id === value)?.label ?? value}{" "}
                    · {value}
                  </span>
                </>
              ) : (
                <>
                  <Shapes />
                  选择图标
                </>
              )}
            </Button>
          </DialogTrigger>
          <DialogContent
            aria-describedby={undefined}
            className="grid h-[min(38rem,88dvh)] grid-cols-1 grid-rows-[auto_minmax(0,1fr)] sm:max-w-xl"
          >
            <DialogTitle>选择图标</DialogTitle>
            <IconGrid
              selected={value}
              picker
              onPick={(key) => {
                onChange(key)
                setOpen(false)
              }}
            />
          </DialogContent>
        </Dialog>
        {value && (
          <Button type="button" variant="ghost" onClick={() => onChange("")}>
            <X />
            清除
          </Button>
        )}
      </div>
    </div>
  )
}

export default function IconLibrary() {
  const [selected, setSelected] = useState("")
  const [notice, setNotice] = useState("")
  async function copy(id: string) {
    setSelected(id)
    try {
      await navigator.clipboard.writeText(id)
      setNotice("已复制图标标识 " + id)
    } catch {
      setNotice("请手动复制图标标识 " + id)
    }
  }
  return (
    <section className="flex min-w-0 flex-col gap-5">
      <PageHeader
        title={
          <>
            <Shapes />
            图标库
          </>
        }
      />
      <div className="surface min-w-0 space-y-4 p-4">
        <div className="flex flex-wrap items-center justify-between gap-2 text-sm">
          <span className="font-medium">内置图标 · {library.length}</span>
          <span
            role="status"
            className="text-xs text-muted-foreground select-text"
          >
            {notice || "点击复制标识，在菜单项或底部信息中选择图标。"}
          </span>
        </div>
        <IconGrid selected={selected} onPick={(id) => void copy(id)} />
      </div>
    </section>
  )
}
