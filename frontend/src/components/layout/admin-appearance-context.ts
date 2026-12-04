import { createContext } from "react"

export type AdminLayoutMode = "side" | "compact" | "full" | "top"
export type AdminSidebarVariant = "inset" | "floating" | "sidebar"
export type AdminSidebarSide = "left" | "right"

export const AdminAppearanceContext = createContext<{
  layout: AdminLayoutMode
  onLayout: (layout: AdminLayoutMode) => void
  variant: AdminSidebarVariant
  onVariant: (variant: AdminSidebarVariant) => void
  sidebarSide: AdminSidebarSide
  onSidebarSide: (side: AdminSidebarSide) => void
} | null>(null)
