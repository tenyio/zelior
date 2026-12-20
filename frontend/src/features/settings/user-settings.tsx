import { LinkIcon } from "@/components/shared/link-icon"
import { ProfileLinks } from "./profile-links"
import { usePersonalOptions, AvatarUpload } from "./personal-files"
import { HeaderButton } from "@/components/shared/page-header"
import { RecordDialog, RecordForm } from "@/components/shared/record-dialog"
import {
  DropdownMenu,
  DropdownMenuChevron,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { NameAvatar } from "@/components/shared/name-avatar"
import {
  useEffect,
  useMemo,
  useState,
  type FormEvent,
  type ReactNode,
} from "react"
import {
  Camera,
  BadgeCheck,
  KeyRound,
  ShieldCheck,
  UserRoundPen,
} from "lucide-react"
import { BirthdayPicker } from "./birthday-picker"

import { ContactField, ContactDialog, type Contact } from "./profile-contact"
import { PageLink } from "@/components/shared/page-link"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Textarea } from "@/components/ui/textarea"
import { api, ApiError, type Account, type DictionaryOption } from "@/lib/api"
import { cn } from "@/lib/utils"

import { NotificationPreferences, LoginDevices } from "./personal-options"
import { settingsSections } from "./settings-navigation"

export function UserSettings({
  section,
  isSuperAdmin,
  account,
  token,
  onProfileChanged,
  onExpired,
  onPassword,
}: {
  isSuperAdmin: boolean
  section: (typeof settingsSections)[number]
  account: Account
  token: string
  onProfileChanged: (account: Account) => void
  onExpired: (token: string) => void
  onPassword: () => void
}) {
  const { options: personal, failure } = usePersonalOptions(token, onExpired)
  const [editingAvatar, setEditingAvatar] = useState(false)
  const [editing, setEditing] = useState<"profile" | "bind">()
  const [notice, setNotice] = useState("")
  const options = useProfileOptions(
    token,
    onExpired,
    editing === "profile" || (section.id === "profile" && !!account.location)
  )
  const editor = {
    account,
    token,
    onExpired,
    onClose: () => setEditing(undefined),
    onProfileChanged: (profile: Account) => {
      onProfileChanged(profile)
      setNotice("个人资料已保存。")
      setEditing(undefined)
    },
  }
  const displayName = account.display_name || account.username
  return (
    <section
      data-profile-page=""
      className="@container/profile flex min-h-0 min-w-0 flex-1 flex-col"
    >
      <header className="flex shrink-0 items-center gap-3 bg-card p-4 text-card-foreground @lg/profile:gap-5">
        <div className="relative shrink-0 rounded-full shadow-md ring-4 ring-card @lg/profile:[&>span]:size-20">
          <NameAvatar large name={displayName} src={account.avatar} />
          {personal?.can_avatar && (
            <button
              type="button"
              aria-label="更换头像"
              title="更换头像"
              onClick={() => setEditingAvatar(true)}
              className="absolute inset-0 cursor-pointer rounded-full transition-colors outline-none hover:bg-foreground/10 focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
            >
              <span className="absolute right-0 bottom-0 grid size-6 place-items-center rounded-full border bg-card text-foreground shadow-sm">
                <Camera className="size-3.5" aria-hidden="true" />
              </span>
            </button>
          )}
        </div>
        <div className="min-w-0 flex-1">
          <h1 className="truncate text-lg font-semibold">{displayName}</h1>
          <p className="truncate text-sm text-muted-foreground">
            @{account.username}
          </p>
        </div>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <HeaderButton>
              编辑
              <DropdownMenuChevron />
            </HeaderButton>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem onSelect={() => setEditing("profile")}>
              <UserRoundPen aria-hidden="true" />
              修改资料
            </DropdownMenuItem>
            <DropdownMenuItem
              onSelect={() =>
                account.email && account.email_verified
                  ? onPassword()
                  : setEditing("bind")
              }
            >
              <KeyRound aria-hidden="true" />
              修改密码
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </header>
      <nav
        aria-label="个人设置"
        className="mx-3 mt-3 mb-2 grid shrink-0 grid-cols-2 gap-1 rounded-md bg-muted p-1 @min-[22rem]/profile:grid-cols-4 @lg/profile:mx-4 @lg/profile:mt-4 @lg/profile:flex"
      >
        {settingsSections.map(({ id, href, label }) => (
          <PageLink
            key={id}
            href={href}
            aria-current={id === section.id ? "page" : undefined}
            className={cn(
              "rounded-sm py-1 text-center text-sm text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring @lg/profile:px-2.5",
              id === section.id &&
                "bg-card font-medium text-card-foreground shadow-xs"
            )}
          >
            {label}
          </PageLink>
        ))}
      </nav>
      <div
        key={section.id}
        data-profile-content=""
        className="min-h-0 [scrollbar-width:thin] overflow-y-auto overscroll-contain px-3 pb-4 @lg/profile:px-4"
      >
        <h2 className="sr-only">{section.label}</h2>
        {notice && (
          <p role="status" className="mb-2 text-sm text-muted-foreground">
            {notice}
          </p>
        )}
        <div className="rounded-md border bg-card text-card-foreground">
          {section.id === "notifications" && (
            <NotificationPreferences
              token={token}
              onExpired={onExpired}
              verified={!!account.email_verified}
            />
          )}
          {section.id === "devices" && (
            <LoginDevices token={token} onExpired={onExpired} />
          )}
          {section.id === "profile" && (
            <dl className="divide-y">
              <Detail label="显示名称">{account.display_name}</Detail>
              <Detail label="登录账号">{account.username}</Detail>
              <Detail label="电子邮箱">
                {account.email && (
                  <span>
                    {account.email}
                    {account.email_verified && (
                      <span
                        className="ml-2 inline-block align-middle text-emerald-600 dark:text-emerald-400"
                        title="邮箱已验证"
                      >
                        <BadgeCheck className="size-4" aria-hidden="true" />
                        <span className="sr-only">邮箱已验证</span>
                      </span>
                    )}
                  </span>
                )}
              </Detail>
              <Detail label="生日">{account.birthday}</Detail>
              <Detail label="手机号">
                {account.phone_number && (
                  <span className="inline-flex flex-wrap items-center gap-2">
                    {account.phone_number}
                    {account.phone_verified ? (
                      <span className="inline-flex items-center gap-1 text-xs text-muted-foreground">
                        <BadgeCheck className="size-3.5" />
                        已验证
                      </span>
                    ) : (
                      personal?.sms && (
                        <span className="text-xs text-muted-foreground">
                          未验证
                        </span>
                      )
                    )}
                  </span>
                )}
              </Detail>
              {isSuperAdmin && (
                <Detail label="角色">
                  <span className="inline-flex items-center gap-1 rounded-md border px-2 py-0.5 text-xs">
                    <ShieldCheck className="size-3.5" aria-hidden="true" />
                    超级管理员
                  </span>
                </Detail>
              )}
              <Detail label="所在地">
                {locationLabel(account.location, options.locationTree.labels)}
              </Detail>
              <Detail label="个人简介">{account.bio}</Detail>
              <Detail label="个人链接">
                {!!account.profile_links?.length && (
                  <ul className="grid gap-1">
                    {account.profile_links.map((link, index) => (
                      <li key={index}>
                        <a
                          className="inline-flex min-w-0 items-center gap-2 text-primary hover:underline"
                          href={link}
                          target="_blank"
                          rel="noopener noreferrer"
                        >
                          <LinkIcon
                            icon={account.profile_link_icons?.[index]}
                            faviconFor={link}
                          />
                          <span className="break-all">{link}</span>
                        </a>
                      </li>
                    ))}
                  </ul>
                )}
              </Detail>
            </dl>
          )}
        </div>
      </div>
      {editing === "bind" && (
        <RecordDialog
          title="请先验证邮箱"
          description="修改密码需要邮箱验证码。请先在个人资料中绑定并验证你的邮箱。"
          onClose={() => setEditing(undefined)}
        >
          <div className="flex justify-end gap-2">
            <Button variant="outline" onClick={() => setEditing(undefined)}>
              取消
            </Button>
            <Button onClick={() => setEditing("profile")}>去配置邮箱</Button>
          </div>
        </RecordDialog>
      )}
      {editing === "profile" && (
        <ProfileForm
          canUpload={!!personal?.can_upload}
          sms={personal?.sms}
          onContactChanged={onProfileChanged}
          {...editor}
          {...options}
        />
      )}
      {failure && (
        <p role="alert" className="mx-4 mb-2 text-sm text-destructive">
          {failure}
        </p>
      )}
      {editingAvatar && personal?.can_avatar && (
        <AvatarUpload
          name={displayName}
          avatar={account.avatar}
          token={token}
          close={() => setEditingAvatar(false)}
          onExpired={onExpired}
          onAvatar={(avatar) => {
            onProfileChanged({ ...account, avatar })
            setEditingAvatar(false)
            setNotice("头像已更新。")
          }}
        />
      )}
    </section>
  )
}

