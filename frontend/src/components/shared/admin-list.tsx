import {
  useEffect,
  useRef,
  useState,
  type FormEvent,
  type ReactNode,
} from "react"
import { createPortal } from "react-dom"
import {
  ChevronLeft,
  ChevronRight,
  ChevronDown,
  ChevronsLeft,
  ChevronsRight,
  Ellipsis,
  Eye,
  KeyRound,
  Pencil,
  Plus,
  CirclePlus,
  RefreshCw,
  Shield,
  SlidersHorizontal,
  Trash2,
  X,
} from "lucide-react"

import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Checkbox } from "@/components/ui/checkbox"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuCheckboxItem,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import { pageSizeOptions, type ListPage } from "@/lib/list-query"
import { cn } from "@/lib/utils"

const statusOptions = [
  { value: "ENABLED", label: "启用" },
  { value: "DISABLED", label: "停用" },
]

type SearchField = {
  name: string
  label: string
  placeholder?: string
  maxLength?: number
  numeric?: boolean
  date?: boolean
  options?: { value: string; label: string }[]
}

export function ListSearch({
  fields,
  status,
  values,
  disabled,
  onSearch,
  onReset,
}: {
  fields: SearchField[]
  status?: boolean
  values?: Record<string, string>
  disabled?: boolean
  onSearch: (fields: FormData) => void
  onReset: () => void
}) {
  const [chosen, setChosen] = useState<Record<string, string>>(values ?? {})
  const [text, setText] = useState<Record<string, string>>(values ?? {})
  const valuesKey = JSON.stringify(values)
  const [previousValuesKey, setPreviousValuesKey] = useState(valuesKey)
  if (valuesKey !== previousValuesKey) {
    setPreviousValuesKey(valuesKey)
    setChosen(values ?? {})
    setText(values ?? {})
  }
  const form = useRef<HTMLFormElement>(null)
  const pending = useRef<number>(undefined)
  const composing = useRef(false)
  const filtered = [...Object.values(text), ...Object.values(chosen)].some(
    Boolean
  )
  const allFields = [
    ...fields,
    ...(status
      ? [{ name: "status", label: "状态", options: statusOptions }]
      : []),
  ]

  function apply(data: FormData) {
    window.clearTimeout(pending.current)
    onSearch(data)
  }

  useEffect(() => () => window.clearTimeout(pending.current), [valuesKey])

  function choose(name: string, value: string) {
    if (!form.current) return
    const data = new FormData(form.current)
    data.set(name, value)
    setChosen((previous) => ({ ...previous, [name]: value }))
    if (form.current.checkValidity()) apply(data)
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    apply(new FormData(event.currentTarget))
  }

  function queueSearch(name: string, value: string) {
    window.clearTimeout(pending.current)
    if (composing.current || !form.current?.checkValidity()) return
    const data = new FormData(form.current)
    data.set(name, value)
    pending.current = window.setTimeout(() => onSearch(data), 250)
  }

  return (
    <form ref={form} onSubmit={submit} className="min-w-0 flex-1">
      <fieldset
        disabled={disabled}
        className="flex min-w-0 flex-wrap items-center gap-2"
      >
        {allFields.map((field: SearchField) =>
          field.options ? (
            <div key={field.name}>
              <input
                type="hidden"
                name={field.name}
                value={chosen[field.name] ?? ""}
              />
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button
                    type="button"
                    variant="outline"
                    className="rounded-md border-dashed px-2.5 shadow-none"
                  >
                    <CirclePlus className="size-4" aria-hidden="true" />
                    {field.label}
                    {chosen[field.name] && (
                      <span className="border-l pl-2 text-xs">
                        {
                          field.options.find(
                            (option) => option.value === chosen[field.name]
                          )?.label
                        }
                      </span>
                    )}
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="start" className="min-w-36">
                  <DropdownMenuLabel>{field.label}</DropdownMenuLabel>
                  <DropdownMenuRadioGroup
                    value={chosen[field.name] ?? ""}
                    onValueChange={(value) => choose(field.name, value)}
                  >
                    <DropdownMenuRadioItem value="">全部</DropdownMenuRadioItem>
                    {field.options
                      .filter(({ value }) => value)
                      .map(({ value, label }) => (
                        <DropdownMenuRadioItem key={value} value={value}>
                          {label}
                        </DropdownMenuRadioItem>
                      ))}
                  </DropdownMenuRadioGroup>
                </DropdownMenuContent>
              </DropdownMenu>
            </div>
          ) : (
            <label
              key={field.name}
              className={
                field.date
                  ? "flex items-center gap-1.5 text-xs text-muted-foreground"
                  : "contents"
              }
            >
              {field.date && field.label}
              <Input
                name={field.name}
                aria-label={field.label}
                type={field.date ? "date" : field.numeric ? "text" : "search"}
                inputMode={field.numeric ? "numeric" : undefined}
                pattern={field.numeric ? "[1-9][0-9]*" : undefined}
                value={text[field.name] ?? ""}
                className={
                  field.date
                    ? "h-8 w-36 rounded-md text-foreground"
                    : "h-8 w-full rounded-md sm:w-38 lg:w-62"
                }
                placeholder={field.placeholder}
                maxLength={field.maxLength}
                max={field.date ? "9998-12-31" : undefined}
                onCompositionStart={() => {
                  composing.current = true
                  window.clearTimeout(pending.current)
                }}
                onCompositionEnd={(event) => {
                  composing.current = false
                  queueSearch(field.name, event.currentTarget.value)
                }}
                onChange={(event) => {
                  const value = event.target.value
                  setText((previous) => ({ ...previous, [field.name]: value }))
                  queueSearch(field.name, value)
                }}
              />
            </label>
          )
        )}
        {filtered && (
          <Button
            type="button"
            variant="ghost"
            className="rounded-md"
            onClick={() => {
              window.clearTimeout(pending.current)
              setText({})
              setChosen({})
              onReset()
            }}
          >
            重置 <X aria-hidden="true" />
          </Button>
        )}
      </fieldset>
    </form>
  )
}

