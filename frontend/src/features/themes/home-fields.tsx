import { useState } from "react"
import { ChevronDown } from "lucide-react"
import { LinkIcon } from "@/components/shared/link-icon"
import { Popover } from "radix-ui"
import { ArrowDown, ArrowUp, Plus, Trash2 } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { FooterImage } from "./footer-image"
import type { ContentProps } from "@/features/content/use-content"
import {
  colorRGB,
  normalizeColor,
  rgbColor,
  defaultHomeTheme,
  extensionLabels,
  footerURL,
  parseColor,
  type HomeTheme,
  type FooterInfo,
} from "@/lib/home-theme"

type Props = { theme: HomeTheme; change: (theme: HomeTheme) => void }

export function ThemeColors({ theme, change }: Props) {
  return (
    <div className="grid gap-5 py-4 @min-[600px]/appearance:grid-cols-2">
      {(["stellar", "satellite"] as const).map((key) => {
        const name = key === "stellar" ? "恒星色｜主题" : "卫星色｜辅助"
        const value = theme[key]
        const color = parseColor(value)
        const rgb = colorRGB(color ?? parseColor(defaultHomeTheme[key])!)
        const hex =
          "#" + rgb.map((n) => n.toString(16).padStart(2, "0")).join("")
        function update(next: string) {
          change({ ...theme, [key]: next })
        }
        return (
          <div key={key} className="min-w-0 space-y-2">
            <label htmlFor={key} className="font-medium">
              {name}
            </label>
            <div className="flex items-center gap-2">
              <Popover.Root>
                <Popover.Trigger
                  type="button"
                  aria-label={"选择" + name}
                  title="调整颜色"
                  className="size-8 shrink-0 cursor-pointer rounded-lg border ring-offset-2 data-[state=open]:ring"
                  style={{
                    backgroundColor: color
                      ? "hsl(" + value + ")"
                      : "transparent",
                  }}
                />
                <Popover.Portal>
                  <Popover.Content
                    align="start"
                    sideOffset={8}
                    collisionPadding={12}
                    aria-label={name + "取色器"}
                    className="z-50 grid max-h-[var(--radix-popover-content-available-height)] w-64 max-w-[calc(100vw-2rem)] gap-3 overflow-auto rounded-lg border bg-popover p-4 text-popover-foreground shadow-lg"
                  >
                    <label className="flex items-center justify-between text-xs font-medium">
                      RGB 取色
                      <input
                        type="color"
                        className="h-8 w-14 cursor-pointer"
                        value={hex}
                        onChange={(e) => update(normalizeColor(e.target.value))}
                      />
                    </label>
                    <div className="grid grid-cols-3 gap-2">
                      {["R", "G", "B"].map((label, i) => (
                        <label key={label} className="grid gap-1 text-xs">
                          {label}
                          <Input
                            type="number"
                            min={0}
                            max={255}
                            value={rgb[i]}
                            onFocus={(e) => e.currentTarget.select()}
                            onChange={(e) => {
                              const changed = [...rgb]
                              changed[i] = Math.round(
                                Math.max(
                                  0,
                                  Math.min(255, Number(e.target.value))
                                )
                              )
                              update(rgbColor(changed))
                            }}
                          />
                        </label>
                      ))}
                    </div>
                    {["色相", "饱和度", "亮度"].map((label, i) => (
                      <label key={label} className="grid gap-2 text-xs">
                        {label}
                        <input
                          type="range"
                          min={0}
                          max={i === 0 ? 360 : 100}
                          step="0.01"
                          value={color?.[i] ?? 0}
                          onChange={(e) => {
                            const channels =
                              color ?? parseColor(defaultHomeTheme[key])!
                            channels[i] = Number(e.target.value)
                            update(
                              channels[0] +
                                "deg " +
                                channels[1] +
                                "% " +
                                channels[2] +
                                "%"
                            )
                          }}
                        />
                      </label>
                    ))}
                  </Popover.Content>
                </Popover.Portal>
              </Popover.Root>
              <Input
                id={key}
                aria-invalid={!color}
                value={value}
                onChange={(e) => update(normalizeColor(e.target.value))}
                placeholder={defaultHomeTheme[key]}
              />
              <Button
                type="button"
                size="sm"
                variant="ghost"
                onClick={() => update(defaultHomeTheme[key])}
              >
                重置
              </Button>
            </div>
            <p className="text-xs text-muted-foreground">
              {!color
                ? "请输入 HSL、rgb(0, 0, 0) 或 #RRGGBB 颜色"
                : key === "stellar"
                  ? "用于主按钮和主题装饰。"
                  : "用于背景光晕、头像边缘和辅助按钮。"}
            </p>
          </div>
        )
      })}
    </div>
  )
}

