import { type ComponentType, lazy, Suspense } from "react"
import groups from "virtual:zelior-icons"

const commonBrands: Record<string, string> = {
  github: "开源 代码 仓库",
  gitee: "码云",
  gitlab: "代码",
  wechat: "微信 微信公众号 微信支付",
  qq: "腾讯 扣扣",
  sinaweibo: "新浪微博",
  bilibili: "哔哩哔哩 B站 b站",
  douyin: "抖音",
  tiktok: "抖音",
  xiaohongshu: "小红书",
  zhihu: "知乎",
  juejin: "掘金",
  telegram: "电报",
  youtube: "视频 油管",
  discord: "社群",
  x: "推特 twitter",
  alipay: "支付宝",
  douban: "豆瓣",
  baidu: "百度",
  google: "谷歌",
  facebook: "脸书",
  instagram: "照片",
  docker: "容器",
  npm: "开发",
  notion: "笔记",
  apple: "苹果",
  android: "安卓",
  linux: "系统",
  steam: "游戏",
  spotify: "音乐",
  netflix: "奈飞",
  weixin: "微信",
}

const terms: Record<string, string> = {
  arrow: "箭头",
  up: "上",
  down: "下",
  left: "左",
  right: "右",
  chevron: "箭头",
  circle: "圆形",
  square: "方形",
  heart: "心 喜欢",
  message: "消息 评论",
  mail: "邮箱 邮件",
  user: "用户 个人 账户",
  users: "用户组 团队",
  book: "书 阅读 文档",
  file: "文件 文档",
  folder: "文件夹",
  calendar: "日历 日期",
  clock: "时间 时钟",
  map: "地图",
  pin: "定位",
  house: "首页 主页",
  list: "列表",
  layout: "布局",
  chart: "统计 图表",
  image: "图片",
  camera: "相机 拍照",
  video: "视频",
  music: "音乐",
  play: "播放",
  cloud: "云",
  moon: "月亮",
  sun: "太阳",
  star: "星 收藏",
  bell: "通知",
  shield: "安全",
  scan: "扫描",
  lock: "锁",
  key: "钥匙 密钥",
  search: "搜索",
  tag: "标签",
  link: "链接",
  code: "代码",
  git: "版本 仓库",
  server: "服务器",
  monitor: "显示器 电脑",
  smartphone: "手机",
  wifi: "网络",
  settings: "设置",
  sliders: "配置",
  palette: "主题 颜色",
  paint: "绘画",
  shopping: "购物",
  truck: "物流",
  train: "火车",
  plane: "飞机",
  bike: "自行车",
  car: "汽车",
  gift: "礼物",
  coffee: "咖啡",
  utensils: "餐饮",
  apple: "苹果",
  cat: "猫",
  dog: "狗",
  bird: "鸟",
  fish: "鱼",
  rabbit: "兔子",
  flower: "花",
  tree: "树",
  leaf: "叶",
  earth: "地球",
  globe: "网站 全球",
  gamepad: "游戏",
  smile: "微笑 表情",
  emoji: "表情",
  flag: "旗帜",
  check: "完成 对勾",
  x: "关闭 删除",
  trash: "垃圾桶 删除",
  pencil: "编辑 铅笔",
  pen: "笔",
  copy: "复制",
  plus: "添加 加号",
  minus: "减少 减号",
  refresh: "刷新",
  share: "分享",
  download: "下载",
  upload: "上传",
  log: "登录 注销",
  credit: "支付",
  wallet: "钱包",
  dollar: "美元",
  banknote: "钱",
  building: "建筑 公司",
  graduation: "毕业 教育",
  sparkles: "闪光 特效",
  bot: "机器人 人工智能",
  brain: "大脑 智能",
  zap: "闪电",
  flame: "火焰 热门",
  phone: "电话",
  send: "发送",
  filter: "筛选",
  bookmark: "书签",
  lightbulb: "灯泡 灵感",
  trophy: "奖杯",
  award: "奖章",
  crown: "皇冠",
  languages: "语言 翻译",
}

export const extraIcons = groups
  .flatMap(({ items, load }) =>
    items.map(([id, name], index) => {
      const brand = id.startsWith("brand-")
      const keywords = brand
        ? (commonBrands[id.slice(6)] ?? "")
        : id
            .split("-")
            .map((part) => terms[part])
            .filter(Boolean)
            .join(" ")
      const Icon = lazy<
        ComponentType<{ className?: string; strokeWidth?: number }>
      >(async () => {
        const mod = await load()
        if (!brand) return { default: mod[name] }
        const path = mod.default![index]
        return {
          default: ({ className }: { className?: string }) => (
            <svg
              className={(className ?? "") + " opacity-70 dark:opacity-80"}
              viewBox="-1.5 -1.5 27 27"
              fill="currentColor"
              aria-hidden="true"
            >
              <path d={path} />
            </svg>
          ),
        }
      })
      return { id, label: name, group: brand ? "品牌" : "更多", keywords, Icon }
    })
  )
  .sort(
    (a, b) =>
      Number(b.group === "品牌" && !!b.keywords) -
      Number(a.group === "品牌" && !!a.keywords)
  )

const byName = new Map(extraIcons.map((item) => [item.id, item]))
export default function ExtraIcon({ name }: { name: string }) {
  const Icon = byName.get(name)?.Icon
  return Icon ? (
    <Suspense fallback={null}>
      <Icon className="size-4 shrink-0" />
    </Suspense>
  ) : null
}
