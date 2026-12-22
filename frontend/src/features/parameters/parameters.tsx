import { useEffect, useId, useState, type FormEvent } from "react"
import { requestPageLeave } from "@/lib/page-location"
import { useDefaultPageSize } from "@/hooks/use-default-page-size"

import { AdminList, ListSearch } from "@/components/shared/admin-list"
import {
  DeleteRecordDialog,
  RecordDetails,
  RecordDialog,
  RecordForm,
} from "@/components/shared/record-dialog"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Textarea } from "@/components/ui/textarea"
import { api, ApiError, mutationFailure, type DictionaryOption, type Parameter, type ParameterType } from "@/lib/api"
import { useAdminPage } from "@/hooks/use-admin-page"

type ParameterProps = {
  token: string
  onExpired: (token: string) => void
  can: (permission: string) => boolean
  onAccessChange: () => void
}

const typeLabels: Record<ParameterType, string> = {
  STRING: "文本",
  INTEGER: "整数",
  BOOLEAN: "布尔值",
  JSON: "JSON",
}
const typeOptions = Object.entries(typeLabels).map(([value, label]) => ({
  value,
  label,
}))
const emptyFilters = { keyword: "", value_type: "" }
const selectClass = "h-8 rounded-lg border border-input bg-background px-2.5"
const defaultYesNoOptions = [{ value: "true", label: "是" }, { value: "false", label: "否" }]

function parameterValueLabel(row: Parameter, yesNoOptions: DictionaryOption[]) {
  if (row.value_type === "BOOLEAN") return yesNoOptions.find(({ value }) => value === row.value)?.label ?? row.value
  return row.value || "—"
}

type Action =
  { kind: "create" } | { kind: "view" | "edit" | "delete"; row: Parameter }

export function Parameters(props: ParameterProps) {
  const permissions = ["read", "create", "update", "delete"].filter(action =>
    props.can("system:parameter:" + action)
  )
  return <ParameterList key={permissions.join(",")} {...props} />
}