function Detail({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="grid grid-cols-[5rem_minmax(0,1fr)] items-start gap-2 px-3 py-3.5 text-sm @lg/profile:grid-cols-[minmax(8rem,16%)_minmax(0,1fr)] @lg/profile:gap-3 @lg/profile:px-4 @lg/profile:py-5">
      <dt>{label}</dt>
      <dd className="min-w-0 wrap-anywhere whitespace-pre-wrap">
        {children || <span className="text-muted-foreground">未设置</span>}
      </dd>
    </div>
  )
}

function locationLabel(
  location: string | undefined,
  labels: Map<string, string>
) {
  if (!location) return
  const parts = location.split("/")
  return parts
    .map((_, i) => labels.get(parts.slice(0, i + 1).join("/")) ?? parts[i])
    .join(" / ")
}

type ProfileEditorProps = {
  onClose: () => void
  account: Account
  token: string
  onProfileChanged: (account: Account) => void
  onExpired: (token: string) => void
}

const profileSelectClass =
  "h-8 w-full min-w-0 rounded-lg border border-input bg-background px-2.5 text-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50"
const overseasLocationCode = "99"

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
    if (
      parts.length !== 3 ||
      province.length !== 2 ||
      /[^0-9]/.test(province) ||
      province === overseasLocationCode ||
      !cityCode ||
      !countyCode
    )
      continue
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
    const parent = option.value.slice(
      0,
      Math.max(0, option.value.lastIndexOf("/"))
    )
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
    {
      label: "区县或县级市",
      parent: cityPath,
      selected: county ? value : "",
      fallback: county,
    },
  ]
  return (
    <fieldset className="grid w-full min-w-0 gap-2">
      <legend className="mb-2 text-sm font-medium">所在地</legend>
      <div className="grid gap-2 @lg/profile:grid-cols-3">
        {(province === overseasLocationCode ? levels.slice(0, 1) : levels).map(
          ({ label, parent, selected, fallback }, index) => {
            const choices =
              index === 0 || parent ? (tree.children.get(parent) ?? []) : []
            const hasSelected = choices.some(({ value }) => value === selected)
            return (
              <label
                key={label}
                className="grid min-w-0 gap-1 text-xs text-muted-foreground"
              >
                {label}
                <select
                  className={profileSelectClass}
                  value={selected}
                  onChange={(event) => onChange(event.target.value || parent)}
                  disabled={saving || (!selected && !choices.length)}
                >
                  <option value="">
                    {loading && index === 0 ? "加载所在地…" : `请选择${label}`}
                  </option>
                  {selected && !hasSelected && (
                    <option value={selected} disabled>
                      {tree.labels.get(selected) ?? fallback}（已保存）
                    </option>
                  )}
                  {choices.map(({ value, label }) => (
                    <option key={value} value={value}>
                      {label}
                    </option>
                  ))}
                </select>
              </label>
            )
          }
        )}
      </div>
      {value && !tree.leaves.has(value) && !loading && (
        <p className="text-xs text-muted-foreground">
          修改所在地时，请选择到区县或县级市。
        </p>
      )}
    </fieldset>
  )
}

