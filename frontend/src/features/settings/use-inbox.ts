import { useEffect, useState } from "react"
import { ApiError, request } from "@/lib/http"
import { messagePage } from "./settings-navigation"

export type Message = {
  id: string
  title: string
  body: string
  created_at: string
  read_at: string | null
  ip_address?: string
}

type Inbox = {
  items: Message[]
  read: number
  unread: number
  total: number
  latest_id: string
  selected?: Message
}
export type InboxProps = {
  token: string
  onExpired: (token: string) => void
}

export function messageHref(message: Message, page = 1) {
  const query = new URLSearchParams({ id: message.id })
  if (message.read_at) query.set("tab", "read")
  if (page > 1) query.set("page", String(page))
  return messagePage.href + "?" + query
}

const relative = new Intl.RelativeTimeFormat("zh-CN")
export function messageTime(value: string) {
  const date = new Date(value)
  const minutes = Math.floor((Date.now() - date.valueOf()) / 60000)
  if (minutes < 1) return "刚刚"
  if (minutes < 60) return relative.format(-minutes, "minute")
  if (minutes < 1440) return relative.format(-Math.floor(minutes / 60), "hour")
  if (minutes < 10080)
    return relative.format(-Math.floor(minutes / 1440), "day")
  return date.toLocaleDateString()
}

export type MessageAction = "read" | "unread" | "delete"
export function changeMessages(
  token: string,
  action: MessageAction,
  ids: string[]
) {
  return request<void>(
    "/me/messages" + (action === "delete" ? "" : "/" + action),
    { method: action === "delete" ? "DELETE" : "PATCH", token, body: { ids } }
  )
}

export function readMessages(
  token: string,
  body: { id: string } | { through_id: string },
  signal?: AbortSignal
) {
  return request<void>("/me/messages/read", {
    method: "PATCH",
    token,
    body,
    signal,
  })
}

export function useInbox(
  { token, onExpired }: InboxProps,
  query: URLSearchParams,
  revision = 0
) {
  const [result, setResult] = useState<{
    token: string
    path: string
    data?: Inbox
    error?: string
  }>()
  const [attempt, setAttempt] = useState(0)
  const path = "/me/messages?" + query
  useEffect(() => {
    let controller: AbortController | undefined
    function load() {
      controller?.abort()
      controller = new AbortController()
      const { signal } = controller
      void request<{ data: Inbox }>(path, { token, signal })
        .then(({ data }) => {
          if (!signal.aborted) setResult({ token, path, data })
        })
        .catch((reason: unknown) => {
          if (signal.aborted) return
          if (reason instanceof ApiError && reason.status === 401)
            onExpired(token)
          else setResult({ token, path, error: "消息加载失败，请重试。" })
        })
    }
    function refreshVisible() {
      if (!document.hidden) load()
    }
    load()
    document.addEventListener("visibilitychange", refreshVisible)
    const timer = window.setInterval(refreshVisible, 60000)
    return () => {
      controller?.abort()
      document.removeEventListener("visibilitychange", refreshVisible)
      window.clearInterval(timer)
    }
  }, [path, token, onExpired, revision, attempt])
  const current =
    result?.token === token && result.path === path ? result : undefined
  return {
    data: current?.data,
    error: current?.error,
    reload: () => setAttempt((n) => n + 1),
  }
}
