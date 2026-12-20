import type { CSSProperties } from "react"

export type Mode = "light" | "dark"
export type Appearance = "system" | Mode
export type ThemePolicy = Record<Mode, string> & {
  appearance: Appearance
  allow_appearance: boolean
  allow_theme: boolean
}
export type Palette = Record<Mode, string> & {
  id: string
  name: string
  base: string
}
export type ThemeSettings = {
  console: ThemePolicy
  personal: ThemePolicy
  custom: Palette[]
}

export type AuthTheme = Pick<ThemePolicy, "appearance" | "allow_appearance"> &
  Record<Mode, { base: string; color?: string }>

export const themeKey = "ui.console_theme"
export const themeHref = "/parameters?tab=themes"
export const modes = ["light", "dark"] as const
export const modeLabels = { light: "浅色", dark: "深色" }
export const presets: Palette[] = [
  {
    id: "default",
    name: "Default",
    base: "default",
    light: "#087f72",
    dark: "#5eead4",
  },
  {
    id: "catppuccin",
    name: "Catppuccin",
    base: "catppuccin",
    light: "#7336c8",
    dark: "#cba6f7",
  },
  {
    id: "flexoki",
    name: "Flexoki",
    base: "flexoki",
    light: "#205ea6",
    dark: "#87b7dc",
  },
  {
    id: "graphite",
    name: "Graphite",
    base: "graphite",
    light: "#242428",
    dark: "#f4f4f5",
  },
]
export const defaults: ThemeSettings = {
  console: {
    appearance: "system",
    light: "graphite",
    dark: "graphite",
    allow_appearance: true,
    allow_theme: true,
  },
  personal: {
    appearance: "light",
    light: "default",
    dark: "default",
    allow_appearance: false,
    allow_theme: false,
  },
  custom: [],
}

// Keep the parameter schema compatible, but ignore legacy personal switches.
export function withManagedPersonalTheme(settings: ThemeSettings): ThemeSettings {
  const { personal } = settings
  if (!personal.allow_appearance && !personal.allow_theme) return settings
  return {
    ...settings,
    personal: { ...personal, allow_appearance: false, allow_theme: false },
  }
}

export function validPalette(value: unknown): value is Omit<Palette, "id"> {
  if (!value || typeof value !== "object") return false
  const item = value as Palette
  return (
    typeof item.name === "string" &&
    !!item.name.trim() &&
    item.name === item.name.trim() &&
    [...item.name].length <= 32 &&
    !/\p{Cc}/u.test(item.name) &&
    presets.some((p) => p.id === item.base) &&
    modes.every(
      (mode) =>
        typeof item[mode] === "string" && /^#[0-9a-f]{6}$/i.test(item[mode])
    )
  )
}

// Limit imports to the same data fields that the server accepts.
export function importPalette(raw: string, id: string): Palette {
  const value: unknown = JSON.parse(raw)
  if (!validPalette(value)) throw new Error("主题格式无效")
  const { name, base, light, dark } = value
  return { id, name, base, light, dark }
}

export function paletteFor(settings: ThemeSettings, id: string) {
  return (
    presets.find((p) => p.id === id) ??
    settings.custom.find((p) => p.id === id) ??
    presets[0]
  )
}

export function resolvePreferences(
  raw: string | null,
  policy: ThemePolicy,
  custom: Palette[]
) {
  let stored: Partial<Record<Mode | "appearance", string>> = {}
  try {
    if (raw) stored = JSON.parse(raw) ?? {}
  } catch {
    /* Ignore damaged browser preferences. */
  }
  const appearance = stored.appearance
  const theme: Appearance =
    policy.allow_appearance &&
    (appearance === "light" || appearance === "dark" || appearance === "system")
      ? appearance
      : policy.appearance
  function choice(mode: Mode) {
    const id = stored[mode]
    return policy.allow_theme &&
      id &&
      [...presets, ...custom].some((p) => p.id === id)
      ? id
      : policy[mode]
  }
  return { theme, light: choice("light"), dark: choice("dark") }
}

