import type { ContentProps } from "@/features/content/use-content"
import { ImageLibraryDialog } from "@/features/content/image-library-dialog"
import { LinkIconPicker } from "@/features/content/link-icon-picker"

export function FooterImage({
  shortcut,
  url,
  value,
  access,
  onChange,
}: {
  shortcut: boolean
  url?: string
  value: string
  access: ContentProps
  onChange: (value: string) => void
}) {
  return (
    <div className="grid min-w-0 justify-items-start gap-2 text-sm">
      <span className="font-medium">图标</span>
      <LinkIconPicker
        value={value}
        faviconFor={url}
        label={shortcut ? "设置快捷导航图标" : "设置底部信息图标"}
        imageUnavailable="没有查看附件库的权限。"
        onChange={onChange}
        renderImage={
          access.can("content:attachment:list")
            ? (select, close) => (
                <ImageLibraryDialog
                  access={access}
                  select={select}
                  close={close}
                />
              )
            : undefined
        }
      />
      {(shortcut || url) && !value && (
        <span className="text-xs text-muted-foreground">
          自动使用网站图标，获取失败时显示回形针。
        </span>
      )}
    </div>
  )
}
