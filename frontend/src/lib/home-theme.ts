export const homePalettes = {
  mist: "晴雾蓝",
  mint: "薄荷绿",
  peach: "杏桃粉",
  cloud: "云灰",
} as const

export const portraits = { small: "小", medium: "中", large: "大" } as const
export const homeOptions = {
  navigation: "顶部导航",
  colorful: "多彩界面",
  motion: "动效",
  avatar_breathing: "头像呼吸动效",
  username: "登录账号",
  bio: "个人简介",
  links: "个人链接",
  profile: "个人中心",
  messages: "消息",
} as const

export type FooterInfo = { text: string; url?: string; icon?: string }
export const extensionLabels = {
  css: "自定义 CSS 代码",
  js: "自定义 JavaScript 代码",
  header: "自定义 HTML 代码 · 头部",
  footer: "自定义 HTML 代码 · 底部",
}
export type HomeExtension = Partial<
  Record<keyof typeof extensionLabels, string>
>
const extraDefaults = {
  enabled: false,
  stellar: "239deg 29% 54%",
  satellite: "203.45deg 40.09% 57.45%",
  colorful: false,
  // Saved themes predate this option. The public API also omits false.
  avatar_breathing: false,
  footer: [] as FooterInfo[],
  shortcuts: [] as FooterInfo[],
  extension: {} as HomeExtension,
}

export type HomeTheme = typeof extraDefaults & {
  designer: string
  palette: keyof typeof homePalettes
  portrait: keyof typeof portraits
} & Record<keyof typeof homeOptions, boolean>

export const defaultHomeTheme: HomeTheme = {
  ...extraDefaults,
  avatar_breathing: true,
  palette: "mist",
  portrait: "medium",
  navigation: true,
  designer: "",
  motion: true,
  username: true,
  bio: true,
  links: true,
  profile: true,
  messages: true,
}

export function parseColor(value: unknown) {
  if (typeof value !== "string") return
  const match =
    /^([0-9]{1,3}(?:\.[0-9]{1,3})?)deg ([0-9]{1,3}(?:\.[0-9]{1,3})?)% ([0-9]{1,3}(?:\.[0-9]{1,3})?)%$/.exec(
      value
    )
  if (!match) return
  const [h, s, l] = match.slice(1).map(Number)
  if (h <= 360 && s <= 100 && l <= 100) return [h, s, l]
}

export function colorRGB([h, s, l]: number[]) {
  const a = (s * Math.min(l, 100 - l)) / 100
  return [0, 8, 4].map((offset) => {
    const k = (offset + h / 30) % 12
    return Math.round((l - a * Math.max(-1, Math.min(k - 3, 9 - k, 1))) * 2.55)
  })
}

export function rgbColor([r, g, b]: number[]) {
  const max = Math.max(r, g, b),
    min = Math.min(r, g, b)
  const delta = max - min,
    light = (max + min) / 510
  const saturation =
    delta === 0 ? 0 : delta / 255 / (1 - Math.abs(2 * light - 1))
  const hue =
    delta === 0
      ? 0
      : max === r
        ? (g - b) / delta
        : max === g
          ? 2 + (b - r) / delta
          : 4 + (r - g) / delta
  const round = (v: number) => Number(v.toFixed(3))
  return (
    round((hue * 60 + 360) % 360) +
    "deg " +
    round(saturation * 100) +
    "% " +
    round(light * 100) +
    "%"
  )
}

