import { UploadSettings, NotificationRows, ChannelPage } from "./site-settings"
import { requestPageLeave, usePageSearch } from "@/lib/page-location"
import { useEffect, useRef, useState } from "react"
import {
  ChevronRight,
  Bell,
  Folder,
  LayoutPanelTop,
  MailCheck,
  Palette,
  Search,
  Settings,
  SlidersHorizontal,
  UserPlus,
  type LucideIcon,
} from "lucide-react"

import { PageHeader } from "@/components/shared/page-header"
import { RecordDialog, RecordForm } from "@/components/shared/record-dialog"
import { Button } from "@/components/ui/button"
import { Textarea } from "@/components/ui/textarea"
import { Input } from "@/components/ui/input"
import ThemeSettingsPage from "@/features/themes/theme-settings"
import { api, ApiError, mutationFailure, type Parameter } from "@/lib/api"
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
import type { ParameterProps } from "./parameters"

const icons: Record<string, LucideIcon> = {
  basic: LayoutPanelTop,
  registration: UserPlus,
  verification: MailCheck,
  notifications: Bell,
  attachments: Folder,
  themes: Palette,
}

type Props = ParameterProps & { tab: "settings" | "themes" | "theme-library" }

export default function SystemSettings(props: Props) {
  const channel = new URLSearchParams(usePageSearch()).get("channel")
  if (props.tab === "settings" && (channel === "email" || channel === "sms"))
    return <ChannelPage {...props} key={channel} channel={channel} />
  if (props.tab === "theme-library")
    return <ThemeSettingsPage {...props} library />
  return <SettingsIndex key={props.tab} {...props} />
}

async function readParameters(token: string, signal: AbortSignal) {
  const wanted = new Set(
    settingsGroups.flatMap((group) => group.fields.map((field) => field.key))
  )
  const rows = new Map<string, Parameter>()
  for (let page = 1; ; page++) {
    const query = new URLSearchParams({ page: String(page), page_size: "50" })
    const result = await api.parameters(token, query, signal)
    for (const row of result.data)
      if (wanted.has(row.key)) rows.set(row.key, row)
    if (rows.size === wanted.size || page * result.page_size >= result.total)
      return rows
  }
}

function SettingsIndex(props: Props) {
  const { token, onExpired, can, tab } = props
  const [query, setQuery] = useState("")
  const [active, setActive] = useState("basic")
  const selectedScroll = useRef<number | null>(null)
  const focusNotifications = useRef(
    new URLSearchParams(window.location.search).get("section") ===
      "notifications"
  )
  const focusTheme = useRef(tab === "themes")
  const [revision, setRevision] = useState(0)
  const [rows, setRows] = useState<Map<string, Parameter>>()
  const [error, setError] = useState("")
  const [entry, setEntry] = useState<Entry>()
  const [notice, setNotice] = useState("")
  const [drafts, setDrafts] = useState(new Map<string, Entry>())
  const gate = "sys.user.register.open"
  const registrationOpen =
    (drafts.get(gate)?.value ?? rows?.get(gate)?.value) === "true"
  const [saving, setSaving] = useState("")
  const [failure, setFailure] = useState<{
    id: string
    key: string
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
  if (upload.dirty) dirty.add("attachments")
  if (theme.dirty) dirty.add("themes")
  const sections = filterSettings(query).map((group) =>
    dirty.has(group.id)
      ? (settingsGroups.find((original) => original.id === group.id) ?? group)
      : group
  )
  const hasTheme = sections.some((section) => section.id === "themes")
  function stage(item: Entry) {
    setDrafts((previous) => {
      const next = new Map(previous)
      if (item.value === item.row.value) next.delete(item.row.key)
      else next.set(item.row.key, item)
      return next
    })
  }
  async function saveGroup(id: string) {
    if (saving || !can("system:parameter:update") || failure?.stale) return
    setSaving(id)
    setFailure(undefined)
    setNotice("")
    const pending = pendingSettings(id, drafts)
    const saved: string[] = []
    for (const item of pending) {
      try {
        const { data } = await api.updateParameter(
          token,
          item.row.id,
          settingUpdate(item.row, item.value)
        )
        setRows((current) => new Map(current).set(data.key, data))
        stage({ ...item, row: data, value: data.value })
        saved.push(item.field.label)
      } catch (reason) {
        if (reason instanceof ApiError && reason.status === 401)
          onExpired(token)
        else {
          const { message, stale } = mutationFailure(reason)
          const done = saved.length ? saved.join("、") + "已保存。" : ""
          setFailure({
            id,
            key: item.row.key,
            stale,
            message: done + "「" + item.field.label + "」" + message,
          })
        }
        setSaving("")
        if (id === "basic") props.onAccessChange()
        return
      }
    }
    if (id === "basic") props.onAccessChange()
    setSaving("")
    setNotice(id)
  }

  function reload() {
    if (failure?.stale) {
      const stale = drafts.get(failure.key)
      if (stale) stage({ ...stale, value: stale.row.value })
    }
    setFailure(undefined)
    props.onAccessChange()
    setRows(undefined)
    setEntry(undefined)
    setError("")
    setNotice("")
    setRevision((value) => value + 1)
  }

  useEffect(() => {
    const controller = new AbortController()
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
      {(drafts.size > 0 || theme.dirty || upload.dirty) && (
        <UnsavedChanges
          settings
          saving={!!saving || theme.saving || upload.saving}
        />
      )}
      <PageHeader
        className="border-b pb-4"
        title={
          <>
            <Settings />
            设置
          </>
        }
        actions={[
          {
            label: "参数管理",
            icon: <SlidersHorizontal />,
            href: "/parameters",
          },
        ]}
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
            {sections
              .filter((section) => section.fields.length > 0)
              .map(({ id, title, fields }) => {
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
                          disabled={!!saving || !!failure?.stale || !rows}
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
                      {fields.map((field) => {
                        const row = rows?.get(field.key)
                        const editable = !!row && can("system:parameter:update")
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
                                disabled={
                                  !editable || !!saving || failure?.stale
                                }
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
                              (failure?.stale && failure.key === field.key)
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
            <NotificationRows
              {...props}
              hidden={!sections.some((s) => s.id === "notifications")}
            />
            <UploadSettings
              {...props}
              hidden={!sections.some((s) => s.id === "attachments")}
              onState={setUpload}
            />
            <div
              hidden={!hasTheme}
              id="setting-themes"
              data-setting="themes"
              className="min-w-0 scroll-mt-20"
            >
              <ThemeSettingsPage
                {...props}
                library={false}
                onDraftChange={(dirty, saving) => setTheme({ dirty, saving })}
                onReady={() => {
                  if (focusTheme.current) {
                    focusTheme.current = false
                    showSection("themes")
                  }
                }}
              />
            </div>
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
