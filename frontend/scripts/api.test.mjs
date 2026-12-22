import { defaultBrand, consoleLogos, validLogo, defaultSite, siteLogos, siteTitle } from "../src/lib/brand.ts"
import { accountPage } from "../src/lib/account-page.ts"
import { publicAttachment } from "./public-attachment.ts"
import { colorRGB,defaultHomeTheme,shortcutFavicon,footerURL,isHomeTheme,normalizeColor,parseColor,readHomeTheme,sameHomeTheme,homeThemeUpdate,homeSnapshot,resetHomeAppearance } from "../src/lib/home-theme.ts"
import { siteLocation } from "../src/lib/site-location.ts"
import { insert, subtree, levels } from "../src/features/content/menu-tree.ts"
import { retainSelection } from "../src/lib/list-selection.ts"
import { revokedScopes, watchAccess } from "../src/lib/access-watch.ts"
import { permissionGroups, togglePermissions } from "../src/features/roles/permission-groups.ts"
import { personalPages, settingsSections } from "../src/features/settings/settings-navigation.ts"
import { authSettings, defaults, importPalette, paletteFor, paletteStyle, presets, resolvePreferences, withManagedPersonalTheme } from "../src/lib/themes.ts"
import assert from "node:assert/strict"
import test from "node:test"
import { authMethods } from "../src/features/auth/auth-methods.ts"
import { codeCooldown, requestCode, smsRecipient } from "../src/features/auth/code-cooldown.ts"
import { api, ApiError, mutationFailure } from "../src/lib/api.ts"
import { onAccessDenied, request } from "../src/lib/http.ts"
import { logPages, operationLogDetailHref } from "../src/features/audit/operation-log-location.ts"
import { containsPage, navigationSearchGroups } from "../src/lib/menu-navigation.ts"
import { consoleNavigation, systemSettingsHref } from "../src/lib/console-menu.ts"
import { filterSettings, displaySetting, pendingSettings, settingUpdate } from "../src/features/system-settings/setting-fields.ts"

import { shareURL, markup } from "../src/features/content/files.ts"
import { availableWidgets, decodeWorkspace, defaultLayout, legacyPatch, workspacePatch, moveWidget, widgetSpan, workspaceGridRows } from "../src/features/workspace/workspace-layout.ts"

test("attachment links use the stable path and extension after renaming", () => {
  const file = { policy_id:"1", name:"<renamed>.txt", media_type:"image/png", public_path:"/files/2026/12/2026-12-21-abc.png" }
  const policies = [{id:"1",options:{domain:"https://cdn.example",thumbnail:"?width={width}",suffixes:[{extensions:"png",query:"?a=1&b=2"}]}}]
  const url = "https://cdn.example"+file.public_path
  assert.equal(shareURL(file,policies,320),url+"?width=320")
  assert.deepEqual(markup(file,policies),{URL:url+"?a=1&b=2",HTML:'<img src="'+url+'?a=1&amp;b=2" alt="&lt;renamed&gt;.txt" />',Markdown:"![\\<renamed\\>.txt]("+url+"?a=1&b=2)"})
})

test("legacy attachments sharing a page address have an explicit download URL", t => {
  globalThis.location = new URL("https://site.example")
  t.after(() => { delete globalThis.location })
  const file = {policy_id:"1",media_type:"image/png",public_path:"/console/users"}
  assert.equal(shareURL(file,[]),location.origin+"/console/users?attachment=1")
  assert.equal(shareURL(file,[{id:"1",options:{thumbnail:"?w={width}"}}],60),location.origin+"/console/users?attachment=1&w=60")
  assert.equal(shareURL({...file,public_path:"/uc/messages"},[]),location.origin+"/uc/messages?attachment=1")
  assert.equal(shareURL({...file,public_path:"/console/users.png"},[]),location.origin+"/console/users.png")
})

test("attachment URLs retain the bucket prefix and the server's escaped upload name", () => {
  const file = { policy_id:"2", name:"资料 #1.png", media_type:"image/png", public_path:"/gallery/2026/03/%E8%B5%84%E6%96%99%20%231.png" }
  const policies = [{id:"2",options:{domain:"http://localhost:9000/zelior/",thumbnail:"?w={width}"}}]
  const url = "http://localhost:9000/zelior"+file.public_path
  assert.equal(shareURL(file,policies,320),url+"?w=320")
  assert.equal(markup(file,policies).URL,url)
  assert.equal(markup(file,policies).Markdown,"![资料 #1.png]("+url+")")
})

test("private-bucket markup uses the selected site URL without the CDN suffix", () => {
  const file = {policy_id:"1", name:"照片.JPG", media_type:"image/jpeg",public_path:"/photos/2026/03/photo.JPG"}
  const site = "https://site.example"+file.public_path
  const policies = [{id:"1",provider:"minio", options:{domain:"http://localhost:9000/zelior",suffixes:[{extensions:"jpg",query:"?width=640"}]}}]
  const result = markup(file,policies,site)
  assert.deepEqual(result,{URL:site,HTML:'<img src="'+site+'" alt="照片.JPG" />',Markdown:"![照片.JPG]("+site+")"})
  assert.equal(shareURL(file,[{id:"1",provider:"local",options:{domain:"https://cdn.example/media/"}}]),"https://cdn.example/media"+file.public_path)
})

test("legacy workspace preferences migrate to both layouts, including monitor visibility", () => {
  const layout = decodeWorkspace('{"summary":false,"activity":true,"shortcuts":false}')
  assert.deepEqual(layout, { desktop: [{id:"activity"}], mobile: [{id:"activity"}] })
  assert.deepEqual(decodeWorkspace("invalid").desktop, defaultLayout())
  assert.deepEqual(decodeWorkspace('{"desktop":[]}').desktop, [])
})

