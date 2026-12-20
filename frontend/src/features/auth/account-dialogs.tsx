import type { FormEvent } from "react"

import { RecordDialog, RecordForm } from "@/components/shared/record-dialog"
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { Button } from "@/components/ui/button"
import { EmailCode } from "./email-code"
import { AuthField } from "./auth-field"

type AccountDialogsProps = {
  email?: string
  token: string
  onExpired: (token: string) => void
  action?: "password" | "logout"
  busy: boolean
  error: string
  onClose: () => void
  onChangePassword: (event: FormEvent<HTMLFormElement>) => void
  onLogout: () => void
}

export function AccountDialogs({
  email,
  token,
  onExpired,
  action,
  busy,
  error,
  onClose,
  onChangePassword,
  onLogout,
}: AccountDialogsProps) {
  return (
    <>
      {action === "password" && (
        <RecordDialog
          title="修改密码"
          description="保存后需使用新密码重新登录。"
          busy={busy}
          onClose={onClose}
        >
          <RecordForm
            busy={busy}
            onCancel={onClose}
            onSubmit={onChangePassword}
          >
            <AuthField
              name="current_password"
              label="当前密码"
              password
              autocomplete="current-password"
              maxLength={128}
            />
            <AuthField
              name="new_password"
              label="新密码"
              password
              autocomplete="new-password"
              minLength={10}
              maxLength={128}
            />
            <div className="grid gap-2 text-sm">
              <span className="wrap-anywhere">验证邮箱 {email}</span>
              <EmailCode
                purpose="change-password"
                token={token}
                email={email ?? ""}
                disabled={busy}
                onExpired={onExpired}
              />
            </div>
            {error && (
              <p role="alert" className="text-sm text-destructive">
                {error}
              </p>
            )}
          </RecordForm>
        </RecordDialog>
      )}
      {action === "logout" && (
        <AlertDialog
          open
          onOpenChange={(open) => {
            if (!open && !busy) onClose()
          }}
        >
          <AlertDialogContent>
            <AlertDialogHeader>
              <AlertDialogTitle>退出登录</AlertDialogTitle>
              <AlertDialogDescription>
                退出当前账号的登录会话。
              </AlertDialogDescription>
            </AlertDialogHeader>
            {error && (
              <p role="alert" className="text-sm text-destructive">
                {error}
              </p>
            )}
            <AlertDialogFooter>
              <AlertDialogCancel disabled={busy}>取消</AlertDialogCancel>
              <Button variant="destructive" disabled={busy} onClick={onLogout}>
                {busy ? "正在退出…" : "退出登录"}
              </Button>
            </AlertDialogFooter>
          </AlertDialogContent>
        </AlertDialog>
      )}
    </>
  )
}
