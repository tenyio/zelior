import { SelectionToolbar } from "@/components/shared/selection-toolbar"
import { BatchActions, type BatchConfig } from "./batch-actions"
import { retainSelection } from "@/lib/list-selection"
import {
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type FormEvent,
  type ReactNode,
} from "react"
import {
  Check,
  Copy,
  ListFilter,
  CircleAlert,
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

import { PageHeader, HeaderButton, type HeaderAction } from "./page-header"
import { StatusLabel } from "./status-label"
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
  primaryCount,
  values,
  disabled,
  onSearch,
  onReset,
}: {
  fields: SearchField[]
  primaryCount?: number
  status?: boolean
  values?: Record<string, string>
  disabled?: boolean
  onSearch: (fields: FormData) => void
  onReset: () => void
}) {
  const [draft, setDraft] = useState<Record<string, string>>(values ?? {})
  const valuesKey = JSON.stringify([values, disabled])
  const [previousValuesKey, setPreviousValuesKey] = useState(valuesKey)
  if (valuesKey !== previousValuesKey) {
    setPreviousValuesKey(valuesKey)
    setDraft(values ?? {})
  }
  const form = useRef<HTMLFormElement>(null)
  const pending = useRef<number>(undefined)
  const composing = useRef(false)

  const allFields: SearchField[] = [
    ...fields,
    ...(status
      ? [{ name: "status", label: "状态", options: statusOptions }]
      : []),
  ]

  const filtered = allFields.some(({ name }) => draft[name])
  const extraFields =
    primaryCount === undefined ? [] : allFields.slice(primaryCount)
  const extraCount = extraFields.filter(({ name }) => draft[name]).length
  const [expanded, setExpanded] = useState(extraCount > 0)

  function renderField(field: SearchField) {
    return field.options ? (
      <div key={field.name} className="max-w-full min-w-0">
        <input
          type="hidden"
          name={field.name}
          value={draft[field.name] ?? ""}
        />
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button
              type="button"
              variant="outline"
              className="max-w-full rounded-md border-dashed px-2.5 shadow-none"
            >
              <CirclePlus className="size-4" aria-hidden="true" />
              {field.label}
              {draft[field.name] && (
                <span className="truncate border-l pl-2 text-xs">
                  {
                    field.options.find(
                      (option) => option.value === draft[field.name]
                    )?.label
                  }
                </span>
              )}
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="start">
            <DropdownMenuLabel>{field.label}</DropdownMenuLabel>
            <DropdownMenuSeparator />
            <DropdownMenuRadioGroup
              value={draft[field.name] ?? ""}
              onValueChange={(value) => choose(field.name, value)}
            >
              <DropdownMenuRadioItem value="">全部</DropdownMenuRadioItem>
              {field.options
                .filter(({ value }) => value)
                .map(({ value, label }) => (
                  <DropdownMenuRadioItem key={value} value={value}>
                    <span className="truncate" title={label}>
                      {label}
                    </span>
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
          value={draft[field.name] ?? ""}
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
            setDraft((previous) => ({ ...previous, [field.name]: value }))
            queueSearch(field.name, value)
          }}
        />
      </label>
    )
  }

  function apply(data: FormData) {
    if (disabled || composing.current) return
    window.clearTimeout(pending.current)
    onSearch(data)
  }

  // Cancel queued filters before a dialog or a history change takes effect.
  useLayoutEffect(() => () => window.clearTimeout(pending.current), [valuesKey])

  function choose(name: string, value: string) {
    if (!form.current) return
    const data = new FormData(form.current)
    data.set(name, value)
    setDraft((previous) => ({ ...previous, [name]: value }))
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
    <form
      ref={form}
      onSubmit={submit}
      onReset={() => {
        window.clearTimeout(pending.current)
        setDraft({})
        onReset()
      }}
      className="min-w-0 flex-1"
    >
      <fieldset
        disabled={disabled}
        className="flex min-w-0 flex-wrap items-center gap-2"
      >
        <button type="submit" hidden>
          搜索
        </button>
        {allFields.slice(0, primaryCount).map(renderField)}
        {extraFields.length > 0 && (
          <Button
            type="button"
            variant="outline"
            aria-expanded={expanded}
            className="rounded-md shadow-none"
            onClick={() => {
              if (expanded && !form.current?.reportValidity()) return
              setExpanded(!expanded)
            }}
          >
            更多筛选
            {extraCount > 0 && (
              <span className="rounded bg-primary/10 px-1.5 text-xs text-primary">
                {extraCount}
              </span>
            )}
            <ChevronDown
              aria-hidden="true"
              className={cn("transition-transform", expanded && "rotate-180")}
            />
          </Button>
        )}
        {(filtered || expanded) && (
          <Button type="reset" variant="ghost" className="rounded-md">
            重置 <X aria-hidden="true" />
          </Button>
        )}
        {extraFields.length > 0 && (
          <div
            hidden={!expanded}
            className={cn(
              "w-full flex-wrap items-center gap-3 border-t pt-3",
              expanded && "flex"
            )}
          >
            {extraFields.map(renderField)}
          </div>
        )}
      </fieldset>
    </form>
  )
}

export function StatusBadge({ status }: { status: "ENABLED" | "DISABLED" }) {
  return (
    <StatusLabel tone={status === "ENABLED" ? "success" : "neutral"}>
      {status === "ENABLED" ? "启用" : "停用"}
    </StatusLabel>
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
  assignment?: { label: string; onSelect: () => void }
  onResetPassword?: () => void
  onDelete?: () => void
  actions?: { label: string; icon: ReactNode; onSelect: () => void }[]
}

export function AdminList<T>({
  title,
  entity,
  entityList = false,
  description,
  batch,
  selectionCopy,
  createIcon,
  headerActions,
  navigation,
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
}: {
  title: string
  entity: string
  entityList?: boolean
  description?: string
  batch?: BatchConfig<T>
  selectionCopy?: { label: string; value: (row: T) => string }
  createIcon?: ReactNode
  headerActions?: HeaderAction[]
  navigation?: ReactNode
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
}) {
  const [hiddenColumns, setHiddenColumns] = useState<string[]>([])
  const [selection, setSelection] = useState<{
    result?: ListPage<T>
    ids: string[]
    only?: boolean
  }>({ ids: [] })
  const selectAll = useRef<HTMLButtonElement>(null)
  const rows = result?.data ?? []
  const rowIds = rows.map(rowKey)
  const mutable = batch && (batch.status || batch.delete)
  const selectable = !!selectionCopy || !!mutable
  const selectableIds =
    mutable && batch.selectable
      ? rows.filter(batch.selectable).map(rowKey)
      : rowIds
  if (
    selection.result &&
    (selection.result !== result ||
      !selectable ||
      selection.ids.some((id) => !selectableIds.includes(id)))
  ) {
    const ids = selectable
      ? retainSelection(selection.result, result, selection.ids, rowKey).filter(
          (id) => selectableIds.includes(id)
        )
      : []
    setSelection(ids.length ? { ...selection, result, ids } : { ids: [] })
  }
  const selected = selection.ids
  const showBulkActions = selected.length > 0 && !loading && !error && !editor
  const onlySelected = selected.length > 0 && !!selection.only
  const selectedRows = rows.filter((_, index) =>
    selected.includes(rowIds[index])
  )
  const [copyFeedback, setCopyFeedback] = useState<{
    ids: string[]
    message: string
  }>()
  useEffect(() => {
    if (!copyFeedback) return
    const timer = window.setTimeout(() => setCopyFeedback(undefined), 2500)
    return () => window.clearTimeout(timer)
  }, [copyFeedback])

  const toolbar = useRef<HTMLDivElement>(null)
  const pagination = useRef<HTMLDivElement>(null)
  const panel = useRef<HTMLElement>(null)
  const scroller = useRef<HTMLDivElement>(null)
  useLayoutEffect(() => {
    if (panel.current) panel.current.scrollTop = 0
    if (scroller.current) scroller.current.scrollTop = 0
  }, [result?.page, result?.page_size, onlySelected])

  // Keep the floating bar clear of pagination without resizing the table on selection.
  useLayoutEffect(() => {
    const bar = toolbar.current
    const list = panel.current
    const footer = pagination.current
    const table = scroller.current
    if (!bar || !list || !footer || !table) return
    function position() {
      if (!bar || !list || !footer || !table) return
      const bounds = footer.getBoundingClientRect()
      const overlap =
        getComputedStyle(list).overflowY !== "auto" &&
        bounds.bottom > window.innerHeight - bar.offsetHeight - 24
      bar.style.bottom = overlap
        ? window.innerHeight - bounds.top + 6 + "px"
        : ""
      table.toggleAttribute("data-floating-actions", overlap)
    }
    const observer = new ResizeObserver(position)
    observer.observe(list)
    observer.observe(footer)
    observer.observe(table)
    observer.observe(bar)
    window.addEventListener("resize", position)
    position()
    return () => {
      observer.disconnect()
      window.removeEventListener("resize", position)
      table.removeAttribute("data-floating-actions")
    }
  }, [showBulkActions, onlySelected, notice])

  function clearSelection() {
    setSelection({ ids: [] })
    selectAll.current?.focus({ preventScroll: true })
  }

  async function copySelected() {
    if (!selectionCopy) return
    try {
      await navigator.clipboard.writeText(
        selectedRows.map(selectionCopy.value).join("\n")
      )
      setCopyFeedback({ ids: selected, message: "已复制" })
    } catch {
      setCopyFeedback({ ids: selected, message: "复制失败，请重试" })
    }
  }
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
      only: onlySelected,
      ids: checked ? [...selected, id] : selected.filter((item) => item !== id),
    })
  }

  return (
    <section
      ref={panel}
      data-admin-list=""
      data-selecting={showBulkActions || undefined}
      className="flex min-h-0 min-w-0 flex-1 flex-col gap-4 sm:gap-6"
    >
      <PageHeader
        title={title}
        description={description}
        actions={[
          ...(headerActions ?? []),
          {
            label: "刷新",
            icon: (
              <RefreshCw
                aria-hidden="true"
                className={cn(loading && "motion-safe:animate-spin")}
              />
            ),
            onClick: onRefresh,
            disabled: loading || !!editor,
          },
        ]}
      >
        {onCreate && (
          <HeaderButton
            variant="default"
            onClick={onCreate}
            disabled={loading || !result || !!editor}
          >
            {createIcon ?? <Plus aria-hidden="true" />}
            新增{entity}
          </HeaderButton>
        )}
      </PageHeader>
      {navigation}
      <div className="surface flex min-h-0 min-w-0 flex-col gap-4 py-4 [&>p]:mx-4">
        <div className="flex shrink-0 items-start justify-between gap-2 px-4">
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
            <DropdownMenuContent align="end">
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
                  <span className="truncate">{column.title}</span>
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
            <div
              ref={scroller}
              className={cn(
                "min-h-0 [scrollbar-gutter:stable] overflow-auto overscroll-contain border-y [&>[data-slot=table-container]]:overflow-visible",
                entityList ? "entity-list" : "data-list"
              )}
            >
              <Table aria-label={navigation ? entity : title}>
                <TableHeader>
                  <TableRow>
                    {selectable && (
                      <TableHead
                        className="w-10 pl-3"
                        data-select={
                          onlySelected ? "取消选择全部" : "选择本页全部"
                        }
                      >
                        <Checkbox
                          ref={selectAll}
                          aria-label={
                            onlySelected ? "取消选择全部" : "选择本页全部"
                          }
                          className="rounded-full"
                          checked={
                            selected.length > 0 &&
                            (onlySelected ||
                              selected.length === selectableIds.length ||
                              "indeterminate")
                          }
                          disabled={!!editor || !selectableIds.length}
                          onCheckedChange={(checked) =>
                            setSelection({
                              result,
                              ids: checked === true ? selectableIds : [],
                            })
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
                        className="h-32 text-center text-muted-foreground"
                      >
                        {empty}
                      </TableCell>
                    </TableRow>
                  )}
                  {rows.map((row, index) =>
                    onlySelected && !selected.includes(rowIds[index]) ? null : (
                      <TableRow
                        key={rowIds[index]}
                        data-state={
                          selected.includes(rowIds[index])
                            ? "selected"
                            : undefined
                        }
                      >
                        {selectable && (
                          <TableCell className="w-10 pl-3" data-select="">
                            <Checkbox
                              aria-label={`选择${rowActions?.(row).label ?? `第 ${index + 1} 行`}`}
                              checked={selected.includes(rowIds[index])}
                              className="rounded-full"
                              disabled={
                                !!editor ||
                                !selectableIds.includes(rowIds[index])
                              }
                              onCheckedChange={(checked) =>
                                toggleRow(rowIds[index], checked === true)
                              }
                            />
                          </TableCell>
                        )}
                        {visibleColumns.map((column) => (
                          <TableCell
                            key={column.id}
                            data-label={column.title}
                            className={cn("h-12 px-3", column.className)}
                          >
                            {column.render(row)}
                          </TableCell>
                        ))}
                        {rowActions && (
                          <TableCell
                            data-actions=""
                            className="pr-2 text-right"
                          >
                            <RowActions
                              {...rowActions(row)}
                              disabled={!!editor}
                            />
                          </TableCell>
                        )}
                      </TableRow>
                    )
                  )}
                </TableBody>
              </Table>
            </div>
            <div
              ref={pagination}
              className="flex flex-wrap items-center justify-between gap-x-4 gap-y-3 px-4 text-sm"
            >
              <div className="flex flex-wrap items-center gap-3">
                <label className="flex items-center gap-2 font-medium whitespace-nowrap">
                  <span className="relative">
                    <select
                      aria-label="每页行数"
                      className="h-8 appearance-none rounded-md border bg-background pr-7 pl-2"
                      value={result.page_size}
                      disabled={!!editor}
                      onChange={(event) => {
                        onPageSizeChange(Number(event.target.value))
                      }}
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
                  共 {result.total} 条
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
      {showBulkActions && (
        <SelectionToolbar
          ref={toolbar}
          count={selected.length}
          onClear={clearSelection}
        >
          <Button
            type="button"
            variant="ghost"
            className="rounded-full px-2 lg:px-2.5"
            title={onlySelected ? "显示全部" : "仅看已选"}
            aria-pressed={onlySelected}
            onClick={() => setSelection({ ...selection, only: !onlySelected })}
          >
            <ListFilter />
            <span className="sr-only lg:not-sr-only">
              {onlySelected ? "显示全部" : "仅看已选"}
            </span>
          </Button>
          {selectionCopy && (
            <Button
              type="button"
              variant="ghost"
              className="rounded-full px-2 lg:px-2.5"
              onClick={copySelected}
              aria-live="polite"
              title={selectionCopy.label}
            >
              {copyFeedback?.ids !== selected ? (
                <Copy />
              ) : copyFeedback.message === "已复制" ? (
                <Check />
              ) : (
                <CircleAlert />
              )}
              <span className="sr-only lg:not-sr-only">
                {copyFeedback?.ids === selected
                  ? copyFeedback.message
                  : selectionCopy.label}
              </span>
            </Button>
          )}
          {mutable && (
            <BatchActions
              config={batch}
              entity={entity}
              rows={selectedRows}
              onRefresh={onRefresh}
            />
          )}
        </SelectionToolbar>
      )}
    </section>
  )
}

