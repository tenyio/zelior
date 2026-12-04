import { useRef, useState, type FormEvent } from "react"
import { Plus, X } from "lucide-react"

import { PageLink } from "@/components/shared/page-link"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Textarea } from "@/components/ui/textarea"
import { api, ApiError, type Account } from "@/lib/api"
import { cn } from "@/lib/utils"

import { settingsSections } from "./settings-navigation"
import { WorkspaceSettings } from "./workspace-settings"

export function UserSettings({
  section,
  account,
  token,
  onProfileChanged,
  onExpired,
  onPassword,
}: {
  section: (typeof settingsSections)[number]
  account: Account
  token: string
  onProfileChanged: (account: Account) => void
  onExpired: (token: string) => void
  onPassword: () => void
}) {
  return (
    <section className="grid gap-6">
      <header className="border-b pb-4">
        <h1 className="text-2xl font-semibold tracking-tight">个人设置</h1>
        <p className="mt-1 text-sm text-muted-foreground">管理自己的资料、账户安全和界面偏好。</p>
      </header>
      <div className="grid min-w-0 items-start gap-5 md:grid-cols-[12rem_minmax(0,1fr)]">
        <nav aria-label="个人设置" className="flex flex-wrap gap-1 md:grid">
          {settingsSections.map(({ id, href, label, icon: Icon }) => (
            <PageLink
              key={id}
              href={href}
              aria-current={id === section.id ? "page" : undefined}
              className={cn(
                "flex items-center gap-2 rounded-md px-3 py-2 text-sm text-muted-foreground outline-none hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring",
                id === section.id && "bg-muted font-medium text-foreground",
              )}
            >
              <Icon className="size-4" aria-hidden="true" /> {label}
            </PageLink>
          ))}
        </nav>
        <div className="grid min-w-0 gap-5 rounded-xl border bg-card p-4 sm:p-6">
          <header className="border-b pb-4">
            <h2 className="text-lg font-semibold">{section.label}</h2>
            {section.id === "profile" && (
              <p className="mt-1 text-sm text-muted-foreground">更新你的显示名称、简介和个人链接。</p>
            )}
          </header>
          {section.id === "profile" && (
            <ProfileForm key={account.id} {...{ account, token, onProfileChanged, onExpired }} />
          )}
          {section.id === "security" && (
            <div className="grid justify-items-start gap-3">
              <div>
                <h3 className="text-sm font-medium">登录密码</h3>
                <p className="mt-1 text-sm text-muted-foreground">修改后，当前会话和其他设备的会话都需要重新登录。</p>
              </div>
              <Button variant="outline" onClick={onPassword}>修改密码</Button>
            </div>
          )}
          {(section.id === "appearance" || section.id === "display") && (
            <WorkspaceSettings key={`${account.id}:${section.id}`} accountID={account.id} mode={section.id} />
          )}
        </div>
      </div>
    </section>
  )
}

function ProfileForm({
  account,
  token,
  onProfileChanged,
  onExpired,
}: {
  account: Account
  token: string
  onProfileChanged: (account: Account) => void
  onExpired: (token: string) => void
}) {
  const [name, setName] = useState(account.display_name)
  const [bio, setBio] = useState(account.bio ?? "")
  const [links, setLinks] = useState(() => (account.profile_links ?? []).map((value, id) => ({ id, value })))
  const nextLinkID = useRef(links.length)
  const [feedback, setFeedback] = useState<{ error: boolean; text: string }>()
  const [saving, setSaving] = useState(false)
  const nextName = name.trim()
  const nextBio = bio.trim()
  const nextLinks = links.map(({ value }) => value.trim()).filter(Boolean)
  const bioChanged = nextBio !== (account.bio ?? "")
  const linksChanged = JSON.stringify(nextLinks) !== JSON.stringify(account.profile_links ?? [])
  const canSave = !!nextName && !saving && (
    nextName !== account.display_name || bioChanged || linksChanged
  )

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!canSave) return
    setSaving(true)
    setFeedback(undefined)
    try {
      const profile = await api.updateProfile(token, {
        display_name: nextName,
        ...(bioChanged && { bio: nextBio }),
        ...(linksChanged && { profile_links: nextLinks }),
      })
      onProfileChanged(profile)
      setName(profile.display_name)
      setBio(profile.bio ?? "")
      setLinks((profile.profile_links ?? []).map((value, id) => ({ id, value })))
      nextLinkID.current = profile.profile_links?.length ?? 0
      setFeedback({ error: false, text: "个人资料已保存。" })
    } catch (error) {
      if (error instanceof ApiError && error.status === 401) onExpired(token)
      else setFeedback({
        error: true,
        text: error instanceof ApiError ? error.message : "无法确认保存结果，请刷新后查看。",
      })
    } finally {
      setSaving(false)
    }
  }

  return (
    <form onSubmit={save} onChange={() => setFeedback(undefined)} className="grid max-w-lg justify-items-start gap-5">
      <label className="grid w-full gap-2 text-sm font-medium">
        登录账号
        <Input value={account.username} disabled />
      </label>
      <label className="grid w-full gap-2 text-sm font-medium">
        显示名称
        <Input value={name} onChange={(event) => setName(event.target.value)} maxLength={100} required disabled={saving} />
      </label>
      <label className="grid w-full gap-2 text-sm font-medium">
        个人简介
        <Textarea value={bio} onChange={(event) => setBio(event.target.value)} maxLength={500} disabled={saving} rows={3} />
      </label>
      <fieldset disabled={saving} className="grid w-full gap-2">
        <legend className="mb-1 text-sm font-medium">个人链接</legend>
        <p className="text-xs text-muted-foreground">可添加最多 5 条 HTTP 或 HTTPS 链接。</p>
        {links.map(({ id, value }, index) => (
          <div key={id} className="flex gap-2">
            <Input type="url" aria-label={`个人链接 ${index + 1}`} value={value} maxLength={512} placeholder="https://example.com" onChange={(event) => {
              const nextValue = event.target.value
              setLinks((current) => current.map((link) => link.id === id ? { id, value: nextValue } : link))
            }} />
            <Button type="button" size="icon" variant="ghost" aria-label={`移除个人链接 ${index + 1}`} onClick={() => {
              setLinks((current) => current.filter((link) => link.id !== id))
              setFeedback(undefined)
            }}><X /></Button>
          </div>
        ))}
        <Button type="button" variant="outline" className="justify-self-start" disabled={links.length >= 5} onClick={() => {
          const id = nextLinkID.current++
          setLinks((current) => [...current, { id, value: "" }])
        }}><Plus /> 添加链接</Button>
      </fieldset>
      {feedback && (
        <p role={feedback.error ? "alert" : "status"} className={cn("text-sm", feedback.error && "text-destructive")}>
          {feedback.text}
        </p>
      )}
      <Button type="submit" disabled={!canSave}>{saving ? "正在保存…" : "保存资料"}</Button>
    </form>
  )
}
