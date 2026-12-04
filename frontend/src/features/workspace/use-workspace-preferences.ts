import { useSyncExternalStore } from "react"

type WorkspacePreferences = {
  theme: "inherit" | "light" | "dark"
  font: "geist" | "system"
  summary: boolean
  shortcuts: boolean
  activity: boolean
}

const defaults: WorkspacePreferences = {
  theme: "inherit",
  font: "geist",
  summary: true,
  shortcuts: true,
  activity: true,
}

const changeEvent = "zelior:workspace-preferences"

function subscribe(notify: () => void) {
  window.addEventListener(changeEvent, notify)
  window.addEventListener("storage", notify)
  return () => {
    window.removeEventListener(changeEvent, notify)
    window.removeEventListener("storage", notify)
  }
}

function decode(raw: string | null): WorkspacePreferences {
  if (!raw) return defaults
  try {
    const value = JSON.parse(raw) as Partial<WorkspacePreferences> | null
    return {
      theme: value?.theme === "light" || value?.theme === "dark" ? value.theme : defaults.theme,
      font: value?.font === "system" ? "system" : defaults.font,
      summary: typeof value?.summary === "boolean" ? value.summary : defaults.summary,
      shortcuts: typeof value?.shortcuts === "boolean" ? value.shortcuts : defaults.shortcuts,
      activity: typeof value?.activity === "boolean" ? value.activity : defaults.activity,
    }
  } catch {
    return defaults
  }
}

export function useWorkspacePreferences(accountID: string) {
  const key = `zelior.workspace.preferences.${accountID}`
  const raw = useSyncExternalStore(subscribe, () => localStorage.getItem(key))
  return {
    preferences: decode(raw),
    update(patch: Partial<WorkspacePreferences>) {
      const next = { ...decode(localStorage.getItem(key)), ...patch }
      localStorage.setItem(key, JSON.stringify(next))
      window.dispatchEvent(new Event(changeEvent))
    },
  }
}
