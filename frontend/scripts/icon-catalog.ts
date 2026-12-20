import { icons } from "lucide-react"
import * as brands from "simple-icons"
import type { Plugin } from "vite"

// Build small local groups instead of importing every SVG into the application.
export function iconCatalog(): Plugin {
  const prefix = "virtual:zelior-icons"
  const modules = new Map<string, string>()
  const groups: string[] = []
  function group(
    entries: [string, string][],
    code: (items: [string, string][]) => string
  ) {
    for (let i = 0; i < entries.length; i += 48) {
      const items = entries.slice(i, i + 48)
      const id = prefix + "/" + groups.length
      modules.set(id, code(items))
      groups.push(
        "{items:" +
          JSON.stringify(items) +
          ",load:()=>import(" +
          JSON.stringify(id) +
          ")}"
      )
    }
  }
  group(
    Object.keys(icons).map((name) => [
      name
        .replace(/([A-Z])([A-Z][a-z])/g, "$1-$2")
        .replace(/([a-z0-9])([A-Z])/g, "$1-$2")
        .replace(/([a-z])([0-9])/g, "$1-$2")
        .toLowerCase(),
      name,
    ]),
    (items) =>
      "export {" +
      items.map(([, name]) => name).join(",") +
      '} from "lucide-react"'
  )
  const byTitle = new Map(
    Object.values(brands)
      .filter((item) => "slug" in item)
      .map((item) => [item.title, item])
  )
  group(
    [...byTitle.values()].map((item) => [
      "brand-" + item.slug.replaceAll("_", "-"),
      item.title,
    ]),
    (items) => {
      const paths = items.map(([, name]) => byTitle.get(name)!.path)
      return "export default " + JSON.stringify(paths)
    }
  )
  modules.set(prefix, "export default [" + groups.join(",") + "]")
  return {
    name: "zelior-icon-catalog",
    resolveId(id) {
      if (modules.has(id)) return "\0" + id
    },
    load(id) {
      if (id.startsWith("\0" + prefix)) return modules.get(id.slice(1))
    },
  }
}
