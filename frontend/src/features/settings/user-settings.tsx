import { useEffect, useId, useMemo, useRef, useState, type FormEvent } from "react"
import { CalendarIcon, Plus, X } from "lucide-react"
import { format, parseISO } from "date-fns"
import { zhCN } from "react-day-picker/locale"

import { EmailCode } from "@/features/auth/email-code"
import { PageLink } from "@/components/shared/page-link"
import { Button } from "@/components/ui/button"
import { Calendar } from "@/components/ui/calendar"
import { Input } from "@/components/ui/input"
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover"
import { Textarea } from "@/components/ui/textarea"
import { api, ApiError, type Account, type DictionaryOption } from "@/lib/api"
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
              <p className="mt-1 text-sm text-muted-foreground">更新你的显示名称、邮箱、所在地、简介和个人链接。</p>
            )}
          </header>
          {section.id === "profile" && (
            <ProfileForm key={account.id} {...{ account, token, onProfileChanged, onExpired }} />
          )}
          {section.id === "security" && (
            <>
              <AccountDetailsForm key={account.id} {...{ account, token, onProfileChanged, onExpired }} />
              <div className="grid justify-items-start gap-3 border-t pt-5">
                <div>
                  <h3 className="text-sm font-medium">登录密码</h3>
                  <p className="mt-1 text-sm text-muted-foreground">修改后，当前会话和其他设备的会话都需要重新登录。</p>
                </div>
                <Button variant="outline" onClick={onPassword}>修改密码</Button>
              </div>
            </>
          )}
          {(section.id === "appearance" || section.id === "display") && (
            <WorkspaceSettings key={`${account.id}:${section.id}`} accountID={account.id} mode={section.id} />
          )}
        </div>
      </div>
    </section>
  )
}

type ProfileEditorProps = {
  account: Account
  token: string
  onProfileChanged: (account: Account) => void
  onExpired: (token: string) => void
}

const profileSelectClass = "h-8 w-full min-w-0 rounded-lg border border-input bg-background px-2.5 text-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50"
const overseasLocationCode = "99"

function splitEmail(address = "") {
  const separator = address.lastIndexOf("@")
  return separator < 0
    ? { local: address, domain: "" }
    : { local: address.slice(0, separator), domain: address.slice(separator + 1).toLowerCase() }
}

function buildLocationTree(options: DictionaryOption[]) {
  const labels = new Map(options.map(({ value, label }) => [value, label]))
  const visible = new Set<string>()
  const leaves = new Set<string>()
  for (const { value } of options) {
    if (value === overseasLocationCode) {
      visible.add(value)
      leaves.add(value)
      continue
    }
    const parts = value.split("/")
    const [province, cityCode, countyCode] = parts
    if (parts.length !== 3 || province.length !== 2 || /[^0-9]/.test(province) ||
      province === overseasLocationCode || !cityCode || !countyCode) continue
    const city = parts.slice(0, 2).join("/")
    if (!labels.has(province) || !labels.has(city)) continue
    visible.add(province)
    visible.add(city)
    visible.add(value)
    leaves.add(value)
  }
  const children = new Map<string, DictionaryOption[]>()
  for (const option of options) {
    if (!visible.has(option.value)) continue
    const parent = option.value.slice(0, Math.max(0, option.value.lastIndexOf("/")))
    const siblings = children.get(parent)
    if (siblings) siblings.push(option)
    else children.set(parent, [option])
  }
  return { children, leaves, labels }
}

function LocationField({
  value,
  onChange,
  tree,
  loading,
  saving,
}: {
  value: string
  onChange: (value: string) => void
  tree: ReturnType<typeof buildLocationTree>
  loading: boolean
  saving: boolean
}) {
  const [province, city, county] = value.split("/")
  const cityPath = city ? `${province}/${city}` : ""
  const levels = [
    { label: "省级地区", parent: "", selected: province, fallback: province },
    { label: "市级地区", parent: province, selected: cityPath, fallback: city },
    { label: "区县或县级市", parent: cityPath, selected: county ? value : "", fallback: county },
  ]
  return (
    <fieldset className="grid w-full gap-2">
      <legend className="mb-2 text-sm font-medium">所在地</legend>
      <div className="grid gap-2 sm:grid-cols-3">
        {(province === overseasLocationCode ? levels.slice(0, 1) : levels).map(({ label, parent, selected, fallback }, index) => {
          const choices = index === 0 || parent ? tree.children.get(parent) ?? [] : []
          const hasSelected = choices.some(({ value }) => value === selected)
          return (
            <label key={label} className="grid min-w-0 gap-1 text-xs text-muted-foreground">
              {label}
              <select
                className={profileSelectClass}
                value={selected}
                onChange={(event) => onChange(event.target.value || parent)}
                disabled={saving || (!selected && !choices.length)}
              >
                <option value="">{loading && index === 0 ? "加载所在地…" : `请选择${label}`}</option>
                {selected && !hasSelected && <option value={selected} disabled>{tree.labels.get(selected) ?? fallback}（已保存）</option>}
                {choices.map(({ value, label }) => <option key={value} value={value}>{label}</option>)}
              </select>
            </label>
          )
        })}
      </div>
      {value && !tree.leaves.has(value) && !loading && (
        <p className="text-xs text-muted-foreground">修改所在地时，请选择到区县或县级市。</p>
      )}
    </fieldset>
  )
}

