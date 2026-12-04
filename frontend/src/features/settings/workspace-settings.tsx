import { useId, useState } from "react"
import { Check } from "lucide-react"

import { PageLink } from "@/components/shared/page-link"
import { Button } from "@/components/ui/button"
import { useWorkspacePreferences } from "@/features/workspace/use-workspace-preferences"

const workspaceThemes = [
  { value: "inherit", label: "跟随后台" },
  { value: "light", label: "浅色" },
  { value: "dark", label: "深色" },
] as const

const workspacePanels = [
  { key: "summary", label: "数据概览", description: "用户、角色、菜单与操作记录统计" },
  { key: "shortcuts", label: "快捷入口", description: "当前账号可访问的管理模块" },
  { key: "activity", label: "最近操作", description: "有权限查看时显示近期操作记录" },
] as const

export function WorkspaceSettings({ accountID, mode }: {
  accountID: string
  mode: "appearance" | "display"
}) {
  const { preferences, update } = useWorkspacePreferences(accountID)
  const [draft, setDraft] = useState(preferences)
  const [feedback, setFeedback] = useState("")
  const themeGroup = useId()
  const changes = mode === "appearance"
    ? { font: draft.font, theme: draft.theme }
    : { summary: draft.summary, shortcuts: draft.shortcuts, activity: draft.activity }
  const isDirty = Object.entries(changes).some(([key, value]) => preferences[key as keyof typeof preferences] !== value)

  return (
    <form className="grid gap-5" onChange={() => setFeedback("")} onSubmit={(event) => {
      event.preventDefault()
      if (!isDirty) return
      try {
        update(changes)
        setFeedback("工作台偏好已保存。")
      } catch {
        setFeedback("当前浏览器无法保存工作台偏好。")
      }
    }}>
      <p className="text-sm text-muted-foreground">保存后应用于工作台，偏好保存在当前浏览器。</p>
      {mode === "appearance" ? (
        <div className="grid max-w-lg gap-5">
          <label className="grid max-w-xs gap-2 text-sm font-medium">
            工作台字体
            <select
              value={draft.font}
              onChange={(event) => {
                const font = event.target.value === "system" ? "system" : "geist"
                setDraft((current) => ({ ...current, font }))
              }}
              className="h-9 rounded-md border border-input bg-background px-3"
            >
              <option value="geist">Geist</option>
              <option value="system">系统字体</option>
            </select>
          </label>
          <fieldset>
            <legend className="mb-2 text-sm font-medium">工作台主题</legend>
            <div className="grid grid-cols-3 gap-2 sm:gap-3">
              {workspaceThemes.map(({ value, label }) => (
                <label key={value} className="grid cursor-pointer gap-2 text-center text-xs">
                  <input
                    name={themeGroup}
                    type="radio"
                    checked={draft.theme === value}
                    onChange={() => setDraft((current) => ({ ...current, theme: value }))}
                    className="peer sr-only"
                  />
                  <span data-workspace-theme={value} style={{ fontFamily: draft.font === "system" ? "system-ui, sans-serif" : "var(--font-sans)" }} className="relative grid aspect-[7/5] w-full gap-2 rounded-lg border bg-background p-2 text-foreground peer-checked:ring-2 peer-checked:ring-ring peer-focus-visible:outline-2 peer-focus-visible:outline-ring sm:p-3">
                    <span className="justify-self-start text-base font-semibold" aria-hidden="true">Aa</span>
                    <span className="h-2 w-2/3 rounded bg-muted-foreground/55" />
                    <span className="grid grid-cols-2 gap-1">
                      <span className="rounded bg-muted" />
                      <span className="rounded bg-muted" />
                    </span>
                    {draft.theme === value && <Check className="absolute top-2 right-2 size-3.5" aria-hidden="true" />}
                  </span>
                  {label}
                </label>
              ))}
            </div>
          </fieldset>
        </div>
      ) : (
        <div className="grid max-w-lg divide-y rounded-md border">
          {workspacePanels.map(({ key, label, description }) => (
            <label key={key} className="flex cursor-pointer items-center gap-3 p-3">
              <input
                type="checkbox"
                checked={draft[key]}
                onChange={(event) => {
                  const checked = event.target.checked
                  setDraft((current) => ({ ...current, [key]: checked }))
                }}
                className="size-4 accent-primary"
              />
              <span className="grid gap-0.5">
                <span className="text-sm font-medium">{label}</span>
                <span className="text-xs text-muted-foreground">{description}</span>
              </span>
            </label>
          ))}
        </div>
      )}
      {feedback && <p className="text-sm text-muted-foreground" role="status">{feedback}</p>}
      <div className="flex flex-wrap gap-2">
        <Button type="submit" disabled={!isDirty}>保存偏好</Button>
        <Button asChild variant="outline"><PageLink href="/workspace">查看工作台</PageLink></Button>
      </div>
    </form>
  )
}
