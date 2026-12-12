<template>
  <aside class="cp-inspector">
    <div v-if="!block" class="cp-inspector__panel">
      <h3 class="cp-inspector__title">页面整体设置</h3>
      <p class="cp-inspector__hint">点击或右击画布任意元素即可编辑内容、自由拖拽嵌套或调整细节样式。</p>
      <el-form label-position="top" size="small">
        <el-form-item label="内容区域最大宽度">
          <el-select :model-value="theme.maxWidth" style="width: 100%" @update:model-value="setTheme('maxWidth', $event)">
            <el-option label="文章精致窄版 (880px)" value="880px" />
            <el-option label="课程标准宽版 (1040px)" value="1040px" />
            <el-option label="全站常规宽版 (1120px)" value="1120px" />
            <el-option label="宽屏展示 (1280px)" value="1280px" />
            <el-option label="铺满全宽 (100%)" value="100%" />
          </el-select>
        </el-form-item>
        <el-form-item label="页面背景色（留空透明）">
          <div class="cp-color-row">
            <el-color-picker :model-value="theme.bgColor" show-alpha @update:model-value="setTheme('bgColor', $event || '')" />
            <el-button v-if="theme.bgColor" size="small" text @click="setTheme('bgColor', '')">重置</el-button>
          </div>
        </el-form-item>
      </el-form>
    </div>

    <div v-else class="cp-inspector__panel">
      <div class="cp-inspector__head">
        <h3 class="cp-inspector__title">{{ blockLabel }}</h3>
        <el-button size="small" text @click="$emit('deselect')">页面设置</el-button>
      </div>

      <el-tabs v-model="activeTab" class="cp-inspector__tabs">
        <!-- 内容设置 -->
        <el-tab-pane label="内容设置" name="content">
          <el-form label-position="top" size="small">
            <!-- 自由容器 -->
            <template v-if="block.type === 'container'">
              <el-form-item label="子元素排布方向">
                <el-radio-group :model-value="d.direction || 'column'" @update:model-value="setData('direction', $event)">
                  <el-radio-button value="column">纵向堆叠</el-radio-button>
                  <el-radio-button value="row">横向换行</el-radio-button>
                </el-radio-group>
              </el-form-item>
              <el-form-item label="内部元素间距（px）">
                <el-slider :model-value="Number(d.gap ?? 14)" :min="0" :max="64" show-input @update:model-value="setData('gap', $event)" />
              </el-form-item>
              <el-form-item label="交叉轴对齐">
                <el-select :model-value="d.alignItems || 'stretch'" style="width: 100%" @update:model-value="setData('alignItems', $event)">
                  <el-option label="拉伸铺满" value="stretch" />
                  <el-option label="起点对齐" value="flex-start" />
                  <el-option label="居中对齐" value="center" />
                  <el-option label="终点对齐" value="flex-end" />
                </el-select>
              </el-form-item>
              <el-form-item v-if="d.direction === 'row'" label="主轴水平分布">
                <el-select :model-value="d.justifyContent || 'flex-start'" style="width: 100%" @update:model-value="setData('justifyContent', $event)">
                  <el-option label="靠左排列" value="flex-start" />
                  <el-option label="水平居中" value="center" />
                  <el-option label="靠右排列" value="flex-end" />
                  <el-option label="两端对齐" value="space-between" />
                </el-select>
              </el-form-item>
            </template>

            <!-- 多列分栏 -->
            <template v-else-if="block.type === 'columns'">
              <el-form-item label="分栏数量">
                <el-radio-group :model-value="Number(d.columns || 2)" @update:model-value="changeColumnsCount($event)">
                  <el-radio-button :value="2">2 栏</el-radio-button>
                  <el-radio-button :value="3">3 栏</el-radio-button>
                  <el-radio-button :value="4">4 栏</el-radio-button>
                </el-radio-group>
              </el-form-item>
              <el-form-item v-if="Number(d.columns || 2) === 2" label="两栏宽度比例">
                <el-radio-group :model-value="d.ratio || 'equal'" @update:model-value="setData('ratio', $event)">
                  <el-radio-button value="equal">1 : 1 均分</el-radio-button>
                  <el-radio-button value="1-2">1 : 2 左窄右宽</el-radio-button>
                  <el-radio-button value="2-1">2 : 1 左宽右窄</el-radio-button>
                </el-radio-group>
              </el-form-item>
              <el-form-item v-else-if="Number(d.columns || 2) === 3" label="三栏宽度比例">
                <el-radio-group :model-value="d.ratio || 'equal'" @update:model-value="setData('ratio', $event)">
                  <el-radio-button value="equal">1 : 1 : 1 均分</el-radio-button>
                  <el-radio-button value="1-2-1">1 : 2 : 1 中宽</el-radio-button>
                </el-radio-group>
              </el-form-item>
              <el-form-item label="栏间距（px）">
                <el-slider :model-value="Number(d.gap ?? 24)" :min="0" :max="64" show-input @update:model-value="setData('gap', $event)" />
              </el-form-item>
              <el-form-item label="垂直对齐">
                <el-select :model-value="d.verticalAlign || 'stretch'" style="width: 100%" @update:model-value="setData('verticalAlign', $event)">
                  <el-option label="等高拉伸" value="stretch" />
                  <el-option label="顶部对齐" value="start" />
                  <el-option label="垂直居中" value="center" />
                  <el-option label="底部对齐" value="end" />
                </el-select>
              </el-form-item>
            </template>

            <!-- 标题 -->
            <template v-else-if="block.type === 'heading'">
              <el-form-item label="眉标（可选）">
                <el-input :model-value="d.eyebrow" @update:model-value="setData('eyebrow', $event)" />
              </el-form-item>
              <el-form-item label="标题文字">
                <el-input :model-value="d.title" @update:model-value="setData('title', $event)" />
              </el-form-item>
              <el-form-item label="副标题说明（可选）">
                <el-input :model-value="d.subtitle" type="textarea" :rows="2" @update:model-value="setData('subtitle', $event)" />
              </el-form-item>
              <el-form-item label="HTML 标签层级">
                <el-radio-group :model-value="d.level || 'h2'" @update:model-value="setData('level', $event)">
                  <el-radio-button value="h1">H1</el-radio-button>
                  <el-radio-button value="h2">H2</el-radio-button>
                  <el-radio-button value="h3">H3</el-radio-button>
                  <el-radio-button value="h4">H4</el-radio-button>
                  <el-radio-button value="h5">H5</el-radio-button>
                </el-radio-group>
              </el-form-item>
              <el-form-item label="显示金色装饰短线">
                <el-switch :model-value="Boolean(d.divider)" @update:model-value="setData('divider', $event)" />
              </el-form-item>
            </template>

            <!-- 段落 / 富文本 -->
            <template v-else-if="block.type === 'paragraph' || block.type === 'richtext'">
              <el-form-item :label="block.type === 'paragraph' ? '段落内容编辑' : '可视化富文本编辑'">
                <MiniVisualTextEditor :model-value="d.html || ''" @update:model-value="setData('html', $event)" />
              </el-form-item>
              <el-form-item v-if="block.type === 'paragraph'" label="段落首行缩进（2 字符）">
                <el-switch :model-value="Boolean(d.indent)" @update:model-value="setData('indent', $event)" />
              </el-form-item>
            </template>

            <!-- 按钮组 -->
            <template v-else-if="block.type === 'button'">
              <el-form-item label="按钮间距（px）">
                <el-slider :model-value="Number(d.gap ?? 12)" :min="4" :max="40" @update:model-value="setData('gap', $event)" />
              </el-form-item>
              <div class="cp-sublist">
                <div class="cp-sublist__head">
                  <span>按钮列表（{{ (d.items || []).length }}）</span>
                  <el-button size="small" type="primary" plain @click="addButtonItem">+ 添加按钮</el-button>
                </div>
                <div v-for="(item, idx) in (d.items || [])" :key="idx" class="cp-subcard">
                  <div class="cp-subcard__bar">
                    <span>按钮 {{ idx + 1 }}</span>
                    <div>
                      <el-button size="small" text :disabled="idx === 0" @click="moveSubItem('items', idx, -1)">上移</el-button>
                      <el-button size="small" text :disabled="idx === d.items.length - 1" @click="moveSubItem('items', idx, 1)">下移</el-button>
                      <el-button size="small" text type="danger" :disabled="(d.items || []).length <= 1" @click="removeSubItem('items', idx)">删</el-button>
                    </div>
                  </div>
                  <el-input v-model="item.text" placeholder="按钮文字" @input="emitBlock" />
                  <el-input v-model="item.href" placeholder="跳转地址（如 /shop 或 https://...）" style="margin-top: 6px" @input="emitBlock" />
                  <div class="cp-row-2" style="margin-top: 6px">
                    <el-select v-model="item.variant" style="width: 100%" @change="emitBlock">
                      <el-option label="金色主按钮" value="primary" />
                      <el-option label="深棕按钮" value="dark" />
                      <el-option label="描边按钮" value="outline" />
                      <el-option label="米白柔按钮" value="soft" />
                    </el-select>
                    <el-select v-model="item.size" style="width: 100%" @change="emitBlock">
                      <el-option label="小尺寸" value="sm" />
                      <el-option label="标准尺寸" value="md" />
                      <el-option label="大号突出" value="lg" />
                    </el-select>
                  </div>
                  <div class="cp-row-2" style="margin-top: 6px; align-items: center">
                    <div class="cp-color-row">
                      <span class="cp-mini-lbl">底色</span>
                      <el-color-picker v-model="item.bgColor" show-alpha @change="emitBlock" />
                    </div>
                    <div class="cp-color-row">
                      <span class="cp-mini-lbl">字色</span>
                      <el-color-picker v-model="item.textColor" @change="emitBlock" />
                    </div>
                  </div>
                  <div style="margin-top: 6px">
                    <el-checkbox v-model="item.newTab" @change="emitBlock">新窗口打开链接</el-checkbox>
                  </div>
                </div>
              </div>
            </template>

            <!-- 文字链接组 -->
            <template v-else-if="block.type === 'link'">
              <el-form-item label="排列方向">
                <el-radio-group :model-value="d.layout || 'row'" @update:model-value="setData('layout', $event)">
                  <el-radio-button value="row">横向并排</el-radio-button>
                  <el-radio-button value="column">纵向清单</el-radio-button>
                </el-radio-group>
              </el-form-item>
              <el-form-item label="链接样式选项">
                <el-checkbox :model-value="d.underline !== false" @update:model-value="setData('underline', $event)">显示下划线</el-checkbox>
                <el-checkbox :model-value="d.showArrow !== false" @update:model-value="setData('showArrow', $event)">尾部箭头 →</el-checkbox>
              </el-form-item>
              <el-form-item label="链接间距（px）">
                <el-slider :model-value="Number(d.gap ?? 16)" :min="4" :max="40" @update:model-value="setData('gap', $event)" />
              </el-form-item>
              <div class="cp-sublist">
                <div class="cp-sublist__head">
                  <span>链接条目（{{ (d.items || []).length }}）</span>
                  <el-button size="small" type="primary" plain @click="addLinkItem">+ 添加链接</el-button>
                </div>
                <div v-for="(item, idx) in (d.items || [])" :key="idx" class="cp-subcard">
                  <div class="cp-subcard__bar">
                    <span>链接 {{ idx + 1 }}</span>
                    <el-button size="small" text type="danger" :disabled="(d.items || []).length <= 1" @click="removeSubItem('items', idx)">删</el-button>
                  </div>
                  <el-input v-model="item.label" placeholder="链接文本" @input="emitBlock" />
                  <el-input v-model="item.href" placeholder="跳转地址（/posts 或 https://...）" style="margin-top: 6px" @input="emitBlock" />
                  <el-checkbox v-model="item.newTab" style="margin-top: 4px" @change="emitBlock">新窗口打开</el-checkbox>
                </div>
              </div>
            </template>

            <!-- 图片 -->
            <template v-else-if="block.type === 'image'">
              <el-form-item label="选择图片">
                <MediaPickerField :model-value="d.src || ''" @update:model-value="setData('src', $event)" />
              </el-form-item>
              <el-form-item label="宽度模式">
                <el-select :model-value="d.widthMode || 'full'" style="width: 100%" @update:model-value="setData('widthMode', $event)">
                  <el-option label="铺满容器 (100%)" value="full" />
                  <el-option label="适中宽图 (840px)" value="wide" />
                  <el-option label="精致插图 (560px)" value="compact" />
                  <el-option label="小图图标 (320px)" value="small" />
                </el-select>
              </el-form-item>
              <el-form-item label="裁剪比例">
                <el-select :model-value="d.aspectRatio || 'auto'" style="width: 100%" @update:model-value="setData('aspectRatio', $event)">
                  <el-option label="按原图比例" value="auto" />
                  <el-option label="横版 16:9" value="16 / 9" />
                  <el-option label="常规 4:3" value="4 / 3" />
                  <el-option label="正方形 1:1" value="1 / 1" />
                </el-select>
              </el-form-item>
              <el-form-item label="图片替代文本 (Alt)">
                <el-input :model-value="d.alt" @update:model-value="setData('alt', $event)" />
              </el-form-item>
              <el-form-item label="图片下方说明">
                <el-input :model-value="d.caption" @update:model-value="setData('caption', $event)" />
              </el-form-item>
              <el-form-item label="点击图片跳转地址（可选）">
                <el-input :model-value="d.href" placeholder="/shop 或留空" @update:model-value="setData('href', $event)" />
              </el-form-item>
              <el-form-item>
                <el-checkbox :model-value="d.shadow !== false" @update:model-value="setData('shadow', $event)">柔和投影</el-checkbox>
                <el-checkbox v-if="d.href" :model-value="Boolean(d.newTab)" @update:model-value="setData('newTab', $event)">新窗口打开</el-checkbox>
              </el-form-item>
            </template>

            <!-- 视频 -->
            <template v-else-if="block.type === 'video'">
              <el-form-item label="视频文件地址 (.mp4)">
                <el-input :model-value="d.src" placeholder="/media/videos/... 或 https://..." @update:model-value="setData('src', $event)" />
              </el-form-item>
              <el-form-item label="视频封面图（可选）">
                <MediaPickerField :model-value="d.poster || ''" @update:model-value="setData('poster', $event)" />
              </el-form-item>
              <el-form-item label="画面比例">
                <el-select :model-value="d.aspectRatio || '16/9'" style="width: 100%" @update:model-value="setData('aspectRatio', $event)">
                  <el-option label="16:9 宽屏" value="16 / 9" />
                  <el-option label="4:3 标准" value="4 / 3" />
                  <el-option label="1:1 方形" value="1 / 1" />
                </el-select>
              </el-form-item>
              <el-form-item label="视频说明文字">
                <el-input :model-value="d.caption" @update:model-value="setData('caption', $event)" />
              </el-form-item>
              <el-form-item>
                <el-checkbox :model-value="Boolean(d.autoplay)" @update:model-value="setData('autoplay', $event)">静音自动播放</el-checkbox>
                <el-checkbox :model-value="Boolean(d.loop)" @update:model-value="setData('loop', $event)">循环播放</el-checkbox>
              </el-form-item>
            </template>

            <!-- 折叠问答 -->
            <template v-else-if="block.type === 'faq'">
              <el-form-item label="问答区标题">
                <el-input :model-value="d.heading" @update:model-value="setData('heading', $event)" />
              </el-form-item>
              <el-form-item label="默认展开第一题">
                <el-switch :model-value="d.defaultOpenFirst !== false" @update:model-value="setData('defaultOpenFirst', $event)" />
              </el-form-item>
              <div class="cp-sublist">
                <div class="cp-sublist__head">
                  <span>问答条目（{{ (d.items || []).length }}）</span>
                  <el-button size="small" type="primary" plain @click="addFaqItem">+ 添加问题</el-button>
                </div>
                <div v-for="(item, idx) in (d.items || [])" :key="idx" class="cp-subcard">
                  <div class="cp-subcard__bar">
                    <span>问题 {{ idx + 1 }}</span>
                    <div>
                      <el-button size="small" text :disabled="idx === 0" @click="moveSubItem('items', idx, -1)">上移</el-button>
                      <el-button size="small" text :disabled="idx === d.items.length - 1" @click="moveSubItem('items', idx, 1)">下移</el-button>
                      <el-button size="small" text type="danger" @click="removeSubItem('items', idx)">删</el-button>
                    </div>
                  </div>
                  <el-input v-model="item.question" placeholder="问题标题" @input="emitBlock" />
                  <div style="margin-top: 6px">
                    <MiniVisualTextEditor :model-value="item.answer || ''" @update:model-value="(v) => { item.answer = v; emitBlock() }" />
                  </div>
                </div>
              </div>
            </template>

            <!-- 间距与分割线 -->
            <template v-else-if="block.type === 'spacer'">
              <el-form-item label="区域高度（px）">
                <el-slider :model-value="Number(d.height ?? 32)" :min="4" :max="180" show-input @update:model-value="setData('height', $event)" />
              </el-form-item>
              <el-form-item label="显示分割线">
                <el-switch :model-value="Boolean(d.showLine)" @update:model-value="setData('showLine', $event)" />
              </el-form-item>
              <template v-if="d.showLine">
                <el-form-item label="线条样式">
                  <el-radio-group :model-value="d.lineStyle || 'solid'" @update:model-value="setData('lineStyle', $event)">
                    <el-radio-button value="solid">实线</el-radio-button>
                    <el-radio-button value="dashed">虚线</el-radio-button>
                    <el-radio-button value="dotted">点线</el-radio-button>
                  </el-radio-group>
                </el-form-item>
                <el-form-item label="线宽（px）">
                  <el-slider :model-value="Number(d.lineWidth ?? 1)" :min="1" :max="6" @update:model-value="setData('lineWidth', $event)" />
                </el-form-item>
                <el-form-item label="线条长度（%）">
                  <el-slider :model-value="Number(d.lineLength ?? 100)" :min="10" :max="100" @update:model-value="setData('lineLength', $event)" />
                </el-form-item>
                <el-form-item label="线条颜色">
                  <el-color-picker :model-value="d.lineColor || '#d9d3c7'" show-alpha @update:model-value="setData('lineColor', $event || '#d9d3c7')" />
                </el-form-item>
              </template>
            </template>

            <!-- 兼容旧 Hero / Split / Cards / Gallery / CTA -->
            <template v-else-if="block.type === 'hero'">
              <el-form-item label="眉标"><el-input :model-value="d.eyebrow" @update:model-value="setData('eyebrow', $event)" /></el-form-item>
              <el-form-item label="主标题"><el-input :model-value="d.title" @update:model-value="setData('title', $event)" /></el-form-item>
              <el-form-item label="副标题"><el-input :model-value="d.subtitle" type="textarea" :rows="2" @update:model-value="setData('subtitle', $event)" /></el-form-item>
              <el-form-item label="背景大图"><MediaPickerField :model-value="d.bgImage || ''" @update:model-value="setData('bgImage', $event)" /></el-form-item>
              <el-form-item label="主按钮文字"><el-input :model-value="d.ctaText" @update:model-value="setData('ctaText', $event)" /></el-form-item>
              <el-form-item label="主按钮链接"><el-input :model-value="d.ctaHref" @update:model-value="setData('ctaHref', $event)" /></el-form-item>
            </template>

            <template v-else-if="block.type === 'split'">
              <el-form-item label="配图"><MediaPickerField :model-value="d.image || ''" @update:model-value="setData('image', $event)" /></el-form-item>
              <el-form-item label="标题"><el-input :model-value="d.title" @update:model-value="setData('title', $event)" /></el-form-item>
              <el-form-item label="正文"><MiniVisualTextEditor :model-value="d.html || ''" @update:model-value="setData('html', $event)" /></el-form-item>
              <el-form-item label="按钮文字"><el-input :model-value="d.ctaText" @update:model-value="setData('ctaText', $event)" /></el-form-item>
              <el-form-item label="按钮链接"><el-input :model-value="d.ctaHref" @update:model-value="setData('ctaHref', $event)" /></el-form-item>
            </template>

            <template v-else-if="block.type === 'cards' || block.type === 'gallery' || block.type === 'cta'">
              <el-alert type="info" :closable="false" show-icon>
                提示：新版支持使用「多列分栏」与「自由容器」任意拖拽拆改内部元素。如需调整此兼容模块，可直接修改以下基础字段或使用右键重排。
              </el-alert>
              <template v-if="block.type === 'cta'">
                <el-form-item label="标题" style="margin-top: 8px"><el-input :model-value="d.title" @update:model-value="setData('title', $event)" /></el-form-item>
                <el-form-item label="说明"><el-input :model-value="d.subtitle" @update:model-value="setData('subtitle', $event)" /></el-form-item>
                <el-form-item label="按钮"><el-input :model-value="d.ctaText" @update:model-value="setData('ctaText', $event)" /></el-form-item>
                <el-form-item label="链接"><el-input :model-value="d.ctaHref" @update:model-value="setData('ctaHref', $event)" /></el-form-item>
              </template>
            </template>

            <template v-else-if="block.type === 'plugin_node'">
              <!-- fanke-code 专用属性面板：直接读写 attrs/caption，支持自动检测语言与按规则格式化 -->
              <template v-if="String(d.tag || '').toLowerCase() === 'fanke-code'">
                <el-form-item label="插件节点">
                  <div style="display: flex; align-items: center; justify-content: space-between; width: 100%; gap: 6px; flex-wrap: wrap">
                    <el-tag size="small" type="primary" effect="plain">高亮代码块</el-tag>
                    <div style="display: flex; gap: 6px">
                      <el-button size="small" @click="detectBuilderCodeLang">🔍 检测语言</el-button>
                      <el-button size="small" type="primary" plain @click="formatBuilderCode">✨ 格式化</el-button>
                    </div>
                  </div>
                </el-form-item>
                <el-form-item label="编程语言">
                  <el-select
                    :model-value="d.attrs?.lang || 'plaintext'"
                    filterable
                    style="width: 100%"
                    @update:model-value="setPluginAttr('lang', $event)"
                  >
                    <el-option v-for="l in CODE_LANGUAGES" :key="l.id" :label="l.label" :value="l.id" />
                  </el-select>
                </el-form-item>
                <el-form-item label="配色方案（留空跟随插件默认）">
                  <el-select
                    :model-value="d.attrs?.theme || ''"
                    clearable
                    placeholder="跟随插件默认"
                    style="width: 100%"
                    @update:model-value="setPluginAttr('theme', $event || '')"
                  >
                    <el-option value="" label="跟随插件默认配色" />
                    <el-option v-for="t in CODE_THEMES" :key="t.id" :label="t.label" :value="t.id" />
                  </el-select>
                </el-form-item>
                <el-form-item label="标题 / 文件名">
                  <el-input
                    :model-value="d.attrs?.title || ''"
                    placeholder="例如 main.go"
                    @update:model-value="setPluginAttr('title', $event)"
                  />
                </el-form-item>
                <div class="cp-row-2">
                  <el-form-item label="高亮行">
                    <el-input
                      :model-value="d.attrs?.highlight || ''"
                      placeholder="2,5-7"
                      @update:model-value="setPluginAttr('highlight', $event)"
                    />
                  </el-form-item>
                  <el-form-item label="起始行号">
                    <el-input
                      :model-value="d.attrs?.startline || '1'"
                      type="number"
                      @update:model-value="setPluginAttr('startline', $event)"
                    />
                  </el-form-item>
                </div>
                <div class="cp-row-2">
                  <el-form-item label="显示行号">
                    <el-switch
                      :model-value="d.attrs?.linenumbers !== 'false'"
                      @update:model-value="setPluginAttr('linenumbers', $event ? 'true' : 'false')"
                    />
                  </el-form-item>
                  <el-form-item label="自动换行">
                    <el-switch
                      :model-value="d.attrs?.wrap === 'true'"
                      @update:model-value="setPluginAttr('wrap', $event ? 'true' : 'false')"
                    />
                  </el-form-item>
                </div>
                <el-form-item label="代码内容（支持 Tab 缩进）">
                  <textarea
                    :value="d.caption || ''"
                    class="cp-code-textarea"
                    spellcheck="false"
                    placeholder="粘贴或输入代码…"
                    @input="setPluginCaption(($event.target as HTMLTextAreaElement).value)"
                    @keydown="onBuilderCodeTab"
                  />
                </el-form-item>
              </template>

              <template v-else>
                <el-form-item label="插件节点">
                  <div style="display: flex; align-items: center; justify-content: space-between; width: 100%; gap: 8px">
                    <el-tag size="small" type="info" effect="plain">{{ pluginReg?.label || d.tag || 'plugin_node' }}</el-tag>
                    <el-button
                      v-if="fetchHookCfg && hasUrlPanelField"
                      type="primary"
                      plain
                      size="small"
                      :loading="fetchingHook"
                      @click="runFetchHook"
                    >
                      {{ fetchHookCfg.label }}
                    </el-button>
                  </div>
                </el-form-item>
                <el-form-item v-if="d.attrs && Object.prototype.hasOwnProperty.call(d.attrs, 'src')" label="媒体图片">
                  <MediaPickerField :model-value="d.attrs.src || ''" @update:model-value="setPluginAttr('src', $event)" />
                </el-form-item>
                <el-form-item label="描述文字">
                  <el-input :model-value="d.caption || ''" placeholder="图片或节点描述" @update:model-value="setPluginCaption($event)" />
                </el-form-item>
                <template v-if="pluginReg?.panel?.sections?.length">
                  <div v-for="(sec, sIdx) in pluginReg.panel.sections" :key="sIdx" class="cp-plugin-sec">
                    <div v-if="sec.title" class="cp-plugin-sec__title">{{ sec.title }}</div>
                    <el-form-item v-for="field in sec.fields" :key="field.key" :label="field.label">
                      <el-input-number
                        v-if="field.type === 'number'"
                        :model-value="Number(pluginPanelValues[field.key] ?? 0)"
                        style="width: 100%"
                        @update:model-value="setPluginField(field.key, $event)"
                      />
                      <el-color-picker
                        v-else-if="field.type === 'color'"
                        :model-value="String(pluginPanelValues[field.key] || '')"
                        show-alpha
                        @update:model-value="setPluginField(field.key, $event || '')"
                      />
                      <el-select
                        v-else-if="field.type === 'select'"
                        :model-value="String(pluginPanelValues[field.key] ?? '')"
                        style="width: 100%"
                        @update:model-value="setPluginField(field.key, $event)"
                      >
                        <el-option v-for="opt in field.options || []" :key="opt.value" :label="opt.label" :value="opt.value" />
                      </el-select>
                      <el-switch
                        v-else-if="field.type === 'checkbox'"
                        :model-value="Boolean(pluginPanelValues[field.key])"
                        @update:model-value="setPluginField(field.key, $event)"
                      />
                      <el-input
                        v-else-if="field.type === 'textarea'"
                        type="textarea"
                        :rows="4"
                        :model-value="String(pluginPanelValues[field.key] ?? '')"
                        :placeholder="field.placeholder"
                        @update:model-value="setPluginField(field.key, $event)"
                      />
                      <el-input
                        v-else
                        :model-value="String(pluginPanelValues[field.key] ?? '')"
                        :placeholder="field.placeholder"
                        @update:model-value="setPluginField(field.key, $event)"
                      />
                    </el-form-item>
                  </div>
                </template>
              </template>
            </template>
          </el-form>
        </el-tab-pane>

        <!-- 完整 Elementor 风格外观样式面板 -->
        <el-tab-pane label="外观样式" name="style">
          <el-collapse v-model="openStyleGroups" class="cp-style-collapse">
            <!-- 1. 排版与文字 -->
            <el-collapse-item title="排版与文字" name="typo">
              <el-form label-position="top" size="small">
                <el-form-item label="字体大小（px，0 为默认）">
                  <el-slider :model-value="Number(s.fontSize || 0)" :min="0" :max="64" show-input @update:model-value="setStyleOpt('fontSize', $event > 0 ? $event : undefined)" />
                </el-form-item>
                <div class="cp-row-2">
                  <el-form-item label="字重">
                    <el-select :model-value="s.fontWeight || ''" style="width: 100%" @update:model-value="setStyleOpt('fontWeight', $event || undefined)">
                      <el-option label="默认" value="" />
                      <el-option label="常规 400" value="400" />
                      <el-option label="中等 500" value="500" />
                      <el-option label="半粗 600" value="600" />
                      <el-option label="加粗 700" value="700" />
                    </el-select>
                  </el-form-item>
                  <el-form-item label="文字色">
                    <div class="cp-color-row">
                      <el-color-picker :model-value="s.textColor || ''" @update:model-value="setStyleOpt('textColor', $event || undefined)" />
                      <el-button v-if="s.textColor" size="small" text @click="setStyleOpt('textColor', undefined)">清</el-button>
                    </div>
                  </el-form-item>
                </div>
                <div class="cp-row-2">
                  <el-form-item label="行高 (0默认)">
                    <el-input-number :model-value="Number(s.lineHeight || 0)" :min="0" :max="3" :step="0.1" style="width: 100%" @update:model-value="setStyleOpt('lineHeight', $event > 0 ? $event : undefined)" />
                  </el-form-item>
                  <el-form-item label="字距 (px)">
                    <el-input-number :model-value="Number(s.letterSpacing || 0)" :min="-2" :max="12" style="width: 100%" @update:model-value="setStyleOpt('letterSpacing', $event !== 0 ? $event : undefined)" />
                  </el-form-item>
                </div>
                <el-form-item label="对齐方式">
                  <el-radio-group :model-value="s.align || ''" @update:model-value="setStyleOpt('align', $event || undefined)">
                    <el-radio-button value="">默认</el-radio-button>
                    <el-radio-button value="left">居左</el-radio-button>
                    <el-radio-button value="center">居中</el-radio-button>
                    <el-radio-button value="right">居右</el-radio-button>
                    <el-radio-button value="justify">两端</el-radio-button>
                  </el-radio-group>
                </el-form-item>
              </el-form>
            </el-collapse-item>

            <!-- 2. 尺寸与间距 -->
            <el-collapse-item title="尺寸与四向间距" name="spacing">
              <el-form label-position="top" size="small">
                <el-form-item label="模块最大宽度">
                  <el-select :model-value="s.maxWidth || ''" style="width: 100%" @update:model-value="setStyleOpt('maxWidth', $event || undefined)">
                    <el-option label="跟随父级容器" value="" />
                    <el-option label="窄版 640px" value="640px" />
                    <el-option label="文章 800px" value="800px" />
                    <el-option label="宽版 960px" value="960px" />
                    <el-option label="整站 1120px" value="1120px" />
                  </el-select>
                </el-form-item>
                <div class="cp-box-label">内边距 Padding（px）</div>
                <div class="cp-row-2">
                  <el-form-item label="上"><el-input-number :model-value="s.paddingTop ?? 0" :min="0" :max="160" :step="4" style="width: 100%" @update:model-value="setStyleOpt('paddingTop', $event)" /></el-form-item>
                  <el-form-item label="下"><el-input-number :model-value="s.paddingBottom ?? 0" :min="0" :max="160" :step="4" style="width: 100%" @update:model-value="setStyleOpt('paddingBottom', $event)" /></el-form-item>
                  <el-form-item label="左"><el-input-number :model-value="s.paddingLeft ?? 0" :min="0" :max="160" :step="4" style="width: 100%" @update:model-value="setStyleOpt('paddingLeft', $event)" /></el-form-item>
                  <el-form-item label="右"><el-input-number :model-value="s.paddingRight ?? 0" :min="0" :max="160" :step="4" style="width: 100%" @update:model-value="setStyleOpt('paddingRight', $event)" /></el-form-item>
                </div>
                <div class="cp-box-label">外边距 Margin（px）</div>
                <div class="cp-row-2">
                  <el-form-item label="上"><el-input-number :model-value="s.marginTop ?? 0" :min="0" :max="160" :step="4" style="width: 100%" @update:model-value="setStyleOpt('marginTop', $event)" /></el-form-item>
                  <el-form-item label="下"><el-input-number :model-value="s.marginBottom ?? 0" :min="0" :max="160" :step="4" style="width: 100%" @update:model-value="setStyleOpt('marginBottom', $event)" /></el-form-item>
                </div>
              </el-form>
            </el-collapse-item>

            <!-- 3. 背景与边框 -->
            <el-collapse-item title="背景、边框与圆角" name="bgborder">
              <el-form label-position="top" size="small">
                <el-form-item label="背景颜色">
                  <div class="cp-color-row">
                    <el-color-picker :model-value="s.bgColor || ''" show-alpha @update:model-value="setStyleOpt('bgColor', $event || undefined)" />
                    <el-button v-if="s.bgColor" size="small" text @click="setStyleOpt('bgColor', undefined)">清除</el-button>
                  </div>
                </el-form-item>
                <el-form-item label="背景图片（可选）">
                  <MediaPickerField :model-value="s.bgImage || ''" @update:model-value="setStyleOpt('bgImage', $event || undefined)" />
                </el-form-item>
                <el-form-item v-if="s.bgImage" label="背景图铺排">
                  <el-radio-group :model-value="s.bgSize || 'cover'" @update:model-value="setStyleOpt('bgSize', $event)">
                    <el-radio-button value="cover">铺满裁切</el-radio-button>
                    <el-radio-button value="contain">完整包含</el-radio-button>
                  </el-radio-group>
                </el-form-item>
                <div class="cp-row-2">
                  <el-form-item label="边框宽度">
                    <el-input-number :model-value="s.borderWidth ?? 0" :min="0" :max="12" style="width: 100%" @update:model-value="setStyleOpt('borderWidth', $event)" />
                  </el-form-item>
                  <el-form-item label="边框线条">
                    <el-select :model-value="s.borderStyle || 'solid'" style="width: 100%" @update:model-value="setStyleOpt('borderStyle', $event)">
                      <el-option label="无" value="none" />
                      <el-option label="实线" value="solid" />
                      <el-option label="虚线" value="dashed" />
                      <el-option label="点线" value="dotted" />
                    </el-select>
                  </el-form-item>
                </div>
                <el-form-item v-if="(s.borderWidth ?? 0) > 0" label="边框颜色">
                  <el-color-picker :model-value="s.borderColor || '#dcdfe6'" show-alpha @update:model-value="setStyleOpt('borderColor', $event || '#dcdfe6')" />
                </el-form-item>
                <el-form-item label="圆角半径（px）">
                  <el-slider :model-value="s.borderRadius ?? 0" :min="0" :max="48" show-input @update:model-value="setStyleOpt('borderRadius', $event)" />
                </el-form-item>
              </el-form>
            </el-collapse-item>

            <!-- 4. 阴影与透明 -->
            <el-collapse-item title="阴影与透明度" name="fx">
              <el-form label-position="top" size="small">
                <el-form-item label="投影强度">
                  <el-radio-group :model-value="s.shadow || 'none'" @update:model-value="setStyleOpt('shadow', $event === 'none' ? undefined : $event)">
                    <el-radio-button value="none">无</el-radio-button>
                    <el-radio-button value="sm">轻柔</el-radio-button>
                    <el-radio-button value="md">中等</el-radio-button>
                    <el-radio-button value="lg">立体</el-radio-button>
                  </el-radio-group>
                </el-form-item>
                <el-form-item label="不透明度（%）">
                  <el-slider :model-value="s.opacity ?? 100" :min="20" :max="100" @update:model-value="setStyleOpt('opacity', $event === 100 ? undefined : $event)" />
                </el-form-item>
              </el-form>
            </el-collapse-item>
          </el-collapse>

          <div class="cp-style-reset">
            <el-button size="small" plain type="danger" style="width: 100%" @click="resetBlockStyle">
              重置本模块全部样式
            </el-button>
          </div>
        </el-tab-pane>
      </el-tabs>
    </div>
  </aside>
