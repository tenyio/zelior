import { AttachmentBrowser } from "./attachments"
import type { ContentProps } from "./use-content"

// The S3 view only restores visibility. Editing the attachment stays in the library.
export default function S3Associations(props: ContentProps) {
  return <AttachmentBrowser {...props} s3 />
}
