import { useState, type PointerEvent } from "react"
import {
  ArrowDown,
  ArrowUp,
  ChevronDown,
  CirclePlus,
  Copy,
  GripVertical,
  ListTree,
  Pencil,
  Plus,
  RefreshCw,
  Star,
  Trash2,
} from "lucide-react"
import { PageHeader, HeaderButton } from "@/components/shared/page-header"
import {
  RecordDialog,
  RecordForm,
  DeleteRecordDialog,
} from "@/components/shared/record-dialog"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuItem as Action,
  DropdownMenuSeparator,
} from "@/components/ui/dropdown-menu"
import { Input } from "@/components/ui/input"
import { workspaceNavigation } from "@/routes/admin-routes"
import { personalPages } from "@/features/settings/settings-navigation"
import { cn } from "@/lib/utils"
import { request } from "@/lib/http"
import { useContent, type ContentProps } from "./use-content"
import { IconField } from "./icon-library"
import { MenuIcon } from "./menu-icons"
import { More, Field, Choose, Note } from "./controls"
import {
  levels,
  subtree,
  insert,
  type Entry,
  type SiteMenu,
  type Drop,
} from "./menu-tree"

type Editor =
  | { mode: "create" | "clone" | "rename" | "delete" | "primary" }
  | { mode: "entry"; item?: Entry; parent: string }
  | { mode: "remove"; item: Entry }

