export type PageBlockType =
  | 'container'
  | 'columns'
  | 'heading'
  | 'paragraph'
  | 'button'
  | 'link'
  | 'image'
  | 'richtext'
  | 'video'
  | 'faq'
  | 'spacer'
  | 'hero'
  | 'split'
  | 'cards'
  | 'gallery'
  | 'cta'
  | 'plugin_node'

export type PresetKey = 'preset-hero' | 'preset-split' | 'preset-cards'

export interface PageBlockStyle {
  // 排版
  fontSize?: number
  fontWeight?: '' | '400' | '500' | '600' | '700'
  lineHeight?: number
  letterSpacing?: number
  align?: '' | 'left' | 'center' | 'right' | 'justify'
  textColor?: string

  // 尺寸与间距
  maxWidth?: '' | '100%' | '1120px' | '960px' | '800px' | '640px'
  paddingY?: 'none' | 'sm' | 'md' | 'lg'
  paddingTop?: number
  paddingBottom?: number
  paddingLeft?: number
  paddingRight?: number
  marginTop?: number
  marginBottom?: number

  // 背景与边框
  bgColor?: string
  bgImage?: string
  bgSize?: '' | 'cover' | 'contain'
  borderWidth?: number
  borderStyle?: '' | 'none' | 'solid' | 'dashed' | 'dotted'
  borderColor?: string
  radius?: 'none' | 'sm' | 'md' | 'lg'
  borderRadius?: number

  // 视觉效果
  shadow?: '' | 'none' | 'sm' | 'md' | 'lg'
  opacity?: number
}

export interface PageBlock {
  id: string
  type: PageBlockType
  data: Record<string, any>
  style?: PageBlockStyle
  children?: PageBlock[]
  slots?: PageBlock[][]
}

export interface PageLayoutTheme {
  maxWidth: '880px' | '1040px' | '1120px' | '1280px' | '100%'
  bgColor: string
}

export interface PageLayoutDoc {
  version: number
  theme: PageLayoutTheme
  blocks: PageBlock[]
}

export interface BlockCatalogItem {
  type: PageBlockType
  label: string
  category: '基础元素' | '自由布局' | '兼容区块'
  icon: string
  desc: string
}

export const BLOCK_CATALOG: BlockCatalogItem[] = [
  { type: 'heading', label: '标题', category: '基础元素', icon: 'H', desc: 'H1-H5 章节标题与眉标' },
  { type: 'paragraph', label: '段落文字', category: '基础元素', icon: 'P', desc: '纯正文段落、行距与字重' },
  { type: 'button', label: '按钮', category: '基础元素', icon: 'BTN', desc: '单按钮/多按钮组，可调配色尺寸' },
  { type: 'link', label: '文字链接', category: '基础元素', icon: '🔗', desc: '横排/竖排文字超链接组' },
  { type: 'image', label: '图片', category: '基础元素', icon: '🖼', desc: '媒体库选图、比例、阴影与跳转' },
  { type: 'richtext', label: '富文本块', category: '基础元素', icon: '¶', desc: '带清单、引用与格式的正文块' },
  { type: 'video', label: '视频', category: '基础元素', icon: '▶', desc: '嵌入式视频播放与封面设置' },
  { type: 'faq', label: '折叠问答', category: '基础元素', icon: '？', desc: '可点击展开/收起的问答列表' },
  { type: 'spacer', label: '间距/分割线', category: '基础元素', icon: '—', desc: '控制留白与虚实分割线' },
  { type: 'container', label: '自由容器', category: '自由布局', icon: '▢', desc: '可嵌套任意元素的弹性盒子' },
  { type: 'columns', label: '多列分栏', category: '自由布局', icon: '◫', desc: '2/3/4 栏布局，每栏自由拖放' },
]

export interface CompositePresetDef {
  key: PresetKey
  label: string
  icon: string
  desc: string
}