</template>

<script setup lang="ts">
import { BLOCK_CATALOG, type PageBlock, type PageBlockStyle, type PageLayoutTheme } from '~/components/page-blocks/types'
import { CODE_LANGUAGES, CODE_THEMES, detectCodeLanguage, formatCodeByLanguage } from '~/utils/codeHighlighter'
import MediaPickerField from './MediaPickerField.vue'
import MiniVisualTextEditor from './MiniVisualTextEditor.vue'

const props = withDefaults(
  defineProps<{
    block: PageBlock | null
    theme: PageLayoutTheme
    tab?: 'content' | 'style'
  }>(),
  { tab: 'content' },
)

const emit = defineEmits<{
  'update:block': [value: PageBlock]
  'update:theme': [value: PageLayoutTheme]
  'update:tab': [value: 'content' | 'style']
  deselect: []
}>()

const activeTab = computed<'content' | 'style'>({
  get: () => props.tab,
  set: (v) => emit('update:tab', v),
})

const openStyleGroups = ref(['typo', 'spacing', 'bgborder'])
const draftData = ref<Record<string, any>>({})
const draftStyle = ref<Record<string, any>>({})

watch(
  () => props.block,
  (b) => {
    draftData.value = b?.data ? { ...b.data } : {}
    draftStyle.value = b?.style ? { ...b.style } : {}
  },
  { immediate: true, deep: true },
)

