import { ExternalLink } from "lucide-react"

import { PageLink } from "@/components/shared/page-link"
import { Button } from "@/components/ui/button"

export function EmbeddedMenuPage({
  title,
  url,
}: {
  title: string
  url: string
}) {
  return (
    <section className="grid min-w-0 gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-2xl font-bold tracking-tight">{title}</h1>
        <Button asChild variant="outline">
          <PageLink href={url} newWindow>
            <ExternalLink aria-hidden="true" /> 在新窗口打开
          </PageLink>
        </Button>
      </div>
      <iframe
        key={url}
        title={title}
        src={url}
        sandbox="allow-forms allow-scripts"
        referrerPolicy="no-referrer"
        className="block h-[calc(100dvh-11rem)] min-h-96 w-full rounded-lg border bg-background"
      />
    </section>
  )
}
