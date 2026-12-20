import {
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type CSSProperties,
} from "react"
import {
  ArrowRight,
  Bell,
  ChevronDown,
  ChevronsUp,
  Ellipsis,
  Menu,
  Rocket,
  UserRound,
} from "lucide-react"
import { LinkIcon } from "@/components/shared/link-icon"
import { NameAvatar } from "@/components/shared/name-avatar"
import { PageLink } from "@/components/shared/page-link"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { MenuIcon } from "@/features/content/menu-icons"
import { levels, type Entry } from "@/features/content/menu-tree"
import type { Account } from "@/lib/api"
import {
  defaultHomeTheme,
  readHomeTheme,
  footerURL,
  type HomeTheme,
} from "@/lib/home-theme"
import { request } from "@/lib/http"
import { GuestAvatar } from "./identity-art"
import { avatarHue, homeColors } from "./home-colors"
import "./home.css"

function menuLink(item: Entry) {
  return {
    href: item.url,
    target: item.new_window ? "_blank" : undefined,
    rel: item.new_window ? "noopener noreferrer" : undefined,
    title: item.name,
    "aria-current": item.url === "/" ? ("page" as const) : undefined,
  }
}

function usePublicSite() {
  const [theme, setTheme] = useState(defaultHomeTheme)
  const [items, setItems] = useState<Entry[]>([])
  const [failed, setFailed] = useState(false)
  const [attempt, setAttempt] = useState(0)
  useEffect(() => {
    const refresh = () => setAttempt((n) => n + 1)
    window.addEventListener("focus", refresh)
    return () => window.removeEventListener("focus", refresh)
  }, [])
  useEffect(() => {
    const controller = new AbortController()
    const { signal } = controller
    void request<{ data: Entry[]; home_theme?: HomeTheme }>(
      "/public/navigation",
      { signal }
    )
      .then(({ data, home_theme }) => {
        if (!signal.aborted) {
          setItems(data)
          setTheme(readHomeTheme(home_theme) ?? defaultHomeTheme)
          setFailed(false)
        }
      })
      .catch(() => {
        if (!signal.aborted) setFailed(true)
      })
    return () => controller.abort()
  }, [attempt])
  return { theme, items, failed, retry: () => setAttempt((n) => n + 1) }
}
function SiteNavigation({
  items,
  failed,
  retry,
}: ReturnType<typeof usePublicSite>) {
  if (failed)
    return (
      <Button variant="ghost" size="sm" onClick={retry}>
        重新加载导航
      </Button>
    )
  if (!items.length) return null
  const groups: Entry[][] = []
  for (const item of items) {
    if (!item.parent) groups.push([item])
    else groups.at(-1)?.push(item)
  }
  const depths = levels(items)
  function dropdown(rows: Entry[], label?: string) {
    return (
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button
            variant="ghost"
            size="sm"
            aria-label={label || "站点菜单"}
            className="max-w-36 gap-1.5 text-slate-600 hover:bg-white/60 hover:text-slate-950"
          >
            {label ? (
              <>
                {label !== "更多" && <MenuIcon name={rows[0].icon} />}
                <span className="truncate">{label}</span>
                <ChevronDown className="size-3.5" />
              </>
            ) : (
              <Menu />
            )}
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="max-w-[min(20rem,90vw)]">
          {rows.map((item) => (
            <DropdownMenuItem key={item.id} asChild>
              <a {...menuLink(item)}>
                <span
                  style={{
                    paddingInlineStart: (depths.get(item.id) ?? 1) * 12 - 12,
                  }}
                  className="flex min-w-0 items-center gap-2"
                >
                  <MenuIcon name={item.icon} />
                  <span className="truncate">{item.name}</span>
                </span>
              </a>
            </DropdownMenuItem>
          ))}
        </DropdownMenuContent>
      </DropdownMenu>
    )
  }
  return (
    <nav aria-label="站点导航" className="shrink-0">
      <div className="@min-[1024px]/landing:hidden">{dropdown(items)}</div>
      <div className="hidden items-center gap-1 @min-[1024px]/landing:flex">
        {groups.slice(0, 3).map((group) => {
          const [item] = group
          return group.length > 1 ? (
            <div key={item.id}>{dropdown(group, item.name)}</div>
          ) : (
            <a
              key={item.id}
              {...menuLink(item)}
              className="flex max-w-36 items-center gap-1.5 rounded-md px-3 py-2 text-sm font-medium text-slate-600 transition-colors hover:bg-white/60 hover:text-slate-950 aria-[current=page]:text-slate-950"
            >
              <MenuIcon name={item.icon} />
              <span className="truncate">{item.name}</span>
            </a>
          )
        })}
        {groups.length > 3 && dropdown(groups.slice(3).flat(), "更多")}
      </div>
    </nav>
  )
}

