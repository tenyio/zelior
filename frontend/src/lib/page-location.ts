import { useSyncExternalStore } from "react"

function subscribe(onChange: () => void) {
  window.addEventListener("popstate", onChange)
  window.addEventListener("hashchange", onChange)
  return () => {
    window.removeEventListener("popstate", onChange)
    window.removeEventListener("hashchange", onChange)
  }
}

export function usePageLocation() {
  return useSyncExternalStore(
    subscribe,
    () => window.location.pathname + window.location.hash
  )
}

export function usePageSearch() {
  return useSyncExternalStore(subscribe, () => window.location.search)
}

export function navigateToPage(href: string, replace = false) {
  const { pathname, search, hash } = window.location
  if (href === pathname + search + hash) return
  if (replace) window.history.replaceState(window.history.state, "", href)
  else window.history.pushState(null, "", href)
  window.dispatchEvent(
    new PopStateEvent("popstate", { state: window.history.state })
  )
  if (!replace && href !== pathname + search) window.scrollTo(0, 0)
}
