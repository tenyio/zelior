import {
  BrandSection,
  SiteSection,
  useBrandEditor,
  useSiteEditor,
} from "./brand-settings"
import { UploadSettings, NotificationRows, ChannelPage } from "./site-settings"
import { requestPageLeave, usePageSearch } from "@/lib/page-location"
import { useEffect, useRef, useState } from "react"
import {
  ChevronRight,
  Bell,
  Folder,
  Route,
  Paintbrush,
  Globe,
  LayoutPanelTop,
  MailCheck,
  Palette,
  Search,
  Settings,
  UserPlus,
  type LucideIcon,
} from "lucide-react"

import { PageHeader } from "@/components/shared/page-header"
import { RecordDialog, RecordForm } from "@/components/shared/record-dialog"
import { Button } from "@/components/ui/button"
import { Textarea } from "@/components/ui/textarea"
import { Input } from "@/components/ui/input"
import ThemeSettingsPage from "@/features/themes/theme-settings"
import { api, ApiError, mutationFailure, type BuiltinSetting } from "@/lib/api"
import { homeSnapshot, homeThemeUpdate } from "@/lib/home-theme"
import { pageSizeOptions } from "@/lib/list-query"
import { cn } from "@/lib/utils"
import {
  displaySetting,
  filterSettings,
  pendingSettings,
  settingUpdate,
  settingsGroups,
  type SettingEntry as Entry,
} from "./setting-fields"
import { UnsavedChanges } from "@/components/shared/unsaved-changes"
import type { SettingsProps } from "./types"

const icons: Record<string, LucideIcon> = {
  site: Globe,
  basic: LayoutPanelTop,
  brand: Paintbrush,
  homepage: Route,
  registration: UserPlus,
  verification: MailCheck,
  notifications: Bell,
  attachments: Folder,
  themes: Palette,
}

type Props = SettingsProps & { tab: "settings" | "themes" }

export default function SystemSettings(props: SettingsProps) {
  const search = new URLSearchParams(usePageSearch())
  const channel = search.get("channel")
  const tab = search.get("tab")
  if (tab === "theme-library") return <ThemeSettingsPage {...props} library />
  if (channel === "email" || channel === "sms")
    return <ChannelPage {...props} key={channel} channel={channel} />
  const section = tab === "themes" ? "themes" : "settings"
  return <SettingsIndex key={section} {...props} tab={section} />
}

async function readParameters(token: string, signal: AbortSignal) {
  const { data } = await api.settingsParameters(token, signal)
  return new Map(data.map((row) => [row.key, row]))
}

