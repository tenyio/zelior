import { lazy, useEffect, useState } from "react"
import type { SiteInfo } from "@/lib/brand"
import type { Account } from "@/lib/api"
import type { Entry } from "@/features/content/menu-tree"
import {
  defaultHomeTheme,
  readHomeTheme,
  type HomeTheme,
} from "@/lib/home-theme"
import { request } from "@/lib/http"
import { navigateToPage } from "@/lib/page-location"
import { workspaceNavigation } from "@/routes/admin-routes"

const HomePage = lazy(() => import("./home-page"))

function usePublicSite() {
  const [theme, setTheme] = useState<HomeTheme>()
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
    void request<{ data: Entry[]; home_theme?: unknown }>(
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

export type PublicSite = ReturnType<typeof usePublicSite>

export default function HomeRoute({
  info,
  account,
  canEnter,
  preview,
}: {
  info?: SiteInfo
  account?: Account
  canEnter?: boolean
  preview?: HomeTheme
}) {
  const site = usePublicSite()
  // A draft can be previewed even when the public homepage is disabled.
  const theme = preview ?? site.theme
  const redirect = !preview && (theme ? !theme.enabled : site.failed)
  useEffect(() => {
    if (redirect) navigateToPage(workspaceNavigation.href, true)
  }, [redirect])

  if (redirect || !theme) return null
  return (
    <HomePage
      info={info}
      account={account}
      canEnter={canEnter}
      preview={!!preview}
      theme={theme}
      site={site}
    />
  )
}
