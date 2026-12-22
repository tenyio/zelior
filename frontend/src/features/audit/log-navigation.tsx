import { PageLink } from "@/components/shared/page-link"
import { logPages } from "./operation-log-location"

export function LogNavigation({
  active,
  can,
}: {
  active: (typeof logPages)[number]["id"]
  can: (permission: string) => boolean
}) {
  return (
    <nav
      aria-label="日志类型"
      className="inline-flex w-fit shrink-0 gap-1 rounded-lg bg-muted p-1"
    >
      {logPages
        .filter((page) => can(page.permission))
        .map((page) => (
          <PageLink
            key={page.id}
            href={page.href}
            aria-current={active === page.id ? "page" : undefined}
            className="rounded-md px-3 py-1.5 text-sm font-medium text-muted-foreground hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring aria-[current=page]:bg-background aria-[current=page]:text-foreground aria-[current=page]:shadow-sm"
          >
            {page.label}
          </PageLink>
        ))}
    </nav>
  )
}