function ProfileForm({ account, token, onProfileChanged, onExpired }: ProfileEditorProps) {
  const [name, setName] = useState(account.display_name)
  const [verifyExisting, setVerifyExisting] = useState(false)
  const [email, setEmail] = useState(() => splitEmail(account.email))
  const [location, setLocation] = useState(account.location ?? "")
  const [bio, setBio] = useState(account.bio ?? "")
  const [links, setLinks] = useState(() => (account.profile_links ?? []).map((value, id) => ({ id, value })))
  const nextLinkID = useRef(links.length)
  const [feedback, setFeedback] = useState<{ error: boolean; text: string }>()
  const [saving, setSaving] = useState(false)
  const [options, setOptions] = useState<{
    domains?: DictionaryOption[]
    locations?: DictionaryOption[]
    error?: boolean
  }>()
  const [optionsRevision, setOptionsRevision] = useState(0)

  useEffect(() => {
    const controller = new AbortController()
    Promise.allSettled([
      api.dictionaryOptions(token, "sys_email_domain", controller.signal),
      api.dictionaryOptions(token, "sys_user_location", controller.signal),
    ]).then(([domains, locations]) => {
      if (controller.signal.aborted) return
      if ([domains, locations].some((result) =>
        result.status === "rejected" && result.reason instanceof ApiError && result.reason.status === 401
      )) {
        onExpired(token)
        return
      }
      setOptions({
        domains: domains.status === "fulfilled" ? domains.value : undefined,
        locations: locations.status === "fulfilled" ? locations.value : undefined,
        error: domains.status === "rejected" || locations.status === "rejected",
      })
    })
    return () => controller.abort()
  }, [token, onExpired, optionsRevision])

  const nextName = name.trim()
  const emailLocal = email.local.trim()
  const savedEmail = splitEmail(account.email)
  const emailChanged = verifyExisting || emailLocal !== savedEmail.local || email.domain !== savedEmail.domain
  const nextEmail = emailLocal ? `${emailLocal}@${email.domain}` : ""
  const domains = [...new Map(options?.domains?.map((option) => [option.value.toLowerCase(), option.label])).entries()]
  const domainAvailable = domains.some(([value]) => value === email.domain)
  const validEmail = (!emailLocal && !email.domain) || (Boolean(emailLocal) && !emailLocal.includes("@") && domainAvailable)
  const locationChanged = location !== (account.location ?? "")
  const locationTree = useMemo(() => buildLocationTree(options?.locations ?? []), [options?.locations])
  const nextBio = bio.trim()
  const nextLinks = links.map(({ value }) => value.trim()).filter(Boolean)
  const bioChanged = nextBio !== (account.bio ?? "")
  const linksChanged = JSON.stringify(nextLinks) !== JSON.stringify(account.profile_links ?? [])
  const nameChanged = nextName !== account.display_name
  const canSave = !!nextName && !saving && (!emailChanged || validEmail) &&
    (!locationChanged || !location || locationTree.leaves.has(location)) && (
    nameChanged || emailChanged || locationChanged || bioChanged || linksChanged
  )

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!canSave) return
    setSaving(true)
    setFeedback(undefined)
    try {
      const fields = new FormData(event.currentTarget)
      const profile = await api.updateProfile(token, {
        ...(nameChanged && { display_name: nextName }),
        ...(emailChanged && {
          email: nextEmail,
          current_password: String(fields.get("current_password") ?? ""),
          email_code: String(fields.get("email_code") ?? ""),
        }),
        ...(locationChanged && { location }),
        ...(bioChanged && { bio: nextBio }),
        ...(linksChanged && { profile_links: nextLinks }),
      })
      onProfileChanged(profile)
      setName(profile.display_name)
      setVerifyExisting(false)
      setEmail(splitEmail(profile.email))
      setLocation(profile.location ?? "")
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
      <fieldset className="grid w-full gap-2">
        <legend className="mb-2 text-sm font-medium">邮箱</legend>
        <div className="grid gap-2 sm:grid-cols-[minmax(0,1fr)_minmax(8rem,11rem)]">
          <Input
            aria-label="邮箱前缀"
            placeholder="邮箱前缀"
            value={email.local}
            onChange={(event) => {
              const local = event.target.value
              setEmail((current) => ({ local, domain: local.trim() ? current.domain : "" }))
            }}
            maxLength={64}
            disabled={saving}
            autoComplete="off"
          />
          <select
            aria-label="邮箱后缀"
            className={profileSelectClass}
            value={email.domain}
            onChange={(event) => setEmail((current) => ({ ...current, domain: event.target.value }))}
            disabled={saving || !domains.length}
          >
            <option value="">{options ? "请选择邮箱后缀" : "加载后缀…"}</option>
            {email.domain && !domainAvailable && <option value={email.domain} disabled>@{email.domain}</option>}
            {domains.map(([value, label]) => <option key={value} value={value}>{label}</option>)}
          </select>
        </div>
        {!emailChanged && account.email && (account.email_verified
          ? <p className="text-xs text-muted-foreground">已验证，可用于登录和找回密码。</p>
          : <Button type="button" variant="outline" onClick={() => setVerifyExisting(true)}>验证当前邮箱</Button>)}
        {emailChanged && validEmail && (
          <>
            {nextEmail && <EmailCode key={nextEmail} email={nextEmail} purpose="bind" token={token} disabled={saving} />}
            <Input name="current_password" type="password" placeholder="输入当前密码确认邮箱变更" aria-label="当前密码" required autoComplete="current-password" maxLength={128} />
          </>
        )}
        {verifyExisting && <Button type="button" variant="ghost" onClick={() => setVerifyExisting(false)}>取消验证</Button>}
        {emailChanged && !validEmail && <p className="text-xs text-muted-foreground">填写邮箱前缀并选择已启用的后缀，或清空邮箱前缀。</p>}
      </fieldset>
      <LocationField value={location} onChange={setLocation} tree={locationTree} loading={!options} saving={saving} />
      {options?.error && (
        <div className="flex items-center gap-2">
          <p role="status" className="text-sm text-muted-foreground">部分资料选项加载失败。</p>
          <Button type="button" variant="outline" size="sm" onClick={() => {
            setOptions(undefined)
            setOptionsRevision((value) => value + 1)
          }}>重试</Button>
        </div>
      )}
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

function AccountDetailsForm({ account, token, onProfileChanged, onExpired }: ProfileEditorProps) {
  const [birthday, setBirthday] = useState(account.birthday ?? "")
  const [birthdayOpen, setBirthdayOpen] = useState(false)
  const birthdayID = useId()
  const [phone, setPhone] = useState(account.phone_number ?? "")
  const [saving, setSaving] = useState(false)
  const [feedback, setFeedback] = useState<{ error: boolean; text: string }>()
  const birthdayChanged = birthday !== (account.birthday ?? "")
  const nextPhone = phone.trim()
  const phoneChanged = nextPhone !== (account.phone_number ?? "")
  const canSave = !saving && (birthdayChanged || phoneChanged)
  const [today] = useState(() => parseISO(new Date(Date.now() + 8 * 60 * 60 * 1000).toISOString().slice(0, 10)))
  const selectedBirthday = birthday ? parseISO(birthday) : undefined

  function chooseBirthday(value?: Date) {
    setBirthday(value ? format(value, "yyyy-MM-dd") : "")
    setBirthdayOpen(false)
    setFeedback(undefined)
  }

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!canSave) return
    setSaving(true)
    setFeedback(undefined)
    try {
      const profile = await api.updateProfile(token, {
        ...(birthdayChanged && { birthday }),
        ...(phoneChanged && { phone_number: nextPhone }),
      })
      onProfileChanged(profile)
      setBirthday(profile.birthday ?? "")
      setPhone(profile.phone_number ?? "")
      setFeedback({ error: false, text: "账户资料已保存。" })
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
      <div className="grid w-full gap-2 text-sm font-medium">
        <label htmlFor={birthdayID}>生日</label>
        <Popover open={birthdayOpen} onOpenChange={setBirthdayOpen}>
          <PopoverTrigger asChild>
            <Button
              id={birthdayID}
              type="button"
              variant="outline"
              disabled={saving}
              className={cn("w-full max-w-60 justify-between font-normal", !birthday && "text-muted-foreground")}
            >
              {birthday || "请选择日期"}
              <CalendarIcon aria-hidden="true" className="text-muted-foreground" />
            </Button>
          </PopoverTrigger>
          <PopoverContent align="start" aria-label="选择生日" className="w-auto gap-0 p-0">
            <Calendar
              mode="single"
              required
              captionLayout="dropdown"
              locale={zhCN}
              selected={selectedBirthday}
              defaultMonth={selectedBirthday ?? today}
              today={today}
              startMonth={parseISO("0001-01-01")}
              endMonth={today}
              disabled={{ after: today }}
              onSelect={chooseBirthday}
              autoFocus
            />
            {birthday && (
              <div className="flex justify-end border-t p-1.5">
                <Button type="button" variant="ghost" size="sm" onClick={() => chooseBirthday()}>清除生日</Button>
              </div>
            )}
          </PopoverContent>
        </Popover>
      </div>
      <label className="grid w-full gap-2 text-sm font-medium">
        手机号
        <Input type="tel" autoComplete="tel" value={phone} onChange={(event) => setPhone(event.target.value)} maxLength={32} disabled={saving} />
        <span className="text-xs font-normal text-muted-foreground">可填写国际区号。手机号用于记录联系方式。</span>
      </label>
      {feedback && (
        <p role={feedback.error ? "alert" : "status"} className={cn("text-sm", feedback.error && "text-destructive")}>
          {feedback.text}
        </p>
      )}
      <Button type="submit" disabled={!canSave}>{saving ? "正在保存…" : "保存账户资料"}</Button>
    </form>
  )
}