function ParameterList({
  token,
  onExpired,
  can,
  onAccessChange,
}: ParameterProps) {
  const [filters, setFilters] = useState(emptyFilters)
  const [page, setPage] = useState(1)
  const defaultPageSize = useDefaultPageSize()
  const [pageSize, setPageSize] = useState(defaultPageSize)
  const [revision, setRevision] = useState(0)
  const current = useAdminPage({
    load: api.parameters, token, onExpired, filters, page, pageSize, setPage, revision,
    fallback: "无法加载参数。",
  })
  const [action, setAction] = useState<Action>()
  const [busy, setBusy] = useState(false)
  const [failure, setFailure] = useState<{ message: string; stale?: boolean }>()
  const [notice, setNotice] = useState("")
  const [yesNoOptions, setYesNoOptions] = useState(defaultYesNoOptions)

  useEffect(() => {
    const controller = new AbortController()
    api.dictionaryOptions(token, "sys_yes_no", controller.signal).then((options) => {
      if (controller.signal.aborted) return
      const available = options.filter(({ value }) => value === "true" || value === "false")
      setYesNoOptions([...available, ...defaultYesNoOptions.filter(({ value }) => !available.some((option) => option.value === value))])
    }).catch((reason: unknown) => {
      if (!controller.signal.aborted && reason instanceof ApiError && reason.status === 401) onExpired(token)
    })
    return () => controller.abort()
  }, [onExpired, token])

  function refresh() {
    setRevision((value) => value + 1)
  }

  function search(next: typeof emptyFilters) {
    setFilters(next)
    setPage(1)
    setNotice("")
    refresh()
  }

  function close() {
    setAction(undefined)
    setFailure(undefined)
  }

  async function mutate(
    operation: () => Promise<unknown>,
    success: string,
  ) {
    if (busy || failure?.stale) return
    setBusy(true)
    setFailure(undefined)
    setNotice("")
    try {
      await operation()
      close()
      setNotice(success)
      refresh()
    } catch (reason) {
      if (reason instanceof ApiError && reason.status === 401) onExpired(token)
      else setFailure(mutationFailure(reason))
    } finally {
      setBusy(false)
    }
  }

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
          onClick={() => requestPageLeave(() => {
            close()
            refresh()
          })}
        >
          刷新列表
        </Button>
      )}
    </div>
  )
  const editing = action?.kind === "edit" ? action.row : undefined

  return (
    <AdminList
      title="参数管理"
      entity="参数"
      empty="暂无符合条件的自定义参数。"
      rowKey={(row) => row.id}
      result={current?.result}
      loading={!current}
      error={current?.error}
      notice={notice}
      batch={{
        token,
        onExpired,
        setNotice,
        resource: "parameters",
        record: (row) => row,
        delete: can("system:parameter:delete"),
        onAccessChange,
      }}
      onRefresh={refresh}
      onPageChange={setPage}
      onPageSizeChange={(size) => {
        setPageSize(size)
        setPage(1)
      }}
      onCreate={
        can("system:parameter:create")
          ? () => setAction({ kind: "create" })
          : undefined
      }
      search={
        <ListSearch
          values={filters}
          disabled={!!action}
          fields={[
            {
              name: "keyword",
              label: "关键词",
              placeholder: "搜索参数键或说明",
              maxLength: 100,
            },
            { name: "value_type", label: "类型", options: typeOptions },
          ]}
          onSearch={(fields) =>
            search({
              keyword: String(fields.get("keyword") ?? "").trim(),
              value_type: String(fields.get("value_type") ?? ""),
            })
          }
          onReset={() => search(emptyFilters)}
        />
      }
      columns={[
        {
          id: "key",
          title: "参数键",
          render: (row) => <span className="font-mono">{row.key}</span>,
        },
        {
          id: "value_type",
          title: "类型",
          render: (row) => typeLabels[row.value_type],
        },
        {
          id: "value",
          title: "参数值",
          render: (row) => (
            <div className="max-w-60 truncate font-mono">
              {parameterValueLabel(row, yesNoOptions)}
            </div>
          ),
        },
        {
          id: "description",
          title: "说明",
          render: (row) => (
            <div className="max-w-64 truncate">{row.description || "—"}</div>
          ),
        },
      ]}
      rowActions={(row) => ({
        label: row.key,
        onView: can("system:parameter:read")
          ? () => setAction({ kind: "view", row })
          : undefined,
        onEdit: can("system:parameter:update")
          ? () => setAction({ kind: "edit", row })
          : undefined,
        onDelete:
          can("system:parameter:delete")
            ? () => setAction({ kind: "delete", row })
            : undefined,
      })}
      editor={
        action?.kind === "view" ? (
          <RecordDetails
            key={action.row.id}
            title="参数详情"
            token={token}
            id={action.row.id}
            load={api.parameter}
            onExpired={onExpired}
            onClose={close}
            fields={(row) => [
              { label: "参数键", value: row.key },
              { label: "类型", value: typeLabels[row.value_type] },
              {
                label: "参数值",
                value: (
                  <span className="whitespace-pre-wrap">
                    {parameterValueLabel(row, yesNoOptions)}
                  </span>
                ),
              },
              { label: "说明", value: row.description || "—" },
              {
                label: "更新时间",
                value: new Date(row.updated_at).toLocaleString(),
              },
            ]}
          />
        ) : action?.kind === "delete" ? (
          <DeleteRecordDialog
            title="删除参数"
            name={action.row.key}
            busy={busy}
            feedback={feedback}
            confirmDisabled={failure?.stale}
            onCancel={close}
            onConfirm={() =>
              void mutate(
                () =>
                  api.deleteParameter(token, action.row.id, action.row.version),
                "已删除参数。"
              )
            }
          />
        ) : action ? (
          <RecordDialog
            title={editing ? "编辑参数" : "新增参数"}
            busy={busy}
            onClose={close}
          >
            <ParameterForm
              editing={editing}
              yesNoOptions={yesNoOptions}
              busy={busy}
              stale={failure?.stale}
              feedback={feedback}
              onClose={close}
              onSubmit={(key, value_type, value, description) => {
                void mutate(
                  () =>
                    editing
                      ? api.updateParameter(token, editing.id, {
                          value,
                          description,
                          version: editing.version,
                        })
                      : api.createParameter(token, {
                          key,
                          value_type,
                          value,
                          description,
                        }),
                  editing ? "已保存参数。" : "已新增参数。"
                )
              }}
            />
          </RecordDialog>
        ) : undefined
      }
    />
  )
}