test("workspace renders saved widgets only for granted pages", () => {
  const { desktop } = decodeWorkspace('{"desktop":[{"id":"users"},{"id":"monitor"},{"id":"roles"},{"id":"shortcuts"}]}')
  const allowed = availableWidgets(["/console/roles"])
  assert.deepEqual(desktop.filter(row => allowed.includes(row.id)), [{id:"roles"},{id:"shortcuts"}])
  assert.deepEqual(availableWidgets(["/console/operation-logs"]), ["logs","shortcuts","activity"])
  assert.deepEqual(availableWidgets(["/console/monitor","/console/users"]), ["users","shortcuts","activity","monitor"])
})

test("workspace validates storage and reorders one layout without mutating the other", () => {
  const data = decodeWorkspace('{"desktop":[{"id":"users","span":12},{"id":"users"},{"id":"bad"},{"id":"shortcuts","hidden":[2,"jobs"]},{"id":"activity","limit":10}],"mobile":[]}')
  assert.deepEqual(data.desktop,[{id:"users"},{id:"shortcuts",hidden:["jobs"]},{id:"activity",limit:10}])
  const stored={tablet:{version:0,widgets:[]},desktop:{version:1,widgets:[{id:"activity"},{id:"shortcuts"}]},mobile:{version:0,widgets:[]}}
  assert.deepEqual(workspacePatch(stored,{tablet:[],desktop:[{id:"activity",limit:5},{id:"shortcuts",hidden:[]}],mobile:[]}),{})
  assert.deepEqual(legacyPatch(stored,"invalid",["users"]),{})
  const rows = moveWidget(data.desktop, "activity", "users")
  assert.equal(rows[0].id, "activity")
  assert.equal(data.desktop[0].id, "users")
  assert.deepEqual(decodeWorkspace(JSON.stringify({...data,desktop:rows})).mobile, [])
  const defaults=defaultLayout()
  assert.deepEqual(defaults.map(w=>w.id),["users","roles","attachments","logs","shortcuts","activity"])
  assert.deepEqual(availableWidgets(["/console/attachments"]),["attachments","shortcuts","activity"])
  assert.deepEqual(defaults.map(row=>widgetSpan(row,defaults,"desktop")),[1.5,1.5,1.5,1.5,3,3])
  assert.deepEqual(defaults.map(row=>widgetSpan(row,defaults,"tablet")),[3,3,3,3,3,3])
  assert.deepEqual(defaults.map(row=>widgetSpan(row,defaults,"mobile")),[3,3,3,3,6,6])
})

test("workspace fills the automatic bottom row without stretching custom layouts", () => {
  const rows = defaultLayout()
  assert.equal(workspaceGridRows(rows, "desktop"), "auto 1fr")
  assert.equal(workspaceGridRows(rows, "tablet"), "auto auto 1fr")
  assert.equal(workspaceGridRows(rows.slice(-2), "desktop"), "1fr")
  assert.equal(workspaceGridRows(rows.slice(-3), "tablet"), "auto 1fr")
  assert.equal(workspaceGridRows(rows, "mobile"), undefined)
  assert.equal(workspaceGridRows([...rows, {id:"monitor"}], "desktop"), undefined)
  assert.equal(workspaceGridRows([{id:"users",height:120}, ...rows.slice(-2)], "desktop"), undefined)
  assert.equal(workspaceGridRows([{id:"shortcuts",span:4}, {id:"activity"}], "tablet"), undefined)
})

test("workspace sync patches only changed devices and never overwrites saved layouts during import", async t => {
  const saved = {
 tablet:{version:3,widgets:[]},
    desktop: {version: 5, widgets: [{id:"users"}]},
    mobile: {version: 0, widgets: [{id:"users"}, {id:"shortcuts"}]}
  }
  assert.deepEqual(workspacePatch(saved,{desktop:saved.desktop.widgets,tablet:[{id:"activity"}],mobile:saved.mobile.widgets}),{tablet:{version:3,widgets:[{id:"activity"}]}})
  const changes = workspacePatch(saved,{tablet:[],desktop:saved.desktop.widgets,mobile:[]})
  assert.deepEqual(changes,{mobile:{version:0, widgets:[]}})
  assert.deepEqual(workspacePatch(saved,{tablet:[],desktop:[],mobile:saved.mobile.widgets}),{desktop:{version:5, widgets:[]}})
  const old = { desktop: [], mobile: [{id:"monitor"}, {id:"shortcuts",hidden:["users","roles"]}] }
  assert.deepEqual(legacyPatch(saved,JSON.stringify(old),["users"]),{mobile:{version:0, widgets:[{id:"shortcuts",hidden:["users"]}]}})
  t.mock.method(globalThis, "fetch", async (url, options) => {
    assert.equal(url, "/api/v1/me/workspace")
    assert.equal(options.headers.get("Authorization"),"Bearer token")
    if(options.method === "PATCH") assert.deepEqual(JSON.parse(options.body),changes)
    else assert.equal(options.method,"GET")
    return Response.json({data:saved})
  })
  assert.deepEqual(await api.workspace("token"), saved)
  assert.deepEqual(await api.saveWorkspace("token",changes),saved)
})

test("cancelled homepage reads never reach the server", async t => {
  const fetch = t.mock.method(globalThis, "fetch", async () => Response.json({data:[]}))
  const controller = new AbortController()
  const pending = request("/public/navigation", {signal:controller.signal})
  controller.abort()
  await assert.rejects(pending, {name:"AbortError"})
  assert.equal(fetch.mock.callCount(),0)
  await request("/public/navigation", {signal:new AbortController().signal})
  assert.equal(fetch.mock.callCount(),1)
})

test("console and personal pages use independent paths without old route aliases", () => {
  for (const signedIn of [true,false]) {
    assert.equal(siteLocation("/",signedIn).home,true)
    assert.equal(siteLocation("/console",signedIn).home,false)
    assert.equal(siteLocation("/uc/",signedIn).requestedHref,"/uc")
    assert.equal(siteLocation("/login",signedIn).home,signedIn)
  }
})