function useProfileOptions(
  token: string,
  onExpired: ProfileEditorProps["onExpired"],
  active: boolean
) {
  const [options, setOptions] = useState<{
    domains?: DictionaryOption[]
    locations?: DictionaryOption[]
    error?: boolean
  }>()
  const [optionsRevision, setOptionsRevision] = useState(0)

  useEffect(() => {
    if (!active) return
    const controller = new AbortController()
    Promise.allSettled([
      api.dictionaryOptions(token, "sys_email_domain", controller.signal),
      api.dictionaryOptions(token, "sys_user_location", controller.signal),
    ]).then(([domains, locations]) => {
      if (controller.signal.aborted) return
      if (
        [domains, locations].some(
          (result) =>
            result.status === "rejected" &&
            result.reason instanceof ApiError &&
            result.reason.status === 401
        )
      ) {
        onExpired(token)
        return
      }
      setOptions({
        domains: domains.status === "fulfilled" ? domains.value : undefined,
        locations:
          locations.status === "fulfilled" ? locations.value : undefined,
        error: domains.status === "rejected" || locations.status === "rejected",
      })
    })
    return () => controller.abort()
  }, [active, token, onExpired, optionsRevision])

  const locationTree = useMemo(
    () => buildLocationTree(options?.locations ?? []),
    [options?.locations]
  )
  return {
    options,
    locationTree,
    retry: () => {
      setOptions(undefined)
      setOptionsRevision((value) => value + 1)
    },
  }
}

