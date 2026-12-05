import { ArrowLeft, ChevronDown, ChevronRight, List, ListTree } from "lucide-react"
import { useCallback, useEffect, useMemo, useState, type FormEvent } from "react"
import { useDefaultPageSize } from "@/hooks/use-default-page-size"

import { AdminList, ListSearch, StatusBadge } from "@/components/shared/admin-list"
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
  type DictionaryPage,
  type DictionaryRecord,
  type DictionaryType,
} from "@/lib/api"
import { pageSizeOptions, useListQuery } from "@/lib/list-query"
import { buildItemTree, itemPath, parentLabels, visibleItems } from "./dictionary-tree"

type Props = {
  accountID: string
  token: string
  onExpired: (token: string) => void
  can: (permission: string) => boolean
}

type Action =
  | { kind: "create" }
  | { kind: "delete-selected"; parentID: string; rows: DictionaryRecord[] }
  | { kind: "view" | "edit" | "delete"; row: DictionaryRecord }

const emptyFilters = { keyword: "", status: "" }
const typeQueryKeys = {
  keyword: "keyword",
  status: "status",
  page: "page",
  pageSize: "page_size",
}
const itemQueryKeys = {
  keyword: "item_keyword",
  status: "item_status",
  page: "item_page",
  pageSize: "item_page_size",
}
const clearItemQuery = {
  [itemQueryKeys.keyword]: "",
  [itemQueryKeys.status]: "",
  [itemQueryKeys.page]: "",
  [itemQueryKeys.pageSize]: "",
  item_view: "",
}

function recordKey(row: DictionaryRecord) {
  return "code" in row ? row.code : row.value
}

function recordName(row: DictionaryRecord) {
  return "name" in row ? row.name : row.label
}

export function Dictionaries(props: Props) {
  const { params, update } = useListQuery()
  const selectedID = params.get("dictionary")
  const parentID =
    selectedID && /^[1-9][0-9]{0,18}$/.test(selectedID) ? selectedID : undefined
  const [selected, setSelected] = useState<DictionaryType>()
  const parentName = selected?.id === parentID ? selected?.name : undefined

  return (
    <div className="flex min-w-0 flex-1 flex-col gap-4">
      {parentID && (
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className="self-start"
          onClick={() => update({ ...clearItemQuery, dictionary: "" })}
        >
          <ArrowLeft aria-hidden="true" />
          返回字典列表
        </Button>
      )}
      <DictionaryTable
        key={`${props.accountID}:${parentID ?? "types"}`}
        {...props}
        parentID={parentID}
        initialParentName={parentName}
        params={params}
        update={update}
        onOpenItems={(row) => {
          setSelected(row)
          update({ ...clearItemQuery, dictionary: row.id })
        }}
      />
    </div>
  )
}