const d = computed(() => draftData.value)
const s = computed<PageBlockStyle>(() => draftStyle.value as PageBlockStyle)

const { nodes: editorNodes, tagSlugs, ensureLoaded: ensureEditorRegistry } = useEditorRegistry()
const { api: adminApi } = useAuth()
const { push: toast } = useToast()
const fetchingHook = ref(false)
onMounted(() => {
  void ensureEditorRegistry()
})

const pluginReg = computed(() => {
  if (props.block?.type !== 'plugin_node') return undefined
  const t = String(d.value.tag || '').trim().toLowerCase()
  return t ? editorNodes.value[t] : undefined
})

const fetchHookCfg = computed(() => {
  const fh = pluginReg.value?.fetchHook
  if (!fh) return null
  const hook = typeof fh === 'string' ? fh : fh.hook
  if (!hook) return null
  const tagKey = String(d.value.tag || '').trim().toLowerCase()
  const slug = (typeof fh === 'object' && fh.slug) || tagSlugs.value[tagKey] || ''
  const label = (typeof fh === 'object' && fh.label) || '抓取链接信息'
  return slug ? { hook, slug, label } : null
})

const hasUrlPanelField = computed(() =>
  Boolean(pluginReg.value?.panel?.sections?.some((sec) => sec.fields.some((f) => f.key === 'url'))),
)

