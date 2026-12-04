import { useEffect, useState, type FormEvent } from "react"
import { ChevronDown, ChevronRight } from "lucide-react"
import { useDefaultPageSize } from "@/hooks/use-default-page-size"

import { AdminList, ListSearch, StatusBadge } from "@/components/shared/admin-list"
import { MenuIconPicker } from "./menu-icon-picker"
import {
  DeleteRecordDialog,
  RecordDetails,
  RecordDialog,
  RecordForm,
} from "@/components/shared/record-dialog"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import {
  api,
  ApiError,
  type MenuOpenMode,
  type MenuRecord,
  type NewMenu,
} from "@/lib/api"
import { orderMenuTree } from "@/lib/menu-tree"
import { findMenuIcon } from "@/lib/menu-icons"

const kinds = { CATALOG: "目录", PAGE: "页面", BUTTON: "按钮" }
const openModes: Record<MenuOpenMode, string> = {
  INTERNAL: "系统内页面",
  IFRAME: "内嵌 iframe",
  NEW_WINDOW: "新窗口",
}
const childKinds = {
  CATALOG: ["CATALOG", "PAGE"],
  PAGE: ["BUTTON"],
  BUTTON: [],
} as const
const filtersInitial = { keyword: "", kind: "", status: "" }
type MenuAction =
  | { kind: "create"; parent?: MenuRecord }
  | { kind: "edit" | "delete"; menu: MenuRecord }
type MenuTree = ReturnType<typeof orderMenuTree<MenuRecord>>
const selectClass =
  "h-8 w-full rounded-lg border border-input bg-background px-2.5 text-sm disabled:text-muted-foreground"