function RowActions({
  label,
  onView,
  onEdit,
  assignment,
  onResetPassword,
  onDelete,
  actions,
  disabled,
}: RowActionOptions & { disabled: boolean }) {
  const hasActions = !!(onEdit || assignment || actions?.length)
  const hasSensitiveActions = !!(onResetPassword || onDelete)
  if (!onView && !hasActions && !hasSensitiveActions) return null

  if (onView && !hasActions && !hasSensitiveActions) {
    return (
      <Button
        variant="ghost"
        size="sm"
        className="text-primary"
        disabled={disabled}
        aria-label={`查看${label}详情`}
        onClick={onView}
      >
        详情
      </Button>
    )
  }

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
        {assignment && (
          <DropdownMenuItem onSelect={assignment.onSelect}>
            <Shield /> {assignment.label}
          </DropdownMenuItem>
        )}
        {actions?.map(({ label, icon, onSelect }) => (
          <DropdownMenuItem key={label} onSelect={onSelect}>
            {icon} {label}
          </DropdownMenuItem>
        ))}
        {(onView || hasActions) && hasSensitiveActions && (
          <DropdownMenuSeparator />
        )}
        {onResetPassword && (
          <DropdownMenuItem onSelect={onResetPassword}>
            <KeyRound /> 重置密码
          </DropdownMenuItem>
        )}
        {onDelete && (
          <DropdownMenuItem variant="destructive" onSelect={onDelete}>
            <Trash2 /> 删除
          </DropdownMenuItem>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