async function runFetchHook() {
  const cfg = fetchHookCfg.value
  const reg = pluginReg.value
  if (!cfg || !reg || !import.meta.client) return
  const targetUrl = String(pluginPanelValues.value.url ?? d.value.attrs?.url ?? '').trim()
  if (!targetUrl) {
    toast('请先填写目标链接 URL', false)
    return
  }
  fetchingHook.value = true
  try {
    const res = await adminApi<Record<string, any>>(
      `/admin/extensions/${encodeURIComponent(cfg.slug)}/hook/${encodeURIComponent(cfg.hook)}`,
      { method: 'POST', body: JSON.stringify({ url: targetUrl }) },
    )
    const nextValues: Record<string, any> = { ...pluginPanelValues.value }
    for (const k of ['url', 'platform', 'title', 'subtitle', 'description', 'avatar', 'badge', 'stat1', 'stat2']) {
      if (res && res[k] !== undefined && res[k] !== null && String(res[k]).trim() !== '') {
        nextValues[k] = String(res[k]).trim()
      }
    }
    const html = reg.toEditor({ ...(d.value.attrs || {}) }, String(d.value.caption || ''))
    const wrap = document.createElement('div')
    wrap.innerHTML = html
    const el = wrap.firstElementChild as HTMLElement | null
    if (el) {
      reg.apply(el, nextValues)
      const parsed = reg.fromEditor(el)
      draftData.value = {
        ...draftData.value,
        attrs: parsed.attrs,
        caption: String(nextValues.description || parsed.caption || ''),
      }
      emitCurrent()
    }
    toast('已抓取链接信息', true)
  } catch (e: any) {
    toast(e?.message || '抓取链接信息失败', false)
  } finally {
    fetchingHook.value = false
  }
}

