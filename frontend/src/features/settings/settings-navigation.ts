import { LockKeyhole, Monitor, Palette, UserRound } from "lucide-react"

export const settingsSections = [
  { id: "profile", href: "/settings", label: "个人资料", icon: UserRound },
  { id: "security", href: "/settings/security", label: "账户安全", icon: LockKeyhole },
  { id: "appearance", href: "/settings/appearance", label: "工作台外观", icon: Palette },
  { id: "display", href: "/settings/display", label: "工作台显示", icon: Monitor },
] as const