test("the public homepage is opt-in and switching it off preserves the theme", () => {
  const {enabled, ...legacy} = defaultHomeTheme
  assert.equal(enabled, false)
  assert.deepEqual(readHomeTheme(legacy), defaultHomeTheme)
  assert.equal(readHomeTheme({...legacy, enabled: "true"}), undefined)
  assert.equal(readHomeTheme({...legacy, enabled: null}), undefined)
  const configured = {...legacy, palette: "cloud", shortcuts: [{text:"Docs", url:"/docs"}]}
  const active = readHomeTheme({...configured, enabled:true})
  const inactive = readHomeTheme({...active, enabled:false})
  assert.equal(active.enabled, true)
  assert.equal(sameHomeTheme(active, inactive), false)
  assert.deepEqual(inactive, {...configured, enabled:false})
})

test("switch-only saves preserve sparse groups and large extensions", () => {
  const stored = {
    palette:"mint", portrait:"medium", navigation:true, motion:true, username:true,
    bio:true, links:true, profile:true, messages:true, extension:{css:"x".repeat(8192)},
  }
  const draft = readHomeTheme(stored)
  assert.deepEqual(homeThemeUpdate(draft,1), {version:1,value:draft})
  assert.deepEqual(homeThemeUpdate({...draft,enabled:true},2,draft), {version:2,enabled:true})
  const edited = homeThemeUpdate({...draft, palette:"cloud", extension:{}},3,draft)
  assert.equal(edited.value.palette, "cloud")
  assert.deepEqual(edited.value.extension, {})
})

test("homepage setting initializes a new site and resetting appearance preserves the switch", () => {
  assert.deepEqual(filterSettings("开启首页").map(s => s.id), ["homepage"])
  const initial = homeSnapshot({version:1,value:null})
  assert.equal(initial.configured,false)
  const active = {...defaultHomeTheme,enabled:true}
  assert.deepEqual(homeThemeUpdate({...initial.theme,enabled:true},initial.version),{version:1,value:active})
  assert.deepEqual(resetHomeAppearance({...active,designer:"test"}),active)
  assert.equal(homeSnapshot({version:2,value:active}).theme.enabled,true)
  assert.throws(()=>homeSnapshot({version:2,value:{enabled:true}}))
})

test("a full 128 KiB home theme can still be disabled when the version grows", () => {
  const theme = {...defaultHomeTheme,enabled:true,extension:{css:""}}
  const bytes = value => Buffer.byteLength(JSON.stringify(value))
  theme.extension.css = "x".repeat(128*1024 - bytes(homeThemeUpdate(theme,9)))
  assert.equal(bytes(homeThemeUpdate(theme,9)), 128*1024)
  const off = homeThemeUpdate({...theme,enabled:false},10,theme)
  assert.deepEqual(off,{version:10,enabled:false})
  assert.ok(bytes(off)<64)
})

test("personal navigation is independent of workspace access", () => {
  assert.deepEqual(personalPages.map(item => item.href), ["/uc","/uc/notifications","/uc/devices","/uc/messages"])
  assert.deepEqual(settingsSections.map(item => item.id), ["profile", "notifications", "devices"])
})

test("search and select only grantable permissions in the matching module", () => {
 const read={module:"用户管理",code:"system:user:read",title:"用户详情",grantable:true}
 const edit={...read,code:"system:user:update",title:"编辑用户",grantable:false}
 const other={...read,module:"角色管理",code:"system:role:list",title:"角色列表"}
 const catalog=[read,edit,other]
 const initial=new Set([other.code])
 assert.deepEqual(permissionGroups(catalog,"USER:READ"),[["用户管理",[read]]])
 const [,items]=permissionGroups(catalog,"用户管理")[0]
 assert.deepEqual(togglePermissions(initial,items,true),new Set([other.code,read.code]))
 assert.deepEqual(togglePermissions(new Set([edit.code]),[{...edit,assigned:true}],false),new Set([edit.code]))
 assert.deepEqual(permissionGroups(catalog,"未注册页面"),[])
})

test("console restriction and grants are versioned together and omission is preserved", async t => {
  const bodies = []
  t.mock.method(globalThis, "fetch", async (url, options) => {
    assert.equal(options.method, "PUT")
    assert.equal(url, "/api/v1/roles/3/permissions")
    bodies.push(JSON.parse(options.body))
    return Response.json({ data: {} })
  })
  for (const flag of [true, false, undefined]) await api.replaceRolePermissions("token", "3", 4, ["system:user:list"], flag)
  const grant = { version: 4, permission_codes: ["system:user:list"] }
  assert.deepEqual(bodies, [{ ...grant, disallow_console: true }, { ...grant, disallow_console: false }, grant])
})

test("batch writes send one versioned request and omit display fields", async t => {
  const calls = []
  t.mock.method(globalThis, "fetch", async (url, options) => {
    assert.equal(options.method, "POST")
    calls.push([url, JSON.parse(options.body)])
    return new Response(null, { status: 204 })
  })
  const items = [{ id: "9007199254740993", version: 2 }, { id: "7", version: 11 }]
  const rows = items.map(item => ({ ...item, display_name: "not a patch", status: "ENABLED" }))
  await api.batch("token", "users", "DISABLED", rows)
  await api.batch("token", { dictionary: "13" }, "ENABLED", rows)
  assert.deepEqual(calls, [
    ["/api/v1/users/batch-status", { items, status: "DISABLED" }],
    ["/api/v1/dict-types/13/items/batch-status", { items, status: "ENABLED" }],
  ])
})

test("tree selection retains only visible rows from the same page and version", () => {
  const parent = { id: "1", version: 1 }
  const child = { id: "2", version: 2 }
  const sibling = { id: "3", version: 1 }
  const page = { page: 1, page_size: 2, total: 3, data: [parent, child] }
  const selected = (next) => retainSelection(page, next, ["1", "2"], row => row.id)
  assert.deepEqual(selected({ ...page, data: [parent, sibling] }), ["1"])
  assert.deepEqual(selected({ ...page, data: [{ ...parent, version: 2 }] }), [])
  assert.deepEqual(selected({ ...page, page: 2 }), [])
  assert.deepEqual(selected({ ...page, page_size: 10 }), [])
  assert.deepEqual(selected(undefined), [])
})