export function FooterFields({
  shortcuts = false,
  theme,
  change,
  access,
}: Props & { access: ContentProps; shortcuts?: boolean }) {
  const field = shortcuts ? "shortcuts" : "footer"
  const entries = theme[field]
  const [expanded, expand] = useState<number>()
  function set(items: FooterInfo[]) {
    change({ ...theme, [field]: items })
  }
  function move(i: number, offset: number) {
    const next = entries.slice()
    next.splice(i + offset, 0, ...next.splice(i, 1))
    expand((current) =>
      current === i ? i + offset : current === i + offset ? i : current
    )
    set(next)
  }
  return (
    <div className={shortcuts ? "grid gap-3" : "mt-5 grid gap-3 border-t pt-4"}>
      <div className="flex items-center justify-between">
        <h3 className="font-medium">{shortcuts ? "快捷导航" : "底部信息"}</h3>
        <Button
          size="sm"
          variant="outline"
          disabled={entries.length >= (shortcuts ? 6 : 12)}
          onClick={() => {
            expand(entries.length)
            set([...entries, { text: "" }])
          }}
        >
          <Plus />
          添加
        </Button>
      </div>
      {entries.length === 0 && (
        <p className="text-xs text-muted-foreground">
          {shortcuts
            ? "最多添加 6 个环绕头像的入口。悬停或聚焦时暂停转动，留空时隐藏。"
            : "可添加备案号、版权说明或友情链接。"}
        </p>
      )}
      {entries.map((item, i) => {
        function update(patch: Partial<FooterInfo>) {
          set(
            entries.map((row, index) =>
              index === i ? { ...row, ...patch } : row
            )
          )
        }
        return (
          <div
            key={i}
            className="grid min-w-0 gap-3 rounded-lg border px-3 py-2"
          >
            <div className="flex items-center gap-1">
              <button
                type="button"
                className="mr-auto flex min-w-0 flex-1 cursor-pointer items-center gap-3 text-left"
                aria-expanded={expanded === i}
                onClick={() => expand(expanded === i ? undefined : i)}
              >
                <ChevronDown
                  className={
                    "size-4 shrink-0 text-muted-foreground transition-transform " +
                    (expanded === i ? "" : "-rotate-90")
                  }
                />
                {(shortcuts || item.icon || item.url) && (
                  <LinkIcon icon={item.icon} faviconFor={item.url} />
                )}
                <span className="grid min-w-0 gap-0.5">
                  <span className="truncate font-medium">
                    {item.text || "新增信息"}
                  </span>
                  {item.url && (
                    <span className="truncate text-xs text-muted-foreground">
                      {item.url}
                    </span>
                  )}
                </span>
              </button>
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label="上移"
                disabled={!i}
                onClick={() => move(i, -1)}
              >
                <ArrowUp />
              </Button>
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label="下移"
                disabled={i === entries.length - 1}
                onClick={() => move(i, 1)}
              >
                <ArrowDown />
              </Button>
              <Button
                variant="ghost"
                size="icon-sm"
                className="text-destructive"
                aria-label="删除"
                onClick={() => {
                  expand((current) =>
                    current === undefined || current === i
                      ? undefined
                      : current > i
                        ? current - 1
                        : current
                  )
                  set(entries.filter((_, n) => n !== i))
                }}
              >
                <Trash2 />
              </Button>
            </div>
            {expanded === i && (
              <div className="grid gap-3 border-t pt-3 pb-2 @min-[700px]/appearance:grid-cols-3">
                <label className="grid min-w-0 gap-2 font-medium">
                  {shortcuts ? "导航名称" : "信息文本"}
                  <Input
                    maxLength={shortcuts ? 40 : 80}
                    value={item.text}
                    required
                    onChange={(e) => update({ text: e.target.value })}
                  />
                </label>
                <label className="grid min-w-0 gap-2 font-medium">
                  {shortcuts ? "导航链接" : "信息链接"}
                  <Input
                    placeholder={
                      shortcuts
                        ? "https:// 或站内路径"
                        : "可选，https:// 或站内路径"
                    }
                    value={item.url ?? ""}
                    aria-invalid={!footerURL(item.url ?? "")}
                    onChange={(e) =>
                      update({ url: e.target.value || undefined })
                    }
                  />
                </label>
                <FooterImage
                  shortcut={shortcuts}
                  url={item.url}
                  access={access}
                  value={item.icon ?? ""}
                  onChange={(icon) => update({ icon: icon || undefined })}
                />
              </div>
            )}
          </div>
        )
      })}
    </div>
  )
}

export function ExtensionFields({ theme, change }: Props) {
  return (
    <div className="grid gap-4">
      <p className="text-xs leading-5 text-muted-foreground">
        代码会公开显示，请勿填写密钥。CSS 和 JavaScript
        仅在首页扩展区域生效，可操作 #header 和
        #footer，无法读取账号、控制台或加载外部资源。
      </p>
      {(Object.keys(extensionLabels) as (keyof typeof extensionLabels)[]).map(
        (key) => (
          <label key={key} className="grid min-w-0 gap-2 font-medium">
            {extensionLabels[key]}
            <textarea
              className="min-h-32 resize-y rounded-lg border bg-muted/40 p-3 font-mono text-sm font-normal"
              spellCheck={false}
              value={theme.extension[key] ?? ""}
              onChange={(e) =>
                change({
                  ...theme,
                  extension: {
                    ...theme.extension,
                    [key]: e.target.value || undefined,
                  },
                })
              }
            />
          </label>
        )
      )}
      <p className="text-xs text-muted-foreground">
        主题配置已使用 {Array.from(JSON.stringify(theme)).length} / 4096 字符
      </p>
    </div>
  )
}
