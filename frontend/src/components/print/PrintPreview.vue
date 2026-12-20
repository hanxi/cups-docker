<template>
  <UCard>
    <template #header>
      <div class="flex items-center justify-between gap-2 flex-wrap">
        <div class="flex items-center gap-2 font-semibold">
          <UIcon name="i-lucide-eye" class="w-5 h-5" /> {{ t('ui.preview') }}
        </div>
        <span class="text-xs sm:text-sm text-muted truncate">
          {{ paperSizeLabel }}<span v-if="paperDimText && !followsPage" class="hidden sm:inline"> · {{ paperDimText }}</span><span v-if="contentScale !== 1"> · {{ Math.round(contentScale * 100) }}%</span>
        </span>
      </div>
    </template>
    <!-- 外层 bg-elevated 提供浅灰底 + padding，使白纸比容器略小一圈更耐看；
         内层白纸宽度 = 容器内容区宽度，高度由 aspect-ratio 按纸张真实比例自动决定。 -->
    <div
      v-if="selectedFile || isMultiImage || previewUrl || previewType"
      class="bg-elevated rounded-lg p-3 sm:p-4"
    >
      <div
        :style="adjustedPreviewStyle"
        class="bg-white shadow-lg border border-default overflow-hidden transition-all duration-300 ease-in-out relative mx-auto"
      >
        <div v-if="previewType === 'image'" class="absolute inset-0 transition-transform duration-200" :style="contentScaleStyle">
          <div class="absolute overflow-hidden" :style="imageContentStyle">
            <img :alt="t('accessibility.preview')" :src="previewUrl" class="w-full h-full" :style="{ objectFit: printScaling === 'fill' ? 'cover' : 'contain' }" @load="onImageLoad" />
          </div>
        </div>
        <PdfCanvas v-else-if="previewType === 'pdf'" :src="previewUrl" :start-page="startPage" :watermark-text="watermarkText" :content-scale="scaleApplied ? 1 : contentScale" @page-size="setPageSize" @preview-failed="onPreviewFailed" @preview-settled="$emit('preview-settled', $event)" />
        <div
          v-else-if="previewType === 'text'"
          class="p-3 text-[8px] leading-tight overflow-hidden h-full text-gray-700 dark:text-gray-300 whitespace-pre-wrap transition-transform duration-200"
          :style="contentScaleStyle"
        >
          {{ textPreview?.substring(0, 800) }}
        </div>
        <div v-else class="flex items-center justify-center h-full text-muted text-sm">
          {{ paperSizeLabel }}
        </div>
      </div>
    </div>
    <div v-else class="py-6 text-center text-xs text-muted"> {{ t('ui.upload_a_file_to_see_a_preview') }} </div>
    <p v-if="pdfPreviewFailed && previewType === 'pdf'" class="mt-2 text-center text-xs text-muted"> {{ t('ui.the_pdf_preview_could_not_be_loaded_printing_is_still') }} </p>
    <p v-if="isMultiImage && previewType === 'image'" class="mt-2 text-center text-xs text-muted"> {{ t('ui.showing_the_first_original_photo_merge_to_pdf_to_preview') }} </p>
  </UCard>
</template>

<script setup>
import { useI18n } from 'vue-i18n'
import { ref, computed, watch } from 'vue'
import PdfCanvas from './PdfCanvas.vue'

const { t } = useI18n()
defineEmits(['preview-settled'])

const props = defineProps({
  selectedFile: { type: [File, null], default: null },
  isMultiImage: { type: Boolean, default: false },
  previewUrl: { type: String, default: '' },
  previewType: { type: String, default: '' },
  startPage: { type: Number, default: 1 },
  textPreview: { type: String, default: '' },
  paperSizeLabel: { type: String, default: '' },
  orientation: { type: String, default: 'auto' },
  imagesPerPage: { type: Number, default: 1 },
  paperDimText: { type: String, default: '' },
  paperPreviewStyle: { type: Object, default: () => ({}) },
  watermarkText: { type: String, default: '' },
  printScaling: { type: String, default: 'auto' },
  scalePercent: { type: Number, default: 100 },
  scaleApplied: { type: Boolean, default: false },
  borderless: { type: Boolean, default: false }
})

// 等待实际缩放 PDF 时，CSS 缩放让百分比调整立即反映在预览中。
// 图片的 fit/fill 和 10mm/无边距内容区与后端生成 PDF 的排版保持一致；
// PDF 直接显示生成结果，不再对页面做 cover 裁切。
const contentScale = computed(() => {
  if (props.printScaling !== 'custom') return 1
  const p = Number(props.scalePercent)
  if (!Number.isFinite(p) || p <= 0) return 1
  // 输入过程中可能出现区间外的中间值，clamp 一下避免预览抽风
  return Math.min(400, Math.max(10, p)) / 100
})

const contentScaleStyle = computed(() =>
  contentScale.value === 1 ? {} : { transform: `scale(${contentScale.value})` }
)

const imageContentStyle = computed(() => {
  const [width, height] = paperDimensions.value
  if (props.borderless || !(width > 20 && height > 20)) return { inset: '0' }
  return {
    left: `${1000 / width}%`, right: `${1000 / width}%`,
    top: `${1000 / height}%`, bottom: `${1000 / height}%`
  }
})

const pageSize = ref(null)
const pdfPreviewFailed = ref(false)
watch([() => props.previewUrl, () => props.previewType], () => {
  pageSize.value = null
  pdfPreviewFailed.value = false
})

function setPageSize({ width, height }) {
  if (pageSize.value?.width !== width || pageSize.value?.height !== height) {
    pageSize.value = { width, height }
  }
}

function onPreviewFailed() {
  pdfPreviewFailed.value = true
  pageSize.value = null
}

function onImageLoad({ target }) {
  setPageSize({ width: target.naturalWidth, height: target.naturalHeight })
}

const followsPage = computed(() => props.orientation === 'auto' &&
  (props.previewType === 'pdf' || (props.previewType === 'image' && props.imagesPerPage === 1)))
const paperDimensions = computed(() => {
  const [width, height] = String(props.paperPreviewStyle.aspectRatio || '').split('/').map(Number)
  if (followsPage.value && props.previewType === 'image' && pageSize.value?.width > pageSize.value?.height) {
    return [Math.max(width, height), Math.min(width, height)]
  }
  return [width, height]
})
const adjustedPreviewStyle = computed(() => {
  const [width, height] = followsPage.value && props.previewType === 'pdf' && pageSize.value
    ? [pageSize.value.width, pageSize.value.height]
    : paperDimensions.value
  if (!(width > 0 && height > 0)) return props.paperPreviewStyle
  return { ...props.paperPreviewStyle, aspectRatio: `${width} / ${height}` }
})
</script>