function ParameterForm({
  editing,
  yesNoOptions,
  busy,
  stale,
  feedback,
  onClose,
  onSubmit,
}: {
  editing?: Parameter
  yesNoOptions: DictionaryOption[]
  busy: boolean
  stale?: boolean
  feedback: React.ReactNode
  onClose: () => void
  onSubmit: (
    key: string,
    valueType: ParameterType,
    value: string,
    description: string
  ) => void
}) {
  const [type, setType] = useState<ParameterType>(
    editing?.value_type ?? "STRING"
  )
  const [valueError, setValueError] = useState("")
  const valueId = useId()
  const valueErrorId = useId()
  const valueProps = {
    id: valueId,
    name: "value",
    "aria-invalid": valueError ? true : undefined,
    "aria-describedby": valueError ? valueErrorId : undefined,
    onChange: () => setValueError(""),
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const data = new FormData(event.currentTarget)
    const value = String(data.get("value") ?? "")
    if (type === "JSON") {
      try {
        JSON.parse(value)
      } catch {
        setValueError("请输入有效的 JSON。")
        return
      }
    }
    onSubmit(
      editing?.key ?? String(data.get("key") ?? ""),
      type,
      value,
      String(data.get("description") ?? "")
    )
  }

  return (
    <RecordForm
      busy={busy}
      onCancel={onClose}
      onSubmit={submit}
      submitDisabled={stale}
    >
      <label className="grid gap-1.5 text-sm">
        参数键
        <Input
          name="key"
          defaultValue={editing?.key}
          disabled={!!editing}
          maxLength={100}
          pattern="[a-z][a-z0-9_\-]*(\.[a-z0-9_\-]+)*"
          placeholder="例如 app.page_size"
          required
        />
      </label>
      <label className="grid gap-1.5 text-sm">
        类型
        <select
          disabled={!!editing}
          className={selectClass}
          value={type}
          onChange={(event) => {
            setType(event.currentTarget.value as ParameterType)
            setValueError("")
          }}
        >
          {typeOptions.map(({ value, label }) => (
            <option key={value} value={value}>
              {label}
            </option>
          ))}
        </select>
      </label>
      <div className="grid gap-1.5 text-sm">
        <label htmlFor={valueId}>参数值</label>
        {type === "BOOLEAN" ? (
          <select
            {...valueProps}
            className={selectClass}
            defaultValue={editing?.value ?? "false"}
          >
            {yesNoOptions.map(({ value, label }) => <option key={value} value={value}>{label}</option>)}
          </select>
        ) : type === "INTEGER" ? (
          <Input
            {...valueProps}
            defaultValue={editing?.value}
            maxLength={20}
            required
          />
        ) : (
          <Textarea
            {...valueProps}
            defaultValue={editing?.value}
            maxLength={4096}
            required={type === "JSON"}
            className="max-h-44 font-mono"
          />
        )}
        {valueError && (
          <span id={valueErrorId} role="alert" className="text-xs text-destructive">
            {valueError}
          </span>
        )}
      </div>
      <label className="grid gap-1.5 text-sm">
        说明
        <Textarea
          name="description"
          defaultValue={editing?.description}
          maxLength={300}
        />
      </label>
      {feedback}
    </RecordForm>
  )
}
