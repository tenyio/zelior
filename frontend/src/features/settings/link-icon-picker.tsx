import { LinkIconPicker as Picker } from "@/features/content/link-icon-picker"
import { AvatarUpload } from "./personal-files"

export function LinkIconPicker({
  token,
  onExpired,
  value,
  url,
  canUpload,
  index,
  onChange,
}: {
  token: string
  onExpired: (token: string) => void
  value: string
  url: string
  canUpload: boolean
  index: number
  onChange: (icon: string) => void
}) {
  return (
    <Picker
      value={value}
      faviconFor={url}
      label={"设置个人链接 " + (index + 1) + " 的图标"}
      imageUnavailable="管理员尚未开启个人附件上传。"
      onChange={onChange}
      renderImage={
        canUpload
          ? (select, close) => (
              <AvatarUpload
                linkIcon
                name="图"
                avatar={value.startsWith("/") ? value : undefined}
                token={token}
                onExpired={onExpired}
                onAvatar={select}
                close={close}
              />
            )
          : undefined
      }
    />
  )
}
