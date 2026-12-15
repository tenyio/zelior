import { lazy } from "react"
import {
  BookOpen,
  Blocks,
  ClipboardList,
  Clock,
  LayoutDashboard,
  ListTree,
  LogIn,
  Monitor,
  Shield,
  SlidersHorizontal,
  UsersRound,
} from "lucide-react"

import { operationLogsHref } from "@/features/audit/operation-log-location"

const LoginLogs = lazy(() =>
  import("./operations").then((m) => ({ default: m.LoginLogs }))
)
const OperationLogs = lazy(() =>
  import("./operations").then((m) => ({ default: m.OperationLogs }))
)
const Dictionaries = lazy(() =>
  import("./configuration").then((m) => ({ default: m.Dictionaries }))
)
const Jobs = lazy(() =>
  import("./operations").then((m) => ({ default: m.Jobs }))
)
const Menus = lazy(() =>
  import("./configuration").then((m) => ({ default: m.Menus }))
)
const ServiceMonitor = lazy(() =>
  import("./operations").then((m) => ({ default: m.ServiceMonitor }))
)
const Parameters = lazy(() =>
  import("./configuration").then((m) => ({ default: m.Parameters }))
)
const OpenApplications = lazy(() =>
  import("./access").then((m) => ({ default: m.OpenApplications }))
)
const Roles = lazy(() =>
  import("./access").then((m) => ({ default: m.Roles }))
)
const Users = lazy(() =>
  import("./access").then((m) => ({ default: m.Users }))
)

export const adminNavigation = [
  {
    href: "/open-applications",
    icon: Blocks,
    permission: "open:application:manage",
    Page: OpenApplications,
  },
  {
    href: "/jobs",
    icon: Clock,
    permission: "system:job:list",
    Page: Jobs,
  },
  {
    href: "/users",
    icon: UsersRound,
    permission: "system:user:list",
    Page: Users,
  },
  {
    href: "/roles",
    icon: Shield,
    permission: "system:role:list",
    Page: Roles,
  },
  {
    href: "/menus",
    icon: ListTree,
    permission: "system:menu:list",
    Page: Menus,
  },
  {
    href: operationLogsHref,
    icon: ClipboardList,
    permission: "system:operation-log:list",
    Page: OperationLogs,
  },
  {
    href: "/login-logs",
    icon: LogIn,
    permission: "system:login-log:list",
    Page: LoginLogs,
  },
  {
    href: "/monitor",
    icon: Monitor,
    permission: "system:monitor:read",
    Page: ServiceMonitor,
  },
  {
    href: "/parameters",
    icon: SlidersHorizontal,
    permission: "system:parameter:list",
    Page: Parameters,
  },
  {
    href: "/dict-types",
    icon: BookOpen,
    permission: "system:dict:list",
    Page: Dictionaries,
  },
]

export const workspaceNavigation = {
  id: "workspace",
  href: "/workspace",
  label: "工作台",
  icon: LayoutDashboard,
}