export const COMPOSITE_PRESETS: CompositePresetDef[] = [
  { key: 'preset-hero', label: '首屏海报组合', icon: '🌄', desc: '容器(标题+段落+按钮)，均可拆拖' },
  { key: 'preset-split', label: '图文双栏组合', icon: '◧', desc: '两栏分栏(左图+右文按钮)，可互换' },
  { key: 'preset-cards', label: '三栏亮点组合', icon: '▦', desc: '三栏分栏(图+标题+段+链)，可改' },
]

export function newBlockId(): string {
  return 'blk-' + Math.random().toString(36).slice(2, 8) + Date.now().toString(36).slice(-4)
}

export function createBlock(type: PageBlockType): PageBlock {
  const id = newBlockId()
  switch (type) {
    case 'container':
      return {
        id,
        type,
        data: {
          direction: 'column',
          gap: 16,
          alignItems: 'stretch',
          justifyContent: 'flex-start',
        },
        style: { paddingTop: 24, paddingBottom: 24, paddingLeft: 24, paddingRight: 24, bgColor: '#faf8f4', borderRadius: 12 },
        children: [],
      }
    case 'columns':
      return {
        id,
        type,
        data: {
          columns: 2,
          ratio: 'equal',
          gap: 24,
          verticalAlign: 'stretch',
        },
        style: { paddingTop: 12, paddingBottom: 12 },
        slots: [[], []],
      }
    case 'heading':
      return {
        id,
        type,
        data: {
          eyebrow: '',
          title: '在这里输入标题文字',
          subtitle: '',
          level: 'h2',
          divider: false,
        },
        style: { paddingTop: 6, paddingBottom: 6, align: 'left' },
      }
    case 'paragraph':
      return {
        id,
        type,
        data: {
          html: '<p>这是一段正文文字。您可以直接在右侧编辑文字内容，也可以调节字号、行高、字色、对齐方式和内外边距。</p>',
          indent: false,
        },
        style: { fontSize: 16, lineHeight: 1.85, paddingTop: 4, paddingBottom: 4, align: 'left' },
      }
    case 'button':
      return {
        id,
        type,
        data: {
          items: [
            { text: '立即点击', href: '/posts', variant: 'primary', size: 'md', newTab: false, bgColor: '', textColor: '' },
          ],
          gap: 12,
        },
        style: { paddingTop: 8, paddingBottom: 8, align: 'left' },
      }
    case 'link':
      return {
        id,
        type,
        data: {
          layout: 'row',
          underline: true,
          showArrow: true,
          gap: 18,
          items: [
            { label: '查看更多详情', href: '/posts', newTab: false },
          ],
        },
        style: { fontSize: 15, paddingTop: 4, paddingBottom: 4, align: 'left' },
      }
    case 'richtext':
      return {
        id,
        type,
        data: {
          html: '<p>可视化富文本模块，支持标题、清单、引用、加粗与超链接，适合较长的复合段落内容。</p>',
        },
        style: { paddingTop: 6, paddingBottom: 6, align: 'left' },
      }
    case 'image':
      return {
        id,
        type,
        data: {
          src: '',
          alt: '',
          caption: '',
          href: '',
          newTab: false,
          widthMode: 'full',
          aspectRatio: 'auto',
          objectFit: 'cover',
          shadow: true,
        },
        style: { paddingTop: 6, paddingBottom: 6, align: 'center', borderRadius: 12 },
      }
    case 'video':
      return {
        id,
        type,
        data: {
          src: '',
          poster: '',
          caption: '',
          aspectRatio: '16/9',
          autoplay: false,
          loop: false,
        },
        style: { paddingTop: 8, paddingBottom: 8, borderRadius: 12 },
      }
    case 'faq':
      return {
        id,
        type,
        data: {
          heading: '常见问题解答',
          defaultOpenFirst: true,
          items: [
            { question: '如何订阅或关注专栏更新？', answer: '<p>点击页面中的专栏入口或前往文章列表页即可浏览最新归档与专题内容。</p>' },
            { question: '文章与专题内容支持哪些设备阅读？', answer: '<p>所有公开文章、长文专题与图文内容均适配桌面端与移动端浏览器阅读。</p>' },
          ],
        },
        style: { paddingTop: 12, paddingBottom: 12 },
      }
    case 'spacer':
      return {
        id,
        type,
        data: {
          height: 32,
          showLine: true,
          lineStyle: 'solid',
          lineWidth: 1,
          lineColor: '#d9d3c7',
          lineLength: 100,
        },
        style: { paddingTop: 0, paddingBottom: 0 },
      }
    case 'hero':
      return {
        id,
        type,
        data: {
          eyebrow: '专题推荐',
          title: '在这里填写醒目的页面主标题',
          subtitle: '简明阐述本次活动、课程或核心价值。',
          bgImage: '',
          overlayOpacity: 45,
          minHeight: '380px',
          ctaText: '立即了解',
          ctaHref: '/shop',
          secondaryText: '',
          secondaryHref: '',
        },
        style: { bgColor: '#2c2520', textColor: '#ffffff', paddingY: 'lg', align: 'center', borderRadius: 16 },
      }
    case 'split':
      return {
        id,
        type,
        data: {
          imagePosition: 'left',
          image: '',
          imageAlt: '',
          eyebrow: '核心亮点',
          title: '图文双栏介绍模块',
          html: '<p>展示图片并清晰讲述背景故事或服务细节。</p>',
          ctaText: '查看详情',
          ctaHref: '',
        },
        style: { bgColor: '#faf8f4', paddingY: 'md', borderRadius: 12 },
      }
    case 'cards':
      return {
        id,
        type,
        data: {
          columns: 3,
          items: [
            { title: '亮点一', description: '简洁说明第一个核心特色。', image: '', badge: '推荐', ctaText: '了解更多', href: '' },
            { title: '亮点二', description: '简洁说明第二个核心特色。', image: '', badge: '', ctaText: '了解更多', href: '' },
            { title: '亮点三', description: '简洁说明第三个核心特色。', image: '', badge: '', ctaText: '了解更多', href: '' },
          ],
        },
        style: { paddingY: 'md' },
      }
    case 'gallery':
      return {
        id,
        type,
        data: {
          columns: 3,
          items: [
            { src: '', alt: '展示图 1', caption: '图片说明 1' },
            { src: '', alt: '展示图 2', caption: '图片说明 2' },
            { src: '', alt: '展示图 3', caption: '图片说明 3' },
          ],
        },
        style: { paddingY: 'md' },
      }
    case 'cta':
      return {
        id,
        type,
        data: {
          title: '准备好开启下一段旅程了吗？',
          subtitle: '立即加入会员或浏览精选商品。',
          ctaText: '立即前往',
          ctaHref: '/shop',
        },
        style: { bgColor: '#2b241d', textColor: '#ffffff', paddingY: 'lg', align: 'center', borderRadius: 16 },
      }
    case 'plugin_node':
      return {
        id,
        type,
        data: {
          tag: '',
          attrs: {},
          caption: '',
        },
        style: { paddingTop: 6, paddingBottom: 6, align: 'center' },
      }
  }
}