export function StatusBadge({ status }: { status: "ENABLED" | "DISABLED" }) {
  return (
    <span
      className={cn(
        "inline-flex items-center rounded-md border px-2 py-0.5 text-xs font-medium whitespace-nowrap",
        status === "ENABLED"
          ? "border-emerald-300/80 bg-emerald-100/65 text-emerald-800 dark:border-emerald-500/25 dark:bg-emerald-950/55 dark:text-emerald-300"
          : "border-border bg-muted/75 text-muted-foreground"
      )}
    >
      {status === "ENABLED" ? "启用" : "停用"}
    </span>
  )
}

type ListColumn<T> = {
  id: string
  title: string
  className?: string
  render: (row: T) => ReactNode
}

type RowActionOptions = {
  label: string
  onView?: () => void
  onEdit?: () => void
  onCreateChild?: () => void
  assignment?: { label: string; onSelect: () => void }
  onResetPassword?: () => void
  onDelete?: () => void
  actions?: { label: string; icon: ReactNode; onSelect: () => void }[]
}

export function AdminList<T>({
  title,
  entity,
  description,
  selectable,
  createIcon,
  headerActions,
  search,
  editor,
  notice,
  result,
  loading,
  error,
  empty,
  columns,
  rowActions,
  rowKey,
  onRefresh,
  onCreate,
  onPageChange,
  onPageSizeChange,
  onDeleteSelected,
}: {
  title: string
  entity: string
  description?: string
  selectable?: boolean
  createIcon?: ReactNode
  headerActions?: ReactNode
  search?: ReactNode
  editor?: ReactNode
  notice?: string
  result?: ListPage<T>
  loading: boolean
  error?: string
  empty: string
  columns: ListColumn<T>[]
  rowActions?: (row: T) => RowActionOptions
  rowKey: (row: T) => string
  onRefresh: () => void
  onCreate?: () => void
  onPageChange: (page: number) => void
  onPageSizeChange: (size: number) => void
  onDeleteSelected?: (rows: T[]) => void
}) {
  const [hiddenColumns, setHiddenColumns] = useState<string[]>([])
  const [selection, setSelection] = useState<{ result?: ListPage<T>; ids: string[] }>({ ids: [] })
  const selectAll = useRef<HTMLButtonElement>(null)
  const rows = result?.data ?? []
  const rowIds = rows.map(rowKey)
  const selected = selection.result === result && selectable ? selection.ids : []
  const showBulkActions = !!onDeleteSelected && selected.length > 0 && !editor && !loading && !error
  const visibleColumns = columns.filter(({ id }) => !hiddenColumns.includes(id))
  const columnCount =
    visibleColumns.length + Number(!!rowActions) + Number(!!selectable)
  const lastPage = Math.max(
    1,
    Math.ceil((result?.total ?? 0) / (result?.page_size ?? 1))
  )
  const currentPage = result?.page ?? 1
  const nearbyPages =
    currentPage <= 3
      ? [2, 3, 4]
      : currentPage >= lastPage - 2
        ? [lastPage - 3, lastPage - 2, lastPage - 1]
        : [currentPage - 1, currentPage, currentPage + 1]
  const pages =
    lastPage <= 5
      ? Array.from({ length: lastPage }, (_, index) => index + 1)
      : [
          ...new Set(
            [1, ...nearbyPages, lastPage].filter(
              (page) => page >= 1 && page <= lastPage
            )
          ),
        ].sort((a, b) => a - b)

  function toggleRow(id: string, checked: boolean) {
    setSelection({
      result,
      ids: checked ? [...selected, id] : selected.filter((item) => item !== id),
    })
  }

  useEffect(() => {
    if (!showBulkActions) return
    function clearOnEscape(event: KeyboardEvent) {
      if (event.key !== "Escape" || event.defaultPrevented || document.querySelector('[role="dialog"], [role="alertdialog"], [role="menu"], [role="listbox"]')) return
      setSelection({ ids: [] })
    }
    document.addEventListener("keydown", clearOnEscape)
    return () => document.removeEventListener("keydown", clearOnEscape)
  }, [showBulkActions])

  return (
    <section className={cn("flex min-w-0 flex-1 flex-col gap-4 sm:gap-6", showBulkActions && "pb-16")}>
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold tracking-tight">{title}</h1>
          {description && (
            <p className="text-muted-foreground">{description}</p>
          )}
        </div>
        <div className="flex flex-wrap gap-2">
          {headerActions}
          <Button
            variant="outline"
            size="lg"
            className="rounded-md px-3"
            onClick={onRefresh}
            disabled={loading || !!editor}
          >
            刷新
            <RefreshCw aria-hidden="true" />
          </Button>
          {onCreate && (
            <Button
              size="lg"
              className="rounded-md px-3"
              onClick={onCreate}
              disabled={loading || !result || !!editor}
            >
              新增{entity}
              {createIcon ?? <Plus aria-hidden="true" />}
            </Button>
          )}
        </div>
      </div>
      <div className="flex min-w-0 flex-1 flex-col gap-4">
        <div className="flex items-start justify-between gap-2">
          {search}
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button
                type="button"
                variant="outline"
                className="ml-auto rounded-md shadow-none"
                aria-label="视图"
                disabled={!!editor}
              >
                <SlidersHorizontal aria-hidden="true" />
                <span className="hidden sm:inline">视图</span>
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-36">
              <DropdownMenuLabel>显示列</DropdownMenuLabel>
              <DropdownMenuSeparator />
              {columns.map((column, index) => (
                <DropdownMenuCheckboxItem
                  key={column.id}
                  checked={!hiddenColumns.includes(column.id)}
                  disabled={index === 0}
                  onSelect={(event) => event.preventDefault()}
                  onCheckedChange={(checked) =>
                    setHiddenColumns((previous) =>
                      checked
                        ? previous.filter((id) => id !== column.id)
                        : [...previous, column.id]
                    )
                  }
                >
                  {column.title}
                </DropdownMenuCheckboxItem>
              ))}
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
        {notice && (
          <p role="status" className="rounded-md border px-3 py-2 text-sm">
            {notice}
          </p>
        )}
        {editor}
        {loading && (
          <p
            role="status"
            className="rounded-md border p-5 text-sm text-muted-foreground"
          >
            正在读取{entity}…
          </p>
        )}
        {error && (
          <p
            role="alert"
            className="rounded-md border p-5 text-sm text-destructive"
          >
            {error}
          </p>
        )}
        {!loading && !error && result && (
          <>
            <div className="overflow-hidden rounded-md border">
              <Table aria-label={title}>
                <TableHeader>
                  <TableRow>
                    {selectable && (
                      <TableHead className="w-10 pl-3">
                        <Checkbox
                          ref={selectAll}
                          aria-label="选择本页全部"
                          className="rounded-full"
                          checked={
                            selected.length > 0 &&
                            (selected.length === rows.length || "indeterminate")
                          }
                          disabled={!!editor || !rows.length}
                          onCheckedChange={(checked) =>
                            setSelection({ result, ids: checked === true ? rowIds : [] })
                          }
                        />
                      </TableHead>
                    )}
                    {visibleColumns.map((column) => (
                      <TableHead
                        key={column.id}
                        className="px-3 font-medium"
                        scope="col"
                      >
                        {column.title}
                      </TableHead>
                    ))}
                    {rowActions && (
                      <TableHead className="w-16">
                        <span className="sr-only">操作</span>
                      </TableHead>
                    )}
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {!rows.length && (
                    <TableRow>
                      <TableCell
                        colSpan={columnCount}
                        className="h-24 text-center"
                      >
                        {empty}
                      </TableCell>
                    </TableRow>
                  )}
                  {rows.map((row, index) => (
                    <TableRow
                      key={rowIds[index]}
                      data-state={
                        selected.includes(rowIds[index])
                          ? "selected"
                          : undefined
                      }
                    >
                      {selectable && (
                        <TableCell className="w-10 pl-3">
                          <Checkbox
                            aria-label={`选择${rowActions?.(row).label ?? `第 ${index + 1} 行`}`}
                            checked={selected.includes(rowIds[index])}
                            className="rounded-full"
                            disabled={!!editor}
                            onCheckedChange={(checked) =>
                              toggleRow(rowIds[index], checked === true)
                            }
                          />
                        </TableCell>
                      )}
                      {visibleColumns.map((column) => (
                        <TableCell
                          key={column.id}
                          className={cn("h-12 px-3", column.className)}
                        >
                          {column.render(row)}
                        </TableCell>
                      ))}
                      {rowActions && (
                        <TableCell className="pr-2 text-right">
                          <RowActions
                            {...rowActions(row)}
                            disabled={!!editor}
                          />
                        </TableCell>
                      )}
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
            <div className="mt-auto flex flex-wrap items-center justify-between gap-x-4 gap-y-3 px-2 text-sm">
              <div className="flex flex-wrap items-center gap-3">
                <label className="flex items-center gap-2 font-medium whitespace-nowrap">
                  <span className="relative">
                    <select
                      aria-label="每页行数"
                      className="h-8 appearance-none rounded-md border bg-background pr-7 pl-2"
                      value={result.page_size}
                      disabled={!!editor}
                      onChange={(event) =>
                        onPageSizeChange(Number(event.target.value))
                      }
                    >
                      {pageSizeOptions.map((size) => (
                        <option key={size} value={size}>
                          {size}
                        </option>
                      ))}
                    </select>
                    <ChevronDown
                      className="pointer-events-none absolute top-2 right-2 size-4 text-muted-foreground"
                      aria-hidden="true"
                    />
                  </span>
                  每页行数
                </label>
                <span className="text-muted-foreground">
                  {selected.length > 0
                    ? `已选 ${selected.length} 条，共 ${result.total} 条`
                    : `共 ${result.total} 条`}
                </span>
              </div>
              <nav
                aria-label="分页"
                className="flex flex-wrap items-center gap-1.5"
              >
                <span className="mr-2 hidden tabular-nums sm:inline">
                  第 {result.page} / {lastPage} 页
                </span>
                <Button
                  variant="outline"
                  size="icon"
                  className="hidden rounded-md @lg/content:inline-flex"
                  aria-label="首页"
                  disabled={!!editor || result.page <= 1}
                  onClick={() => onPageChange(1)}
                >
                  <ChevronsLeft />
                </Button>
                <Button
                  variant="outline"
                  size="icon"
                  className="rounded-md"
                  aria-label="上一页"
                  disabled={!!editor || result.page <= 1}
                  onClick={() => onPageChange(result.page - 1)}
                >
                  <ChevronLeft />
                </Button>
                {pages.map((page, index) => (
                  <span key={page} className="flex items-center gap-1.5">
                    {index > 0 && page - pages[index - 1] > 1 && (
                      <span className="text-muted-foreground">…</span>
                    )}
                    <Button
                      variant={page === currentPage ? "default" : "outline"}
                      className="min-w-8 rounded-md px-2"
                      disabled={!!editor}
                      aria-label={`第 ${page} 页`}
                      aria-current={page === currentPage ? "page" : undefined}
                      onClick={() => page !== currentPage && onPageChange(page)}
                    >
                      {page}
                    </Button>
                  </span>
                ))}
                <Button
                  variant="outline"
                  size="icon"
                  className="rounded-md"
                  aria-label="下一页"
                  disabled={
                    !!editor || result.page * result.page_size >= result.total
                  }
                  onClick={() => onPageChange(result.page + 1)}
                >
                  <ChevronRight />
                </Button>
                <Button
                  variant="outline"
                  size="icon"
                  className="hidden rounded-md @lg/content:inline-flex"
                  aria-label="末页"
                  disabled={!!editor || result.page >= lastPage}
                  onClick={() => onPageChange(lastPage)}
                >
                  <ChevronsRight />
                </Button>
              </nav>
            </div>
          </>
        )}
      </div>
      {showBulkActions && createPortal(
        <div role="toolbar" aria-label="批量操作" className="fixed bottom-[max(1rem,env(safe-area-inset-bottom))] left-1/2 z-40 flex max-w-[calc(100%-1rem)] -translate-x-1/2 items-center gap-2 rounded-xl border bg-popover p-1.5 text-popover-foreground shadow-lg sm:bottom-6">
          <Button type="button" size="icon-sm" variant="ghost" aria-label="取消选择" title="取消选择 (Esc)" onClick={() => {
            setSelection({ ids: [] })
            selectAll.current?.focus()
          }}><X aria-hidden="true" /></Button>
          <span role="status" className="me-1 whitespace-nowrap text-sm tabular-nums">已选 {selected.length} 条</span>
          <Button type="button" size="sm" variant="destructive" onClick={() => onDeleteSelected(rows.filter((row) => selected.includes(rowKey(row))))}>
            <Trash2 aria-hidden="true" /> 批量删除
          </Button>
        </div>, document.body
      )}
    </section>
  )
}

function RowActions({
  label,
  onView,
  onEdit,
  onCreateChild,
  assignment,
  onResetPassword,
  onDelete,
  actions,
  disabled,
}: RowActionOptions & { disabled: boolean }) {
  if (
    !onView &&
    !onEdit &&
    !onCreateChild &&
    !onDelete &&
    !actions?.length &&
    !assignment &&
    !onResetPassword
  )
    return null

  return (
    <DropdownMenu modal={false}>
      <DropdownMenuTrigger asChild>
        <Button
          size="icon-sm"
          variant="ghost"
          aria-label={`${label}的操作`}
          disabled={disabled}
        >
          <Ellipsis />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        {onView && (
          <DropdownMenuItem onSelect={onView}>
            <Eye /> 查看详情
          </DropdownMenuItem>
        )}
        {onEdit && (
          <DropdownMenuItem onSelect={onEdit}>
            <Pencil /> 编辑
          </DropdownMenuItem>
        )}
        {onCreateChild && (
          <DropdownMenuItem onSelect={onCreateChild}>
            <Plus /> 新增子菜单
          </DropdownMenuItem>
        )}
        {assignment && (
          <DropdownMenuItem onSelect={assignment.onSelect}>
            <Shield /> {assignment.label}
          </DropdownMenuItem>
        )}
        {onResetPassword && (
          <DropdownMenuItem onSelect={onResetPassword}>
            <KeyRound /> 重置密码
          </DropdownMenuItem>
        )}
        {actions?.map(({ label, icon, onSelect }) => (
          <DropdownMenuItem key={label} onSelect={onSelect}>
            {icon} {label}
          </DropdownMenuItem>
        ))}
        {onDelete && (
          <DropdownMenuItem variant="destructive" onSelect={onDelete}>
            <Trash2 /> 删除
          </DropdownMenuItem>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
