import { useSyncExternalStore } from "react"
import { legacySettingsLink } from "./console-menu"

function currentPage() {
  const url = new URL(window.location.href)
  const target = legacySettingsLink(url)
  if (!target) return url
  window.history.replaceState(window.history.state, "", target)
  return target
}

// Only publish accepted navigation events. A blocked history traversal may
// change the browser URL before the original entry has been restored.
let page = currentPage()

let index = history.state?.pageIndex ?? 0
let pendingStep = 0
let acceptedStep = 0
type Guard = (proceed: () => void) => void
const guards = new Set<Guard>()
const listeners = new Set<() => void>()

export function guardPageLeave(block: Guard) {
  guards.add(block)
  return () => {
    guards.delete(block)
  }
}

function sync(event: Event) {
  const guard = [...guards].at(-1)
  const next = history.state?.pageIndex ?? 0
  const step = next - index
  if (event.type === "popstate" && event.isTrusted && guard) {
    if (pendingStep && !step) {
      const move = pendingStep
      pendingStep = 0
      guard(() => {
        acceptedStep = move
        history.go(move)
      })
      return
    }
    if (step && step !== acceptedStep) {
      pendingStep = step
      history.go(-step)
      return
    }
  }
  pendingStep = acceptedStep = 0
  page = currentPage()
  index = next
  listeners.forEach((notify) => notify())
}

function subscribe(onChange: () => void) {
  listeners.add(onChange)
  window.addEventListener("popstate", sync)
  window.addEventListener("hashchange", sync)
  return () => {
    listeners.delete(onChange)
    if (listeners.size) return
    window.removeEventListener("popstate", sync)
    window.removeEventListener("hashchange", sync)
  }
}

export function usePageLocation() {
  return useSyncExternalStore(subscribe, () => page.pathname + page.hash)
}

export function usePageSearch() {
  return useSyncExternalStore(subscribe, () => page.search)
}

export function requestPageLeave(proceed: () => void) {
  const guard = [...guards].at(-1)
  if (guard) guard(proceed)
  else proceed()
}

export function navigateToPage(href: string, replace = false) {
  const { pathname, search, hash } = window.location
  if (href === pathname + search + hash) return
  function commit() {
    if (replace) window.history.replaceState(window.history.state, "", href)
    else
      window.history.pushState(
        { pageIndex: (window.history.state?.pageIndex ?? 0) + 1 },
        "",
        href
      )
    window.dispatchEvent(
      new PopStateEvent("popstate", { state: window.history.state })
    )
    if (!replace && href !== pathname + search) window.scrollTo(0, 0)
  }
  if (replace) commit()
  else requestPageLeave(commit)
}
