import { requestPageLeave } from "@/lib/page-location"
import { useEffect, useEffectEvent, useState, type ReactNode } from "react"
import { Palette } from "lucide-react"
import { Switch } from "radix-ui"

import { PageLink } from "@/components/shared/page-link"
import { PalettePicker } from "@/components/shared/palette-picker"
import { themes } from "@/components/shared/theme-switch"
import { Button } from "@/components/ui/button"
import { api, ApiError, mutationFailure, type Parameter } from "@/lib/api"
import {
  defaults,
  themeKey,
  validPalette,
  withManagedPersonalTheme,
  type ThemeSettings,
  type ThemePolicy,
} from "@/lib/themes"
import { ThemeLibrary } from "./theme-library"

type Props = {
  token: string
  library: boolean
  onAccessChange: () => void
  onExpired: (token: string) => void
  onReady?: () => void
  onDraftChange?: (dirty: boolean, saving: boolean) => void
}

type Snapshot = { row?: Parameter; settings: ThemeSettings }

async function readSettings(
  token: string,
  signal: AbortSignal
): Promise<Snapshot> {
  // Read the current version from the management API, independent of the runtime cache.
  for (let page = 1; ; page++) {
    const result = await api.parameters(
      token,
      new URLSearchParams({
        keyword: themeKey,
        page: String(page),
        page_size: "50",
      }),
      signal
    )
    const row = result.data.find((p) => p.key === themeKey)
    if (row) {
      const settings: ThemeSettings = JSON.parse(row.value)
      if (
        row.value_type !== "JSON" ||
        !settings?.console ||
        !settings.personal ||
        !Array.isArray(settings.custom) ||
        !settings.custom.every(validPalette)
      )
        throw new Error("Invalid theme settings")
      return { row, settings: withManagedPersonalTheme(settings) }
    }
    if (page * result.page_size >= result.total) return { settings: defaults }
  }
}