function HomeFooter({ theme }: { theme: HomeTheme }) {
  const { footer, designer } = theme
  const space = useRef<HTMLDivElement>(null)
  const measure = useRef<HTMLDivElement>(null)
  const [limit, setLimit] = useState(0)
  useLayoutEffect(() => {
    const area = space.current,
      items = measure.current
    if (!area || !items) return
    function fit() {
      let used = 0,
        count = 0
      const available = area!.clientWidth
      for (const node of items!.children) {
        used += node.clientWidth + (count ? 14 : 0)
        if (used + (count < footer.length - 1 ? 78 : 0) > available) break
        count++
      }
      setLimit(count)
    }
    const observer = new ResizeObserver(fit)
    observer.observe(area)
    observer.observe(items)
    fit()
    return () => observer.disconnect()
  }, [footer])
  function label(i: number, measuring = false) {
    const { text, icon, url } = footer[i]
    return (
      <span key={i} className="inline-flex shrink-0 items-center gap-1.5">
        {(icon || url) && (
          <span className="inline-flex size-4 shrink-0">
            {!measuring && <LinkIcon icon={icon} faviconFor={url} />}
          </span>
        )}
        <span className="max-w-48 truncate">{text}</span>
      </span>
    )
  }
  function item(i: number) {
    const { url, text } = footer[i]
    return url && footerURL(url) ? (
      <a
        key={i}
        href={url}
        title={text}
        className="inline-flex items-center hover:underline"
        target="_blank"
        rel="noopener noreferrer"
      >
        {label(i)}
      </a>
    ) : (
      label(i)
    )
  }
  return (
    <footer className="absolute inset-x-0 bottom-[max(2cqh,env(safe-area-inset-bottom))] flex items-center gap-2 px-4 text-xs text-slate-600 @min-[640px]/landing:px-10">
      <span className="max-w-[calc(100%-4.5rem)] truncate">
        © {designer.trim() || "tenyon"}版权所有 · 架构于Zeilor
      </span>
      <div
        ref={space}
        className="relative flex min-w-0 flex-1 items-center justify-end gap-3.5"
      >
        <div
          className="pointer-events-none invisible absolute inset-0 overflow-hidden"
          aria-hidden="true"
        >
          <div ref={measure} className="flex w-max gap-3.5">
            {footer.map((_, i) => label(i, true))}
          </div>
        </div>
        {footer.slice(0, limit).map((_, i) => item(i))}
        {limit < footer.length && (
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button
                size="sm"
                variant="ghost"
                aria-label="更多底部信息"
                className="gap-1 px-1.5 text-xs text-slate-600 hover:bg-white/60"
              >
                更多
                <ChevronsUp className="size-3.5" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent
              align="end"
              side="top"
              className="max-w-[90vw]"
            >
              {footer.slice(limit).map((entry, i) =>
                entry.url && footerURL(entry.url) ? (
                  <DropdownMenuItem key={i} asChild>
                    {item(limit + i)}
                  </DropdownMenuItem>
                ) : (
                  <div key={i} className="px-2 py-1.5 text-sm">
                    {item(limit + i)}
                  </div>
                )
              )}
            </DropdownMenuContent>
          </DropdownMenu>
        )}
      </div>
    </footer>
  )
}