const pluginPanelValues = computed<Record<string, any>>(() => {
  const reg = pluginReg.value
  if (!reg || !import.meta.client) return {}
  try {
    const html = reg.toEditor({ ...(d.value.attrs || {}) }, String(d.value.caption || ''))
    const wrap = document.createElement('div')
    wrap.innerHTML = html
    const el = wrap.firstElementChild as HTMLElement | null
    return el ? reg.read(el) : {}
  } catch {
    return {}
  }
})

function setPluginAttr(key: string, val: string) {
  const nextAttrs = { ...(d.value.attrs || {}), [key]: val }
  draftData.value = { ...draftData.value, attrs: nextAttrs }
  emitCurrent()
}

function setPluginCaption(val: string) {
  const nextAttrs = { ...(d.value.attrs || {}) }
  if (Object.prototype.hasOwnProperty.call(nextAttrs, 'des')) {
    nextAttrs.des = val
  }
  draftData.value = { ...draftData.value, caption: val, attrs: nextAttrs }
  emitCurrent()
}

function detectBuilderCodeLang() {
  const code = String(d.value.caption || '')
  if (!code.trim()) {
    toast('请先在下方输入或粘贴代码', false)
    return
  }
  const detected = detectCodeLanguage(code)
  setPluginAttr('lang', detected)
  toast(`已识别语言：${CODE_LANGUAGES.find((l) => l.id === detected)?.label || detected}`, true)
}

