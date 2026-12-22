<template>
  <UCard :ui="{ body: 'p-3 sm:p-4' }">
    <div class="space-y-2">
      <!-- 拖拽区 -->
      <div
        class="border-2 border-dashed rounded-lg p-2 sm:p-4 text-center cursor-pointer transition-colors"
        :class="isDragging ? 'border-primary bg-primary/5' : 'border-muted hover:border-primary/50'"
        @dragover.prevent="isDragging = true"
        @dragleave="isDragging = false"
        @drop.prevent="onDrop"
        @click="fileInput.click()"
      >
        <input ref="fileInput" type="file" class="hidden" multiple :accept="liteFileAccept" @change="onFileChange" />
        <div v-if="!selectedFile && !displayName">
          <!-- 移动端：单行紧凑 -->
          <div class="flex sm:hidden items-center justify-center gap-2 text-sm text-muted py-1">
            <UIcon name="i-lucide-upload-cloud" class="w-4 h-4" />
            <span>{{ t('ui.click_or_drag_files_here_to_upload') }}</span>
          </div>
          <!-- 桌面端：维持原样 -->
          <div class="hidden sm:block">
            <UIcon name="i-lucide-upload-cloud" class="w-8 h-8 sm:w-10 sm:h-10 mx-auto text-muted mb-2" />
            <p class="text-sm text-muted">{{ t('ui.click_or_drag_files_to_upload') }}</p>
            <p class="text-xs text-muted mt-1">{{ t(supportedFormatsLabel) }}</p>
          </div>
        </div>
        <div v-else class="flex items-center gap-2 sm:gap-3 w-full">
          <UIcon name="i-lucide-file-check" class="w-5 h-5 sm:w-8 sm:h-8 text-success shrink-0" />
          <div class="flex-1 min-w-0 text-left">
            <p class="text-sm font-medium break-all line-clamp-2 leading-snug">{{ displayName || (selectedFile && selectedFile.name) }}</p>
            <p v-if="selectedFile" class="text-xs text-muted mt-0.5">{{ formatFileSize(selectedFile.size) }}</p>
            <p v-else-if="isMultiImage && totalSize > 0" class="text-xs text-muted mt-0.5">{{ t('ui.total_2') }} {{ formatFileSize(totalSize) }}</p>
          </div>
          <UButton :aria-label="t('accessibility.remove')"
            variant="ghost"
            size="xs"
            icon="i-lucide-x"
            color="error"
            class="shrink-0 !w-6 !h-6 !min-h-0 !p-0"
            @click.stop="$emit('clear')"
          />
        </div>
      </div>

      <label v-if="/\.docx$/i.test(selectedFile?.name || '') && !converted" class="block text-xs text-muted">
        {{ t('ui.docx_local_fonts') }}
        <input
          type="file"
          accept=".ttf"
          multiple
          :disabled="converting"
          class="mt-1 block w-full"
          @change="$emit('docx-fonts', Array.from($event.target.files))"
        />
      </label>

      <a
        v-if="!selectedFile && !displayName"
        href="https://github.com/hanxi/pdf-workbench"
        target="_blank"
        rel="noopener noreferrer"
        class="inline-flex items-center gap-1.5 text-xs text-muted hover:text-primary underline underline-offset-2"
      >
        <UIcon name="i-lucide-external-link" class="size-3.5 shrink-0" aria-hidden="true" />
        {{ t('ui.prepare_pdf_with_pdf_workbench') }}
      </a>

      <!-- 状态 + 操作合并成一行；仅在需要时显示 -->
      <div
        v-if="selectedFile || isMultiImage || converting"
        class="flex items-center justify-between gap-2 text-xs"
      >
        <!-- 左侧：状态文字 -->
        <div class="flex items-center gap-1.5 min-w-0 text-muted">
          <UIcon v-if="converting" name="i-lucide-loader-circle" class="w-3.5 h-3.5 animate-spin text-info shrink-0" />
          <UIcon v-else-if="converted" name="i-lucide-check-circle" class="w-3.5 h-3.5 text-success shrink-0" />
          <UIcon v-else name="i-lucide-clock" class="w-3.5 h-3.5 shrink-0" />
          <span class="truncate">
            {{ converting
              ? (isMultiImage ? t('ui.merging_images') : t('ui.converting_to_pdf'))
              : (converted ? t('ui.converted_to_pdf_and_ready_to_print') : t('ui.awaiting_conversion')) }}
          </span>
        </div>
        <!-- 右侧：按钮 -->
        <div class="flex items-center gap-1 shrink-0">
          <UButton
            v-if="canConvert"
            variant="ghost"
            size="xs"
            icon="i-lucide-file-text"
            :loading="converting"
            @click="$emit('convert')"
          >{{ isMultiImage ? t('ui.merge') : t('ui.convert_to_pdf') }}</UButton>
          <!-- Repair with local Go/WASM or the Go server after user confirmation. -->
          <UButton
            v-if="isPdf && (!webLite || localPdfRepair)"
            variant="ghost"
            size="xs"
            :icon="pdfRepaired ? 'i-lucide-check-circle' : 'i-lucide-wand-2'"
            :loading="pdfRepairing"
            :disabled="printing || pdfRepaired || pdfRepairing || preprocessApplying || preprocessApplied"
            @click="$emit('repair-pdf')"
          >{{ pdfRepaired ? t('ui.pdf_repaired') : t(localPdfRepair ? 'ui.prepare_pdf_for_print' : 'ui.repair_pdf') }}</UButton>
          <UButton
            v-if="isPdf && !webLite && preprocessAvailable"
            variant="ghost"
            size="xs"
            :icon="preprocessApplied ? 'i-lucide-check-circle' : 'i-lucide-wand-2'"
            :loading="preprocessApplying"
            :disabled="printing || pdfRepairing || preprocessApplied || preprocessApplying"
            @click="$emit('apply-preprocess')"
          >{{ preprocessApplied ? t('ui.preprocess_applied') : t('ui.apply_preprocess') }}</UButton>
          <UButton
            v-if="converted && pdfBlob && previewUrl"
            variant="ghost"
            size="xs"
            icon="i-lucide-download"
            :href="previewUrl"
            :download="downloadName"
            tag="a"
          >{{ t('ui.download') }}</UButton>
        </div>
      </div>
      <p v-if="isPdf && !webLite && preprocessAvailable" class="text-xs text-muted mt-1">{{ t('ui.preprocess_order_hint') }}</p>
    </div>
  </UCard>
