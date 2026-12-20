import { useEffect, useMemo, useState } from "react"
import { ChevronRight, Info, Search, X } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { Input } from "@/components/ui/input"
import { useUnsavedChanges } from "@/components/shared/unsaved-changes"
import {
  api,
  ApiError,
  mutationFailure,
  type Role,
  type RolePermissionSelection,
} from "@/lib/api"
import {
  changeable,
  permissionGroups,
  togglePermissions,
} from "./permission-groups"

type Props = {
  id: string
  token: string
  onExpired: (token: string) => void
  onSaved: (role: Role) => void
}

export function RolePermissions({ id, token, onExpired, onSaved }: Props) {
  const [initial, setInitial] = useState<RolePermissionSelection>()
  const [selected, setSelected] = useState(new Set<string>())
  const [restricted, setRestricted] = useState(false)
  const [saving, setSaving] = useState(false)
  const [failure, setFailure] = useState<{ message: string; stale: boolean }>()
  const [saved, setSaved] = useState(false)
  const [revision, setRevision] = useState(0)
  const [search, setSearch] = useState("")
  const [expanded, setExpanded] = useState(new Set<string>())
  const [collapsedMatches, setCollapsedMatches] = useState(new Set<string>())
  const dirty =
    !!initial &&
    (restricted !== initial.disallow_console ||
      initial.permissions.some((m) => selected.has(m.code) !== m.assigned))
  const { confirmLeave, prompt } = useUnsavedChanges(dirty, saving)
  const blocked =
    initial?.disallow_console && !restricted
      ? initial.permissions.filter((m) => selected.has(m.code) && !m.grantable)
      : []
  useEffect(() => {
    const controller = new AbortController()
    api
      .rolePermissions(token, id, controller.signal)
      .then((data) => {
        if (controller.signal.aborted) return
        setInitial(data)
        setRestricted(data.disallow_console)
        setSelected(
          new Set(data.permissions.filter((m) => m.assigned).map((m) => m.code))
        )
        setExpanded(
          new Set(
            data.permissions.filter((m) => m.assigned).map((m) => m.module)
          )
        )
      })
      .catch((err: unknown) => {
        if (controller.signal.aborted) return
        if (err instanceof ApiError && err.status === 401) onExpired(token)
        else
          setFailure({
            message:
              err instanceof ApiError ? err.message : "无法读取权限设置。",
            stale: true,
          })
      })
    return () => controller.abort()
  }, [id, token, revision, onExpired])
  function reload() {
    confirmLeave(() => {
      setInitial(undefined)
      setFailure(undefined)
      setSaved(false)
      setSearch("")
      setCollapsedMatches(new Set())
      setRevision((v) => v + 1)
    })
  }
  async function save() {
    if (
      !initial ||
      initial.outside_scope ||
      saving ||
      failure?.stale ||
      !dirty ||
      blocked.length
    )
      return
    setSaving(true)
    setFailure(undefined)
    try {
      const { data } = await api.replaceRolePermissions(
        token,
        id,
        initial.version,
        [...selected],
        restricted
      )
      setInitial({
        version: data.version,
        disallow_console: data.disallow_console,
        permissions: initial.permissions.map((m) => ({
          ...m,
          assigned: selected.has(m.code),
        })),
      })
      setSaved(true)
      onSaved(data)
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) onExpired(token)
      else {
        const reason = mutationFailure(err)
        setFailure({
          ...reason,
          stale:
            reason.stale || (err instanceof ApiError && err.status === 403),
        })
      }
    } finally {
      setSaving(false)
    }
  }
  function changed() {
    setSaved(false)
    setFailure(undefined)
  }
  const locked = initial?.outside_scope || saving || failure?.stale
  const filtering = !!search.trim()
  const sections = useMemo(
    () => permissionGroups(initial?.permissions ?? [], search),
    [initial, search]
  )
  const groups = sections.map(([module]) => module)
  const open = (id: string) =>
    filtering ? !collapsedMatches.has(id) : expanded.has(id)
  const allOpen = groups.every(open)
  function toggleGroup(id: string) {
    const next = new Set(filtering ? collapsedMatches : expanded)
    if (next.has(id)) next.delete(id)
    else next.add(id)
    if (filtering) setCollapsedMatches(next)
    else setExpanded(next)
  }
  function query(value: string) {
    setSearch(value)
    setCollapsedMatches(new Set())
  }
  return (
    <>
      {prompt}
      {!initial && !failure && (
        <p role="status" className="p-4 text-sm">
          正在读取权限设置…
        </p>
      )}
      {initial && (
        <div className="min-h-0 [scrollbar-width:thin] overflow-y-auto overscroll-contain p-3 text-sm sm:p-4">
          {initial.outside_scope && (
            <p role="status" className="mb-3">
              此角色超出你的管理范围，仅可查看。
            </p>
          )}
          <div className="mb-3 flex items-start gap-2 rounded-md bg-muted/70 p-3">
            <Checkbox
              id="disallow-console"
              className="mt-0.5"
              disabled={locked}
              checked={restricted}
              onCheckedChange={(v) => {
                setRestricted(v === true)
                changed()
              }}
            />
            <div>
              <label
                className="cursor-pointer font-medium"
                htmlFor="disallow-console"
              >
                禁止访问控制台
              </label>
              <p className="mt-1 text-xs leading-5 text-muted-foreground">
                {restricted
                  ? "此角色仅可访问个人中心，已选权限保留但不生效。其他角色的授权仍有效。"
                  : "至少授予一个可用页面才能进入控制台。勾选分组会同时选择下级可分配权限。"}
              </p>
            </div>
          </div>
          <div className="sticky -top-3 z-10 flex flex-wrap items-center gap-x-3 gap-y-2 bg-card pt-1 pb-3 sm:-top-4">
            <div className="relative min-w-0 basis-full sm:flex-1">
              <Search className="pointer-events-none absolute top-2 left-2.5 size-4 text-muted-foreground" />
              <Input
                type="text"
                aria-label="搜索权限"
                placeholder="按模块、权限名称或权限码搜索…"
                className="rounded-md px-8"
                value={search}
                onChange={(e) => query(e.target.value)}
              />
              {search && (
                <button
                  className="absolute top-0 right-0 grid size-8 place-items-center"
                  aria-label="清空搜索"
                  onClick={() => query("")}
                >
                  <X className="size-4" />
                </button>
              )}
            </div>
            <span
              role="status"
              className="text-xs text-muted-foreground tabular-nums"
            >
              已选 {selected.size} / {initial.permissions.length}
            </span>
            <button
              className="ml-auto cursor-pointer text-xs text-muted-foreground hover:text-foreground disabled:opacity-50"
              disabled={!groups.length}
              onClick={() => {
                if (filtering)
                  setCollapsedMatches(new Set(allOpen ? groups : []))
                else setExpanded(new Set(allOpen ? [] : groups))
              }}
            >
              {allOpen && groups.length ? "全部收起" : "全部展开"}
            </button>
          </div>
          {filtering && (
            <p className="mb-2 text-xs text-muted-foreground">
              仅对搜索命中的权限进行分组勾选。
            </p>
          )}
          <div className="divide-y overflow-hidden rounded-md border">
            {!sections.length && (
              <p className="p-6 text-center text-muted-foreground">
                {filtering ? "没有匹配的权限" : "暂无权限"}
              </p>
            )}
            {sections.map(([module, items]) => {
              const isOpen = open(module)
              const total = items.filter(changeable).length
              const count = items.filter((item) =>
                selected.has(item.code)
              ).length
              const checked = items.filter(
                (item) => changeable(item) && selected.has(item.code)
              ).length
              return (
                <div key={module} className="divide-y">
                  <div className="flex min-h-10 items-center gap-2 bg-muted/40 px-3 hover:bg-muted/80">
                    <button
                      type="button"
                      aria-label={(isOpen ? "收起" : "展开") + module}
                      aria-expanded={isOpen}
                      className="grid size-6 shrink-0 place-items-center rounded hover:bg-muted"
                      onClick={() => toggleGroup(module)}
                    >
                      <ChevronRight
                        className={isOpen ? "size-3.5 rotate-90" : "size-3.5"}
                      />
                    </button>
                    <Checkbox
                      aria-label={"全选" + module}
                      disabled={locked || total === 0}
                      checked={
                        checked > 0 &&
                        (checked === total ? true : "indeterminate")
                      }
                      onCheckedChange={(v) => {
                        changed()
                        setSelected(
                          togglePermissions(selected, items, v === true)
                        )
                      }}
                    />
                    <button
                      className="flex min-w-0 flex-1 cursor-pointer items-center justify-between gap-2 py-2 text-left"
                      aria-expanded={isOpen}
                      onClick={() => toggleGroup(module)}
                    >
                      <span className="font-medium wrap-anywhere">
                        {module}
                      </span>
                      <span className="shrink-0 text-xs text-muted-foreground tabular-nums">
                        {count}/{items.length}
                      </span>
                    </button>
                  </div>
                  {isOpen &&
                    items.map((item) => (
                      <label
                        key={item.code}
                        className="flex min-h-10 cursor-pointer items-center gap-2 py-2 pr-3 pl-11 hover:bg-muted/40 has-disabled:cursor-default"
                      >
                        <Checkbox
                          aria-label={item.title}
                          disabled={locked || !changeable(item)}
                          checked={selected.has(item.code)}
                          onCheckedChange={(v) => {
                            changed()
                            setSelected(
                              togglePermissions(selected, [item], v === true)
                            )
                          }}
                        />
                        <span className="flex min-w-0 flex-1 flex-wrap items-center gap-x-2 wrap-anywhere">
                          <span>{item.title}</span>
                          <span className="text-xs text-muted-foreground">
                            {item.code}
                          </span>
                        </span>
                        {(item.page || !item.grantable) && (
                          <span className="shrink-0 text-xs text-muted-foreground">
                            {item.super_admin_only
                              ? "仅限超管"
                              : !item.grantable
                                ? item.assigned
                                  ? "仅可查看"
                                  : "不可分配"
                                : "页面访问"}
                          </span>
                        )}
                      </label>
                    ))}
                </div>
              )
            })}
          </div>
        </div>
      )}
      <div className="flex shrink-0 flex-wrap items-center gap-3 border-t px-4 py-3 text-sm">
        {initial && !initial.outside_scope && (
          <Button
            onClick={() => void save()}
            disabled={locked || !dirty || !!blocked.length}
          >
            {saving ? "正在保存…" : "保存"}
          </Button>
        )}
        {failure ? (
          <p role="alert" className="min-w-0 flex-1 text-destructive">
            {failure.message}
          </p>
        ) : blocked.length ? (
          <p
            role="alert"
            className="min-w-0 flex-1 text-xs wrap-anywhere text-destructive"
          >
            恢复访问前，请取消勾选「{blocked[0].title}」
            {blocked.length > 1 && `等 ${blocked.length} 项`}
            不可分配的权限，或联系管理员。
          </p>
        ) : saved ? (
          <p role="status">权限设置已保存。</p>
        ) : dirty ? (
          <span className="flex items-center gap-1 text-xs text-muted-foreground">
            <Info className="size-3.5" />
            有未保存的修改
          </span>
        ) : null}
        {failure?.stale && (
          <Button variant="outline" onClick={reload}>
            刷新权限
          </Button>
        )}
      </div>
    </>
  )
}