test("static navigation filters registered routes, empty groups and super admin pages", () => {
 const routes=[
  {id:"users",href:"/console/users",group:"身份与权限",label:"用户",permission:"system:user:list"},
  {id:"system-settings",href:systemSettingsHref,group:"系统",label:"系统设置",permission:"system:settings:read",superAdminOnly:true},
  {id:"params",href:"/console/parameters",group:"系统",label:"参数管理",permission:"system:parameter:list"},
  {id:"apps",href:"/console/open-applications",group:"开放平台",label:"应用",permission:"open:application:manage"},
 ]
 assert.deepEqual(consoleNavigation(routes,["open:application:manage","system:menu:list"],false).nodes,[])
 const granted=consoleNavigation(routes,["system:parameter:list"],false)
 assert.deepEqual(granted.pages,[routes[2]])
 assert.equal(granted.nodes[0].children[0].href,"/console/parameters")
 const admin=consoleNavigation(routes,[],true)
 assert.equal(admin.nodes[1].children[0].href,systemSettingsHref)
 assert.equal(admin.pages.length,4)
 assert.equal(admin.nodes[1].children[1].href,"/console/parameters")
 assert.equal(consoleNavigation(routes,["system:settings:read"],false).pages.length,0)
 const themes=[{id:"theme",group:"外观",permission:"system:settings:read",superAdminOnly:true,href:"/console/theme",label:"主题"}]
 assert.equal(consoleNavigation(themes,["system:settings:read"],false,true).pages.length,0)
 assert.deepEqual(consoleNavigation(themes,[],true),{nodes:[],pages:[]})
 assert.equal(consoleNavigation(themes,[],true,true).pages.length,1)
})
test("home theme accepts only preset values and boolean display options",()=>{
 assert.equal(isHomeTheme(defaultHomeTheme),true)
 assert.equal(isHomeTheme({...defaultHomeTheme,footer:[{text:"A",url:"//other"}]}),false)
 assert.equal(isHomeTheme({...defaultHomeTheme,extension:{other:"oops"}}),false)
 assert.equal(isHomeTheme({...defaultHomeTheme,satellite:"222deg 20% 101%"}),false)
 const {designer,navigation,...old}=defaultHomeTheme
 assert.deepEqual(readHomeTheme({...old,hills:false,icons:false}),defaultHomeTheme)
 assert.equal(readHomeTheme(old),undefined)
 for(const patch of [{palette:"other"},{portrait:"huge"},{navigation:null},{designer:"x".repeat(41)},{designer:"bad\nname"},{motion:0},{style:"css"}])assert.equal(isHomeTheme({...defaultHomeTheme,...patch}),false)
 assert.equal(sameHomeTheme(defaultHomeTheme,{...defaultHomeTheme,motion:false}),false)
})
test("new homes enable breathing without overriding saved or legacy choices", () => {
 const {avatar_breathing, ...previous}=defaultHomeTheme
 assert.equal(avatar_breathing,true)
 const disabled={...previous,avatar_breathing:false}
 assert.deepEqual(readHomeTheme(previous),disabled)
 assert.deepEqual(readHomeTheme(disabled),disabled)
 assert.deepEqual(readHomeTheme(defaultHomeTheme),defaultHomeTheme)
 assert.equal(sameHomeTheme(defaultHomeTheme,disabled),false)
 assert.equal(isHomeTheme({...previous,avatar_breathing:"false"}),false)
})
test("settings search matches groups, fields and parameter keys without unrelated options", () => {
  assert.deepEqual(filterSettings("用户").map(s => s.id), ["registration", "verification","notifications"])
  assert.deepEqual(filterSettings("个人中心").map(s => s.id), ["attachments","themes"])
  assert.equal(filterSettings("SMTP")[0].id,"notifications")
  assert.equal(filterSettings("存储策略")[0].id,"attachments")
  const [section] = filterSettings(" SYS.EMAIL.CODE.TTL ")
  assert.deepEqual(section.fields.map(f => f.label), ["验证码有效期"])
  assert.equal(displaySetting(section.fields[0], "300"), "300 秒")
  assert.equal(displaySetting(filterSettings("邮箱注册")[0].fields[0], "false"), "已关闭")
  assert.deepEqual(filterSettings("no-such-setting"), [])
})

test("resend cooldown follows the recipient across forms and expires after the server interval", async t => {
  t.mock.timers.enable({ apis: ["Date", "setTimeout"], now: 1000 })
  const email = "qa@example.test"
  const send = t.mock.fn(async () => ({ interval: 3 }))
  const pending = requestCode(email, send)
  assert.equal(codeCooldown(email), "sending")
  assert.equal(await requestCode(email.toUpperCase(), send), false)
  assert.equal(await pending, true)
  assert.equal(codeCooldown(email), 3)
  assert.equal(codeCooldown("other@example.test"), 0)
  t.mock.timers.tick(2000)
  assert.equal(codeCooldown(email.toUpperCase()), 1)
  assert.equal(await requestCode(email, send), false)
  assert.equal(send.mock.callCount(), 1)
  t.mock.timers.tick(1000)
  assert.equal(codeCooldown(email), 0)
  await assert.rejects(requestCode(email, async () => { throw new Error("offline") }), /offline/)
  assert.equal(codeCooldown(email), 0)
})