// Surface, canvas, body text and muted text for each base.
const tones: Record<string, Record<Mode, string[]>> = {
  default: {
    light: ["#ffffff", "#f4f7f7", "#182625", "#586967"],
    dark: ["#161919", "#0c1010", "#f4f7f7", "#a1b2af"],
  },
  graphite: {
    light: ["#ffffff", "#f6f6f7", "#202024", "#65656f"],
    dark: ["#1b1b1f", "#101013", "#f4f4f5", "#acacb7"],
  },
  catppuccin: {
    light: ["#faf9ff", "#eff0f8", "#43445d", "#666780"],
    dark: ["#24243a", "#181825", "#cdd6f4", "#a6adc8"],
  },
  flexoki: {
    light: ["#fffcf0", "#f2f0e5", "#282726", "#686660"],
    dark: ["#221f1d", "#161513", "#e6e4d9", "#b7b5ac"],
  },
}

function channels(hex: string) {
  return [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16))
}

function luminance(hex: string) {
  const [r, g, b] = channels(hex).map((channel) => {
    const v = channel / 255
    return v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4
  })
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}

// Keep the stored swatch intact. Move only the rendered color toward the
// palette's text color when controls would disappear on the card or canvas.
function controlColor(
  hex: string,
  surface: string,
  canvas: string,
  text: string
) {
  const backgrounds = [surface, canvas].map((color) => luminance(color) + 0.05)
  const start = channels(hex)
  const end = channels(text)
  for (let step = 0; step < 10; step++) {
    const color =
      step === 0
        ? hex
        : "#" +
          start
            .map((channel, index) =>
              Math.round(channel + ((end[index] - channel) * step) / 10)
                .toString(16)
                .padStart(2, "0")
            )
            .join("")
    const brightness = luminance(color) + 0.05
    const ratio = Math.min(
      ...backgrounds.map((bg) => Math.max(brightness / bg, bg / brightness))
    )
    if (ratio >= 3) return { color, link: ratio >= 4.5 ? color : text }
  }
  return { color: text, link: text }
}

export function paletteStyle(
  palette: Palette,
  mode: Mode
): CSSProperties & Record<`--${string}`, string> {
  const [surface, canvas, text, muted] = tones[palette.base][mode]
  const { color, link: accentText } = controlColor(
    palette[mode],
    surface,
    canvas,
    text
  )
  const primaryText = luminance(color) > 0.179 ? "#000000" : "#ffffff"
  return {
    "--background": surface,
    "--canvas": canvas,
    "--foreground": text,
    "--card": surface,
    "--popover": surface,
    "--muted-foreground": muted,
    "--primary": color,
    "--primary-foreground": primaryText,
    "--secondary":
      "color-mix(in srgb, var(--foreground) 6%, var(--background))",
    "--muted": "var(--secondary)",
    "--accent": "color-mix(in srgb, var(--primary) 10%, var(--background))",
    "--accent-foreground": accentText,
    "--sidebar-accent-foreground": accentText,
    "--border": "color-mix(in srgb, var(--foreground) 12%, var(--background))",
    "--input": "var(--border)",
    "--ring": accentText,
    "--link": accentText,
  }
}

export function newID() {
  return "custom-" + crypto.getRandomValues(new Uint32Array(3)).join("-")
}

export function authSettings(theme?: AuthTheme): ThemeSettings {
  if (!theme) return defaults
  const custom: Palette[] = []
  function resolve(mode: Mode, { base, color }: AuthTheme[Mode]) {
    const preset = presets.find((p) => p.id === base) ?? presets[0]
    if (!color || !/^#[0-9a-f]{6}$/i.test(color)) return preset.id
    const id = "auth-" + mode
    custom.push({ ...preset, id, [mode]: color })
    return id
  }
  return {
    console: {
      appearance: theme.appearance,
      allow_appearance: theme.allow_appearance,
      allow_theme: false,
      light: resolve("light", theme.light),
      dark: resolve("dark", theme.dark),
    },
    personal: defaults.personal,
    custom,
  }
}