export function Menus({
  token,
  can,
  isSuperAdmin,
  onExpired,
  onAccessChange,
}: {
  token: string
  can: (permission: string) => boolean
  isSuperAdmin: boolean
  onExpired: (token: string) => void
  onAccessChange: () => void
}) {
  const [filters, setFilters] = useState(filtersInitial)
  const [page, setPage] = useState(1)
  const defaultPageSize = useDefaultPageSize()
  const [pageSize, setPageSize] = useState(defaultPageSize)
  const [expanded, setExpanded] = useState<Set<string>>(() => new Set())
  const [revision, setRevision] = useState(0)
  const [snapshot, setSnapshot] = useState<{
    revision: number
    menus?: MenuRecord[]
    error?: string
  }>()
  const [selected, setSelected] = useState<string>()
  const [action, setAction] = useState<MenuAction>()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<{ message: string; stale?: boolean }>()
  const [notice, setNotice] = useState("")
  const loading = snapshot?.revision !== revision
  const tree = orderMenuTree(snapshot?.menus ?? [])
  const lookup = new Map(tree.map(({ menu }) => [menu.id, menu]))
  const keyword = filters.keyword.toLowerCase()
  const filtering = Boolean(keyword || filters.kind || filters.status)
  const branches = new Set(
    tree
      .filter(({ depth }, index) => (tree[index + 1]?.depth ?? 0) > depth)
      .map(({ menu }) => menu.id)
  )
  let collapsedDepth: number | undefined
  const visibleTree = tree.filter(({ menu, depth }) => {
    if (collapsedDepth !== undefined && depth > collapsedDepth) return false
    collapsedDepth = expanded.has(menu.id) ? undefined : depth
    return true
  })
  const matching = filtering
    ? tree.filter(
        ({ menu }) =>
          (!keyword ||
            [
              menu.title,
              menu.permission_code,
              menu.route_path,
              menu.target_url,
            ].some((value) => value?.toLowerCase().includes(keyword))) &&
          (!filters.kind || filters.kind === menu.kind) &&
          (!filters.status || filters.status === menu.status)
      )
    : visibleTree
  const visiblePage = Math.min(
    page,
    Math.max(1, Math.ceil(matching.length / pageSize))
  )
  const editing = action?.kind === "edit" ? action.menu : undefined
  const deleting = action?.kind === "delete" ? action.menu : undefined
  const parent = action?.kind === "create" ? action.parent : undefined

  useEffect(() => {
    const controller = new AbortController()
    api
      .menus(token, controller.signal)
      .then((menus) => {
        if (!controller.signal.aborted) setSnapshot({ revision, menus })
      })
      .catch((reason: unknown) => {
        if (controller.signal.aborted) return
        if (reason instanceof ApiError && reason.status === 401)
          onExpired(token)
        else
          setSnapshot({
            revision,
            error:
              reason instanceof ApiError ? reason.message : "无法加载菜单。",
          })
      })
    return () => controller.abort()
  }, [onExpired, revision, token])

  function close() {
    setAction(undefined)
    setError(undefined)
  }

  function reload() {
    setRevision((value) => value + 1)
  }

  function toggleBranch(id: string) {
    setPage(visiblePage)
    setExpanded((previous) => {
      const next = new Set(previous)
      if (next.has(id)) next.delete(id)
      else next.add(id)
      return next
    })
  }

  async function save(input?: NewMenu) {
    if (!action || busy || error?.stale) return
    setBusy(true)
    setError(undefined)
    setNotice("")
    try {
      if (action.kind === "delete") {
        await api.deleteMenu(token, action.menu.id, action.menu.version)
        setNotice(`已删除菜单「${action.menu.title}」。`)
      } else if (input) {
        const {
          parent_id,
          title,
          status,
          sort_order,
          open_mode,
          route_path,
          target_url,
          icon,
          icon_color,
        } = input
        const editableDestination =
          editing?.kind === "PAGE" && !editing.built_in
        const { data } = editing
          ? await api.updateMenu(token, editing.id, {
              parent_id,
              title,
              status,
              sort_order,
              ...(editing.kind !== "BUTTON" && { icon, icon_color }),
              ...(editableDestination && { open_mode, route_path, target_url }),
              version: editing.version,
            })
          : await api.createMenu(token, input)
        setNotice(`已${editing ? "保存" : "新增"}菜单「${data.title}」。`)
        if (parent) {
          const branch = new Set<string>()
          let ancestor: MenuRecord | undefined = parent
          while (ancestor && !branch.has(ancestor.id)) {
            branch.add(ancestor.id)
            ancestor = ancestor.parent_id
              ? lookup.get(ancestor.parent_id)
              : undefined
          }
          setExpanded((previous) => new Set([...previous, ...branch]))
        }
      }
      close()
      reload()
      onAccessChange()
    } catch (reason) {
      if (reason instanceof ApiError && reason.status === 401) onExpired(token)
      else
        setError({
          message:
            reason instanceof ApiError
              ? reason.message
              : "无法确认操作结果，请刷新列表后重试。",
          stale:
            reason instanceof ApiError && reason.code === "VERSION_CONFLICT",
        })
    } finally {
      setBusy(false)
    }
  }

  const feedback = error && (
    <div className="grid gap-2">
      <p className="text-sm text-destructive" role="alert">
        {error.message}
      </p>
      {error.stale && (
        <Button
          type="button"
          variant="outline"
          className="justify-self-start"
          onClick={() => {
            close()
            reload()
          }}
        >
          刷新列表
        </Button>
      )}
    </div>
  )

  return (
    <AdminList
      title="菜单管理"
      description="维护目录、页面和按钮权限。"
      entity="菜单"
      loading={loading}
      error={loading ? undefined : snapshot?.error}
      result={
        loading || snapshot?.error
          ? undefined
          : {
              data: matching.slice(
                (visiblePage - 1) * pageSize,
                visiblePage * pageSize
              ),
              total: matching.length,
              page: visiblePage,
              page_size: pageSize,
            }
      }
      notice={notice}
      empty="没有符合条件的菜单。"
      rowKey={({ menu }) => menu.id}
      onRefresh={reload}
      onPageChange={setPage}
      onPageSizeChange={(size) => {
        setPageSize(size)
        setPage(1)
      }}
      onCreate={isSuperAdmin ? () => setAction({ kind: "create" }) : undefined}
      search={
        <ListSearch
          disabled={!!action || !!selected}
          fields={[
            {
              name: "keyword",
              label: "关键词",
              placeholder: "搜索名称、地址或权限标识",
              maxLength: 128,
            },
            {
              name: "kind",
              label: "类型",
              options: [
                { value: "", label: "全部" },
                ...Object.entries(kinds).map(([value, label]) => ({
                  value,
                  label,
                })),
              ],
            },
          ]}
          status
          onSearch={(fields) => {
            setFilters({
              keyword: String(fields.get("keyword") ?? "").trim(),
              kind: String(fields.get("kind") ?? ""),
              status: String(fields.get("status") ?? ""),
            })
            setPage(1)
          }}
          onReset={() => {
            setFilters(filtersInitial)
            setPage(1)
          }}
        />
      }
      columns={[
        {
          id: "title",
          title: "名称",
          render: ({ menu, depth }) => {
            const open = expanded.has(menu.id)
            const Icon = findMenuIcon(menu.icon)?.Icon
            return (
              <div
                className="flex items-center gap-1 font-medium"
                style={{ paddingInlineStart: 16 * Math.min(depth, 5) }}
              >
                {!filtering &&
                  (branches.has(menu.id) ? (
                    <Button
                      type="button"
                      size="icon-xs"
                      variant="ghost"
                      aria-label={`${open ? "折叠" : "展开"}${menu.title}`}
                      aria-expanded={open}
                      disabled={!!action || !!selected}
                      onClick={() => toggleBranch(menu.id)}
                    >
                      {open ? (
                        <ChevronDown aria-hidden="true" />
                      ) : (
                        <ChevronRight aria-hidden="true" />
                      )}
                    </Button>
                  ) : (
                    <span className="size-6 shrink-0" aria-hidden="true" />
                  ))}
                {Icon && (
                  <Icon
                    className="size-4 shrink-0 text-muted-foreground"
                    style={{ color: menu.icon_color ?? undefined }}
                    aria-hidden="true"
                  />
                )}
                {menu.title}
              </div>
            )
          },
        },
        { id: "kind", title: "类型", render: ({ menu }) => kinds[menu.kind] },
        {
          id: "open_mode",
          title: "打开方式",
          render: ({ menu }) =>
            menu.kind === "PAGE"
              ? openModes[menu.open_mode ?? "INTERNAL"]
              : "—",
        },
        {
          id: "permission",
          title: "权限标识",
          render: ({ menu }) => menu.permission_code ?? "—",
        },
        {
          id: "status",
          title: "状态",
          render: ({ menu }) => <StatusBadge status={menu.status} />,
        },
        { id: "sort", title: "排序", render: ({ menu }) => menu.sort_order },
      ]}
      rowActions={({ menu }) => ({
        label: menu.title,
        onView: can("system:menu:read")
          ? () => setSelected(menu.id)
          : undefined,
        onEdit: isSuperAdmin
          ? () => setAction({ kind: "edit", menu })
          : undefined,
        onCreateChild:
          isSuperAdmin && childKinds[menu.kind].length > 0
            ? () => setAction({ kind: "create", parent: menu })
            : undefined,
        onDelete:
          isSuperAdmin && !menu.built_in
            ? () => setAction({ kind: "delete", menu })
            : undefined,
      })}
      editor={
        deleting ? (
          <DeleteRecordDialog
            title="删除菜单"
            name={deleting.title}
            description="此操作会一并删除所有下级菜单，并移除这些菜单与角色的绑定。"
            busy={busy}
            confirmDisabled={error?.stale}
            feedback={feedback}
            onCancel={close}
            onConfirm={() => void save()}
          />
        ) : action ? (
          <RecordDialog
            title={editing ? "编辑菜单" : parent ? "新增子菜单" : "新增菜单"}
            busy={busy}
            onClose={close}
          >
            <MenuForm
              tree={tree}
              editing={editing}
              parent={parent}
              busy={busy}
              stale={error?.stale}
              onCancel={close}
              onSave={(input) => void save(input)}
            >
              {feedback}
            </MenuForm>
          </RecordDialog>
        ) : (
          selected && (
            <RecordDetails
              key={selected}
              title="菜单详情"
              id={selected}
              token={token}
              load={api.menu}
              onExpired={onExpired}
              onClose={() => setSelected(undefined)}
              fields={(menu) => [
                { label: "名称", value: menu.title },
                { label: "类型", value: kinds[menu.kind] },
                ...(menu.kind !== "BUTTON"
                  ? [
                      {
                        label: "图标",
                        value: findMenuIcon(menu.icon)?.label ?? "无图标",
                      },
                    ]
                  : []),
                {
                  label: "上级菜单",
                  value: menu.parent_id
                    ? (lookup.get(menu.parent_id)?.title ?? menu.parent_id)
                    : "顶级",
                },
                {
                  label: "打开方式",
                  value:
                    menu.kind === "PAGE"
                      ? openModes[menu.open_mode ?? "INTERNAL"]
                      : "—",
                },
                {
                  label: "地址",
                  value: menu.target_url ?? menu.route_path ?? "—",
                },
                { label: "权限标识", value: menu.permission_code ?? "—" },
                { label: "排序", value: menu.sort_order },
                { label: "状态", value: <StatusBadge status={menu.status} /> },
              ]}
            />
          )
        )
      }
    />
  )
}