export function createCompositePresetNode(key: PresetKey): PageBlock {
  if (key === 'preset-hero') {
    const box = createBlock('container')
    box.style = {
      bgColor: '#2c2520',
      textColor: '#ffffff',
      paddingTop: 56,
      paddingBottom: 56,
      paddingLeft: 32,
      paddingRight: 32,
      borderRadius: 16,
      align: 'center',
    }
    const h = createBlock('heading')
    h.data = { eyebrow: '专题推荐', title: '在这里填写醒目的页面主标题', subtitle: '', level: 'h1', divider: false }
    h.style = { align: 'center', textColor: '#ffffff', paddingTop: 0, paddingBottom: 0 }
    const p = createBlock('paragraph')
    p.data = { html: '<p>这是一段可以独立编辑、拖动或删改的横幅导语说明，所有子元素都可以任意调整位置。</p>' }
    p.style = { fontSize: 17, align: 'center', textColor: '#f3ede3', maxWidth: '640px', paddingTop: 4, paddingBottom: 8 }
    const btn = createBlock('button')
    btn.data.items = [
      { text: '立即了解', href: '/shop', variant: 'primary', size: 'lg', newTab: false, bgColor: '#c89d54', textColor: '#1c1610' },
      { text: '浏览更多', href: '/posts', variant: 'outline', size: 'lg', newTab: false, bgColor: '', textColor: '#ffffff' },
    ]
    btn.style = { align: 'center', paddingTop: 8, paddingBottom: 0 }
    box.children = [h, p, btn]
    return box
  }

  if (key === 'preset-split') {
    const cols = createBlock('columns')
    cols.data = { columns: 2, ratio: 'equal', gap: 28, verticalAlign: 'center' }
    cols.style = { bgColor: '#faf8f4', paddingTop: 28, paddingBottom: 28, paddingLeft: 28, paddingRight: 28, borderRadius: 14 }
    const img = createBlock('image')
    img.style = { paddingTop: 0, paddingBottom: 0, borderRadius: 12 }
    const h = createBlock('heading')
    h.data = { eyebrow: '核心亮点', title: '左图右文自由组合区', subtitle: '', level: 'h2', divider: false }
    h.style = { align: 'left', paddingTop: 0, paddingBottom: 4 }
    const p = createBlock('paragraph')
    p.data = { html: '<p>此组合内部完全由基础组件拼装而成，您可以随时把文字拖到左侧、把按钮拖出外层或任意增加图片。</p>' }
    const btn = createBlock('button')
    btn.data.items = [{ text: '查看详情', href: '/shop', variant: 'primary', size: 'md', newTab: false, bgColor: '', textColor: '' }]
    cols.slots = [[img], [h, p, btn]]
    return cols
  }

  const cols = createBlock('columns')
  cols.data = { columns: 3, ratio: 'equal', gap: 20, verticalAlign: 'stretch' }
  cols.slots = [1, 2, 3].map((idx) => {
    const cardBox = createBlock('container')
    cardBox.data = { direction: 'column', gap: 10, alignItems: 'stretch', justifyContent: 'flex-start' }
    cardBox.style = {
      bgColor: '#ffffff',
      borderWidth: 1,
      borderStyle: 'solid',
      borderColor: '#e5dfd5',
      borderRadius: 14,
      paddingTop: 18,
      paddingBottom: 18,
      paddingLeft: 18,
      paddingRight: 18,
      shadow: 'sm',
    }
    const img = createBlock('image')
    img.style = { paddingTop: 0, paddingBottom: 4, borderRadius: 10 }
    const h = createBlock('heading')
    h.data = { eyebrow: '', title: `精选亮点 ${idx}`, subtitle: '', level: 'h3', divider: false }
    h.style = { paddingTop: 0, paddingBottom: 0, align: 'left' }
    const p = createBlock('paragraph')
    p.data = { html: '<p>可自由拖拽或删除里面的任意图片、段落和链接元素。</p>' }
    p.style = { fontSize: 14.5, paddingTop: 0, paddingBottom: 0 }
    const lnk = createBlock('link')
    lnk.data.items = [{ label: '了解更多', href: '/shop', newTab: false }]
    cardBox.children = [img, h, p, lnk]
    return [cardBox]
  })
  return cols
}