export default function ThemeSettingsPage({
  token,
  library,
  onExpired,
  onAccessChange,
  onReady,
  onDraftChange,
}: Props) {
  const [snapshot, setSnapshot] = useState<Snapshot>()
  const [draft, setDraft] = useState<ThemeSettings>()
  const [attempt, retry] = useState(0)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState("")
  const [saved, setSaved] = useState(false)
  const ready = !!snapshot || !!error
  const notifyReady = useEffectEvent(() => onReady?.())
  useEffect(() => {
    if (ready) notifyReady()
  }, [ready])

  useEffect(() => {
    const controller = new AbortController()
    readSettings(token, controller.signal)
      .then((result) => {
        if (!controller.signal.aborted) setSnapshot(result)
      })
      .catch((reason: unknown) => {
        if (controller.signal.aborted) return
        if (reason instanceof ApiError && reason.status === 401)
          onExpired(token)
        else
          setError(
            reason instanceof ApiError
              ? reason.message
              : "无法读取主题配置，请检查连接和控制台主题参数。"
          )
      })
    return () => controller.abort()
  }, [token, onExpired, attempt])

  async function save(settings: ThemeSettings) {
    if (!snapshot || busy || error) return false
    setBusy(true)
    onDraftChange?.(true, true)
    setSaved(false)
    const row = snapshot.row
    const value = JSON.stringify(settings)
    try {
      const result = row
        ? await api.updateParameter(token, row.id, {
            version: row.version,
            value,
            description: row.description,
          })
        : await api.createParameter(token, {
            key: themeKey,
            value_type: "JSON",
            value,
            description: "控制台和个人中心的主题设置",
          })
      setSnapshot({ row: result.data, settings })
      setDraft(undefined)
      onDraftChange?.(false, false)
      setSaved(true)
      return true
    } catch (reason) {
      onDraftChange?.(!!draft, false)
      if (reason instanceof ApiError && reason.status === 401) onExpired(token)
      else setError(mutationFailure(reason).message)
      return false
    } finally {
      setBusy(false)
      onAccessChange()
    }
  }

  const settings = draft ?? snapshot?.settings
  const disabled = busy || !!error
  return (
    <section className="grid min-w-0 grid-cols-1 gap-5">
      {error && (
        <div
          role="alert"
          className="surface flex flex-wrap items-center gap-3 p-4 text-sm text-destructive"
        >
          {error}
          <Button
            variant="outline"
            size="sm"
            onClick={() =>
              requestPageLeave(() => {
                setDraft(undefined)
                onDraftChange?.(false, false)
                setSnapshot(undefined)
                setError("")
                setSaved(false)
                retry((n) => n + 1)
                onAccessChange()
              })
            }
          >
            重新加载
          </Button>
        </div>
      )}
      {!settings ? (
        !error && (
          <p role="status" className="text-sm text-muted-foreground">
            正在读取主题设置…
          </p>
        )
      ) : library ? (
        <ThemeLibrary
          status={busy ? "正在保存…" : saved ? "已保存" : ""}
          settings={settings}
          busy={busy}
          failure={error}
          save={save}
        />
      ) : (
        <div className="surface @container grid min-w-0 grid-cols-1 overflow-clip">
          <div className="sticky top-0 z-10 flex min-h-[49px] flex-wrap items-center justify-between gap-2 border-b bg-card px-3 py-2.5 sm:px-5">
            <h2 className="flex items-center gap-2 text-base font-semibold">
              <Palette className="size-4 text-muted-foreground" />
              控制台主题
              <span
                role="status"
                className="sr-only text-xs font-normal text-muted-foreground @sm:not-sr-only"
              >
                {busy ? "正在保存…" : saved ? "已保存" : ""}
              </span>
            </h2>
            <div className="ml-auto flex items-center gap-2">
              <Button variant="outline" size="sm" asChild disabled={busy}>
                <PageLink href="/parameters?tab=theme-library">
                  管理主题
                </PageLink>
              </Button>
              {draft && (
                <Button
                  size="sm"
                  disabled={disabled}
                  aria-label="保存控制台主题"
                  onClick={() => void save(draft)}
                >
                  保存
                </Button>
              )}
            </div>
          </div>
          {(["console", "personal"] as const).map((area) => {
            const policy = settings[area]
            const title = area === "console" ? "控制台" : "个人中心"
            function change(patch: Partial<ThemePolicy>) {
              if (!settings || !snapshot || disabled) return
              const next = { ...settings, [area]: { ...policy, ...patch } }
              const changed =
                JSON.stringify(next) !== JSON.stringify(snapshot.settings)
              setSaved(false)
              setDraft(changed ? next : undefined)
              onDraftChange?.(changed, false)
            }
            return (
              <section key={area} aria-label={title}>
                <h3 className="border-b bg-muted/60 px-4 py-2.5 text-sm font-medium sm:px-6">
                  {title}
                </h3>
                <div className="divide-y px-4 sm:px-6">
                  <Row label="默认外观">
                    <div className="inline-flex w-fit max-w-full rounded-lg bg-muted p-1">
                      {themes.map(({ value, label, icon: Icon }) => (
                        <label key={value} className="relative cursor-pointer">
                          <input
                            className="peer sr-only"
                            name={area}
                            value={value}
                            type="radio"
                            checked={policy.appearance === value}
                            disabled={disabled}
                            onChange={() => change({ appearance: value })}
                          />
                          <span className="flex items-center gap-1.5 rounded-md px-2.5 py-1.5 text-xs whitespace-nowrap text-muted-foreground peer-checked:bg-background peer-checked:font-medium peer-checked:text-foreground peer-checked:shadow-sm peer-focus-visible:ring-2 peer-focus-visible:ring-ring peer-disabled:opacity-60 @lg:px-3.5 @lg:text-sm">
                            <Icon className="size-4" />
                            {label}
                          </span>
                        </label>
                      ))}
                    </div>
                  </Row>
                  <Row label="默认主题">
                    <div className="w-full max-w-[21rem]">
                      <PalettePicker
                        disabled={disabled}
                        settings={settings}
                        selected={policy}
                        onChange={(mode, id) => change({ [mode]: id })}
                      />
                    </div>
                  </Row>
                  {area === "console" &&
                    (["allow_appearance", "allow_theme"] as const).map(
                      (key) => {
                        const appearance = key === "allow_appearance"
                        const label = appearance
                          ? "允许用户切换外观"
                          : "允许用户切换主题"
                        return (
                          <Row
                            key={key}
                            label={label}
                            hint={
                              appearance
                                ? "关闭后，用户不能切换跟随系统、浅色或深色。"
                                : "关闭后，用户只能使用这里设置的浅色和深色主题。"
                            }
                          >
                            <Switch.Root
                              aria-label={label}
                              checked={policy[key]}
                              disabled={disabled}
                              onCheckedChange={(checked) =>
                                change({ [key]: checked })
                              }
                              className="h-5 w-9 shrink-0 cursor-pointer rounded-full bg-muted-foreground/45 p-0.5 outline-offset-2 focus-visible:outline-ring disabled:opacity-60 data-[state=checked]:bg-primary"
                            >
                              <Switch.Thumb className="block size-4 rounded-full bg-background shadow-sm transition-transform data-[state=checked]:translate-x-4 data-[state=checked]:bg-primary-foreground" />
                            </Switch.Root>
                          </Row>
                        )
                      }
                    )}
                </div>
              </section>
            )
          })}
        </div>
      )}
    </section>
  )
}

function Row({
  label,
  hint,
  children,
}: {
  label: string
  hint?: string
  children: ReactNode
}) {
  return (
    <div
      className={
        "flex min-w-0 justify-between gap-3 py-4 " +
        (hint ? "items-center" : "flex-col @lg:flex-row @lg:items-center")
      }
    >
      <div className="grid shrink-0 gap-1 text-sm has-[p]:shrink">
        <span className="font-medium">{label}</span>
        {hint && (
          <p className="text-xs leading-5 text-muted-foreground">{hint}</p>
        )}
      </div>
      {children}
    </div>
  )
}