function DictionaryTable({
  accountID,
  token,
  onExpired,
  can,
  parentID,
  initialParentName,
  params,
  update,
  onOpenItems,
}: Props & Pick<ReturnType<typeof useListQuery>, "params" | "update"> & {
  parentID?: string
  initialParentName?: string
  onOpenItems: (row: DictionaryType) => void
}) {
  const itemMode = parentID !== undefined
  const viewStorageKey = `zelior.dictionary.view.${accountID}.${parentID}`
  const [savedView, setSavedView] = useState(() => {
    if (!itemMode) return "flat"
    try {
      return window.localStorage.getItem(viewStorageKey) === "tree" ? "tree" : "flat"
    } catch {
      return "flat"
    }
  })
  const requestedView = params.get("item_view")
  const treeMode = itemMode && (requestedView === "tree" || (requestedView !== "flat" && savedView === "tree"))
  const [expanded, setExpanded] = useState<Set<string>>(() => new Set())
  const queryKeys = itemMode ? itemQueryKeys : typeQueryKeys
  const keyword = (params.get(queryKeys.keyword) ?? "").trim().slice(0, 100)
  const requestedStatus = params.get(queryKeys.status)
  const status =
    requestedStatus === "ENABLED" || requestedStatus === "DISABLED"
      ? requestedStatus
      : ""
  const requestedPage = Number(params.get(queryKeys.page))
  const page =
    Number.isInteger(requestedPage) &&
    requestedPage >= 1 &&
    requestedPage <= 1_000_000
      ? requestedPage
      : 1
  const defaultPageSize = useDefaultPageSize()
  const requestedSize = Number(params.get(queryKeys.pageSize))
  const pageSize = pageSizeOptions.includes(requestedSize)
    ? requestedSize
    : defaultPageSize
  const [revision, setRevision] = useState(0)
  const requestPage = treeMode ? 1 : page
  const requestQuery = new URLSearchParams(treeMode ? { view: "tree" } : {
    keyword, status, page: String(page), page_size: String(pageSize),
  }).toString()
  const requestKey = JSON.stringify([token, parentID, requestQuery, revision])
  const [response, setResponse] = useState<{
    key: string
    result?: DictionaryPage
    error?: string
  }>()
  const [action, setAction] = useState<Action>()
  const [busy, setBusy] = useState(false)
  const [failure, setFailure] = useState<{ message: string; stale: boolean }>()
  const [notice, setNotice] = useState("")
  const entity = itemMode ? "明细" : "字典"
  const canRead = can("system:dict:read")
  const canUpdate = can("system:dict:update")
  const canDelete = can("system:dict:delete")
  const loadDetails = useCallback(
    (token: string, id: string, signal: AbortSignal) =>
      api.dictionary(token, parentID, id, signal),
    [parentID]
  )

  useEffect(() => {
    const controller = new AbortController()
    api
      .dictionaries(token, parentID, new URLSearchParams(requestQuery), controller.signal)
      .then((result) => {
        if (controller.signal.aborted) return
        const lastPage = Math.max(1, Math.ceil(result.total / result.page_size))
        if (requestPage > lastPage) update({ [queryKeys.page]: String(lastPage) }, true)
        else setResponse({ key: requestKey, result })
      })
      .catch((reason: unknown) => {
        if (controller.signal.aborted) return
        if (reason instanceof ApiError && reason.status === 401)
          onExpired(token)
        else
          setResponse({
            key: requestKey,
            error:
              reason instanceof ApiError
                ? reason.message
                : `无法加载${entity}。`,
          })
      })
    return () => controller.abort()
  }, [
    entity,
    onExpired,
    parentID,
    queryKeys,
    requestKey,
    requestPage,
    requestQuery,
    token,
    update,
  ])

  function refresh() {
    setRevision((value) => value + 1)
  }

  function switchView() {
    const nextView = treeMode ? "flat" : "tree"
    setSavedView(nextView)
    try {
      window.localStorage.setItem(viewStorageKey, nextView)
    } catch {
      // The URL still holds the active view when storage is unavailable.
    }
    update({ item_view: nextView, [queryKeys.page]: "" }, true)
  }

  function search(next: typeof emptyFilters) {
    update(
      {
        [queryKeys.keyword]: next.keyword,
        [queryKeys.status]: next.status,
        [queryKeys.page]: "",
      },
      true
    )
    setNotice("")
  }

  function close() {
    setAction(undefined)
    setFailure(undefined)
  }

  async function mutate(operation: () => Promise<unknown>, success: string) {
    if (busy || failure?.stale) return
    setBusy(true)
    setFailure(undefined)
    setNotice("")
    try {
      await operation()
      close()
      refresh()
      setNotice(success)
    } catch (reason) {
      if (reason instanceof ApiError && reason.status === 401) onExpired(token)
      else if (reason instanceof ApiError)
        setFailure({
          message: reason.message,
          stale: reason.code === "VERSION_CONFLICT" || reason.status === 404,
        })
      else
        setFailure({ message: "无法确认保存结果，请刷新列表。", stale: true })
    } finally {
      setBusy(false)
    }
  }

  const editing = action?.kind === "edit" ? action.row : undefined
  const current = response?.key === requestKey ? response : undefined
  const treeRows = treeMode ? current?.result?.data : undefined
  const tree = useMemo(() => buildItemTree(treeRows ?? []), [treeRows])
  const hierarchyResult = useMemo(() => {
    if (!treeRows) return undefined
    const rows = visibleItems(tree, expanded, keyword, status)
    const visiblePage = Math.min(page, Math.max(1, Math.ceil(rows.length / pageSize)))
    return {
      data: rows.slice((visiblePage - 1) * pageSize, visiblePage * pageSize),
      total: rows.length,
      page: visiblePage,
      page_size: pageSize,
    }
  }, [treeRows, tree, expanded, keyword, status, page, pageSize])
  const filteringTree = treeMode && Boolean(keyword || status)
  const parentName = response?.result?.dictionary?.name ?? initialParentName
  const feedback = failure && (
    <div className="grid gap-2">
      <p role="alert" className="text-sm text-destructive">
        {failure.message}
      </p>
      {failure.stale && (
        <Button
          type="button"
          variant="outline"
          className="justify-self-start"
          onClick={() => {
            close()
            refresh()
          }}
        >
          刷新列表
        </Button>
      )}
    </div>
  )

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const fields = new FormData(event.currentTarget)
    const key = String(fields.get("key") ?? "").trim()
    const name = String(fields.get("name") ?? "").trim()
    const status: DictionaryRecord["status"] =
      fields.get("status") === "DISABLED" ? "DISABLED" : "ENABLED"
    const sort_order = Number(fields.get("sort_order") ?? 0)
    if (!name || (!editing && !key)) {
      setFailure({ message: "请输入有效的名称和标识。", stale: false })
      return
    }
    if (editing) {
      const changes = itemMode
        ? { label: name, sort_order, status }
        : { name, status }
      void mutate(
        () =>
          api.updateDictionary(token, parentID, editing.id, {
            ...changes,
            version: editing.version,
          }),
        `已保存${entity}。`
      )
    } else {
      const input = itemMode
        ? { value: key, label: name, sort_order, status }
        : { code: key, name, status }
      void mutate(
        () => api.createDictionary(token, parentID, input),
        `已新增${entity}。`
      )
    }
  }

  return (
    <AdminList<DictionaryRecord>
      title={itemMode ? "字典明细" : "字典管理"}
      entity={entity}
      description={
        itemMode
          ? parentName ?? (current ? `字典 ID ${parentID}` : undefined)
          : "维护字典类型和业务选项。"
      }
      empty={`没有符合条件的${entity}。`}
      rowKey={(row) => row.id}
      result={treeMode ? hierarchyResult : current?.result}
      loading={!current}
      error={current?.error}
      notice={notice}
      selectable={itemMode && canDelete}
      onDeleteSelected={parentID && canDelete
        ? (rows) => setAction({ kind: "delete-selected", parentID, rows })
        : undefined}
      onRefresh={refresh}
      headerActions={itemMode && (
        <Button
          type="button"
          variant="outline"
          size="lg"
          className="rounded-md px-3"
          disabled={!!action}
          onClick={switchView}
        >
          {treeMode ? <List aria-hidden="true" /> : <ListTree aria-hidden="true" />}
          {treeMode ? "平铺展示" : "按层级展示"}
        </Button>
      )}
      onPageChange={(page) => update({ [queryKeys.page]: String(page) }, true)}
      onPageSizeChange={(size) => {
        update({ [queryKeys.pageSize]: String(size), [queryKeys.page]: "" }, true)
      }}
      onCreate={
        can("system:dict:create")
          ? () => setAction({ kind: "create" })
          : undefined
      }
      search={
        <ListSearch
          values={{ keyword, status }}
          disabled={!!action}
          fields={[
            {
              name: "keyword",
              label: "关键词",
              placeholder: itemMode
                ? "搜索选项值或显示名称"
                : "搜索字典编码或名称",
              maxLength: 100,
            },
          ]}
          status
          onSearch={(fields) =>
            search({
              keyword: String(fields.get("keyword") ?? "").trim(),
              status: String(fields.get("status") ?? ""),
            })
          }
          onReset={() => search(emptyFilters)}
        />
      }
      columns={[
        {
          id: "key",
          title: itemMode ? "选项值" : "字典编码",
          render: (row) => {
            if (!treeMode || !("value" in row)) return <span className="font-mono">{recordKey(row)}</span>
            const open = expanded.has(row.value)
            const hasChildren = tree.children.has(row.value)
            return (
              <div className="flex items-center gap-1" style={{ paddingInlineStart: 16 * Math.min(itemPath(row.value).length - 1, 5) }}>
                {hasChildren && !filteringTree ? (
                  <Button
                    type="button"
                    size="icon-xs"
                    variant="ghost"
                    aria-label={`${open ? "折叠" : "展开"}${row.label}`}
                    aria-expanded={open}
                    disabled={!!action}
                    onClick={() => setExpanded((previous) => {
                      const next = new Set(previous)
                      if (open) next.delete(row.value)
                      else next.add(row.value)
                      return next
                    })}
                  >
                    {open ? <ChevronDown aria-hidden="true" /> : <ChevronRight aria-hidden="true" />}
                  </Button>
                ) : <span className="size-6 shrink-0" aria-hidden="true" />}
                <span className="font-mono">{row.value}</span>
              </div>
            )
          },
        },
        {
          id: "name",
          title: itemMode ? "显示名称" : "字典名称",
          render: (row) =>
            "code" in row ? (
              <Button
                type="button"
                variant="ghost"
                size="sm"
                className="-ms-2 max-w-64 justify-start"
                aria-label={`查看${row.name}的明细`}
                disabled={!!action}
                onClick={() => onOpenItems(row)}
              >
                <span className="min-w-0 truncate">{row.name}</span>
                <ChevronRight aria-hidden="true" />
              </Button>
            ) : (
              <div>
                {row.label}
                {filteringTree && tree.parents.has(row.value) && (
                  <div className="text-xs text-muted-foreground">{parentLabels(tree, row.value)}</div>
                )}
              </div>
            ),
        },
        {
          id: "status",
          title: "状态",
          render: (row) => <StatusBadge status={row.status} />,
        },
        ...(itemMode
          ? [
              {
                id: "level",
                title: "层级",
                render: (row: DictionaryRecord) => "value" in row ? itemPath(row.value).length : null,
              },
              {
                id: "sort_order",
                title: "排序",
                render: (row: DictionaryRecord) =>
                  "sort_order" in row ? row.sort_order : null,
              },
            ]
          : []),
      ]}
      rowActions={
        canRead || canUpdate || canDelete
          ? (row) => ({
              label: recordName(row),
              onView: canRead
                ? () => setAction({ kind: "view", row })
                : undefined,
              onEdit: canUpdate
                ? () => setAction({ kind: "edit", row })
                : undefined,
              onDelete: canDelete
                ? () => setAction({ kind: "delete", row })
                : undefined,
            })
          : undefined
      }
      editor={
        action?.kind === "view" ? (
          <RecordDetails
            key={action.row.id}
            title={`${entity}详情`}
            token={token}
            id={action.row.id}
            load={loadDetails}
            onExpired={onExpired}
            onClose={close}
            fields={(row) => [
              {
                label: itemMode ? "选项值" : "字典编码",
                value: recordKey(row),
              },
              {
                label: itemMode ? "显示名称" : "字典名称",
                value: recordName(row),
              },
              { label: "状态", value: <StatusBadge status={row.status} /> },
              ...("sort_order" in row
                ? [{ label: "排序", value: row.sort_order }]
                : []),
              {
                label: "更新时间",
                value: new Date(row.updated_at).toLocaleString(),
              },
            ]}
          />
        ) : action?.kind === "delete-selected" ? (
          <DeleteRecordDialog
            title={`删除 ${action.rows.length} 条字典明细`}
            name={`${action.rows.length} 条已选明细`}
            description="此操作无法撤销。"
            confirmationText="删除"
            busy={busy}
            feedback={feedback}
            confirmDisabled={failure?.stale}
            onCancel={close}
            onConfirm={() => void mutate(
              () => api.deleteDictionaryItems(token, action.parentID, action.rows.map(({ id, version }) => ({ id, version }))),
              `已删除 ${action.rows.length} 条字典明细。`
            )}
          />
        ) : action?.kind === "delete" ? (
          <DeleteRecordDialog
            title={`删除${entity}`}
            name={recordName(action.row)}
            description={itemMode ? undefined : "删除前需清空该字典的明细。"}
            busy={busy}
            feedback={feedback}
            confirmDisabled={failure?.stale}
            onCancel={close}
            onConfirm={() =>
              void mutate(
                () =>
                  api.deleteDictionary(
                    token,
                    parentID,
                    action.row.id,
                    action.row.version
                  ),
                `已删除${entity}。`
              )
            }
          />
        ) : action ? (
          <RecordDialog
            title={`${editing ? "编辑" : "新增"}${entity}`}
            busy={busy}
            onClose={close}
          >
            <RecordForm
              busy={busy}
              onCancel={close}
              onSubmit={submit}
              submitDisabled={failure?.stale}
            >
              <label className="grid gap-1.5 text-sm">
                {itemMode ? "选项值" : "字典编码"}
                <Input
                  name="key"
                  defaultValue={editing ? recordKey(editing) : undefined}
                  disabled={!!editing}
                  maxLength={100}
                  pattern={
                    itemMode
                      ? undefined
                      : "[a-z][a-z0-9_\\-]*(\\.[a-z0-9_\\-]+)*"
                  }
                  placeholder={itemMode ? "例如 32/3205/320583" : "例如 order_status"}
                  required
                />
                {itemMode && !editing && <span className="text-xs text-muted-foreground">用 / 分隔层级，上级选项需单独创建。</span>}
              </label>
              <label className="grid gap-1.5 text-sm">
                {itemMode ? "显示名称" : "字典名称"}
                <Input
                  name="name"
                  defaultValue={editing ? recordName(editing) : undefined}
                  maxLength={100}
                  required
                />
              </label>
              {itemMode && (
                <label className="grid gap-1.5 text-sm">
                  排序
                  <Input
                    name="sort_order"
                    type="number"
                    min={0}
                    max={999999}
                    step={1}
                    defaultValue={
                      editing && "sort_order" in editing
                        ? editing.sort_order
                        : 0
                    }
                    required
                  />
                </label>
              )}
              <label className="grid gap-1.5 text-sm">
                状态
                <select
                  name="status"
                  defaultValue={editing?.status ?? "ENABLED"}
                  className="h-8 rounded-lg border border-input bg-background px-2.5"
                >
                  <option value="ENABLED">启用</option>
                  <option value="DISABLED">停用</option>
                </select>
              </label>
              {feedback}
            </RecordForm>
          </RecordDialog>
        ) : undefined
      }
    />
  )
}
