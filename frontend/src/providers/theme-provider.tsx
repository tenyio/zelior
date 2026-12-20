import * as React from "react"
import {
  defaults,
  paletteFor,
  paletteStyle,
  resolvePreferences,
  withManagedPersonalTheme,
  type Appearance,
  type Mode,
  type ThemeSettings,
} from "@/lib/themes"

type ThemeProviderState = {
  theme: Appearance
  systemMode: Mode
  setTheme: (theme: Appearance) => void
  settings: ThemeSettings
  area: "console" | "personal"
  light: string
  dark: string
  setPalette: (mode: Mode, id: string) => void
  reset: () => void
}

const COLOR_SCHEME_QUERY = "(prefers-color-scheme: dark)"
const ThemeProviderContext = React.createContext<
  ThemeProviderState | undefined
>(undefined)
const changeEvent = "zelior:theme"

function subscribe(notify: () => void) {
  window.addEventListener("storage", notify)
  window.addEventListener(changeEvent, notify)
  return () => {
    window.removeEventListener("storage", notify)
    window.removeEventListener(changeEvent, notify)
  }
}

function getSystemTheme(): Mode {
  return window.matchMedia(COLOR_SCHEME_QUERY).matches ? "dark" : "light"
}

function disableTransitionsTemporarily() {
  const style = document.createElement("style")
  style.appendChild(
    document.createTextNode(
      "*,*::before,*::after{-webkit-transition:none!important;transition:none!important}"
    )
  )
  document.head.appendChild(style)

  return () => {
    window.getComputedStyle(document.body)
    requestAnimationFrame(() => {
      requestAnimationFrame(() => {
        style.remove()
      })
    })
  }
}

function isEditableTarget(target: EventTarget | null) {
  if (!(target instanceof HTMLElement)) {
    return false
  }

  if (target.isContentEditable) {
    return true
  }

  const editableParent = target.closest(
    "input, textarea, select, [contenteditable='true']"
  )
  if (editableParent) {
    return true
  }

  return false
}

function subscribeSystem(notify: () => void) {
  const query = window.matchMedia(COLOR_SCHEME_QUERY)
  query.addEventListener("change", notify)
  return () => query.removeEventListener("change", notify)
}

function usePreferences(
  accountID: string | undefined,
  area: ThemeProviderState["area"],
  settings: ThemeSettings
) {
  const key = accountID
    ? "zelior.theme." + accountID + "." + area
    : "zelior.theme.guest"
  const raw = React.useSyncExternalStore(subscribe, () =>
    localStorage.getItem(key)
  )
  // Read the original shared key only until a scoped preference or a site theme exists.
  const legacy =
    area === "console" && settings === defaults
      ? localStorage.getItem("theme")
      : null
  const policy = settings[area]
  const preferences = resolvePreferences(
    raw ?? JSON.stringify({ appearance: legacy }),
    policy,
    settings.custom
  )
  return { key, legacy, preferences }
}

export function ThemeProvider({
  children,
  accountID,
  area = "console",
  settings: configuredSettings = defaults,
}: {
  children: React.ReactNode
  accountID?: string
  area?: "console" | "personal"
  settings?: ThemeSettings
}) {
  const settings = withManagedPersonalTheme(configuredSettings)
  const policy = settings[area]
  const { key, legacy, preferences } = usePreferences(accountID, area, settings)
  const systemMode = React.useSyncExternalStore(subscribeSystem, getSystemTheme)
  const { theme, light, dark } = preferences

  function save(patch: Partial<Record<Mode | "appearance", string>>) {
    const stored = localStorage.getItem(key)
    let current = legacy ? { appearance: legacy } : {}
    try {
      if (stored) current = JSON.parse(stored) ?? {}
    } catch {
      /* Replace invalid data. */
    }
    localStorage.setItem(key, JSON.stringify({ ...current, ...patch }))
    window.dispatchEvent(new Event(changeEvent))
  }

  function setTheme(next: Appearance) {
    if (!policy.allow_appearance) return
    save({ appearance: next === policy.appearance ? undefined : next })
  }

  function setPalette(mode: Mode, id: string) {
    if (policy.allow_theme)
      save({ [mode]: id === policy[mode] ? undefined : id })
  }

  function reset() {
    if (policy.allow_appearance) setTheme(policy.appearance)
    if (policy.allow_theme) save({ light: undefined, dark: undefined })
  }

  const mode = theme === "system" ? systemMode : theme
  const palette = paletteFor(settings, mode === "light" ? light : dark)
  React.useLayoutEffect(() => {
    const root = document.documentElement
    const restore = disableTransitionsTemporarily()
    root.classList.remove("light", "dark")
    root.classList.add(mode)
    const style = paletteStyle(palette, mode)
    for (const [name, value] of Object.entries(style))
      root.style.setProperty(name, String(value))
    restore()
    return () => {
      for (const name of Object.keys(style)) root.style.removeProperty(name)
    }
  }, [mode, palette])

  const toggle = React.useEffectEvent(() => {
    setTheme(mode === "light" ? "dark" : "light")
  })
  React.useEffect(() => {
    if (!policy.allow_appearance) return
    function handleKeyDown(event: KeyboardEvent) {
      if (
        !event.repeat &&
        !event.defaultPrevented &&
        !event.metaKey &&
        !event.ctrlKey &&
        !event.altKey &&
        !isEditableTarget(event.target) &&
        event.key.toLowerCase() === "d"
      )
        toggle()
    }
    window.addEventListener("keydown", handleKeyDown)
    return () => window.removeEventListener("keydown", handleKeyDown)
  }, [policy.allow_appearance])

  return (
    <ThemeProviderContext.Provider
      value={{
        ...preferences,
        settings,
        area,
        systemMode,
        setTheme,
        setPalette,
        reset,
      }}
    >
      {children}
    </ThemeProviderContext.Provider>
  )
}

export const useTheme = () => {
  const context = React.useContext(ThemeProviderContext)

  if (context === undefined) {
    throw new Error("useTheme must be used within a ThemeProvider")
  }

  return context
}