function formatBuilderCode() {
  const code = String(d.value.caption || '')
  if (!code.trim()) {
    toast('请先在下方输入或粘贴代码', false)
    return
  }
  let lang = String(d.value.attrs?.lang || '').trim()
  if (!lang || lang === 'plaintext') {
    lang = detectCodeLanguage(code)
    setPluginAttr('lang', lang)
  }
  const formatted = formatCodeByLanguage(code, lang, 2)
  setPluginCaption(formatted)
  toast(`已按 ${CODE_LANGUAGES.find((l) => l.id === lang)?.label || lang} 规则格式化`, true)
}

function onBuilderCodeTab(e: KeyboardEvent) {
  if (e.key !== 'Tab') return
  e.preventDefault()
  const el = e.target as HTMLTextAreaElement
  const start = el.selectionStart
  const end = el.selectionEnd
  const cur = String(d.value.caption || '')
  const next = cur.slice(0, start) + '  ' + cur.slice(end)
  setPluginCaption(next)
  nextTick(() => {
    el.selectionStart = el.selectionEnd = start + 2
  })
}

function setPluginField(key: string, val: any) {
  const reg = pluginReg.value
  if (!reg || !import.meta.client) return
  try {
    const html = reg.toEditor({ ...(d.value.attrs || {}) }, String(d.value.caption || ''))
    const wrap = document.createElement('div')
    wrap.innerHTML = html
    const el = wrap.firstElementChild as HTMLElement | null
    if (!el) return
    reg.apply(el, { ...pluginPanelValues.value, [key]: val })
    const parsed = reg.fromEditor(el)
    draftData.value = {
      ...draftData.value,
      attrs: parsed.attrs,
      caption: parsed.caption,
    }
    emitCurrent()
  } catch {
    // 忽略异常插件脚本错误
  }
}