test("a section save includes all its drafts in one request", async t => {
  const enabled = "sys.user.register.enabled"
  const role = "sys.user.register.role"
  const drafts = new Map([[enabled, { row: { key: enabled, version: 1 }, value: "true" }],
    [role, { row: { key: role, version: 2 }, value: "REGISTERED_USER" }],
    ["ui.app_name", { row: { key: "ui.app_name" }, value: "Test" }]])
  const pending = pendingSettings("registration", drafts)
  assert.deepEqual(pendingSettings("basic", drafts).map(entry => entry.row.key), ["ui.app_name"])
  assert.deepEqual(pendingSettings("verification", drafts), [])
  assert.equal(filterSettings("邮箱域名")[0].id,"registration")
  assert.equal(filterSettings("注册设置")[0].id, "registration")
  const changes = [{ key: enabled, value: "true", version: 1 }, { key: role, value: "REGISTERED_USER", version: 2 }]
  t.mock.method(globalThis, "fetch", async (path, options) => {
    assert.equal(path, "/api/v1/settings/parameters")
    assert.equal(options.method, "PUT")
    assert.deepEqual(JSON.parse(options.body), { changes })
    return Response.json({ data: changes })
  })
  const result = await api.saveSettingsParameters("token", pending.map(({row,value}) => settingUpdate(row,value)))
  assert.deepEqual(result.data, changes)
})

test("log detail links preserve a single encoded ID", () => {
  const url = new URL(operationLogDetailHref("42&next=#"), "https://example.test")
  assert.equal(url.pathname, "/console/operation-logs")
  assert.deepEqual([...url.searchParams], [["detail", "42&next=#"]])
})

test("open platform requests preserve methods, versions, cursors and response envelopes", async t => {
  const calls = []
  const signal = new AbortController().signal
  const app = { id: "7", version: 2, name: "Demo", enabled: true }
  const client = { id: "8", version: 3 }
  const page = { data: [app], total: 1 }
  const results = [page, { data: app }, { data: app }, { data: client }, { data: client },
    { data: { client_secret: "rotated" } }, { data: [] }, null, null, null]
  t.mock.method(globalThis, "fetch", async (path, options) => {
    assert.equal(options.headers.get("Authorization"), "Bearer token")
    if (options.method === "GET") assert.equal(options.signal, signal)
    if (options.body) assert.equal(options.headers.get("Content-Type"), "application/json")
    calls.push([options.method, path, options.body && JSON.parse(options.body)])
    const result = results.shift()
    return result === null ? new Response(null, { status: 204 }) : Response.json(result)
  })
  assert.deepEqual(await api.openApplications("token", new URLSearchParams({ page: "2" }), signal), page)
  assert.deepEqual(await api.saveOpenApplication("token", app), app)
  assert.deepEqual(await api.saveOpenApplication("token", app, "7"), app)
  assert.deepEqual(await api.saveOpenClient("token", "7", client), client)
  assert.deepEqual(await api.saveOpenClient("token", "7", client, "8"), client)
  assert.deepEqual(await api.rotateOpenSecret("token", "7", client), { client_secret: "rotated" })
  assert.deepEqual(await api.openGrants("token", "8", "a+b&c", signal), [])
  assert.equal(await api.revokeOpenGrant("token", "8", "9"), undefined)
  assert.equal(await api.deleteOpenClient("token", "7", client), undefined)
  assert.equal(await api.deleteOpenApplication("token", app), undefined)
  const base = "/api/v1/open-applications"
  assert.deepEqual(calls, [
    ["GET", base + "?page=2", undefined],
    ["POST", base, app],
    ["PUT", base + "/7", app],
    ["POST", base + "/7/clients", client],
    ["PUT", base + "/7/clients/8", client],
    ["POST", base + "/7/clients/8/rotate", { version: 3 }],
    ["GET", base + "/clients/8/grants?after=a%2Bb%26c", undefined],
    ["DELETE", base + "/clients/8/grants/9", undefined],
    ["DELETE", base + "/7/clients/8?version=3", undefined],
    ["DELETE", base + "/7?version=2", undefined],
  ])
})

test("permission denial refreshes only the current account and never recurses on permission reads", async t => {
  let refreshed = 0
  const unsubscribe = onAccessDenied("current", () => refreshed++)
  t.after(unsubscribe)
  let code = "FORBIDDEN"
  t.mock.method(globalThis, "fetch", async () =>
    Response.json({ error: { code, message: "权限不足" } }, { status: 403 }))
  const denied = (path, token = "current") =>
    assert.rejects(request(path, { token }), e => e.status === 403)
  await denied("/parameters")
  await denied("/parameters", "previous")
  await denied("/me/permissions")
  await denied("/me/permissions?watch=current")
  code = "BUILT_IN_ROLE_PROTECTED"
  await denied("/permissions/7")
  unsubscribe()
  code = "FORBIDDEN"
  await denied("/users")
  assert.equal(refreshed, 1)
})

test("revoking actions invalidates only affected editors while additions keep drafts", () => {
  const before = { permissions: ["system:user:list", "system:user:update", "system:role:list"] }
  const after = { permissions: ["system:user:list", "system:role:list", "system:role:grant"] }
  const revoked = revokedScopes({ access: before }, after)
  assert.deepEqual(revoked, { "system:user": 1 })
  assert.deepEqual(revokedScopes({ access: after, revoked }, after), revoked)
  assert.deepEqual(revokedScopes({ access: after, revoked }, { permissions: [] }), {
    "system:user": 2, "system:role": 2,
  })
})

test("permission watches use the current token and revision, tolerate 204, and ignore cancelled replies", async t => {
  const controller = new AbortController()
  const requests = []
  t.mock.method(globalThis, "fetch", async (url, options) => {
    requests.push([url, options.headers.get("Authorization")])
    if (requests.length === 1) return new Response(null, { status: 204 })
    controller.abort()
    return Response.json({ data: { revision: "obsolete" } })
  })
  assert.equal(await api.watchPermissionAccess("token", "old", controller.signal), undefined)
  let received = false
  watchAccess("token", "new", controller.signal, () => { received = true }, () => { received = true })
  await new Promise(resolve => setImmediate(resolve))
  assert.deepEqual(requests, [
    ["/api/v1/me/permissions?watch=old", "Bearer token"],
    ["/api/v1/me/permissions?watch=new", "Bearer token"],
  ])
  assert.equal(received, false)
})

