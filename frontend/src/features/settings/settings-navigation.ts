import { Bell, BellRing, Monitor, UserRound } from "lucide-react"

export const settingsSections = [
  { id: "profile", href: "/settings", label: "个人资料", icon: UserRound },
  {
    id: "notifications",
    href: "/settings/notifications",
    label: "通知配置",
    icon: BellRing,
  },
  {
    id: "devices",
    href: "/settings/devices",
    label: "登录设备",
    icon: Monitor,
  },
] as const

export const messagePage = {
  id: "messages",
  href: "/settings/messages",
  label: "消息",
  icon: Bell,
} as const

export const personalPages = [...settingsSections, messagePage] as const