function ProfileForm({
  canUpload,
  sms,
  onContactChanged,
  account,
  token,
  onProfileChanged,
  onExpired,
  onClose,
  options,
  locationTree,
  retry,
}: ProfileEditorProps & {
  canUpload: boolean
  sms?: boolean
  onContactChanged: (profile: Account) => void
} & ReturnType<typeof useProfileOptions>) {
  const [name, setName] = useState(account.display_name)
  const [contact, setContact] = useState<Contact>()
  const [location, setLocation] = useState(account.location ?? "")
  const [bio, setBio] = useState(account.bio ?? "")
  const [links, setLinks] = useState(() =>
    (account.profile_links ?? []).map((value, id) => ({
      id,
      value,
      icon: account.profile_link_icons?.[id] ?? "",
    }))
  )
  const [feedback, setFeedback] = useState<string>()
  const [saving, setSaving] = useState(false)
  const [birthday, setBirthday] = useState(account.birthday ?? "")
  const birthdayChanged = birthday !== (account.birthday ?? "")
  const nextName = name.trim()
  const locationChanged = location !== (account.location ?? "")
  const nextBio = bio.trim()
  const filledLinks = links.filter((link) => link.value.trim())
  const nextLinks = filledLinks.map(({ value }) => value.trim())
  const nextIcons = filledLinks.map((link) => link.icon)
  const bioChanged = nextBio !== (account.bio ?? "")
  const linksChanged =
    JSON.stringify(nextLinks) !== JSON.stringify(account.profile_links ?? []) ||
    nextIcons.some(
      (icon, index) => icon !== (account.profile_link_icons?.[index] ?? "")
    )
  const nameChanged = nextName !== account.display_name
  const dirty =
    birthdayChanged ||
    nameChanged ||
    locationChanged ||
    bioChanged ||
    linksChanged
  const canSave =
    dirty &&
    !!nextName &&
    !saving &&
    !!account.email &&
    (!locationChanged || !location || locationTree.leaves.has(location))

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!canSave) return
    setSaving(true)
    setFeedback(undefined)
    try {
      const profile = await api.updateProfile(token, {
        ...(birthdayChanged && { birthday }),
        ...(nameChanged && { display_name: nextName }),
        ...(locationChanged && { location }),
        ...(bioChanged && { bio: nextBio }),
        ...(linksChanged && {
          profile_links: nextLinks,
          profile_link_icons: nextIcons,
        }),
      })
      onProfileChanged(profile)
    } catch (error) {
      if (error instanceof ApiError && error.status === 401) onExpired(token)
      else
        setFeedback(
          error instanceof ApiError
            ? error.message
            : "无法确认保存结果，请刷新后查看。"
        )
    } finally {
      setSaving(false)
    }
  }

  return (
    <RecordDialog
      title="编辑资料"
      busy={saving}
      onClose={onClose}
      className="@container/profile sm:max-w-2xl"
    >
      <RecordForm
        busy={saving}
        error={feedback}
        dirty={dirty}
        submitLabel="保存资料"
        submitDisabled={!canSave}
        onCancel={onClose}
        onSubmit={save}
      >
        <div
          className="grid min-w-0 gap-4"
          onChange={() => setFeedback(undefined)}
        >
          <label className="grid w-full gap-2 text-sm font-medium">
            登录账号
            <Input value={account.username} disabled />
          </label>
          <label className="grid w-full gap-2 text-sm font-medium">
            <span>
              显示名称{" "}
              <span className="text-destructive" aria-hidden="true">
                *
              </span>
            </span>
            <Input
              value={name}
              onChange={(event) => setName(event.target.value)}
              maxLength={100}
              required
              disabled={saving}
            />
          </label>
          <ContactField
            label="电子邮箱"
            value={account.email}
            required
            onEdit={() => setContact("email")}
          />
          <ContactField
            label="手机号"
            value={account.phone_number}
            onEdit={() => setContact("phone")}
          />
          <BirthdayPicker
            value={birthday}
            disabled={saving}
            onChange={(value) => {
              setBirthday(value)
              setFeedback(undefined)
            }}
          />
          <LocationField
            value={location}
            onChange={setLocation}
            tree={locationTree}
            loading={!options}
            saving={saving}
          />
          {options?.error && (
            <div className="flex items-center gap-2">
              <p role="status" className="text-sm text-muted-foreground">
                部分资料选项加载失败。
              </p>
              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={saving}
                onClick={retry}
              >
                重试
              </Button>
            </div>
          )}
          <label className="grid w-full gap-2 text-sm font-medium">
            个人简介
            <Textarea
              value={bio}
              onChange={(event) => setBio(event.target.value)}
              maxLength={500}
              disabled={saving}
              rows={3}
            />
          </label>
          <ProfileLinks
            links={links}
            setLinks={(next) => {
              setFeedback(undefined)
              setLinks(next)
            }}
            token={token}
            onExpired={onExpired}
            canUpload={canUpload}
          />
        </div>
      </RecordForm>
      {contact && (
        <ContactDialog
          kind={contact}
          account={account}
          token={token}
          sms={sms}
          domains={options?.domains}
          onExpired={onExpired}
          onClose={() => setContact(undefined)}
          onSaved={(updated) => {
            onContactChanged(updated)
            setFeedback(undefined)
            setContact(undefined)
          }}
        />
      )}
    </RecordDialog>
  )
}
