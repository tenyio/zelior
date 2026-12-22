import type { BuiltinSetting } from "@/lib/api"

export function settingUpdate(row: BuiltinSetting, value: string) {
  return { key: row.key, value, version: row.version }
}

export type SettingField = {
  key: string
  label: string
  hint: string
  range?: [number, number]
}

export type SettingEntry = {
  row: BuiltinSetting
  field: SettingField
  value: string
}

export function pendingSettings(id: string, drafts: Map<string, SettingEntry>) {
  const fields = settingsGroups.find((group) => group.id === id)?.fields ?? []
  return fields.flatMap((field) => drafts.get(field.key) ?? [])
}

export const settingsGroups: {
  id: string
  title: string
  group: string
  fields: SettingField[]
}[] = [
  { id: "site", title: "基本设置", group: "站点", fields: [] },
  { id: "brand", title: "品牌信息", group: "站点", fields: [] },
  { id: "homepage", title: "主题路由", group: "站点", fields: [] },
  {
    id: "registration",
    title: "登录与注册",
    group: "用户",
    fields: [
      {
        key: "sys.user.login.sms.enabled",
        label: "短信验证码登录",
        hint: "已验证手机号的用户可使用短信验证码登录。需要开启短信通知。",
      },
      {
        key: "sys.user.recover.sms.enabled",
        label: "短信找回密码",
        hint: "允许通过已验证的手机号重置密码。需要开启短信通知，可独立于短信登录和手机号注册使用。",
      },
      {
        key: "sys.user.register.open",
        label: "开放注册",
        hint: "关闭后暂停所有自助注册，保留下方的注册配置。开启后还需启用至少一种注册方式。",
      },
      {
        key: "sys.user.register.reserved",
        label: "保留用户名与名称",
        hint: "注册用户名和修改显示名称时不能使用以下名称。用逗号或换行分隔，忽略大小写，留空不限制。",
      },
      {
        key: "sys.user.register.sms.enabled",
        label: "手机号注册",
        hint: "使用短信验证码注册，独立于邮箱注册。需要开启短信通知并配置普通注册角色。",
      },
      {
        key: "sys.user.register.enabled",
        label: "邮箱注册",
        hint: "允许用户通过邮箱自行注册账号。",
      },
      {
        key: "sys.user.register.role",
        label: "注册默认角色",
        hint: "填写已启用且未授予管理权限的普通角色标识，仅影响新账号。",
      },
    ],
  },
  {
    id: "verification",
    title: "邮箱验证",
    group: "用户",
    fields: [
      {
        key: "sys.email.code.ttl",
        label: "验证码有效期",
        hint: "验证码发送后可使用的时长，范围为 60 至 900 秒。",
        range: [60, 900],
      },
      {
        key: "sys.email.code.interval",
        label: "重发间隔",
        hint: "同一邮箱再次获取验证码的最短间隔，范围为 30 至 300 秒。",
        range: [30, 300],
      },
    ],
  },
  { id: "notifications", title: "通知设置", group: "用户", fields: [] },
  { id: "attachments", title: "附件设置", group: "内容", fields: [] },
  {
    id: "basic",
    title: "控制台设置",
    group: "控制台",
    fields: [
      {
        key: "ui.app_name",
        label: "后台名称",
        hint: "登录后显示在侧栏顶部，最多 40 个字符。",
      },
      {
        key: "ui.default_page_size",
        label: "默认每页条数",
        hint: "打开管理列表时显示的记录数。",
      },
    ],
  },
  { id: "themes", title: "控制台主题", group: "控制台", fields: [] },
]

export function filterSettings(input: string) {
  const query = input.trim().toLowerCase()
  const category = settingsGroups.filter((section) => section.group === query)
  if (category.length) return category
  return settingsGroups.flatMap((section) => {
    if (
      section.id === "site" &&
      "站点标题 站点副标题 浅色主题 logo 深色主题 logo favicon 浏览器图标 网站图标".includes(
        query
      )
    )
      return [section]
    if (
      section.id === "brand" &&
      "登录页 logo 控制台 logo 大小 深色 小尺寸 折叠 显示控制台页脚信息 自定义页脚信息".includes(
        query
      )
    )
      return [section]
    if (
      section.id === "homepage" &&
      "开启首页 公开首页 首页设置 首页主题 仪表盘 home_enabled".includes(query)
    )
      return [section]
    const aliases =
      section.id === "registration"
        ? "允许注册的邮箱域名列表 邮箱后缀 sys_email_domain 注册设置 短信注册 短信登录 手机号找回密码 短信验证码找回密码 密码重置"
        : section.id === "attachments"
          ? "管理端 个人中心 头像 上传 存储策略 附件分组 minio"
          : section.id === "notifications"
            ? "邮件通知 短信通知 邮箱 smtp 阿里云 腾讯云 手机号"
            : section.id === "themes"
              ? "个人中心 明暗 浅色 深色 默认外观 默认主题 配色 跟随系统 允许用户切换外观 允许用户切换主题 管理主题 ui.console_theme"
              : ""
    if (
      [section.group, section.title, aliases].some((text) =>
        text.includes(query)
      )
    )
      return [section]
    const fields = section.fields.filter((field) =>
      [field.key, field.label, field.hint].some((text) =>
        text.toLowerCase().includes(query)
      )
    )
    if (
      section.id === "registration" &&
      fields.some((field) => field.key.startsWith("sys.user.register."))
    )
      return [section]
    return fields.length ? [{ ...section, fields }] : []
  })
}

export function displaySetting(field: SettingField, value: string) {
  if (field.range) return value + " 秒"
  if (field.key === "sys.user.register.reserved" && !value.trim())
    return "不限制"
  if (field.key === "sys.user.register.open" || field.key.endsWith(".enabled"))
    return value === "true" ? "已开启" : "已关闭"
  if (field.key === "ui.default_page_size") return value + " 条"
  return value
}
