import { Check, ChevronDown } from "lucide-react"
import { useState } from "react"
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import {
  modeLabels,
  modes,
  paletteFor,
  paletteStyle,
  presets,
  type Mode,
  type Palette,
  type ThemeSettings,
} from "@/lib/themes"
import { cn } from "@/lib/utils"

export function PalettePreview({
  palette,
  mode,
  small = false,
}: {
  palette: Palette
  mode: Mode
  small?: boolean
}) {
  return (
    <span
      aria-hidden="true"
      data-workspace-theme={mode}
      style={paletteStyle(palette, mode)}
      className={cn(
        "grid aspect-[8/5] grid-cols-[24%_1fr] overflow-hidden rounded-md border bg-canvas text-foreground",
        small ? "w-12 shrink-0 rounded" : "w-full"
      )}
    >
      <span className="flex flex-col gap-[9%] border-r bg-background px-[14%] pt-[25%]">
        <span className="mb-[20%] h-[12%] w-1/2 rounded-sm bg-primary" />
        <span className="h-[7%] rounded-full bg-primary/70" />
        <span className="h-[6%] w-3/4 rounded-full bg-muted-foreground/30" />
        <span className="h-[6%] rounded-full bg-muted-foreground/30" />
      </span>
      <span className="grid grid-rows-[13%_27%_1fr] gap-[9%] p-[9%]">
        <span className="flex items-center justify-between">
          <span className="h-3/5 w-2/5 rounded-full bg-foreground/70" />
          <span className="h-full w-1/4 rounded-sm bg-primary" />
        </span>
        <span className="grid grid-cols-3 gap-[6%]">
          {[1, 2, 3].map((key) => (
            <span
              key={key}
              className="rounded-xs bg-background ring-1 ring-border"
            />
          ))}
        </span>
        <span className="flex items-end justify-around rounded-xs bg-background px-[6%] py-[4%] ring-1 ring-border">
          {[30, 68, 49, 95, 65, 84, 44].map((h) => (
            <span
              key={h}
              style={{ height: h + "%" }}
              className="w-[9%] rounded-t-xs bg-primary/75"
            />
          ))}
        </span>
      </span>
    </span>
  )
}

export function PalettePicker({
  settings,
  selected,
  onChange,
  disabled,
}: {
  settings: ThemeSettings
  selected: Record<Mode, string>
  onChange: (mode: Mode, id: string) => void
  disabled?: boolean
}) {
  const [open, setOpen] = useState<Mode>()
  return (
    <div className="grid min-w-0 grid-cols-2 gap-2">
      {modes.map((mode) => {
        const current = paletteFor(settings, selected[mode])
        const label = "选择" + modeLabels[mode] + "主题"
        return (
          <Dialog
            key={mode}
            open={open === mode}
            onOpenChange={(show) => setOpen(show ? mode : undefined)}
          >
            <DialogTrigger asChild>
              <button
                type="button"
                disabled={disabled}
                aria-label={label}
                title={current.name}
                className="flex min-w-0 cursor-pointer items-center gap-2 rounded-lg border bg-background p-2 text-left hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-60"
              >
                <PalettePreview small mode={mode} palette={current} />
                <span className="grid min-w-0 flex-1 text-xs">
                  <span className="text-muted-foreground">
                    {modeLabels[mode]}
                  </span>
                  <span className="truncate font-medium">{current.name}</span>
                </span>
                <ChevronDown className="hidden size-3.5 shrink-0 text-muted-foreground sm:block" />
              </button>
            </DialogTrigger>
            <DialogContent
              aria-describedby={undefined}
              className="max-h-[85dvh] overflow-y-auto sm:max-w-lg"
            >
              <DialogHeader>
                <DialogTitle>{label}</DialogTitle>
              </DialogHeader>
              <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
                {[...presets, ...settings.custom].map((p) => (
                  <button
                    type="button"
                    disabled={disabled}
                    key={p.id}
                    aria-pressed={p.id === current.id}
                    className="grid min-w-0 cursor-pointer gap-2 rounded-lg border p-2 text-left hover:bg-muted aria-pressed:border-primary aria-pressed:ring-1 aria-pressed:ring-primary"
                    onClick={() => {
                      setOpen(undefined)
                      if (current.id !== p.id) onChange(mode, p.id)
                    }}
                  >
                    <PalettePreview mode={mode} palette={p} />
                    <span className="flex min-w-0 items-center justify-between gap-1 text-xs">
                      <span className="truncate" title={p.name}>
                        {p.name}
                      </span>
                      {p.id === current.id && (
                        <Check className="size-4 shrink-0" />
                      )}
                    </span>
                  </button>
                ))}
              </div>
            </DialogContent>
          </Dialog>
        )
      })}
    </div>
  )
}