function dropAt(event: PointerEvent): Drop | undefined {
  const row = document
    .elementFromPoint(event.clientX, event.clientY)
    ?.closest<HTMLElement>("[data-menu-entry]")
  if (!row?.dataset.menuEntry) return
  const rect = row.getBoundingClientRect()
  const pos = (event.clientY - rect.top) / rect.height
  return {
    id: row.dataset.menuEntry,
    zone: pos < 0.3 ? "before" : pos > 0.7 ? "after" : "inside",
  }
}
export default function SiteMenus(
  props: ContentProps & {
    consolePages: readonly { href: string; label: string }[]
  }
) {
  const { token, can } = props
  const { data, loading, loadError, reload, error, setError, run, busy } =
    useContent<SiteMenu[]>("/site-menus", props)
  const [active, setActive] = useState("")
  const [editor, setEditor] = useState<Editor>()
  const [drop, setDrop] = useState<Drop>()
  const [icon, setIcon] = useState("")
  const [kind, setKind] = useState<Entry["kind"]>("link")
  const [snapshot, setSnapshot] = useState<SiteMenu>()
  const menu = editor
    ? snapshot
    : (data?.find((m) => m.id === active) ?? data?.[0])
  const items = menu?.items ?? []
  const depths = levels(items)
  const create = can("content:menu:create"),
    update = can("content:menu:update"),
    remove = can("content:menu:delete"),
    primary = can("content:menu:primary")
  const disabled = busy || loading
  const pages = [
    { href: "/", label: "首页" },
    ...personalPages.map(({ href, label, id }) => ({
      href,
      label: id === "profile" ? "个人中心" : label,
    })),
    workspaceNavigation,
    ...props.consolePages,
  ]
  function open(value?: Editor) {
    setSnapshot(value ? menu : undefined)
    setEditor(value)
    setError("")
    setIcon(value?.mode === "entry" ? (value.item?.icon ?? "") : "")
    setKind(value?.mode === "entry" && value.item ? value.item.kind : "link")
  }
  const close = () => open()
  const base = "/site-menus"
  const path = base + "/" + menu?.id
  function save(url: string, method: "POST" | "PUT" | "DELETE", body: object) {
    void run(async () => {
      const { data: id } = await request<{ data: string }>(url, {
        method,
        body,
        token,
      })
      setActive(method === "DELETE" ? "" : id)
      close()
    })
  }
  function change(next: Entry[], name = menu?.name) {
    if (!menu || next === items) return
    if (next.length > 500 || Math.max(...levels(next).values()) > 8) {
      setError("每个菜单最多 500 项，最多嵌套 8 层。")
      return
    }
    save(path, "PUT", { items: next, name, version: menu.version })
  }
  const editing = editor?.mode === "entry" ? editor.item : undefined
  const excluded = editing ? subtree(items, editing.id) : []
  const deleting =
    editor?.mode === "remove" ? subtree(items, editor.item.id) : []
  const title =
    editor &&
    {
      entry: editing ? "编辑菜单项" : "新建菜单项",
      create: "新建菜单",
      rename: "编辑菜单",
      clone: "克隆菜单",
      delete: "删除菜单",
      remove: "删除菜单项",
      primary: "设为主菜单",
    }[editor.mode]
  const addItem = () => open({ mode: "entry", parent: "" })
  return (
    <section className="flex min-w-0 flex-col gap-4 sm:gap-6">
      <PageHeader
        title={
          <>
            <ListTree />
            菜单
          </>
        }
        actions={[
          {
            label: "刷新",
            icon: <RefreshCw />,
            onClick: () => {
              setError("")
              reload()
            },
            disabled,
          },
        ]}
      >
        {create && (
          <HeaderButton
            variant="default"
            disabled={disabled || !data}
            onClick={() => open({ mode: "create" })}
          >
            <Plus />
            新建菜单
          </HeaderButton>
        )}
      </PageHeader>
      <Note error={loadError || (!editor ? error : "")} />
      {!data && loading && <p role="status">正在加载菜单…</p>}
      {data && (
        <div className="@container min-w-0 rounded-xl border bg-card text-card-foreground shadow-sm">
          {menu ? (
            <>
              <div className="flex flex-wrap items-center justify-between gap-2 border-b p-3">
                <div className="flex max-w-full min-w-0 items-center gap-1">
                  <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                      <Button
                        variant="ghost"
                        disabled={disabled}
                        className="min-w-0 text-base"
                      >
                        <span className="truncate">{menu.name}</span>
                        {menu.is_primary && (
                          <span className="rounded bg-muted px-1.5 text-xs">
                            主菜单
                          </span>
                        )}
                        <span className="hidden text-xs font-normal text-muted-foreground @lg:inline">
                          {items.length} 个菜单项
                        </span>
                        <ChevronDown />
                      </Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent>
                      {data.map((row) => (
                        <Action
                          key={row.id}
                          onSelect={() => {
                            setActive(row.id)
                            setError("")
                          }}
                        >
                          <span className="max-w-48 truncate">{row.name}</span>
                          {row.is_primary && <Star />}
                          <span className="ml-auto text-xs text-muted-foreground">
                            {row.items.length} 项
                          </span>
                        </Action>
                      ))}
                      {create && (
                        <>
                          <DropdownMenuSeparator />
                          <Action onSelect={() => open({ mode: "create" })}>
                            <Plus />
                            新建菜单
                          </Action>
                        </>
                      )}
                    </DropdownMenuContent>
                  </DropdownMenu>
                  {(create ||
                    update ||
                    remove ||
                    (primary && !menu.is_primary)) && (
                    <More disabled={disabled} label="菜单操作">
                      {primary && !menu.is_primary && (
                        <Action onSelect={() => open({ mode: "primary" })}>
                          <Star />
                          设为主菜单
                        </Action>
                      )}
                      {create && (
                        <Action onSelect={() => open({ mode: "clone" })}>
                          <Copy />
                          克隆菜单
                        </Action>
                      )}
                      {update && (
                        <Action onSelect={() => open({ mode: "rename" })}>
                          <Pencil />
                          编辑菜单
                        </Action>
                      )}
                      {remove && (
                        <Action
                          variant="destructive"
                          onSelect={() => open({ mode: "delete" })}
                        >
                          <Trash2 />
                          删除菜单
                        </Action>
                      )}
                    </More>
                  )}
                </div>
                {update && (
                  <Button onClick={addItem} disabled={disabled}>
                    <CirclePlus />
                    新建菜单项
                  </Button>
                )}
              </div>
              {!items.length && (
                <p className="py-16 text-center text-sm text-muted-foreground">
                  此菜单暂无菜单项
                </p>
              )}
              <div className="divide-y">
                {items.map((item) => {
                  const siblings = items.filter(
                      (row) => row.parent === item.parent
                    ),
                    i = siblings.indexOf(item)
                  function shift(offset: number) {
                    const to = siblings[i + offset]
                    if (to)
                      change(
                        insert(items, item, {
                          id: to.id,
                          zone: offset < 0 ? "before" : "after",
                        })
                      )
                  }
                  return (
                    <div
                      key={item.id}
                      data-menu-entry={item.id}
                      className={cn(
                        "flex min-w-0 items-center gap-1 px-3 py-2.5 hover:bg-muted/40",
                        drop?.id === item.id &&
                          {
                            before: "shadow-[inset_0_2px_var(--primary)]",
                            after: "shadow-[inset_0_-2px_var(--primary)]",
                            inside: "bg-accent ring-1 ring-primary ring-inset",
                          }[drop.zone]
                      )}
                    >
                      <span
                        style={{
                          width:
                            "calc(" +
                            ((depths.get(item.id) ?? 1) - 1) +
                            " * min(2.5rem, 4cqw))",
                        }}
                        className="shrink-0"
                      />
                      {update && (
                        <Button
                          size="icon"
                          variant="ghost"
                          className="cursor-grab touch-none text-muted-foreground active:cursor-grabbing"
                          title="拖动排序，拖到行中间设为子项，也可按上下键排序"
                          aria-label={"移动 " + item.name}
                          disabled={disabled}
                          onPointerDown={(e) => {
                            if (e.button === 0)
                              e.currentTarget.setPointerCapture(e.pointerId)
                          }}
                          onPointerMove={(e) => {
                            if (e.currentTarget.hasPointerCapture(e.pointerId))
                              setDrop(dropAt(e))
                          }}
                          onLostPointerCapture={() => setDrop(undefined)}
                          onPointerUp={(e) => {
                            if (!e.currentTarget.hasPointerCapture(e.pointerId))
                              return
                            const target = dropAt(e)
                            if (target) change(insert(items, item, target))
                            setDrop(undefined)
                          }}
                          onKeyDown={(e) => {
                            if (e.key === "ArrowUp" || e.key === "ArrowDown") {
                              e.preventDefault()
                              shift(e.key === "ArrowUp" ? -1 : 1)
                            }
                          }}
                        >
                          <GripVertical />
                        </Button>
                      )}
                      <button
                        disabled={!update || disabled}
                        className="grid min-w-0 flex-1 gap-1 px-1 text-left text-sm"
                        onClick={() =>
                          open({ mode: "entry", item, parent: item.parent })
                        }
                      >
                        <span className="flex items-center gap-2">
                          <MenuIcon name={item.icon} />
                          <span className="truncate font-medium">
                            {item.name}
                          </span>
                          <span className="shrink-0 rounded border px-1 text-xs text-muted-foreground">
                            {item.kind === "link" ? "自定义链接" : "页面"}
                          </span>
                        </span>
                        <span className="truncate text-xs text-muted-foreground">
                          {item.url}
                        </span>
                      </button>
                      {update && (
                        <More disabled={disabled} label={item.name + " 的操作"}>
                          <Action
                            onSelect={() =>
                              open({ mode: "entry", item, parent: item.parent })
                            }
                          >
                            <Pencil />
                            编辑
                          </Action>
                          <Action
                            disabled={depths.get(item.id) === 8}
                            onSelect={() =>
                              open({ mode: "entry", parent: item.id })
                            }
                          >
                            <Plus />
                            添加子菜单项
                          </Action>
                          <Action disabled={!i} onSelect={() => shift(-1)}>
                            <ArrowUp />
                            上移
                          </Action>
                          <Action
                            disabled={i === siblings.length - 1}
                            onSelect={() => shift(1)}
                          >
                            <ArrowDown />
                            下移
                          </Action>
                          <Action
                            variant="destructive"
                            onSelect={() => open({ mode: "remove", item })}
                          >
                            <Trash2 />
                            删除
                          </Action>
                        </More>
                      )}
                    </div>
                  )
                })}
              </div>
            </>
          ) : (
            <div className="grid justify-items-center gap-3 px-5 py-16 text-center">
              <ListTree className="size-9 text-muted-foreground" />
              <strong>暂无菜单</strong>
              <p className="text-sm text-muted-foreground">
                创建菜单并设为主菜单后，首页会显示这组导航。
              </p>
            </div>
          )}
        </div>
      )}
      {editor &&
      (editor.mode === "delete" || editor.mode === "remove") &&
      menu ? (
        <DeleteRecordDialog
          title={title!}
          name={editor.mode === "remove" ? editor.item.name : menu.name}
          description={
            editor.mode === "delete"
              ? "该菜单下的所有菜单项将一并删除。" +
                (menu.is_primary ? "公开导航将变为空。" : "")
              : deleting.length > 1
                ? "同时删除 " + (deleting.length - 1) + " 个子菜单项。"
                : ""
          }
          busy={busy}
          feedback={<Note error={error} />}
          onCancel={close}
          onConfirm={() =>
            editor.mode === "delete"
              ? save(path, "DELETE", { version: menu.version })
              : change(items.filter((item) => !deleting.includes(item)))
          }
        />
      ) : (
        editor && (
          <RecordDialog title={title!} busy={busy} onClose={close}>
            <RecordForm
              busy={busy}
              error={error}
              extraDirty={
                editor.mode === "entry" && icon !== (editing?.icon ?? "")
              }
              onCancel={close}
              submitLabel={editor.mode === "primary" ? "确认设置" : "保存"}
              onSubmit={(e) => {
                e.preventDefault()
                const form = new FormData(e.currentTarget)
                const value = (key: string) =>
                  String(form.get(key) ?? "").trim()
                const name = value("name")
                if (editor.mode === "primary")
                  save(path + "/primary", "POST", { version: menu?.version })
                else if (editor.mode === "entry")
                  change(
                    insert(items, {
                      id:
                        editing?.id ??
                        Array.from(
                          crypto.getRandomValues(new Uint32Array(4))
                        ).join("-"),
                      parent: value("parent"),
                      kind,
                      name,
                      url: value("url"),
                      icon: icon || undefined,
                      new_window: value("window") === "new",
                    })
                  )
                else if (editor.mode === "rename") change([...items], name)
                else
                  save(base, "POST", {
                    name,
                    items: editor.mode === "clone" ? items : [],
                  })
              }}
            >
              {editor.mode === "primary" ? (
                <p className="text-sm">
                  将「{menu?.name}
                  」设为主菜单后，全部菜单项将在首页公开显示。原主菜单会保留。
                </p>
              ) : editor.mode === "entry" ? (
                <>
                  <Field label="上级菜单项">
                    <Choose name="parent" defaultValue={editor.parent}>
                      <option value="">无上级菜单项</option>
                      {items
                        .filter(
                          (row) =>
                            !excluded.includes(row) && depths.get(row.id)! < 8
                        )
                        .map((row) => (
                          <option key={row.id} value={row.id}>
                            {"　".repeat(depths.get(row.id)! - 1)}
                            {row.name}
                          </option>
                        ))}
                    </Choose>
                  </Field>
                  <Field label="类型">
                    <Choose
                      value={kind}
                      onChange={(e) => setKind(e.target.value as Entry["kind"])}
                    >
                      <option value="link">自定义链接</option>
                      <option value="page">页面</option>
                    </Choose>
                  </Field>
                  <Field label="名称">
                    <Input
                      name="name"
                      defaultValue={editing?.name}
                      required
                      maxLength={100}
                    />
                  </Field>
                  <IconField value={icon} onChange={setIcon} />
                  {kind === "link" ? (
                    <Field label="链接地址">
                      <Input
                        name="url"
                        defaultValue={editing?.url}
                        required
                        maxLength={2048}
                        placeholder="https://example.com、/路径 或 #锚点"
                      />
                    </Field>
                  ) : (
                    <Field label="页面">
                      <Choose
                        name="url"
                        defaultValue={
                          editing?.kind === "page" ? editing.url : ""
                        }
                        required
                      >
                        <option value="">选择页面</option>
                        {editing?.kind === "page" &&
                          !pages.some((p) => p.href === editing.url) && (
                            <option>{editing.url}</option>
                          )}
                        {pages.map((page) => (
                          <option key={page.href} value={page.href}>
                            {page.label}
                          </option>
                        ))}
                      </Choose>
                      <span className="text-xs text-muted-foreground">
                        页面仍需按原有权限访问。
                      </span>
                    </Field>
                  )}
                  <Field label="打开方式">
                    <Choose
                      name="window"
                      defaultValue={editing?.new_window ? "new" : "same"}
                    >
                      <option value="same">当前窗口</option>
                      <option value="new">新窗口</option>
                    </Choose>
                  </Field>
                </>
              ) : (
                <Field label="菜单名称">
                  <Input
                    name="name"
                    maxLength={80}
                    required
                    defaultValue={
                      editor.mode === "clone"
                        ? menu?.name + " 副本"
                        : editor.mode === "rename"
                          ? menu?.name
                          : ""
                    }
                  />
                </Field>
              )}
            </RecordForm>
          </RecordDialog>
        )
      )}
    </section>
  )
}
