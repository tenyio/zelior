import {
  AssignmentDialog,
  type AssignmentCallbacks,
} from "@/components/shared/assignment-dialog"
import { api, type User } from "@/lib/api"

async function loadRoles(token: string, id: string, signal: AbortSignal) {
  const { version, roles, outside_scope } = await api.userRoles(
    token,
    id,
    signal
  )
  return {
    version,
    readOnly: outside_scope,
    options: roles.map((role) => ({
      id: role.id,
      title: role.name,
      description: role.code,
      assigned: role.assigned,
      grantable: role.grantable,
      inactive: role.status === "DISABLED",
    })),
  }
}

export function UserRolesDialog({
  user,
  ...props
}: AssignmentCallbacks & { user: User }) {
  return (
    <AssignmentDialog
      {...props}
      id={user.id}
      title="分配角色"
      description={`选择用户「${user.username}」的角色`}
      entity="角色"
      load={loadRoles}
      replace={api.replaceUserRoles}
    />
  )
}