export function createEmptyLayout(): PageLayoutDoc {
  return {
    version: 1,
    theme: {
      maxWidth: '1120px',
      bgColor: '',
    },
    blocks: [],
  }
}

function normalizeBlockNode(raw: any, prefix: string): PageBlock {
  const type = (raw?.type || 'paragraph') as PageBlockType
  const node: PageBlock = {
    id: String(raw?.id || `${prefix}-${Math.random().toString(36).slice(2, 6)}`),
    type,
    data: raw?.data && typeof raw.data === 'object' ? { ...raw.data } : {},
    style: raw?.style && typeof raw.style === 'object' ? { ...raw.style } : {},
  }
  if (type === 'container') {
    node.children = Array.isArray(raw?.children)
      ? raw.children.map((ch: any, idx: number) => normalizeBlockNode(ch, `${node.id}-c${idx + 1}`))
      : []
  }
  if (type === 'columns') {
    const colCount = Math.max(2, Math.min(4, Number(node.data?.columns || raw?.slots?.length || 2)))
    const rawSlots = Array.isArray(raw?.slots) ? raw.slots : []
    node.slots = Array.from({ length: colCount }, (_, colIdx) =>
      Array.isArray(rawSlots[colIdx])
        ? rawSlots[colIdx].map((ch: any, idx: number) => normalizeBlockNode(ch, `${node.id}-s${colIdx}-${idx + 1}`))
        : [],
    )
  }
  return node
}

