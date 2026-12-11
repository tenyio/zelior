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

import { LoginLogs } from "@/features/audit/login-logs"
import { operationLogsHref } from "@/features/audit/operation-log-location"
import { OperationLogs } from "@/features/audit/operation-logs"
import { Dictionaries } from "@/features/dictionaries/dictionaries"
import { Jobs } from "@/features/jobs/jobs"
import { Menus } from "@/features/menus/menus"
import { ServiceMonitor } from "@/features/monitor/service-monitor"
import { Parameters } from "@/features/parameters/parameters"
import { OpenApplications } from "@/features/open-platform/open-applications"
import { Roles } from "@/features/roles/roles"
import { Users } from "@/features/users/users"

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
