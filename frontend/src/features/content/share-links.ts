import { request } from "@/lib/http"
import { publicURL, shareURL, type Attachment, type Folder } from "./files"

// Check bucket access only when the user actually requests a share link.
export function needsBucketCheck(file: Attachment, policies: Folder[]) {
  const policy = policies.find((p) => p.id === file.policy_id)
  return policy?.provider === "minio" && !!policy.options.domain
}

export async function resolveLinks(
  files: Attachment[],
  policies: Folder[],
  token: string,
  signal?: AbortSignal
) {
  const ids = files.filter((file) => needsBucketCheck(file, policies))
  const checked: Record<string, string> = {}
  for (let i = 0; i < ids.length; i += 100) {
    const query = new URLSearchParams()
    for (const file of ids.slice(i, i + 100)) query.append("id", file.id)
    const { data } = await request<{ data: Record<string, string> }>(
      "/attachments/public-links?" + query,
      { token, signal }
    )
    Object.assign(checked, data)
  }
  return files.map((file) => {
    const raw = checked[file.id]
    if (raw?.startsWith("/")) return { url: publicURL(file), fallback: true }
    const url = shareURL(file, policies)
    // A changed binding should never send the user back to an outdated host.
    return { url: raw && !url.startsWith(raw) ? raw : url, fallback: false }
  })
}