export function normalizeLayoutDoc(raw: any): PageLayoutDoc {
  if (!raw || typeof raw !== 'object') return createEmptyLayout()
  const blocks: PageBlock[] = Array.isArray(raw.blocks)
    ? raw.blocks.map((b: any, idx: number) => normalizeBlockNode(b, `blk-${idx + 1}`))
    : []
  return {
    version: Number(raw.version || 1),
    theme: {
      maxWidth: raw.theme?.maxWidth || '1120px',
      bgColor: raw.theme?.bgColor || '',
    },
    blocks,
  }
}

const PADDING_Y_FALLBACK: Record<string, number> = {
  none: 0,
  sm: 12,
  md: 22,
  lg: 38,
}

const RADIUS_FALLBACK: Record<string, number> = {
  none: 0,
  sm: 6,
  md: 12,
  lg: 18,
}

const SHADOW_MAP: Record<string, string> = {
  none: 'none',
  sm: '0 4px 14px rgba(24, 20, 16, 0.06)',
  md: '0 10px 28px rgba(24, 20, 16, 0.10)',
  lg: '0 18px 44px rgba(24, 20, 16, 0.16)',
}

/**
 * 统一把区块 `style` 转成内联 CSS，保证搭建器画布与前台纯 Vue 页面完全一致。
 */
