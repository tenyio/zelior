export const defaultSite = {
  title: "Zelior 开放平台",
  subtitle: "",
  logo: "",
  dark_logo: "",
  favicon: "",
}

export type SiteInfo = typeof defaultSite

export function siteLogos(site: SiteInfo | undefined, dark: boolean) {
  if (!site) return []
  return [...new Set([dark ? site.dark_logo : "", site.logo].filter(Boolean))]
}

export function siteTitle(site?: SiteInfo, page?: string) {
  if (!site) return defaultSite.title
  if (page) return page + " - " + site.title
  return [site.title, site.subtitle].filter(Boolean).join(" - ")
}

export const defaultBrand = {
  login_logo: "",
  console_logo: "",
  console_dark: "",
  compact_logo: "",
  compact_dark: "",
  logo_size: 100,
  show_footer: false,
  footer: "",
}

export type BrandSettings = typeof defaultBrand

export function consoleLogos(
  brand: BrandSettings | undefined,
  dark: boolean,
  compact: boolean
) {
  if (!brand) return []
  return [
    ...new Set(
      [
        compact && dark && brand.compact_dark,
        compact && brand.compact_logo,
        dark && brand.console_dark,
        brand.console_logo,
      ].filter((src): src is string => !!src)
    ),
  ]
}

export function validLogo(src: string) {
  if (!src) return true
  if (src.length > 2048 || /[\\\s<>"\p{Cc}]/u.test(src) || src.startsWith("//"))
    return false
  if (src.startsWith("/")) return true
  try {
    const url = new URL(src)
    return (
      /^https?:\/\//i.test(src) &&
      !!url.hostname &&
      !url.username &&
      !url.password
    )
  } catch {
    return false
  }
}