test("version conflicts preserve the API error type", async t => {
  t.mock.method(globalThis, "fetch", async () =>
    Response.json({ error: { code: "VERSION_CONFLICT", message: "版本冲突" } }, { status: 409 }))
  await assert.rejects(api.deleteOpenApplication("token", { id: "7", version: 2 }),
    error => error instanceof ApiError && error.status === 409 &&
      error.code === "VERSION_CONFLICT" && error.message === "版本冲突")
})

test("uncertain writes and stale versions require a refresh, editable errors do not", () => {
  const failure = (status, code) => new ApiError(status, code, "example")
  assert.equal(mutationFailure(new TypeError("offline")).stale, true)
  assert.equal(mutationFailure(failure(503, "UNAVAILABLE")).stale, true)
  assert.equal(mutationFailure(failure(404, "NOT_FOUND")).stale, true)
  assert.equal(mutationFailure(failure(409, "VERSION_CONFLICT")).stale, true)
  assert.equal(mutationFailure(failure(409, "CONFLICT")).stale, true)
  assert.equal(mutationFailure(failure(409, "CONFLICT"), false).stale, false)
  for (const code of ["DUPLICATE_USERNAME", "DUPLICATE_ROLE_CODE", "JOB_BUSY"]) {
    assert.deepEqual(mutationFailure(failure(409, code)), { message: "example", stale: false })
  }
  assert.equal(mutationFailure(failure(400, "VALIDATION_FAILED")).stale, false)
})

test("theme overrides respect each switch and fall back when a custom theme is removed", () => {
  const custom = importPalette(JSON.stringify({ name: "Sky", base: "default", light: "#224466", dark: "#AABBFF", css: "ignored" }), "custom-sky")
  assert.equal("css" in custom, false)
  assert.throws(() => importPalette(JSON.stringify({ ...custom, light: "url(x)" }), "custom-sky"))
  const raw = JSON.stringify({ appearance: "dark", light: custom.id, dark: "flexoki" })
  const policy = defaults.console
  assert.deepEqual(resolvePreferences(raw, { ...policy, allow_appearance: false }, [custom]), {
    theme: "system", light: custom.id, dark: "flexoki",
  })
  assert.deepEqual(resolvePreferences(raw, { ...policy, allow_theme: false }, [custom]), {
    theme: "dark", light: "graphite", dark: "graphite",
  })
  assert.equal(resolvePreferences(raw, policy, []).light, "graphite")
  assert.equal(resolvePreferences("broken", defaults.personal, []).theme, "light")
})

test("public pages use only the published colors and respect locked appearance", () => {
  const settings = authSettings({
    appearance: "dark", allow_appearance: false,
    light: {base:"graphite"}, dark: {base:"flexoki",color:"#abcdef"},
  })
  const active = resolvePreferences('{"appearance":"light","dark":"default"}',settings.console,settings.custom)
  assert.equal(active.theme,"dark")
  assert.equal(active.light,"graphite")
  assert.equal(paletteFor(settings,active.dark).dark,"#abcdef")
  assert.equal(authSettings().console.light,"graphite")
})

test("near-invisible swatches are adjusted for controls without changing the saved palette", () => {
  for (const base of presets) {
    const palette = { ...base, light: "#ffffff", dark: "#000000" }
    for (const mode of ["light","dark"]) {
      const style = paletteStyle(palette, mode)
      assert.notEqual(style["--primary"], palette[mode])
      assert.notEqual(style["--primary"], style["--background"])
      assert.equal(paletteStyle(base,mode)["--primary"], base[mode])
    }
    assert.equal(palette.light,"#ffffff")
    assert.equal(palette.dark,"#000000")
  }
})

test("managed personal appearance ignores old browser colors and follows administrator changes", () => {
  const old = JSON.stringify({ appearance: "dark", light: "graphite", dark: "catppuccin" })
  assert.deepEqual(resolvePreferences(old, defaults.personal, []), {
    theme: "light", light: "default", dark: "default",
  })
  const policy = { ...defaults.personal, appearance: "system", light: "flexoki", dark: "graphite" }
  assert.deepEqual(resolvePreferences(old, policy, []), {
    theme: "system", light: "flexoki", dark: "graphite",
  })
  assert.equal(resolvePreferences(old, defaults.console, []).theme, "dark")
})

test("legacy personal switches cannot re-enable user overrides or affect console settings", () => {
  const personal = { ...defaults.personal, appearance: "dark", light: "flexoki", dark: "graphite" }
  for (const allow_appearance of [true, false]) {
    for (const allow_theme of [true, false]) {
      const settings = withManagedPersonalTheme({
        ...defaults,
        personal: { ...personal, allow_appearance, allow_theme },
      })
      assert.deepEqual(settings.personal, personal)
      assert.deepEqual(settings.console, defaults.console)
      assert.deepEqual(resolvePreferences('{"appearance":"light","dark":"default"}', settings.personal, []), {
        theme: "dark", light: "flexoki", dark: "graphite",
      })
    }
  }
})

test("menu moves keep children ordered and reject self nesting", () => {
  const entry=(id,parent="")=>({id,parent,name:id,kind:"link",url:"/",new_window:false})
  const rows=[entry("a"),entry("b","a"),entry("c","b"),entry("d"),entry("e","d")]
  assert.deepEqual(subtree(rows,"a"),rows.slice(0,3))
  assert.equal(insert(rows,rows[0],{id:"c",zone:"inside"}),rows)
  const moved=insert(rows,rows[0],{id:"d",zone:"after"})
  assert.deepEqual(moved.map(item=>item.id),["d","e","a","b","c"])
  const nested=insert(rows,rows[1],{id:"d",zone:"inside"})
  assert.equal(levels(nested).get("c"),3)
  assert.deepEqual(nested.map(item=>item.id),["a","d","e","b","c"])
  assert.equal(nested[3].parent,"d")
  const first=insert(nested,nested[3],{id:"a",zone:"before"})
  assert.equal(first[0].parent,"")
  assert.equal(first[1].parent,"b")
  assert.deepEqual(insert(rows,entry("f","a")).map(item=>item.id),["a","b","c","f","d","e"])
  assert.equal(rows[1].parent,"a")
})

