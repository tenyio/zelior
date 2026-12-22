export const widgetInfo = {
  users: { label: "用户总数", href: "/console/users", category: "统计" },
  roles: { label: "角色总数", href: "/console/roles", category: "统计" },
  attachments: { label: "附件总数", href: "/console/attachments", category: "统计" },
  logs: { label: "操作记录", href: "/console/operation-logs", category: "统计" },
  shortcuts: { label: "快捷访问", href: "", category: "常用" },
  // Keep the persisted widget ID so device layouts retain position and limit.
  activity: { label: "消息通知", href: "", category: "常用" },
  monitor: { label: "服务状态", href: "/console/monitor", category: "常用" },
} as const

export type WidgetID = keyof typeof widgetInfo
export type Widget = {
  id: WidgetID
  span?: number
  height?: number
  hidden?: string[]
  limit?: number
}
export const devices = ["desktop", "tablet", "mobile"] as const
export type Device = (typeof devices)[number]
export type WorkspacePreferences = Record<Device, Widget[]>
export const widgetIDs = Object.keys(widgetInfo) as WidgetID[]

export function availableWidgets(hrefs: string[]) {
  return widgetIDs.filter(
    (id) =>
      id === "shortcuts" ||
      id === "activity" ||
      hrefs.includes(widgetInfo[id].href)
  )
}

export function defaultLayout(): Widget[] {
  return widgetIDs.filter((id) => id !== "monitor").map((id) => ({ id }))
}

function readLayout(value: unknown): Widget[] {
  if (!Array.isArray(value)) return defaultLayout()
  const rows: Widget[] = []
  for (const item of value) {
    if (
      !item ||
      !widgetIDs.includes(item.id) ||
      rows.some((row) => row.id === item.id)
    )
      continue
    const row: Widget = { id: item.id }
    if ([2, 3, 4, 6].includes(item.span)) row.span = item.span
    if (
      Number.isInteger(item.height) &&
      item.height >= 96 &&
      item.height <= 720
    )
      row.height = item.height
    if (item.id === "shortcuts" && Array.isArray(item.hidden))
      row.hidden = item.hidden.filter((id: unknown) => typeof id === "string")
    if (item.id === "activity" && [3, 5, 10].includes(item.limit))
      row.limit = item.limit
    rows.push(row)
  }
  return value.length && !rows.length ? defaultLayout() : rows
}

export function decodeWorkspace(
  raw: string | null
): Pick<WorkspacePreferences, "desktop" | "mobile"> {
  try {
    const value = JSON.parse(raw ?? "null")
    if (value?.desktop || value?.mobile) {
      return {
        desktop: readLayout(value.desktop),
        mobile: readLayout(value.mobile),
      }
    }
    if (!value) return { desktop: defaultLayout(), mobile: defaultLayout() }
    // The former summary switch also controlled the monitor card.
    const layout = widgetIDs
      .filter((id) => id !== "attachments")
      .map((id) => ({ id }))
      .filter(
        ({ id }) =>
          value?.[id === "shortcuts" || id === "activity" ? id : "summary"] !==
          false
      )
    return { desktop: layout, mobile: layout }
  } catch {
    return { desktop: defaultLayout(), mobile: defaultLayout() }
  }
}

// Compare and save equivalent settings identically after edits are undone.
function normalize(rows: Widget[]) {
  return rows.map(({ id, span, height, hidden, limit }) => ({
    id,
    span,
    height,
    hidden: hidden?.length ? [...hidden].sort() : undefined,
    limit: limit === 5 ? undefined : limit,
  }))
}
export type StoredWorkspace = Record<
  Device,
  { version: number; widgets: Widget[] }
>

export function workspacePatch(
  saved: StoredWorkspace,
  draft: WorkspacePreferences
) {
  const changes: Partial<StoredWorkspace> = {}
  for (const device of devices) {
    const { version, widgets } = saved[device]
    if (
      JSON.stringify(normalize(widgets)) !==
      JSON.stringify(normalize(draft[device]))
    ) {
      changes[device] = { version, widgets: draft[device] }
    }
  }
  return changes
}

export function legacyPatch(
  saved: StoredWorkspace,
  raw: string | null,
  pages: string[]
) {
  const changes: Partial<StoredWorkspace> = {}
  if (!raw) return changes
  // Invalid cache data must not claim the first writer's version.
  try {
    const value = JSON.parse(raw)
    if (
      !Array.isArray(value?.desktop) &&
      !Array.isArray(value?.mobile) &&
      !["summary", "activity", "shortcuts"].some(
        (key) => typeof value?.[key] === "boolean"
      )
    )
      return changes
  } catch {
    return changes
  }
  const legacy = decodeWorkspace(raw)
  for (const device of ["desktop", "mobile"] as const) {
    if (saved[device].version !== 0) continue
    const allowed = new Set(saved[device].widgets.map((w) => w.id))
    if (pages.includes("monitor")) allowed.add("monitor")
    const widgets = legacy[device]
      .filter((w) => allowed.has(w.id))
      .map((w) => ({
        ...w,
        ...(w.hidden
          ? {
              hidden: [...new Set(w.hidden.filter((id) => pages.includes(id)))],
            }
          : {}),
        ...(device === "mobile" && w.span ? { span: w.span < 4 ? 3 : 6 } : {}),
      }))
    changes[device] = { version: 0, widgets }
  }
  return changes
}

export function moveWidget(rows: Widget[], id: WidgetID, to: WidgetID) {
  const from = rows.findIndex((row) => row.id === id)
  const target = rows.findIndex((row) => row.id === to)
  if (from < 0 || target < 0 || from === target) return rows
  const next = [...rows]
  next.splice(target, 0, ...next.splice(from, 1))
  return next
}

// Only the automatic shortcuts/messages row should absorb spare viewport height.
export function workspaceGridRows(visible: Widget[], device: Device) {
  if (
    device === "mobile" ||
    visible.some((item) => item.height || item.span) ||
    visible.at(-2)?.id !== "shortcuts" ||
    visible.at(-1)?.id !== "activity" ||
    visible.slice(0, -2).some(({ id }) => widgetInfo[id].category !== "统计")
  )
    return
  const stats = visible.length - 2
  const rows = device === "tablet" ? Math.ceil(stats / 2) : Math.min(stats, 1)
  return "auto ".repeat(rows) + "1fr"
}

export function widgetSpan(item: Widget, visible: Widget[], device: Device) {
  const mobile = device === "mobile"
  if (item.span) return mobile ? (item.span < 4 ? 3 : 6) : item.span
  if (widgetInfo[item.id].category === "统计") {
    const cards = visible.filter(
      (row) => widgetInfo[row.id].category === "统计"
    )
    if (
      device !== "desktop" &&
      cards.length % 2 &&
      cards.at(-1)?.id === item.id
    )
      return 6
    return device !== "desktop" ? 3 : 6 / cards.length
  }
  if (
    !mobile &&
    (item.id === "shortcuts" || item.id === "activity") &&
    visible.some(
      (row) => row.id === (item.id === "shortcuts" ? "activity" : "shortcuts")
    )
  )
    return 3
  return 6
}