</template>

<script setup>
import { useI18n } from 'vue-i18n'
import { isPhotoFile } from '../../utils/photo-upload'
import { ref, computed } from 'vue'
import { formatFileSize } from '../../utils/format'
import { isOfficeFile, isOFDFile } from '../../utils/file'

const { t } = useI18n()

const props = defineProps({
  webLite: { type: Boolean, default: false },
  localLegacyOffice: { type: Boolean, default: false },
  localPdfRepair: { type: Boolean, default: false },
  selectedFile: { type: [File, null], default: null },
  displayName: { type: String, default: '' },
  converting: { type: Boolean, default: false },
  converted: { type: Boolean, default: false },
  previewUrl: { type: String, default: '' },
  downloadName: { type: String, default: '' },
  pdfBlob: { type: [Blob, null], default: null },
  canConvert: { type: Boolean, default: false },
  canPrint: { type: Boolean, default: false },
  printing: { type: Boolean, default: false },
  isMultiImage: { type: Boolean, default: false },
  totalSize: { type: Number, default: 0 },
  preprocessApplying: { type: Boolean, default: false },
  preprocessApplied: { type: Boolean, default: false },
  preprocessAvailable: { type: Boolean, default: false },
  pdfRepairing: { type: Boolean, default: false },
  pdfRepaired: { type: Boolean, default: false }
})

const emit = defineEmits(['file-selected', 'files-selected', 'files-batch-selected', 'docx-fonts', 'clear', 'convert', 'repair-pdf', 'apply-preprocess', 'print', 'download'])

const liteFileAccept = computed(() => {
  if (!props.webLite) return undefined
  const formats = '.pdf,.ofd,.docx,.xlsx,.pptx,.txt,.md,.html,text/*,.jpg,.jpeg,.png,.gif,.heic,.heif'
  return props.localLegacyOffice ? formats + ',.doc,.xls,.ppt' : formats
})
const supportedFormatsLabel = computed(() => {
  if (!props.webLite) return 'ui.supports_pdf_word_excel_powerpoint_ofd_and_images_multiple_images'
  return props.localLegacyOffice ? 'ui.web_lite_supported_legacy_formats' : 'ui.web_lite_supported_formats'
})

const isPdf = computed(() => {
  const file = props.selectedFile
  return file && !isOfficeFile(file) && !isOFDFile(file) &&
    (file.type === 'application/pdf' || /\.pdf$/i.test(file.name))
})

const isDragging = ref(false)
const fileInput = ref(null)

function handleFiles(files) {
  if (!files || files.length === 0) return
  if (files.length === 1) {
    emit('file-selected', files[0])
    return
  }
  const arr = Array.from(files)
  const allImages = arr.every(f => !isOfficeFile(f) && !isOFDFile(f) && isPhotoFile(f))
  if (allImages) {
    emit('files-selected', arr)
  } else {
    // 混合文件类型：走批量打印流程
    emit('files-batch-selected', arr)
  }
}

function onDrop(e) {
  isDragging.value = false
  handleFiles(e.dataTransfer.files)
}

function onFileChange(e) {
  handleFiles(e.target.files)
  // 重置 input 以便可以重新选择相同文件
  if (fileInput.value) fileInput.value.value = ''
}
</script>
