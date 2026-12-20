declare module "virtual:zelior-icons" {
  import type { LucideIcon } from "lucide-react"
  const groups: {
    items: [string, string][]
    load: () => Promise<Record<string, LucideIcon> & { default?: string[] }>
  }[]
  export default groups
}
