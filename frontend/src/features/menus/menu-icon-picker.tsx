import { useRef, useState } from "react"
import { ImageOff, Pipette } from "lucide-react"

import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { findMenuIcon, menuIcons } from "@/lib/menu-icons"

const choices = [{ value: "", label: "无图标", Icon: ImageOff }, ...menuIcons]
const swatches = [
  "#EF4444",
  "#F97316",
  "#CA8A04",
  "#16A34A",
  "#0891B2",
  "#2563EB",
  "#7C3AED",
  "#DB2777",
  "#64748B",
]
type EyeDropperWindow = Window & {
  EyeDropper?: new () => {
    open(options: { signal: AbortSignal }): Promise<{ sRGBHex: string }>
  }
}

export function MenuIconPicker({
  value,
  color,
  onChange,
}: {
  value: string | null
  color: string | null
  onChange: (value: string | null, color: string | null) => void
}) {
  const selected = findMenuIcon(value)
  const Preview = selected?.Icon
  const [draftIcon, setDraftIcon] = useState("")
  const [draftColor, setDraftColor] = useState("")
  const [query, setQuery] = useState("")
  const [samplingError, setSamplingError] = useState(false)
  const sampling = useRef<AbortController | null>(null)
  const EyeDropper = (window as EyeDropperWindow).EyeDropper
  const keyword = query.trim().toLowerCase()
  const visibleChoices = choices.filter(
    ({ value, label }) => label.includes(keyword) || value.includes(keyword)
  )
  const hex = draftColor.toUpperCase().replace(/^#?/, "#")
  const invalidColor =
    draftIcon !== "" && draftColor !== "" && !/^#[0-9A-F]{6}$/.test(hex)
  const chosenColor = draftIcon && draftColor && !invalidColor ? hex : null

  async function sampleColor() {
    if (!EyeDropper || sampling.current) return
    const controller = new AbortController()
    sampling.current = controller
    setSamplingError(false)
    try {
      const { sRGBHex } = await new EyeDropper().open({
        signal: controller.signal,
      })
      if (!controller.signal.aborted) setDraftColor(sRGBHex.toUpperCase())
    } catch (error) {
      if (
        !controller.signal.aborted &&
        !(error instanceof DOMException && error.name === "AbortError")
      ) {
        setSamplingError(true)
      }
    } finally {
      if (sampling.current === controller) sampling.current = null
    }
  }

  return (
    <div className="grid gap-1.5 text-sm">
      <span>图标</span>
      <Dialog
        onOpenChange={(open) => {
          if (open) {
            setDraftIcon(selected?.value ?? "")
            setDraftColor(selected ? (color ?? "") : "")
            setQuery("")
            setSamplingError(false)
          } else {
            sampling.current?.abort()
            sampling.current = null
          }
        }}
      >
        <DialogTrigger asChild>
          <Button
            type="button"
            variant="outline"
            className="justify-start font-normal"
            aria-label={`选择图标，当前：${selected?.label ?? "无图标"}`}
          >
            {Preview && (
              <Preview
                style={{ color: color ?? undefined }}
                aria-hidden="true"
              />
            )}
            {selected?.label ?? "无图标"}
            <span className="ml-auto text-muted-foreground">选择</span>
          </Button>
        </DialogTrigger>
        <DialogContent
          className="max-h-[85svh] overflow-y-auto sm:max-w-lg"
          aria-describedby={undefined}
        >
          <DialogHeader>
            <DialogTitle>选择菜单图标</DialogTitle>
          </DialogHeader>
          <Input
            aria-label="搜索图标"
            placeholder="搜索图标名称，如报表或 chart"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
          />
          <div className="max-h-56 overflow-y-auto p-0.5">
            <div className="grid grid-cols-3 gap-2 sm:grid-cols-5">
              {visibleChoices.map(({ value, label, Icon }) => (
                <Button
                  key={value}
                  type="button"
                  variant="outline"
                  className="h-auto min-h-16 flex-col gap-1 px-1 py-2 font-normal aria-pressed:border-ring aria-pressed:bg-accent"
                  aria-pressed={draftIcon === value}
                  onClick={() => setDraftIcon(value)}
                >
                  <Icon
                    className="size-5"
                    style={{
                      color:
                        value === draftIcon
                          ? (chosenColor ?? undefined)
                          : undefined,
                    }}
                    aria-hidden="true"
                  />
                  <span>{label}</span>
                </Button>
              ))}
            </div>
            {visibleChoices.length === 0 && (
              <p className="py-4 text-center text-muted-foreground">
                没有匹配的图标。
              </p>
            )}
          </div>
          {draftIcon && (
            <fieldset className="grid gap-2 border-t pt-2">
              <legend className="pr-2 font-medium">图标颜色</legend>
              <div className="flex flex-wrap items-center gap-2">
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  aria-pressed={!draftColor}
                  onClick={() => setDraftColor("")}
                >
                  跟随主题
                </Button>
                {swatches.map((swatch) => (
                  <button
                    key={swatch}
                    type="button"
                    aria-label={`选择颜色 ${swatch}`}
                    aria-pressed={chosenColor === swatch}
                    style={{ backgroundColor: swatch }}
                    className="size-6 rounded-full border border-border focus-visible:ring-2 focus-visible:ring-ring aria-pressed:ring-2 aria-pressed:ring-ring"
                    onClick={() => setDraftColor(swatch)}
                  />
                ))}
              </div>
              <div className="flex items-center gap-2">
                <Input
                  type="color"
                  aria-label="颜色选择器"
                  className="w-11 cursor-pointer px-1"
                  value={chosenColor ?? "#64748B"}
                  onChange={(event) =>
                    setDraftColor(event.target.value.toUpperCase())
                  }
                />
                <Input
                  aria-label="HEX 颜色"
                  placeholder="#RRGGBB"
                  className="w-28 font-mono"
                  maxLength={7}
                  value={draftColor}
                  aria-invalid={invalidColor}
                  onChange={(event) => setDraftColor(event.target.value)}
                />
                {EyeDropper && (
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    onClick={() => void sampleColor()}
                  >
                    <Pipette aria-hidden="true" /> 屏幕取色
                  </Button>
                )}
              </div>
              {invalidColor && (
                <p role="alert" className="text-destructive">
                  请输入六位 HEX 颜色。
                </p>
              )}
              {samplingError && (
                <p role="status" className="text-muted-foreground">
                  取色工具无法打开，可使用颜色选择器。
                </p>
              )}
            </fieldset>
          )}
          <DialogFooter>
            <DialogClose asChild>
              <Button type="button" variant="outline">
                取消
              </Button>
            </DialogClose>
            <DialogClose asChild>
              <Button
                type="button"
                disabled={invalidColor}
                onClick={() => onChange(draftIcon || null, chosenColor)}
              >
                确认
              </Button>
            </DialogClose>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  )
}