test("SMS and password forms submit to separate same-origin endpoints", async t => {
  const calls = []
  t.mock.method(globalThis, "fetch", async (url, options) => {
    calls.push([url, options.method, JSON.parse(options.body)])
    return Response.json({ data: { interval: 60 } })
  })
  const phone = "+8613800000111"
  assert.equal(smsRecipient("138 0000 0111"), phone)
  assert.equal(smsRecipient("+86 (138) 0000-0111"), phone)
  assert.equal(smsRecipient("+1 202-555-0111"), "+12025550111")
  const sms = { phone, code: "123456" }
  const password = { username: "example", password: "example-password" }
  assert.equal((await api.sendSMSCode(phone, "register")).interval, 60)
  await api.registerPhone({ ...sms, ...password })
  await api.sendSMSCode(phone,"recover")
  await api.recoverPhone({...sms, password:password.password})
  await api.login(sms)
  await api.login(password)
  assert.deepEqual(calls, [
    ["/api/v1/auth/sms-code", "POST", { phone, purpose: "register" }],
    ["/api/v1/auth/sms-register", "POST", { ...sms, ...password }],
    ["/api/v1/auth/sms-code", "POST", {phone, purpose:"recover"}],
    ["/api/v1/auth/sms-recover", "POST", {...sms, password:password.password}],
    ["/api/v1/auth/sms-login", "POST", sms],
    ["/api/v1/auth/login", "POST", password],
  ])
})

test("password recovery channels are independent of login and registration", () => {
  for (const available of [false, true]) {
    for (const recovery of [false, true]) {
      const methods = authMethods({ available, registration: !available, sms: { recovery, login: !recovery, registration: !recovery } })
      assert.deepEqual(methods.recover, { primary: available, sms: recovery })
      assert.equal(methods.login.sms, !recovery)
      assert.equal(methods.register.sms, !recovery)
    }
  }
  assert.deepEqual(authMethods().recover, { primary: false, sms: false })
  assert.equal(filterSettings("短信找回密码")[0].fields[0].key, "sys.user.recover.sms.enabled")
})

test("home colors round trip RGB input and footer links stay navigable", () => {
  for (const rgb of [[0,0,0],[255,255,255],[18,52,86],[170,5,115],[22,255,130],[255,0,0]]) {
    const hsl = normalizeColor("rgb(" + rgb.join(", ") + ")")
    assert.deepEqual(colorRGB(parseColor(hsl)), rgb)
  }
  assert.deepEqual(colorRGB(parseColor(normalizeColor("#123456"))),[18,52,86])
  assert.equal(parseColor(normalizeColor("rgb(999,0,0)")),undefined)
  assert.equal(shortcutFavicon("/guide","https://local.test"),"https://local.test/favicon.ico")
  assert.equal(shortcutFavicon("https://site.test:8443/guide?q=1#x","https://local.test"),"https://site.test:8443/favicon.ico")
  for(const url of ["","javascript:void(0)","//site.test","https://user@site.test"])assert.equal(shortcutFavicon(url,"https://local.test"),undefined)
  assert.equal(footerURL("/guide"),true)
  assert.equal(footerURL("javascript:void(0)"),false)
})

test("console and personal deep links bypass the public attachment proxy", () => {
  const proxy = new RegExp(publicAttachment)
  const paths = [
    "/console", systemSettingsHref,
    ...["attachments","s3-associations","site-menus","theme","icons","users","roles","parameters","dict-types","monitor","jobs","open-applications"].map(id => "/console/" + id),
    ...logPages.map(page => page.href),
    ...personalPages.map(page => page.href),
  ]
  for (const path of paths) {
    assert.equal(accountPage.test(path),true,path)
    for (const suffix of ["", "/", "?channel=email", "/?tab=themes"]) {
      assert.equal(proxy.test(path + suffix), false, path + suffix)
    }
  }
  assert.equal(proxy.test("/files/2026/12/system-settings.png"), true)
  assert.equal(proxy.test("/console/files/logo.png"),true)
  assert.equal(proxy.test("/uc/photos/logo.png"),true)
  assert.equal(systemSettingsHref,"/console/system-settings")
})

test("workspace uses one totals request and preserves a zero count", async t => {
  const controller = new AbortController()
  t.mock.method(globalThis, "fetch", async (url, init) => {
    assert.equal(url, "/api/v1/me/workspace/stats?widgets=attachments%2Cusers")
    assert.equal(init.headers.get("Authorization"), "Bearer token")
    assert.equal(init.signal, controller.signal)
    return Response.json({ data: { attachments: 0, users: 12 } })
  })
  assert.deepEqual(await api.workspaceStats("token", "attachments,users", controller.signal), { attachments: 0, users: 12 })
})

