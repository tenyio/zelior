import { colorRGB, parseColor, type HomeTheme } from "@/lib/home-theme"

// Use the most prominent chromatic hue, skipping transparent or neutral pixels.
export function avatarHue(image: HTMLImageElement) {
  const canvas = document.createElement("canvas")
  canvas.width = canvas.height = 24
  const ctx = canvas.getContext("2d")
  if (!ctx) return
  try {
    ctx.drawImage(image, 0, 0, 24, 24)
    const pixels = ctx.getImageData(0, 0, 24, 24).data
    const weights = new Array<number>(24).fill(0)
    for (let i = 0; i < pixels.length; i += 4) {
      const [r, g, b, a] = pixels.subarray(i, i + 4)
      const high = Math.max(r, g, b),
        delta = high - Math.min(r, g, b)
      if (delta < 24 || a < 128) continue
      const hue =
        high === r
          ? (g - b) / delta
          : high === g
            ? 2 + (b - r) / delta
            : 4 + (r - g) / delta
      weights[Math.round((hue + 6) * 4) % 24] += delta
    }
    const top = Math.max(...weights)
    if (top > 0) return weights.indexOf(top) * 15
  } catch {
    // Cross-origin avatars without CORS use the administrator's colors.
    return
  }
}

export function homeColors(theme: HomeTheme, hue?: number) {
  const custom = theme.colorful && hue !== undefined
  const primary = custom
    ? [hue, 50, 43]
    : (parseColor(theme.stellar) ?? [239, 29, 54])
  const secondary = custom
    ? [(hue + 325) % 360, 54, 60]
    : (parseColor(theme.satellite) ?? [203, 40, 57])
  const [r, g, b] = colorRGB(primary).map((channel) => {
    const v = channel / 255
    return v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4
  })
  const light = 0.2126 * r + 0.7152 * g + 0.0722 * b
  return {
    "--accent":
      "hsl(" + primary[0] + "deg " + primary[1] + "% " + primary[2] + "%)",
    "--satellite":
      "hsl(" +
      secondary[0] +
      "deg " +
      secondary[1] +
      "% " +
      secondary[2] +
      "%)",
    "--accent-ink": light > 0.179 ? "#000" : "#fff",
  }
}