export function computeSectionStyle(style?: PageBlockStyle): Record<string, string> {
  const s = style || {}
  const css: Record<string, string> = {}

  // 排版
  if (typeof s.fontSize === 'number' && s.fontSize > 0) css.fontSize = `${s.fontSize}px`
  if (s.fontWeight) css.fontWeight = s.fontWeight
  if (typeof s.lineHeight === 'number' && s.lineHeight > 0) css.lineHeight = String(s.lineHeight)
  if (typeof s.letterSpacing === 'number') css.letterSpacing = `${s.letterSpacing}px`
  if (s.align) css.textAlign = s.align
  if (s.textColor) css.color = s.textColor

  // 尺寸与内边距
  if (s.maxWidth && s.maxWidth !== '100%') {
    css.maxWidth = s.maxWidth
    css.marginInline = 'auto'
  }
  const pyFallback = s.paddingY ? PADDING_Y_FALLBACK[s.paddingY] : undefined
  if (typeof s.paddingTop === 'number') css.paddingTop = `${s.paddingTop}px`
  else if (pyFallback !== undefined) css.paddingTop = `${pyFallback}px`

  if (typeof s.paddingBottom === 'number') css.paddingBottom = `${s.paddingBottom}px`
  else if (pyFallback !== undefined) css.paddingBottom = `${pyFallback}px`

  if (typeof s.paddingLeft === 'number') css.paddingLeft = `${s.paddingLeft}px`
  else if (s.bgColor || s.bgImage || (s.borderWidth && s.borderWidth > 0)) css.paddingLeft = '22px'

  if (typeof s.paddingRight === 'number') css.paddingRight = `${s.paddingRight}px`
  else if (s.bgColor || s.bgImage || (s.borderWidth && s.borderWidth > 0)) css.paddingRight = '22px'

  if (typeof s.marginTop === 'number') css.marginTop = `${s.marginTop}px`
  if (typeof s.marginBottom === 'number') css.marginBottom = `${s.marginBottom}px`

  // 背景与边框
  if (s.bgColor) css.backgroundColor = s.bgColor
  if (s.bgImage) {
    css.backgroundImage = `url("${String(s.bgImage).replace(/"/g, '\\"')}")`
    css.backgroundPosition = 'center'
    css.backgroundRepeat = 'no-repeat'
    css.backgroundSize = s.bgSize || 'cover'
  }
  if (typeof s.borderWidth === 'number' && s.borderWidth > 0 && s.borderStyle !== 'none') {
    css.border = `${s.borderWidth}px ${s.borderStyle || 'solid'} ${s.borderColor || '#dcdfe6'}`
  }
  if (typeof s.borderRadius === 'number') {
    css.borderRadius = `${s.borderRadius}px`
  } else if (s.radius && RADIUS_FALLBACK[s.radius] !== undefined) {
    css.borderRadius = `${RADIUS_FALLBACK[s.radius]}px`
  }

  // 视觉效果
  if (s.shadow && SHADOW_MAP[s.shadow]) css.boxShadow = SHADOW_MAP[s.shadow]
  if (typeof s.opacity === 'number' && s.opacity > 0 && s.opacity < 100) {
    css.opacity = String(s.opacity / 100)
  }

  return css
}

export interface PageTemplateDef {
  key: string
  name: string
  desc: string
  build: () => PageLayoutDoc
}

export const PAGE_TEMPLATES: PageTemplateDef[] = [
  {
    key: 'event',
    name: '活动专题页（全可拆组合）',
    desc: '首屏容器 + 图文两栏 + 三栏亮点 + 折叠问答 + 底部号召',
    build: () => {
      const hero = createCompositePresetNode('preset-hero')
      const split = createCompositePresetNode('preset-split')
      const heading = createBlock('heading')
      heading.data = { eyebrow: 'HIGHLIGHTS', title: '活动三大核心亮点', subtitle: '以下任意模块与内部文字图片均支持独立拖拽重组', level: 'h2', divider: true }
      heading.style = { align: 'center', paddingTop: 12, paddingBottom: 4 }
      const cards = createCompositePresetNode('preset-cards')
      const faq = createBlock('faq')
      return { version: 1, theme: { maxWidth: '1120px', bgColor: '' }, blocks: [hero, split, heading, cards, faq] }
    },
  },
  {
    key: 'course',
    name: '课程 / 服务介绍页',
    desc: '标题 + 图文双栏 + 视频介绍 + 常见问题',
    build: () => {
      const heading = createBlock('heading')
      heading.data = { eyebrow: 'COURSE OVERVIEW', title: '系统化课程与进阶指南', subtitle: '每处元素都能通过右键或拖拽自由修改', level: 'h2', divider: true }
      heading.style = { align: 'center', paddingTop: 8, paddingBottom: 8 }
      const split = createCompositePresetNode('preset-split')
      const video = createBlock('video')
      const faq = createBlock('faq')
      return { version: 1, theme: { maxWidth: '1040px', bgColor: '' }, blocks: [heading, split, video, faq] }
    },
  },
  {
    key: 'blank-columns',
    name: '自由两栏空白起步',
    desc: '标题 + 段落 + 空两栏容器 + 按钮组',
    build: () => {
      const heading = createBlock('heading')
      const p = createBlock('paragraph')
      const cols = createBlock('columns')
      const btn = createBlock('button')
      return { version: 1, theme: { maxWidth: '1120px', bgColor: '' }, blocks: [heading, p, cols, btn] }
    },
  },
]