function PersonalLinks({ urls, icons }: { urls: string[]; icons?: string[] }) {
  const ref = useRef<HTMLElement>(null)
  const [slots, setSlots] = useState(5)
  useLayoutEffect(() => {
    const row = ref.current!
    const observer = new ResizeObserver(([entry]) =>
      setSlots(Math.max(1, Math.floor((entry.contentRect.width + 8) / 44)))
    )
    observer.observe(row)
    return () => observer.disconnect()
  }, [])
  const visible = urls.length > slots ? slots - 1 : urls.length
  function item(index: number, overflow = false) {
    const href = urls[index]
    const label = href.replace(/^https?:\/\/(?:www\.)?/i, "").split(/[/?#]/)[0]
    return (
      <a
        key={index}
        href={href}
        target="_blank"
        rel="noopener noreferrer"
        title={href}
        aria-label={"个人链接 " + (index + 1) + " " + href}
      >
        <LinkIcon icon={icons?.[index]} faviconFor={href} />
        {overflow ? (
          <span className="truncate">{href}</span>
        ) : (
          urls.length <= 3 && <span className="truncate">{label}</span>
        )}
      </a>
    )
  }
  return (
    <nav aria-label="个人链接" className="developer-links" ref={ref}>
      {urls.slice(0, visible).map((_, index) => item(index))}
      {visible < urls.length && (
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <button type="button" aria-label="更多个人链接">
              <Ellipsis className="size-4" />
            </button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" className="max-w-[min(20rem,90vw)]">
            {urls.slice(visible).map((_, index) => (
              <DropdownMenuItem key={index} asChild>
                {item(visible + index, true)}
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
      )}
    </nav>
  )
}

export default function HomePage({
  account,
  canEnter = false,
  preview,
}: {
  account?: Account
  canEnter?: boolean
  preview?: HomeTheme
}) {
  const site = usePublicSite()
  const theme = preview ?? site.theme
  const [sample, setSample] = useState<{ src: string; hue?: number }>()
  const colors = homeColors(
    theme,
    sample && sample.src === account?.avatar ? sample.hue : undefined
  )
  const extension = theme.extension
  const name = account?.display_name || account?.username || ""
  const destination = !account
    ? "/login"
    : canEnter
      ? "/workspace"
      : "/settings"
  const action = !account
    ? "前去登录"
    : canEnter
      ? "进入工作台"
      : "进入个人中心"
  return (
    <div
      className={preview ? "developer-home h-full" : "developer-home h-dvh"}
      style={colors as CSSProperties}
      data-palette={theme.palette}
      data-portrait={theme.portrait}
      data-motion={theme.motion}
    >
      {Object.values(extension).some(Boolean) && (
        <iframe
          key={JSON.stringify(extension)}
          src="/home-extension.html"
          sandbox="allow-scripts"
          title="首页扩展"
          tabIndex={-1}
          className="pointer-events-none absolute inset-x-0 top-[10%] h-[78%] w-full border-0"
          onLoad={(e) =>
            e.currentTarget.contentWindow?.postMessage(
              { type: "home-extension", content: extension },
              "*"
            )
          }
        />
      )}
      {theme.navigation && (
        <header className="absolute inset-x-0 top-0 z-20 flex justify-end px-5 py-4 @min-[640px]/landing:px-10 @min-[640px]/landing:py-6 @min-[1024px]/landing:justify-center">
          <SiteNavigation {...site} />
        </header>
      )}
      <main
        onLoadCapture={(event) => {
          const target = event.target
          if (
            target instanceof HTMLImageElement &&
            target.closest(".developer-portrait") &&
            account?.avatar
          )
            setSample({ src: account.avatar, hue: avatarHue(target) })
        }}
        id={preview ? undefined : "home"}
        className="relative flex w-full min-w-0 flex-col items-center px-5 text-center"
      >
        <div className={theme.shortcuts.length ? "home-system" : "relative"}>
          <PageLink
            href={destination}
            data-breathing={!!account && theme.avatar_breathing}
            title={action}
            aria-label={account ? name + "，" + action : "前去登录"}
            className="developer-portrait"
          >
            {account ? (
              <NameAvatar large name={name} src={account.avatar} />
            ) : (
              <GuestAvatar />
            )}
            {account && <span className="online-dot" aria-hidden="true" />}
          </PageLink>
          {theme.shortcuts.length > 0 && (
            <nav aria-label="快捷导航" className="home-planets">
              {theme.shortcuts.map(({ text, url, icon }, index) => (
                <a
                  key={index}
                  href={url && footerURL(url) ? url : undefined}
                  target="_blank"
                  rel="noopener noreferrer"
                  title={text}
                  aria-label={text}
                  style={
                    {
                      "--start": (100 * index) / theme.shortcuts.length + "%",
                      "--delay": (-68 * index) / theme.shortcuts.length + "s",
                    } as CSSProperties
                  }
                >
                  <span>
                    <LinkIcon icon={icon} faviconFor={url} />
                  </span>
                  <small>{text}</small>
                </a>
              ))}
            </nav>
          )}
        </div>
        <h1 className="mt-[clamp(.6rem,3cqh,1.8rem)] max-w-full truncate text-[clamp(1.625rem,min(6cqh,8cqw),3rem)] leading-tight font-bold tracking-tight">
          {account ? name : "暂未登录"}
        </h1>
        {theme.username && account && (
          <p className="mt-1 max-w-full truncate font-mono text-sm tracking-wider text-slate-600">
            @{account.username}
          </p>
        )}
        {theme.bio && account?.bio && (
          <p className="developer-bio mt-3 line-clamp-2 max-w-md text-sm leading-6 wrap-anywhere text-slate-700">
            {account.bio}
          </p>
        )}
        {theme.links && !!account?.profile_links?.length && (
          <PersonalLinks
            urls={account.profile_links}
            icons={account.profile_link_icons}
          />
        )}
        <nav className="developer-actions" aria-label="快捷入口">
          <PageLink className="developer-go" href={destination}>
            <Rocket aria-hidden="true" />
            {action}
            <ArrowRight aria-hidden="true" />
          </PageLink>
          {account && (
            <>
              {theme.profile && canEnter && (
                <PageLink
                  href="/settings"
                  title="个人中心"
                  aria-label="个人中心"
                >
                  <UserRound />
                </PageLink>
              )}
              {theme.messages && (
                <PageLink
                  href="/settings/messages"
                  title="消息"
                  aria-label="消息"
                >
                  <Bell />
                </PageLink>
              )}
            </>
          )}
        </nav>
      </main>
      <HomeFooter theme={theme} />
    </div>
  )
}
