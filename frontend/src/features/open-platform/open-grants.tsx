import { useEffect, useState } from "react"

import { RecordDialog } from "@/components/shared/record-dialog"
import { Button } from "@/components/ui/button"
import { ApiError } from "@/lib/http"
import { openApi, type OpenClient, type OpenGrant } from "./api"

export function OpenGrants({
  client,
  token,
  onExpired,
  onClose,
}: {
  client: OpenClient
  token: string
  onExpired: (token: string) => void
  onClose: () => void
}) {
  const [cursors, setCursors] = useState([""])
  const cursor = cursors[cursors.length - 1]
  const [attempt, setAttempt] = useState(0)
  const [response, setResponse] = useState<{
    cursor: string
    data: OpenGrant[]
    error?: string
  }>()
  const [removed, setRemoved] = useState<string[]>([])
  const [busy, setBusy] = useState(false)
  const [confirm, setConfirm] = useState<OpenGrant>()
  const [error, setError] = useState("")
  const page = cursor === response?.cursor ? response : undefined

  useEffect(() => {
    const controller = new AbortController()
    void openApi
      .openGrants(token, client.id, cursor, controller.signal)
      .then((data) => {
        if (!controller.signal.aborted) setResponse({ cursor, data })
      })
      .catch((reason: unknown) => {
        if (controller.signal.aborted) return
        if (reason instanceof ApiError && reason.status === 401)
          onExpired(token)
        else
          setResponse({
            cursor,
            data: [],
            error:
              reason instanceof ApiError
                ? reason.message
                : "无法读取授权会话。",
          })
      })
    return () => controller.abort()
  }, [attempt, client.id, cursor, onExpired, token])

  function navigate(next: string[]) {
    setError("")
    setConfirm(undefined)
    setResponse(undefined)
    setCursors(next)
    setAttempt((value) => value + 1)
  }

  async function revoke(grant: OpenGrant) {
    if (busy || grant.id !== confirm?.id) return
    setBusy(true)
    setError("")
    try {
      await openApi.revokeOpenGrant(token, client.id, grant.id)
      setRemoved((previous) => [...previous, grant.id])
      setConfirm(undefined)
    } catch (reason) {
      if (reason instanceof ApiError && reason.status === 401) onExpired(token)
      else
        setError(
          reason instanceof ApiError ? reason.message : "无法撤销授权会话。"
        )
    } finally {
      setBusy(false)
    }
  }

  const visible =
    page?.data.filter((grant) => !removed.includes(grant.id)) ?? []
  return (
    <RecordDialog
      title={`${client.name} · 授权会话`}
      busy={busy}
      onClose={onClose}
    >
      {!page && <p role="status">正在读取授权会话…</p>}
      {page?.error && (
        <div className="grid justify-items-start gap-2">
          <p role="alert" className="text-sm text-destructive">
            {page.error}
          </p>
          <Button variant="outline" onClick={() => navigate(cursors)}>
            重试
          </Button>
        </div>
      )}
      {page && !page.error && !visible.length && (
        <p className="text-sm text-muted-foreground">
          当前页暂无有效授权会话。
        </p>
      )}
      {visible.map((grant) => (
        <div
          className="grid gap-2 rounded-md border p-3 text-sm"
          key={grant.id}
        >
          <div className="font-medium">{grant.username}</div>
          <div className="text-muted-foreground">{grant.scopes}</div>
          <div className="text-muted-foreground">
            到期时间 {new Date(grant.expires_at).toLocaleString()}
          </div>
          {confirm?.id === grant.id ? (
            <div className="flex flex-wrap gap-2">
              <Button
                variant="outline"
                size="sm"
                disabled={busy}
                onClick={() => {
                  setConfirm(undefined)
                  setError("")
                }}
              >
                取消
              </Button>
              <Button
                variant="destructive"
                size="sm"
                disabled={busy}
                onClick={() => void revoke(grant)}
              >
                {busy ? "正在撤销…" : "确认撤销"}
              </Button>
              {error && (
                <p role="alert" className="w-full text-sm text-destructive">
                  {error}
                </p>
              )}
            </div>
          ) : (
            <Button
              className="justify-self-start"
              size="sm"
              variant="outline"
              disabled={busy}
              onClick={() => {
                setError("")
                setConfirm(grant)
              }}
            >
              撤销会话
            </Button>
          )}
        </div>
      ))}
      <div className="flex flex-wrap justify-between gap-2">
        <Button variant="outline" onClick={onClose} disabled={busy}>
          返回客户端
        </Button>
        {cursors.length > 2 && (
          <Button
            variant="outline"
            onClick={() => navigate([""])}
            disabled={busy}
          >
            回到第一页
          </Button>
        )}
        {cursor && (
          <Button
            variant="outline"
            onClick={() => navigate(cursors.slice(0, -1))}
            disabled={busy}
          >
            上一页
          </Button>
        )}
        {page?.data.length === 50 && (
          <Button
            variant="outline"
            onClick={() => navigate([...cursors, page.data[49].id])}
            disabled={busy}
          >
            下一页
          </Button>
        )}
      </div>
    </RecordDialog>
  )
}