const NAME_FALLBACK: Record<string, string> = {
  hero: '旧海报区',
  split: '旧图文双栏',
  cards: '旧多列卡片',
  gallery: '多图画廊',
  cta: '旧行动号召',
  plugin_node: '插件积木',
}
const blockLabel = computed(() => {
  const t = props.block?.type || ''
  if (t === 'plugin_node' && pluginReg.value?.label) return pluginReg.value.label
  return BLOCK_CATALOG.find((c) => c.type === t)?.label || NAME_FALLBACK[t] || '模块属性'
})

function emitCurrent() {
  if (!props.block) return
  emit('update:block', {
    ...props.block,
    data: { ...draftData.value },
    style: { ...draftStyle.value } as PageBlockStyle,
  })
}

function emitBlock() {
  emitCurrent()
}

function setData(key: string, val: any) {
  if (!props.block) return
  draftData.value = { ...draftData.value, [key]: val }
  emitCurrent()
}

function setStyleOpt<K extends keyof PageBlockStyle>(key: K, val: PageBlockStyle[K]) {
  if (!props.block) return
  const nextStyle: Record<string, any> = { ...draftStyle.value }
  if (val === undefined) delete nextStyle[key as string]
  else nextStyle[key as string] = val
  draftStyle.value = nextStyle
  emitCurrent()
}

