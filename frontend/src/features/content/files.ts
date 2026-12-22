import { accountPage } from "../../lib/account-page.ts"

export type Provider = "local" | "minio"
export type StorageConnection = {
  endpoint: string
  bucket: string
  region: string
  style: "path" | "virtual"
  agent: string
  access_key?: string
  secret_key?: string
}
export type PolicyOptions = {
  priority: number
  hidden: boolean
  template?: string
  random_length?: number
  rename: string
  duplicate: string
  domain: string
  suffixes: { extensions: string; query: string }[] | null
  thumbnail: string
}
export type Folder = {
  builtin?: boolean
  options: PolicyOptions
  configured: boolean
  custom?: StorageConnection
  id: string
  name: string
  provider?: "local" | "minio"
  prefix?: string
  version: number
  count: number
}
export type Attachment = {
  s3_new?: boolean
  s3_etag?: string
  s3_problem?: string
  s3_detached?: boolean
  s3_path?: string
  id: string
  name: string
  object_key: string
  public_path: string
  media_type: string
  size_bytes: number
  policy_id: string
  group_id: string | null
  uploader: string
  created_at: string
  version: number
}
export type Library = {
  month?: string
  current_month?: string
  s3_warnings?: string[]
  admin_policy?: string | null
  admin_group?: string | null
  can_store_keys: boolean
  groups: Folder[]
  policies: Folder[]
  files: Attachment[]
  total: number
  uploaders: string[]
}
export function publicURL(file: Attachment) {
  return (
    location.origin +
    file.public_path +
    (accountPage.test(file.public_path) ? "?attachment=1" : "")
  )
}
export function fileSize(size: number) {
  return size < 1024
    ? size + " B"
    : size < 1048576
      ? (size / 1024).toFixed(1) + " KB"
      : (size / 1048576).toFixed(1) + " MB"
}
export function shareURL(file: Attachment, policies: Folder[], width?: number) {
  const options = policies.find((p) => p.id === file.policy_id)?.options
  const base = options?.domain
    ? options.domain.replace(/\/+$/, "") + file.public_path
    : publicURL(file)
  const ext = file.public_path.split(".").pop()?.toLowerCase() ?? ""
  const query =
    width && options?.thumbnail && file.media_type.startsWith("image/")
      ? options.thumbnail.replaceAll("{width}", String(width))
      : (options?.suffixes?.find((rule) =>
          rule.extensions.toLowerCase().split(",").includes(ext)
        )?.query ?? "")
  return base + (base.includes("?") ? query.replace(/^\?/, "&") : query)
}
export function markup(
  file: Attachment,
  policies: Folder[],
  url = shareURL(file, policies)
) {
  const image = file.media_type.startsWith("image/")
  const href = url
    .replaceAll("&", "&amp;")
    .replaceAll('"', "&quot;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
  const text = file.name
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
  const md = file.name.replace(/[\\[\]<>]/g, "\\$&")
  return {
    URL: url,
    HTML: image
      ? '<img src="' + href + '" alt="' + text + '" />'
      : '<a href="' + href + '">' + text + "</a>",
    Markdown: (image ? "!" : "") + "[" + md + "](" + url + ")",
  }
}
export const maxBytes = 128 * 1024 * 1024
export async function downloadFile(address: string) {
  const url = new URL(address)
  if (
    !["http:", "https:"].includes(url.protocol) ||
    url.username ||
    url.password
  )
    throw Error()
  const res = await fetch(url, {
    mode: "cors",
    credentials: "omit",
    referrerPolicy: "no-referrer",
    signal: AbortSignal.timeout(120000),
  })
  if (!res.ok || !res.body) throw Error()
  const reader = res.body.getReader()
  const chunks: BlobPart[] = []
  let length = 0
  while (true) {
    const { value, done } = await reader.read()
    if (done) break
    length += value.byteLength
    if (length > maxBytes) {
      await reader.cancel()
      throw Error()
    }
    chunks.push(value as BlobPart)
  }
  const name = decodeURIComponent(url.pathname.split("/").pop() || "download")
    .replaceAll("/", "_")
    .replaceAll("\\", "_")
  return new File(chunks, name)
}
