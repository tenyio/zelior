import { lazy } from "react"
import {
  Shapes,
  FolderClosed,
  Cloud,
  ListTree,
  Palette,
  BookOpen,
  Blocks,
  ClipboardList,
  Clock,
  LayoutDashboard,
  LogIn,
  Monitor,
  Shield,
  SlidersHorizontal,
  Settings,
  UsersRound,
} from "lucide-react"

import { systemSettingsHref } from "@/lib/console-menu"
import { logPages } from "@/features/audit/operation-log-location"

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
const ServiceMonitor = lazy(() =>
  import("./operations").then((m) => ({ default: m.ServiceMonitor }))
)
const Parameters = lazy(() =>
  import("./configuration").then((m) => ({ default: m.Parameters }))
)
const OpenApplications = lazy(() =>
  import("./access").then((m) => ({ default: m.OpenApplications }))
)
const Roles = lazy(() => import("./access").then((m) => ({ default: m.Roles })))
const Users = lazy(() => import("./access").then((m) => ({ default: m.Users })))

const Attachments = lazy(() => import("@/features/content/attachments"))
const SiteMenus = lazy(() => import("@/features/content/site-menus"))

export const adminNavigation = [
  {
    id: "attachments",
    folderRoot: true,
    folder: "附件",
    group: "内容",
    label: "附件",
    searchLabel: "附件库",
    href: "/console/attachments",
    icon: FolderClosed,
    permission: "content:attachment:list",
    Page: Attachments,
  },
  {
    id: "s3-associations",
    folder: "附件",
    group: "内容",
    label: "S3 关联",
    searchLabel: "S3 关联",
    href: "/console/s3-associations",
    icon: Cloud,
    permission: "content:s3:list",
    Page: lazy(() => import("@/features/content/s3-associations")),
  },
  {
    id: "theme",
    group: "外观",
    label: "主题",
    searchLabel: "首页主题",
    href: "/console/theme",
    icon: Palette,
    permission: "system:settings:read",
    superAdminOnly: true,
    Page: lazy(() => import("@/features/themes/home-theme-settings")),
  },
  {
    id: "site-menus",
    group: "外观",
    label: "菜单",
    searchLabel: "站点菜单",
    href: "/console/site-menus",
    icon: ListTree,
    permission: "content:menu:list",
    Page: SiteMenus,
  },
  {
    id: "icons",
    group: "外观",
    label: "图标库",
    href: "/console/icons",
    icon: Shapes,
    permission: "content:menu:list",
    Page: lazy(() => import("@/features/content/icon-library")),
  },
  {
    id: "users",
    folderRoot: true,
    folder: "用户",
    group: "身份与权限",
    label: "用户",
    searchLabel: "用户管理",
    href: "/console/users",
    icon: UsersRound,
    permission: "system:user:list",
    Page: Users,
  },
  {
    id: "roles",
    folder: "用户",
    group: "身份与权限",
    label: "角色",
    searchLabel: "角色管理",
    href: "/console/roles",
    icon: Shield,
    permission: "system:role:list",
    Page: Roles,
  },
  {
    id: "system-settings",
    folderRoot: true,
    folder: "系统设置",
    group: "系统",
    label: "系统设置",
    href: systemSettingsHref,
    icon: Settings,
    permission: "system:settings:read",
    superAdminOnly: true,
    Page: lazy(() => import("@/features/system-settings/system-settings")),
  },
  {
    id: "parameters",
    folder: "系统设置",
    group: "系统",
    label: "参数管理",
    searchLabel: "参数管理",
    href: "/console/parameters",
    icon: SlidersHorizontal,
    permission: "system:parameter:list",
    Page: Parameters,
  },
  {
    id: "dict-types",
    folder: "系统设置",
    group: "系统",
    label: "字典",
    searchLabel: "字典管理",
    href: "/console/dict-types",
    icon: BookOpen,
    permission: "system:dict:list",
    Page: Dictionaries,
  },
  ...logPages.map((page) => ({
    ...page,
    group: "审计与运维",
    tabGroup: "日志管理",
    icon: page.id === "login-logs" ? LogIn : ClipboardList,
    Page: page.id === "login-logs" ? LoginLogs : OperationLogs,
  })),
  {
    id: "monitor",
    group: "审计与运维",
    label: "服务监控",
    searchLabel: "服务监控",
    href: "/console/monitor",
    icon: Monitor,
    permission: "system:monitor:read",
    Page: ServiceMonitor,
  },
  {
    id: "jobs",
    group: "审计与运维",
    label: "定时任务",
    searchLabel: "定时任务",
    href: "/console/jobs",
    icon: Clock,
    permission: "system:job:list",
    Page: Jobs,
  },
  {
    id: "open-applications",
    group: "开放平台",
    label: "应用",
    searchLabel: "应用管理",
    href: "/console/open-applications",
    icon: Blocks,
    permission: "open:application:manage",
    Page: OpenApplications,
  },
]

export const workspaceNavigation = {
  id: "workspace",
  href: "/console",
  label: "仪表盘",
  icon: LayoutDashboard,
}
