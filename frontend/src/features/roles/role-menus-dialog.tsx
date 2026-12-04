import {
  AssignmentDialog,
  type AssignmentCallbacks,
  type AssignmentOption,
} from "@/components/shared/assignment-dialog"
import { api, type Role } from "@/lib/api"
import { orderMenuTree } from "@/lib/menu-tree"

async function loadMenus(token: string, id: string, signal: AbortSignal) {
  const { version, menus } = await api.roleMenus(token, id, signal)
  const options: AssignmentOption[] = orderMenuTree(menus).map(
    ({ menu, depth }) => ({
      id: menu.id,
      title: menu.title,
      description: menu.permission_code,
      assigned: menu.assigned,
      inactive: !menu.enabled,
      grantable: menu.grantable ?? menu.enabled,
      depth,
    })
  )
  return { version, options }
}

export function RoleMenusDialog({
  role,
  ...props
}: AssignmentCallbacks & { role: Role }) {
  return (
    <AssignmentDialog
      {...props}
      id={role.id}
      title="分配菜单权限"
      description={`为角色「${role.name}」分配权限。勾选父节点可批量勾选下级权限。`}
      entity="菜单权限"
      cascade
      load={loadMenus}
      replace={api.replaceRoleMenus}
    />
  )
}