function SettingsIndex(props: Props) {
  const { token, onExpired, can, tab } = props
  const [query, setQuery] = useState("")
  const site = useSiteEditor(props)
  const brand = useBrandEditor(props)
  const [active, setActive] = useState("site")
  const selectedScroll = useRef<number | null>(null)
  const focusNotifications = useRef(
    new URLSearchParams(window.location.search).get("section") ===
      "notifications"
  )
  const focusTheme = useRef(tab === "themes")
  const [revision, setRevision] = useState(0)
  const [rows, setRows] = useState<Map<string, BuiltinSetting>>()
  const [error, setError] = useState("")
  const [entry, setEntry] = useState<Entry>()
  const [notice, setNotice] = useState("")
  const [drafts, setDrafts] = useState(new Map<string, Entry>())
  const [home, setHome] = useState<ReturnType<typeof homeSnapshot>>()
  const [homeError, setHomeError] = useState(false)
  const [homeDraft, setHomeDraft] = useState<boolean>()
  const gate = "sys.user.register.open"
  const registrationOpen =
    (drafts.get(gate)?.value ?? rows?.get(gate)?.value) === "true"
  const [saving, setSaving] = useState("")
  const [failure, setFailure] = useState<{
    id: string
    message: string
    stale?: boolean
  }>()
  const [upload, setUpload] = useState({ dirty: false, saving: false })
  const [theme, setTheme] = useState({ dirty: false, saving: false })
  const list = useRef<HTMLDivElement>(null)
  const dirty = new Set(
    settingsGroups
      .filter((group) => group.fields.some((field) => drafts.has(field.key)))
      .map((group) => group.id)
  )
  if (site.dirty) dirty.add("site")
  if (brand.dirty) dirty.add("brand")
  if (upload.dirty) dirty.add("attachments")
  if (theme.dirty) dirty.add("themes")
  if (homeDraft !== undefined) dirty.add("homepage")
  const sections = filterSettings(query).map((group) =>
    dirty.has(group.id)
      ? (settingsGroups.find((original) => original.id === group.id) ?? group)
      : group
  )
  function stage(item: Entry) {
    setDrafts((previous) => {
      const next = new Map(previous)
      if (item.value === item.row.value) next.delete(item.row.key)
      else next.set(item.row.key, item)
      return next
    })
  }
  async function saveGroup(id: string) {
    if (saving || !can("system:settings:update") || failure?.stale) return
    setSaving(id)
    setFailure(undefined)
    setNotice("")
    const pending = pendingSettings(id, drafts)
    try {
      if (id === "homepage") {
        if (!home || homeDraft === undefined) return
        const update = homeThemeUpdate(
          { ...home.theme, enabled: homeDraft },
          home.version,
          home.configured ? home.theme : undefined
        )
        const result =
          "enabled" in update
            ? await api.setHomeEnabled(token, update)
            : await api.saveThemeConfig(token, "home", update)
        setHome(homeSnapshot(result))
        setHomeDraft(undefined)
        props.onAccessChange()
        setNotice(id)
        return
      }
      const { data } = await api.saveSettingsParameters(
        token,
        pending.map(({ row, value }) => settingUpdate(row, value))
      )
      setRows((current) => {
        const next = new Map(current)
        for (const row of data) next.set(row.key, row)
        return next
      })
      setDrafts((current) => {
        const next = new Map(current)
        for (const row of data) next.delete(row.key)
        return next
      })
      if (id === "basic") props.onAccessChange()
      setNotice(id)
    } catch (reason) {
      if (reason instanceof ApiError && reason.status === 401) onExpired(token)
      else setFailure({ id, ...mutationFailure(reason) })
    } finally {
      setSaving("")
    }
  }

  function reload() {
    if (failure?.stale) {
      if (failure.id === "homepage") setHomeDraft(undefined)
      setDrafts((current) => {
        const next = new Map(current)
        for (const item of pendingSettings(failure.id, current))
          next.delete(item.row.key)
        return next
      })
    }
    setFailure(undefined)
    props.onAccessChange()
    setRows(undefined)
    setHome(undefined)
    setHomeError(false)
    setEntry(undefined)
    setError("")
    setNotice("")
    setRevision((value) => value + 1)
  }

  useEffect(() => {
    const controller = new AbortController()
    api
      .themeConfig<object>(token, "home", controller.signal)
      .then(homeSnapshot)
      .then((result) => {
        if (!controller.signal.aborted) setHome(result)
      })
      .catch((reason: unknown) => {
        if (controller.signal.aborted) return
        if (reason instanceof ApiError && reason.status === 401)
          onExpired(token)
        else setHomeError(true)
      })
    readParameters(token, controller.signal)
      .then((result) => {
        if (!controller.signal.aborted) setRows(result)
      })
      .catch((reason: unknown) => {
        if (controller.signal.aborted) return
        if (reason instanceof ApiError && reason.status === 401)
          onExpired(token)
        else
          setError(
            reason instanceof ApiError ? reason.message : "无法加载系统设置。"
          )
      })
    return () => controller.abort()
  }, [token, onExpired, revision])

  function showSection(id: string) {
    const panel = list.current
    const card = document.getElementById("setting-" + id)
    if (!panel || !card) return
    panel.scrollTop +=
      card.getBoundingClientRect().top - panel.getBoundingClientRect().top
    selectedScroll.current = panel.scrollTop
    setActive(id)
  }

  useEffect(() => {
    const panel = list.current
    if (!panel) return
    const cards = Array.from(
      panel.querySelectorAll<HTMLElement>("[data-setting]:not([hidden])")
    )
    function sync() {
      if (!panel || selectedScroll.current === panel.scrollTop) return
      selectedScroll.current = null
      const end =
        panel.scrollTop > 0 &&
        panel.scrollTop + panel.clientHeight >= panel.scrollHeight - 2
      const top = panel.getBoundingClientRect().top
      const current = end
        ? cards.at(-1)
        : cards.findLast((card) => card.getBoundingClientRect().top <= top + 16)
      setActive((current ?? cards[0])?.dataset.setting ?? "")
    }
    selectedScroll.current = null
    panel.scrollTop = 0
    sync()
    const frame = requestAnimationFrame(() => {
      if (focusNotifications.current) {
        focusNotifications.current = false
        showSection("notifications")
      }
    })
    panel.addEventListener("scroll", sync, { passive: true })
    const observer = new ResizeObserver(sync)
    observer.observe(panel)
    return () => {
      cancelAnimationFrame(frame)
      observer.disconnect()
      panel.removeEventListener("scroll", sync)
    }
  }, [query])

  return (
    <section className="@container/settings grid min-h-0 min-w-0 flex-1 grid-cols-1 grid-rows-[auto_minmax(0,1fr)] gap-4">
      {dirty.size > 0 && (
        <UnsavedChanges
          settings
          saving={
            !!saving ||
            theme.saving ||
            upload.saving ||
            brand.saving ||
            site.saving
          }
        />
      )}
      <PageHeader
        className="border-b pb-4"
        title={
          <>
            <Settings />
            系统设置
          </>
        }
      />
      <div className="grid min-h-0 min-w-0 grid-cols-1 grid-rows-[auto_minmax(0,1fr)] gap-4 @3xl/settings:grid-cols-[11rem_minmax(0,1fr)] @3xl/settings:grid-rows-1 @3xl/settings:gap-7">
        <nav
          aria-label="设置分类"
          className="flex max-h-[24dvh] flex-wrap gap-1 overflow-y-auto overscroll-contain text-sm @3xl/settings:grid @3xl/settings:max-h-full @3xl/settings:content-start @3xl/settings:gap-0.5"
        >
          {sections.map(({ id, title, group }, index) => {
            const Icon = icons[id]
            return (
              <div key={id}>
                {sections[index - 1]?.group !== group && (
                  <div
                    className={cn(
                      "hidden px-2 pb-1 text-xs text-muted-foreground @3xl/settings:block",
                      index > 0 && "pt-5"
                    )}
                  >
                    {group}
                  </div>
                )}
                <button
                  type="button"
                  aria-current={id === active ? "location" : undefined}
                  onClick={() => showSection(id)}
                  className="flex h-8 w-full items-center gap-2 rounded-md px-2.5 text-left text-muted-foreground hover:bg-foreground/5 hover:text-foreground aria-[current=location]:bg-foreground/10 aria-[current=location]:font-medium aria-[current=location]:text-foreground"
                >
                  <Icon className="size-4" />
                  {title}
                  {dirty.has(id) && (
                    <span
                      aria-label="未保存"
                      className="ml-auto size-1.5 shrink-0 rounded-full bg-amber-600 dark:bg-amber-400"
                    />
                  )}
                </button>
              </div>
            )
          })}
        </nav>
        <div className="flex min-h-0 min-w-0 flex-col gap-4">
          <div className="relative shrink-0">
            <Search
              aria-hidden
              className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground"
            />
            <Input
              type="search"
              aria-label="搜索设置"
              placeholder="搜索设置"
              className="bg-background pl-9"
              value={query}
              onChange={(event) => {
                focusTheme.current = false
                setQuery(event.target.value)
              }}
            />
          </div>
          <div
            ref={list}
            data-settings-scroll=""
            role="region"
            aria-label="设置列表"
            tabIndex={0}
            className="grid min-h-0 min-w-0 flex-1 [scrollbar-gutter:stable] auto-rows-max grid-cols-1 content-start gap-4 overflow-y-auto overscroll-contain px-0.5 pt-px pb-3 outline-none focus-visible:ring-1 focus-visible:ring-ring"
          >
            {error && (
              <div
                role="alert"
                className="flex items-center justify-between gap-3 text-sm text-destructive"
              >
                {error}
                <Button variant="outline" onClick={reload}>
                  重新加载
                </Button>
              </div>
            )}
            {sections.length === 0 && (
              <div className="surface grid justify-items-center gap-3 p-8 text-sm text-muted-foreground">
                没有匹配的设置。
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => setQuery("")}
                >
                  清除搜索
                </Button>
              </div>
            )}
            {settingsGroups.map(({ id }) => {
              const section = sections.find((group) => group.id === id)
              // Keep editors with local drafts mounted while filtering.
              if (id === "notifications")
                return (
                  <NotificationRows key={id} {...props} hidden={!section} />
                )
              if (id === "attachments")
                return (
                  <UploadSettings
                    key={id}
                    {...props}
                    hidden={!section}
                    onState={setUpload}
                  />
                )
              if (id === "themes")
                return (
                  <div
                    key={id}
                    hidden={!section}
                    id="setting-themes"
                    data-setting="themes"
                    className="min-w-0 scroll-mt-20"
                  >
                    <ThemeSettingsPage
                      {...props}
                      library={false}
                      onDraftChange={(dirty, saving) =>
                        setTheme({ dirty, saving })
                      }
                      onReady={() => {
                        if (focusTheme.current) {
                          focusTheme.current = false
                          showSection("themes")
                        }
                      }}
                    />
                  </div>
                )
              if (!section) return null
              const { title, fields } = section
              if (id === "site")
                return <SiteSection key={id} editor={site} access={props} />
              if (id === "brand")
                return <BrandSection key={id} editor={brand} access={props} />
              const Icon = icons[id]
              return (
                <section
                  key={id}
                  id={"setting-" + id}
                  data-setting={id}
                  aria-label={title}
                  className="surface min-w-0 scroll-mt-20 overflow-hidden"
                >
                  <div className="flex min-h-[49px] items-center gap-2 border-b px-4 py-2.5 sm:px-5">
                    <h2 className="flex items-center gap-2 text-base font-semibold">
                      <Icon className="size-4 text-muted-foreground" />
                      {title}
                    </h2>
                    {notice === id && (
                      <span
                        role="status"
                        className="text-xs text-muted-foreground"
                      >
                        已保存
                      </span>
                    )}
                    {dirty.has(id) && (
                      <Button
                        size="sm"
                        className="ml-auto"
                        aria-label={"保存" + title}
                        disabled={
                          !!saving ||
                          !!failure?.stale ||
                          (id === "homepage" ? !home || homeError : !rows)
                        }
                        onClick={() => void saveGroup(id)}
                      >
                        {saving === id ? "正在保存…" : "保存"}
                      </Button>
                    )}
                  </div>
                  {failure?.id === id && (
                    <div
                      role="alert"
                      className="flex items-center justify-between gap-2 border-b p-3 text-sm text-destructive"
                    >
                      {failure.message}
                      {failure.stale && (
                        <Button
                          variant="outline"
                          size="sm"
                          onClick={() => requestPageLeave(reload)}
                        >
                          重新加载
                        </Button>
                      )}
                    </div>
                  )}
                  <div className="divide-y">
                    {id === "homepage" &&
                      (homeError ? (
                        <div
                          role="alert"
                          className="flex items-center justify-between px-5 py-3 text-sm text-destructive"
                        >
                          无法读取主题路由。
                          <Button size="sm" variant="outline" onClick={reload}>
                            重试
                          </Button>
                        </div>
                      ) : (
                        <label className="flex items-center justify-between gap-4 px-3 py-3 text-sm sm:px-5">
                          <span>
                            开启首页
                            <span className="mt-1 block text-xs text-muted-foreground">
                              开启后，访客可以访问首页，管理员可在「外观 →
                              主题」编辑首页。关闭后访问 /
                              将跳转到仪表盘，已保存的主题会保留。
                            </span>
                          </span>
                          <input
                            aria-label="开启首页"
                            type="checkbox"
                            className="size-4 shrink-0 cursor-pointer accent-primary disabled:cursor-default"
                            checked={homeDraft ?? home?.theme.enabled ?? false}
                            disabled={
                              !home ||
                              !can("system:settings:update") ||
                              !!saving ||
                              failure?.stale
                            }
                            onChange={(event) => {
                              setNotice("")
                              const enabled = event.target.checked
                              setHomeDraft(
                                enabled === home?.theme.enabled
                                  ? undefined
                                  : enabled
                              )
                            }}
                          />
                        </label>
                      ))}
                    {fields.map((field) => {
                      const row = rows?.get(field.key)
                      const editable = !!row && can("system:settings:update")
                      if (field.key === gate && row)
                        return (
                          <label
                            key={field.key}
                            className="flex items-center justify-between gap-4 px-3 py-3 text-sm sm:px-5"
                          >
                            <span>
                              {field.label}
                              <span className="mt-1 block text-xs text-muted-foreground">
                                {field.hint}
                              </span>
                            </span>
                            <input
                              aria-label={field.label}
                              type="checkbox"
                              className="size-4 shrink-0 cursor-pointer accent-primary disabled:cursor-default"
                              checked={registrationOpen}
                              disabled={!editable || !!saving || failure?.stale}
                              onChange={(event) => {
                                setNotice("")
                                stage({
                                  row,
                                  field,
                                  value: String(event.target.checked),
                                })
                              }}
                            />
                          </label>
                        )
                      if (
                        !registrationOpen &&
                        field.key !== gate &&
                        field.key.startsWith("sys.user.register.")
                      )
                        return null
                      return (
                        <button
                          type="button"
                          key={field.key}
                          disabled={
                            !editable ||
                            !!saving ||
                            (failure?.stale && failure.id === id)
                          }
                          onClick={() => {
                            if (row) {
                              setNotice("")
                              setEntry(
                                drafts.get(field.key) ?? {
                                  row,
                                  field,
                                  value: row.value,
                                }
                              )
                            }
                          }}
                          className="flex min-h-12 w-full items-center justify-between gap-2 px-3 py-3 text-left text-sm outline-offset-[-3px] enabled:cursor-pointer enabled:hover:bg-muted/60 sm:gap-3 sm:px-5"
                        >
                          <span className="shrink-0">{field.label}</span>
                          <span className="flex min-w-0 items-center gap-1 text-right text-xs text-muted-foreground @sm/settings:gap-2 @sm/settings:text-sm">
                            <span
                              className={
                                field.key === "sys.user.register.reserved"
                                  ? "truncate"
                                  : "wrap-anywhere"
                              }
                            >
                              {row
                                ? displaySetting(
                                    field,
                                    drafts.get(field.key)?.value ?? row.value
                                  )
                                : error
                                  ? "读取失败"
                                  : rows
                                    ? "未配置"
                                    : "加载中…"}
                            </span>
                            {editable && (
                              <ChevronRight className="size-4 shrink-0" />
                            )}
                          </span>
                        </button>
                      )
                    })}
                    {id === "registration" &&
                      registrationOpen &&
                      fields.some((field) => field.key === gate) && (
                        <RegistrationDomains token={token} />
                      )}
                  </div>
                </section>
              )
            })}
          </div>
        </div>
      </div>
      {entry && (
        <SettingEditor
          entry={entry}
          close={() => setEntry(undefined)}
          apply={(value) => {
            stage({ ...entry, value })
            if (!failure?.stale) setFailure(undefined)
            setEntry(undefined)
          }}
        />
      )}
    </section>
  )
}
function RegistrationDomains({ token }: { token: string }) {
  const [domains, setDomains] = useState<string[]>()
  const [error, setError] = useState(false)
  useEffect(() => {
    const controller = new AbortController()
    api
      .dictionaryOptions(token, "sys_email_domain", controller.signal)
      .then((items) => {
        if (!controller.signal.aborted)
          setDomains(items.map((item) => item.value))
      })
      .catch(() => {
        if (!controller.signal.aborted) setError(true)
      })
    return () => controller.abort()
  }, [token])
  return (
    <div className="space-y-2 px-3 py-3 text-sm sm:px-5">
      <div>允许注册的邮箱域名列表</div>
      <div className="flex flex-wrap gap-1.5 text-xs">
        {error
          ? "无法读取邮箱后缀，请检查数据字典。"
          : !domains
            ? "加载中…"
            : domains.length
              ? domains.map((domain) => (
                  <span
                    key={domain}
                    className="rounded-md bg-muted px-2 py-1 wrap-anywhere"
                  >
                    {domain}
                  </span>
                ))
              : "没有启用的域名，暂时无法使用邮箱注册。"}
      </div>
      <p className="text-xs text-muted-foreground">
        使用数据字典「邮箱后缀」中已启用的值，可在字典管理中修改。
      </p>
    </div>
  )
}
function SettingEditor({
  entry,
  close,
  apply,
}: {
  entry: Entry
  close: () => void
  apply: (value: string) => void
}) {
  const { field, row } = entry
  const [value, setValue] = useState(entry.value)
  const choices =
    row.key === "ui.default_page_size"
      ? pageSizeOptions.map(String)
      : row.value_type === "BOOLEAN"
        ? ["true", "false"]
        : undefined
  return (
    <RecordDialog title={field.label} description={field.hint} onClose={close}>
      <RecordForm
        busy={false}
        submitLabel="确定"
        onCancel={close}
        onSubmit={(event) => {
          event.preventDefault()
          apply(value)
        }}
        submitDisabled={value === entry.value}
      >
        {row.key === "sys.user.register.reserved" ? (
          <Textarea
            aria-label={field.label}
            maxLength={4096}
            rows={5}
            value={value}
            onChange={(event) => setValue(event.target.value)}
          />
        ) : choices ? (
          <select
            aria-label={field.label}
            className="h-9 rounded-md border bg-background px-2 text-sm"
            value={value}
            onChange={(e) => setValue(e.target.value)}
          >
            {choices.map((choice) => (
              <option key={choice} value={choice}>
                {displaySetting(field, choice)}
              </option>
            ))}
          </select>
        ) : (
          <Input
            aria-label={field.label}
            value={value}
            onChange={(e) => setValue(e.target.value)}
            type={field.range ? "number" : "text"}
            min={field.range?.[0]}
            max={field.range?.[1]}
            maxLength={row.key === "ui.app_name" ? 80 : 64}
            required
          />
        )}
        <p className="text-xs text-muted-foreground">
          确定后，请在所属设置分区点击保存。
        </p>
      </RecordForm>
    </RecordDialog>
  )
}