function MenuForm({
  tree,
  editing,
  parent,
  busy,
  stale,
  onCancel,
  onSave,
  children,
}: {
  tree: MenuTree
  editing?: MenuRecord
  parent?: MenuRecord
  busy: boolean
  stale?: boolean
  onCancel: () => void
  onSave: (input: NewMenu) => void
  children: React.ReactNode
}) {
  const availableKinds = parent
    ? childKinds[parent.kind]
    : (Object.keys(kinds) as MenuRecord["kind"][])
  const [kind, setKind] = useState(
    editing?.kind ?? availableKinds[0] ?? "CATALOG"
  )
  const [icon, setIcon] = useState(editing?.icon ?? null)
  const [iconColor, setIconColor] = useState(editing?.icon_color ?? null)
  const [openMode, setOpenMode] = useState<MenuOpenMode>(
    editing?.open_mode ?? "INTERNAL"
  )
  const [routePath, setRoutePath] = useState(editing?.route_path ?? "")
  const [targetURL, setTargetURL] = useState(editing?.target_url ?? "")
  const destinationLocked = !!editing?.built_in
  const editingIndex = tree.findIndex(({ menu }) => menu.id === editing?.id)
  const family = new Set<string>()
  if (editingIndex >= 0) {
    for (let index = editingIndex; index < tree.length; index++) {
      const { menu, depth } = tree[index]
      if (index > editingIndex && depth <= tree[editingIndex].depth) break
      family.add(menu.id)
    }
  }
  const parents = tree.filter(
    ({ menu }) =>
      menu.id === editing?.parent_id ||
      (!family.has(menu.id) &&
        menu.kind === (kind === "BUTTON" ? "PAGE" : "CATALOG"))
  )
  const allowRoot =
    kind !== "BUTTON" || (!!editing && editing.parent_id === null)

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const data = new FormData(event.currentTarget)
    onSave({
      kind,
      icon: kind === "BUTTON" ? null : icon,
      icon_color: kind === "BUTTON" || !icon ? null : iconColor,
      parent_id: parent?.id ?? (String(data.get("parent_id") ?? "") || null),
      title: String(data.get("title") ?? "").trim(),
      open_mode: kind === "PAGE" ? openMode : "INTERNAL",
      route_path:
        kind === "PAGE" && openMode === "INTERNAL"
          ? routePath.trim() || null
          : null,
      target_url:
        kind === "PAGE" && openMode !== "INTERNAL"
          ? targetURL.trim() || null
          : null,
      permission_code: String(data.get("permission_code") ?? "").trim() || null,
      sort_order: Number(data.get("sort_order")),
      status: data.get("status") === "DISABLED" ? "DISABLED" : "ENABLED",
    })
  }

  return (
    <RecordForm
      busy={busy}
      submitDisabled={stale}
      onCancel={onCancel}
      onSubmit={submit}
    >
      <label className="grid gap-1.5 text-sm">
        名称
        <Input
          name="title"
          defaultValue={editing?.title}
          required
          maxLength={100}
        />
      </label>
      <label className="grid gap-1.5 text-sm">
        类型
        <select
          className={selectClass}
          disabled={!!editing || availableKinds.length === 1}
          value={kind}
          onChange={(event) =>
            setKind(event.target.value as MenuRecord["kind"])
          }
        >
          {availableKinds.map((value) => (
            <option key={value} value={value}>
              {kinds[value]}
            </option>
          ))}
        </select>
      </label>
      <label className="grid gap-1.5 text-sm">
        上级菜单
        {parent ? (
          <Input readOnly value={parent.title} />
        ) : (
          <select
            key={kind}
            className={selectClass}
            name="parent_id"
            required={!allowRoot}
            defaultValue={editing?.parent_id ?? ""}
          >
            <option value="" disabled={!allowRoot}>
              {allowRoot ? "顶级" : "请选择页面"}
            </option>
            {parents.map(({ menu, depth }) => (
              <option
                key={menu.id}
                value={menu.id}
              >{`${"　".repeat(Math.min(depth, 5))}${menu.title}`}</option>
            ))}
          </select>
        )}
      </label>
      {kind !== "BUTTON" && (
        <MenuIconPicker
          value={icon}
          color={iconColor}
          onChange={(value, color) => {
            setIcon(value)
            setIconColor(color)
          }}
        />
      )}
      {kind === "PAGE" && (
        <>
          <label className="grid gap-1.5 text-sm">
            打开方式
            <select
              name="open_mode"
              className={selectClass}
              disabled={destinationLocked}
              value={openMode}
              onChange={(event) =>
                setOpenMode(event.target.value as MenuOpenMode)
              }
            >
              {Object.entries(openModes).map(([value, label]) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </select>
          </label>
          {openMode === "INTERNAL" ? (
            <label className="grid gap-1.5 text-sm">
              路由
              <Input
                name="route_path"
                value={routePath}
                onChange={(event) => setRoutePath(event.target.value)}
                disabled={destinationLocked}
                required={!destinationLocked}
                maxLength={128}
                placeholder="例如 /reports"
              />
            </label>
          ) : (
            <label className="grid gap-1.5 text-sm">
              目标地址
              <Input
                name="target_url"
                type="url"
                value={targetURL}
                onChange={(event) => setTargetURL(event.target.value)}
                required
                maxLength={2048}
                placeholder="https://example.com"
              />
              {openMode === "IFRAME" && (
                <span className="text-xs text-muted-foreground">
                  目标站点需允许被嵌入。
                </span>
              )}
            </label>
          )}
        </>
      )}
      <label className="grid gap-1.5 text-sm">
        权限标识
        <Input
          name="permission_code"
          defaultValue={editing?.permission_code ?? ""}
          disabled={!!editing}
          required={kind === "BUTTON" && !editing}
          maxLength={128}
          placeholder="例如 system:report:read"
        />
      </label>
      <div className="grid grid-cols-2 gap-3">
        <label className="grid gap-1.5 text-sm">
          排序
          <Input
            name="sort_order"
            type="number"
            required
            min={0}
            max={999999}
            defaultValue={editing?.sort_order ?? 0}
          />
        </label>
        <label className="grid gap-1.5 text-sm">
          状态
          <select
            name="status"
            className={selectClass}
            defaultValue={editing?.status ?? "ENABLED"}
          >
            <option value="ENABLED">启用</option>
            <option value="DISABLED">停用</option>
          </select>
        </label>
      </div>
      {children}
    </RecordForm>
  )
}
