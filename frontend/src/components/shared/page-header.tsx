import type { ComponentProps, ReactNode } from "react"
import { Ellipsis } from "lucide-react"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { cn } from "@/lib/utils"
import { PageLink } from "./page-link"

export function HeaderButton({
  className,
  variant = "outline",
  ...props
}: ComponentProps<typeof Button>) {
  return (
    <Button
      variant={variant}
      size="lg"
      className={cn("rounded-md px-3", className)}
      {...props}
    />
  )
}

export function PageHeader({
  title,
  description,
  actions = [],
  children,
  className,
}: {
  title: ReactNode
  description?: ReactNode
  actions?: HeaderAction[]
  children?: ReactNode
  className?: string
}) {
  return (
    <header className={cn("@container/page min-w-0 shrink-0", className)}>
      <div className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-2 gap-y-1">
        <h1 className="flex min-w-0 items-center gap-2 text-lg font-semibold tracking-tight @sm/page:text-xl [&>svg]:size-5 [&>svg]:shrink-0">
          {title}
        </h1>
        <div
          className={cn(
            "flex items-center gap-2",
            !!description && "@lg/page:row-span-2"
          )}
        >
          {actions.length > 0 && <HeaderActions items={actions} />}
          {children}
        </div>
        {description && (
          <div
            className="col-span-full min-w-0 truncate text-sm text-muted-foreground @lg/page:col-span-1"
            title={typeof description === "string" ? description : undefined}
          >
            {description}
          </div>
        )}
      </div>
    </header>
  )
}
export type HeaderAction = { label: string; icon: ReactNode } & (
  { href: string } | { onClick: () => void; disabled?: boolean }
)

function HeaderActions({ items }: { items: HeaderAction[] }) {
  // Keep a bounded number of actions next to the primary button.
  const compact = items.length > 1
  return (
    <>
      <div
        className={cn(
          "flex items-center gap-2",
          compact && "@max-lg/page:hidden"
        )}
      >
        {items.slice(-2).map((action) =>
          "href" in action ? (
            <Button
              key={action.label}
              variant="outline"
              size="lg"
              className="rounded-md px-3"
              asChild
            >
              <PageLink href={action.href}>
                {action.icon}
                {action.label}
              </PageLink>
            </Button>
          ) : (
            <Button
              key={action.label}
              variant="outline"
              size="lg"
              className="rounded-md px-3"
              title={action.label}
              disabled={action.disabled}
              onClick={action.onClick}
            >
              {action.icon}
              <span className="@max-xs/page:sr-only">{action.label}</span>
            </Button>
          )
        )}
      </div>
      {compact && (
        <MoreHeaderActions items={items} className="@lg/page:hidden" />
      )}
      {items.length > 2 && (
        <MoreHeaderActions
          items={items.slice(0, -2)}
          className="@max-lg/page:hidden"
        />
      )}
    </>
  )
}

function MoreHeaderActions({
  items,
  className,
}: {
  items: HeaderAction[]
  className: string
}) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          variant="outline"
          size="icon-lg"
          title="更多操作"
          aria-label="更多操作"
          className={cn("rounded-md", className)}
        >
          <Ellipsis />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        {items.map((action) =>
          "href" in action ? (
            <DropdownMenuItem key={action.label} asChild>
              <PageLink href={action.href}>
                {action.icon}
                {action.label}
              </PageLink>
            </DropdownMenuItem>
          ) : (
            <DropdownMenuItem
              key={action.label}
              disabled={action.disabled}
              onSelect={action.onClick}
            >
              {action.icon}
              {action.label}
            </DropdownMenuItem>
          )
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
