import { useSyncExternalStore } from "react"

function mediaHook(query: string) {
  function subscribe(onChange: () => void) {
    const media = window.matchMedia(query)
    media.addEventListener("change", onChange)
    return () => media.removeEventListener("change", onChange)
  }
  return function useMatch() {
    return useSyncExternalStore(
      subscribe,
      () => window.matchMedia(query).matches
    )
  }
}
export const useIsMobile = mediaHook("(width < 768px)")
export const useIsTablet = mediaHook("(768px <= width < 1200px)")