function resetBlockStyle() {
  if (!props.block) return
  draftStyle.value = {}
  emitCurrent()
}

function changeColumnsCount(nextCount: number) {
  if (!props.block) return
  const count = Math.max(2, Math.min(4, Number(nextCount)))
  const curSlots = Array.isArray(props.block.slots) ? props.block.slots.map((col) => [...col]) : [[], []]
  const nextSlots: PageBlock[][] = Array.from({ length: count }, (_, i) => curSlots[i] || [])
  // Retain extra columns' children in the last column so nothing is accidentally lost
  if (curSlots.length > count) {
    for (let i = count; i < curSlots.length; i++) {
      nextSlots[count - 1].push(...curSlots[i])
    }
  }
  emit('update:block', {
    ...props.block,
    data: { ...props.block.data, columns: count, ratio: 'equal' },
    slots: nextSlots,
  })
}

function setTheme(key: keyof PageLayoutTheme, val: any) {
  emit('update:theme', { ...props.theme, [key]: val })
}

function addButtonItem() {
  if (!props.block) return
  const list = Array.isArray(props.block.data.items) ? [...props.block.data.items] : []
  list.push({ text: '次按钮', href: '/shop', variant: 'outline', size: 'md', newTab: false, bgColor: '', textColor: '' })
  setData('items', list)
}

function addLinkItem() {
  if (!props.block) return
  const list = Array.isArray(props.block.data.items) ? [...props.block.data.items] : []
  list.push({ label: '新超链接', href: '/posts', newTab: false })
  setData('items', list)
}

function addFaqItem() {
  if (!props.block) return
  const list = Array.isArray(props.block.data.items) ? [...props.block.data.items] : []
  list.push({ question: '新常见问题', answer: '<p>在这里补充详细解答。</p>' })
  setData('items', list)
}

function moveSubItem(field: string, idx: number, delta: number) {
  if (!props.block) return
  const list = Array.isArray(props.block.data[field]) ? [...props.block.data[field]] : []
  const target = idx + delta
  if (target < 0 || target >= list.length) return
  const [item] = list.splice(idx, 1)
  list.splice(target, 0, item)
  setData(field, list)
}

function removeSubItem(field: string, idx: number) {
  if (!props.block) return
  const list = Array.isArray(props.block.data[field]) ? [...props.block.data[field]] : []
  list.splice(idx, 1)
  setData(field, list)
}
</script>

<style scoped>
.cp-inspector {
  background: #fff;
  border-left: 1px solid #e5e8ef;
  height: 100%;
  overflow-y: auto;
}
.cp-inspector__panel { padding: 12px 14px 28px; }
.cp-inspector__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 4px;
}
.cp-inspector__title { margin: 0; font-size: 14.5px; color: #1f2533; }
.cp-inspector__hint { margin: 6px 0 14px; font-size: 12px; color: #7c8598; line-height: 1.5; }
.cp-color-row { display: flex; align-items: center; gap: 6px; }
.cp-mini-lbl { font-size: 11.5px; color: #6c7486; }
.cp-row-2 { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px; }
.cp-box-label { font-size: 12px; font-weight: 600; color: #4e5668; margin: 4px 0 6px; }
.cp-sublist { display: flex; flex-direction: column; gap: 10px; margin-top: 6px; }
.cp-sublist__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 12.5px;
  font-weight: 600;
  color: #3a4254;
}
.cp-subcard {
  border: 1px solid #e5e8ef;
  border-radius: 8px;
  padding: 10px;
  background: #fafbfd;
}
.cp-code-textarea {
  width: 100%;
  min-height: 200px;
  padding: 10px 12px;
  box-sizing: border-box;
  border: 1px solid #d0d7de;
  border-radius: 6px;
  background: #1e222a;
  color: #e2e8f0;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 12.5px;
  line-height: 1.6;
  resize: vertical;
  outline: none;
}
.cp-code-textarea:focus {
  border-color: #4a7dff;
}
.cp-subcard__bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 12px;
  font-weight: 600;
  color: #5b6375;
  margin-bottom: 8px;
}
.cp-style-collapse {
  border-top: 0;
}
.cp-style-reset {
  margin-top: 14px;
}
.cp-plugin-sec {
  margin-top: 10px;
  padding-top: 10px;
  border-top: 1px dashed #e5e8ef;
}
.cp-plugin-sec__title {
  font-size: 12px;
  font-weight: 600;
  color: #4e5668;
  margin-bottom: 8px;
}
</style>