export function normalizeColor(value: string) {
  const rgb =
    /^rgb\(\s*(\d{1,3})\s*[, ]\s*(\d{1,3})\s*[, ]\s*(\d{1,3})\s*\)$/i.exec(
      value.trim()
    )
  if (rgb && rgb.slice(1).every((v) => Number(v) <= 255))
    return rgbColor(rgb.slice(1).map(Number))
  if (/^#[a-f0-9]{6}$/i.test(value))
    return rgbColor([1, 3, 5].map((i) => parseInt(value.slice(i, i + 2), 16)))
  return value
}

export function shortcutFavicon(url: string, origin: string) {
  if (!url || !footerURL(url)) return
  return new URL("/favicon.ico", new URL(url, origin)).href
}

export function footerURL(url: string) {
  if (!url) return true
  if (/[\\\s<>"]/.test(url)) return false
  if (url.startsWith("#") || (url.startsWith("/") && !url.startsWith("//")))
    return true
  try {
    const link = new URL(url)
    return (
      /^https?:\/\//i.test(url) &&
      !!link.hostname &&
      !link.username &&
      !link.password
    )
  } catch {
    return false
  }
}

export function isHomeTheme(value: unknown): value is HomeTheme {
  if (!value || typeof value !== "object") return false
  const candidate = value as Record<string, unknown>
  return (
    !!parseColor(candidate.stellar) &&
    !!parseColor(candidate.satellite) &&
    Array.isArray(candidate.shortcuts) &&
    candidate.shortcuts.length <= 6 &&
    candidate.shortcuts.every(
      (item) =>
        item &&
        typeof item.text === "string" &&
        item.text.trim() &&
        typeof item.url === "string" &&
        item.url &&
        footerURL(item.url) &&
        (item.icon === undefined || typeof item.icon === "string")
    ) &&
    Array.isArray(candidate.footer) &&
    candidate.footer.length <= 12 &&
    candidate.footer.every(
      (item) =>
        item &&
        typeof item.text === "string" &&
        item.text.trim() &&
        (item.url === undefined ||
          (typeof item.url === "string" && footerURL(item.url))) &&
        (item.icon === undefined || typeof item.icon === "string")
    ) &&
    !!candidate.extension &&
    typeof candidate.extension === "object" &&
    !Array.isArray(candidate.extension) &&
    Object.entries(candidate.extension).every(
      ([key, value]) =>
        Object.hasOwn(extensionLabels, key) && typeof value === "string"
    ) &&
    typeof candidate.designer === "string" &&
    Array.from(candidate.designer).length <= 40 &&
    !/\p{Cc}/u.test(candidate.designer) &&
    typeof candidate.palette === "string" &&
    Object.hasOwn(homePalettes, candidate.palette) &&
    typeof candidate.portrait === "string" &&
    Object.hasOwn(portraits, candidate.portrait) &&
    typeof candidate.enabled === "boolean" &&
    Object.keys(homeOptions).every((k) => typeof candidate[k] === "boolean") &&
    Object.keys(candidate).length === Object.keys(defaultHomeTheme).length
  )
}

export function readHomeTheme(value: unknown): HomeTheme | undefined {
  if (!value || typeof value !== "object") return
  const { hills, icons, ...fields } = value as Record<string, unknown>
  const legacy = typeof hills === "boolean" && typeof icons === "boolean"
  const theme = {
    ...extraDefaults,
    designer: "",
    ...(legacy ? { navigation: true } : {}),
    ...fields,
  }
  if (!theme.stellar) theme.stellar = extraDefaults.stellar
  if (!theme.satellite) theme.satellite = extraDefaults.satellite
  return isHomeTheme(theme) ? theme : undefined
}

export function homeSnapshot({
  version,
  value,
}: {
  version: number
  value: object | null
}) {
  const theme = value === null ? defaultHomeTheme : readHomeTheme(value)
  if (!theme) throw new Error("Invalid home theme")
  return { configured: value !== null, version, theme }
}

export function resetHomeAppearance(theme: HomeTheme) {
  return { ...defaultHomeTheme, enabled: theme.enabled }
}

// A switch-only save never resubmits the presentation or expands legacy defaults.
export function homeThemeUpdate(
  theme: HomeTheme,
  version: number,
  stored?: HomeTheme
):
  | { version: number; enabled: boolean }
  | { version: number; value: HomeTheme } {
  if (stored && sameHomeTheme({ ...stored, enabled: theme.enabled }, theme)) {
    return { version, enabled: theme.enabled }
  }
  return { version, value: theme }
}

export function sameHomeTheme(a: HomeTheme, b: HomeTheme) {
  return (Object.keys(defaultHomeTheme) as (keyof HomeTheme)[]).every(
    (key) =>
      a[key] === b[key] || JSON.stringify(a[key]) === JSON.stringify(b[key])
  )
}