test("navigation nests authorized pages and combines logs without losing deep links", () => {
  const routes = [
    {id:"system-settings",href:"/console/system-settings",permission:"settings",group:"系统",folder:"系统设置",folderRoot:true,label:"系统设置",superAdminOnly:true},
    {id:"parameters",href:"/console/parameters",permission:"parameters",group:"系统",folder:"系统设置",label:"参数管理"},
    {id:"dict-types",href:"/console/dict-types",permission:"dict",group:"系统",folder:"系统设置",label:"字典管理"},
    {id:"operation-logs",href:"/console/operation-logs",permission:"op",group:"审计与运维",tabGroup:"日志管理",label:"操作日志"},
    {id:"login-logs",href:"/console/login-logs",permission:"login",group:"审计与运维",tabGroup:"日志管理",label:"登录日志"},
  ]
  const {nodes,pages} = consoleNavigation(routes,["dict","parameters","op","login"],false,false,"/console/login-logs")
  assert.equal(nodes[0].children[0].landing,undefined)
  assert.deepEqual(nodes[0].children[0].children.map(x => x.id),["parameters","dict-types"])
  const admin = consoleNavigation(routes,[],true)
  const settings = admin.nodes[0].children[0]
  assert.equal(settings.landing.href,"/console/system-settings")
  assert.deepEqual(settings.children.map(x => x.id),["parameters","dict-types"])
  assert.equal(containsPage(settings,"/console/system-settings"),true)
  assert.equal(containsPage(settings,"/console/parameters"),true)
  assert.equal(containsPage(nodes[0],"/console/system-settings"),false)
  assert.deepEqual(navigationSearchGroups(admin.nodes).flatMap(g => g.items.map(x => x.id)),routes.map(x => x.id))
  assert.equal(nodes[1].children.length,1)
  assert.equal(nodes[1].children[0].href,"/console/login-logs")
  assert.equal(nodes[1].children[0].tabs.length,2)
  assert.equal(pages.length,4)
  const member = consoleNavigation(routes,["dict","login"],false)
  assert.equal(member.nodes[0].children[0].href,"/console/dict-types")
  assert.deepEqual(member.nodes[1].children[0].tabs.map(x => x.id),["login-logs"])
})

test("focus keeps a single watch, ignores late snapshots and pauses while hidden", async t => {
  const controller = new AbortController()
  const signals = [], revisions = [], applied = []
  const tick = () => new Promise(resolve => setImmediate(resolve))
  let hidden = false, reads = 0, resolveWatch, resolveRefresh
  t.mock.method(api, "watchPermissionAccess", async (_, revision, signal) => {
    signals.push(signal)
    revisions.push(revision)
    return new Promise(resolve => { resolveWatch = resolve })
  })
  t.mock.method(api, "permissionAccess", async () => {
    reads++
    if (reads === 1) return new Promise(resolve => { resolveRefresh = resolve })
    return {revision:"new"}
  })
  const sync = watchAccess("token","old",controller.signal,data => applied.push(data.revision),assert.fail,assert.fail,() => hidden)
  sync.focus()
  sync.focus()
  assert.equal(reads,1)
  assert.equal(signals[0].aborted,false)
  assert.deepEqual(revisions,["old"])
  hidden = true
  resolveWatch({revision:"new"})
  await tick()
  resolveRefresh({revision:"old"})
  await tick()
  assert.equal(applied.includes("old"),false)
  assert.equal(applied[0],"new")
  assert.equal(revisions.length,1)
  hidden = false
  sync.focus()
  await tick()
  assert.deepEqual(revisions,["old","new"])
  controller.abort()
  resolveWatch({revision:"obsolete"})
  await tick()
  assert.equal(applied.includes("obsolete"),false)
})

test("folder names link directly without duplicating parents or hiding child-only grants", () => {
  for (const [root,child,folder] of [["users","roles","用户"],["attachments","s3-associations","附件"]]) {
    const routes = [root,child].map(id => ({ id, label:id===root?folder:child, group:"group", folder, folderRoot:id===root, href:"/console/"+id, permission:id }))
    const item = permissions => consoleNavigation(routes,permissions,false).nodes[0].children[0]
    const both = item([root,child])
    assert.equal(both.landing.href,"/console/"+root)
    assert.deepEqual(both.children.map(x=>x.href),["/console/"+child])
    assert.equal(item([root]).href,"/console/"+root)
    assert.equal(item([child]).href,"/console/"+child)
  }
})

test("site settings put brand between basic and theme routing",()=>{
 assert.deepEqual(filterSettings("站点").map(s=>s.title),["基本设置","品牌信息","主题路由"])
 assert.deepEqual(filterSettings("Logo").map(s=>s.id),["site","brand"])
 assert.deepEqual(filterSettings("首页设置").map(s=>s.id),["homepage"])
})
test("brand variants fall back to matching sizes and themes",()=>{
 const brand={...defaultBrand,console_logo:"/day",console_dark:"/night",compact_logo:"/small",compact_dark:"/small-dark"}
 assert.deepEqual(consoleLogos(brand,false,false),["/day"])
 assert.deepEqual(consoleLogos(brand,true,false),["/night","/day"])
 assert.deepEqual(consoleLogos(brand,true,true),["/small-dark","/small","/night","/day"])
 assert.deepEqual(consoleLogos({...brand,compact_dark:"",compact_logo:""},true,true),["/night","/day"])
 assert.deepEqual(consoleLogos(undefined,false,true),[])
 for(const url of ["","/files/a.png","https://example.com/a.png","http://localhost:9000/logo"])assert.equal(validLogo(url),true)
 for(const url of ["#link","//example.com","javascript:alert(1)","https://user@example.org/a","data:image/png,abc","/\\foo"])assert.equal(validLogo(url),false)
})

test("site identity has separate logo fallbacks, document title, and settings search", () => {
 const site = {...defaultSite,title:"站点",subtitle:"说明",logo:"/day.png",dark_logo:"/night.png"}
 assert.deepEqual(siteLogos(site,false),["/day.png"])
 assert.deepEqual(siteLogos(site,true),["/night.png","/day.png"])
 assert.deepEqual(siteLogos({...site,dark_logo:""},true),["/day.png"])
 assert.equal(siteTitle(site),"站点 - 说明")
 assert.equal(siteTitle(site,"仪表盘"),"仪表盘 - 站点")
 assert.equal(siteTitle(undefined,"仪表盘"),"Zelior 开放平台")
 for (const name of ["站点标题","站点副标题","favicon","深色主题 Logo"]) {
   assert.deepEqual(filterSettings(name).map(s=>s.id),["site"])
 }
})
