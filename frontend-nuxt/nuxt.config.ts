// fanke 前端(Nuxt 3 + Vue 3,纯静态 SPA)
// 产物:.output/public → 直接由 1Panel/OpenResty 作为静态站点托管。
// SEO 让位于「纯静态部署」;所有数据浏览器端同域 fetch /api/v1(反代到 Go 后端)。
export default defineNuxtConfig({
  ssr: false,
  devtools: { enabled: false },
  compatibilityDate: '2025-01-01',

  modules: ['@element-plus/nuxt'],

  css: [
    '~/assets/css/tokens.css', // 内置 Element Plus 主题令牌(上传主题运行时注入覆盖)
    'element-plus/theme-chalk/dark/css-vars.css', // Element Plus 暗色变量(挂 html.dark)
    '~/assets/css/global.css',
  ],

  // 组件库扁平引用:<PostEditor> / <MediaLibrary> 等,与目录层级无关
  components: [
    { path: '~/components/admin', pathPrefix: false },
    { path: '~/components' },
  ],

  app: {
    head: {
      htmlAttrs: { lang: 'zh-CN' },
      title: 'fanke',
      meta: [
        { charset: 'utf-8' },
        { name: 'viewport', content: 'width=device-width, initial-scale=1' },
      ],
      link: [{ rel: 'icon', href: '/favicon.ico' }],
      script: [
        // 首屏前恢复暗色偏好与缓存的站点主题,避免闪烁。
        // fanke-js 标记让下方关键 CSS 在 body 解析前就隐藏后端注入的 SEO 语义块
        // (无 JS 的爬虫仍可读到它),JS 用户不再先看到一屏无样式蓝链列表。
        {
          children:
            "(()=>{try{const d=document.documentElement;d.classList.add('fanke-js');const t=localStorage.getItem('fanke-theme');const dark=t==='dark'||(!t&&matchMedia('(prefers-color-scheme: dark)').matches);if(dark){d.dataset.theme='dark';d.classList.add('dark')}if(!location.pathname.startsWith('/admin')&&!location.pathname.startsWith('/setup')){const raw=localStorage.getItem('fanke-theme-css-site');if(raw){const c=JSON.parse(raw);if(c&&c.name&&c.css){d.dataset.siteTheme=c.name;const s=document.createElement('style');s.id='runtime-theme-site';s.textContent=c.css;document.head.append(s);const vars=(dark?c.dark:c.light)||{};for(const k in vars)d.style.setProperty(k,vars[k])}}}}catch(e){}})();",
        },
      ],
      style: [
        {
          // 关键首屏 CSS:必须内联在 head,不能等 entry.css 下载完才生效。
          // SEO 块隐藏后用一块与卡片同宽的骨架占位,Vue 挂载替换 #__nuxt 后自动消失。
          children:
            "html{background:#f4f6fb}html[data-theme='dark']{background:#14181f}html.fanke-js .seo-ssr{display:none!important}html.fanke-js #__nuxt:has(>.seo-ssr)::before{content:'';display:block;width:min(1120px,calc(100% - 40px));height:min(56vw,420px);margin:88px auto 0;border-radius:10px;background:linear-gradient(100deg,rgba(127,127,127,.10) 40%,rgba(127,127,127,.18) 50%,rgba(127,127,127,.10) 60%);background-size:200% 100%;animation:fanke-boot-shine 1.4s ease infinite}@keyframes fanke-boot-shine{0%{background-position:100% 50%}100%{background-position:0 50%}}@media (prefers-reduced-motion:reduce){html.fanke-js #__nuxt:has(>.seo-ssr)::before{animation:none}}",
        },
      ],
    },
  },

  runtimeConfig: {
    public: {
      // 生产同域;本地开发可用 NUXT_PUBLIC_API_BASE 覆盖
      apiBase: process.env.NUXT_PUBLIC_API_BASE || '/api/v1',
    },
  },

  router: {
    options: {
      // 分类/标签详情之间切换时只刷新列表,保持当前滚动位置;
      // 其他路由跳转仍然回到顶部(默认行为)。
      scrollBehavior(to, from, savedPosition) {
        if (savedPosition) return savedPosition
        const sameTermPage = /^\/(categories|tags)\/[^/]+$/
        if (
          sameTermPage.test(to.path) &&
          sameTermPage.test(from.path) &&
          to.path.split('/')[1] === from.path.split('/')[1]
        ) {
          return false
        }
        return { top: 0 }
      },
    },
  },

  nitro: {
    // 仅开发模式生效:把 API/本地上传目录/缩图接口代理到后端
    devProxy: {
      '/api': { target: process.env.API_PROXY_TARGET || 'http://127.0.0.1:8081', changeOrigin: true },
      '/uploads': { target: process.env.API_PROXY_TARGET || 'http://127.0.0.1:8081', changeOrigin: true },
      '/img': { target: process.env.API_PROXY_TARGET || 'http://127.0.0.1:8081', changeOrigin: true },
    },
  },
})
