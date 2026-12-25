<template>
  <UModal :title="t('ui.font_missing_title')" :open="open" @update:open="val => emit('update:open', val)">
    <template #content>
      <div class="p-4 sm:p-6 space-y-4">
        <div class="flex items-start gap-3">
          <div class="p-2 bg-amber-500/10 text-amber-600 rounded-lg shrink-0 mt-0.5">
            <UIcon name="i-lucide-alert-triangle" class="w-6 h-6" />
          </div>
          <div class="min-w-0">
            <h3 class="text-base sm:text-lg font-semibold text-foreground">
              {{ t('ui.font_missing_title') }}
            </h3>
            <p class="text-sm text-muted mt-1 leading-relaxed">
              {{ t('ui.font_missing_desc') }}
            </p>
          </div>
        </div>

        <div v-if="rows.length" class="space-y-1.5">
          <div class="text-xs font-medium text-muted uppercase tracking-wider">
            {{ t('ui.font_missing_list') }} ({{ rows.length }})
          </div>
          <div class="max-h-64 overflow-y-auto rounded-md border border-default bg-elevated/50 p-2 space-y-1">
            <div
              v-for="row in rows"
              :key="row.font"
              class="flex flex-wrap items-center gap-2 text-xs py-1.5 px-1.5 rounded hover:bg-muted/20"
            >
              <UIcon name="i-lucide-type" class="w-3.5 h-3.5 text-muted shrink-0" />
              <span class="truncate font-medium text-foreground">{{ row.font }}</span>
              <UBadge v-if="row.installed" color="success" variant="subtle" size="xs">
                {{ t('ui.font_missing_installed') }}
              </UBadge>
              <div class="flex items-center gap-1.5 ms-auto">
                <UButton
                  v-if="row.installId && !row.installed"
                  size="xs"
                  color="primary"
                  icon="i-lucide-download"
                  :loading="row.installing"
                  :disabled="row.installing"
                  @click="install(row)"
                >
                  {{ row.installing ? t('ui.font_missing_installing') : t('ui.font_missing_install') }}
                </UButton>
                <UButton
                  v-if="row.downloadUrl"
                  size="xs"
                  variant="outline"
                  color="neutral"
                  icon="i-lucide-external-link"
                  :to="row.downloadUrl"
                  target="_blank"
                  rel="noopener"
                >
                  {{ t('ui.font_missing_download') }}
                </UButton>
                <UButton
                  v-if="row.searchUrl"
                  size="xs"
                  variant="outline"
                  color="neutral"
                  icon="i-lucide-search"
                  :to="row.searchUrl"
                  target="_blank"
                  rel="noopener"
                >
                  {{ t('ui.font_missing_search') }}
                </UButton>
              </div>
            </div>
          </div>
        </div>

        <p v-if="errorMessage" class="text-xs text-error break-words">
          {{ errorMessage }}
        </p>
        <p v-else-if="uploadedNote" class="text-xs text-success">
          {{ t('ui.font_missing_upload_success') }}
        </p>

        <div class="flex flex-col sm:flex-row sm:justify-end gap-2 pt-2 border-t border-default">
          <UButton
            variant="outline"
            color="neutral"
            class="justify-center sm:mr-auto"
            icon="i-lucide-upload"
            :loading="uploading"
            :disabled="uploading"
            @click="triggerUpload"
          >
            {{ t('ui.font_missing_upload') }}
          </UButton>
          <input
            ref="uploadInput"
            type="file"
            class="hidden"
            accept=".ttf,.ttc,.otf"
            multiple
            @change="onUpload"
          />
          <UButton
            variant="ghost"
            color="neutral"
            class="justify-center"
            @click="onClose"
          >
            {{ t('ui.font_missing_keep_substitute') }}
          </UButton>
          <UButton
            color="primary"
            class="justify-center"
            icon="i-lucide-refresh-cw"
            :disabled="installing"
            @click="onRetry"
          >
            {{ t(retryKey) }}
          </UButton>
        </div>
      </div>
    </template>
  </UModal>
</template>

<script setup>
import { useI18n } from 'vue-i18n'
import { computed, ref, watch } from 'vue'
import { apiFetch, readError } from '../../utils/api'

const { t } = useI18n()

const props = defineProps({
  open: { type: Boolean, default: false },
  missingFonts: { type: Array, default: () => [] },
  // Retry means "run the conversion again now that fonts are installed".
  retryKey: { type: String, default: 'ui.font_missing_reconvert' }
})

const emit = defineEmits(['update:open', 'retry', 'cancel'])

const rows = ref([])
const errorMessage = ref('')
const uploadInput = ref(null)
const uploading = ref(false)
const uploadedNote = ref(false)

const installing = computed(() => rows.value.some(row => row.installing))

function blankRow(font) {
  return { font, installId: '', downloadUrl: '', homepage: '', searchUrl: '', installed: false, installing: false }
}

async function loadSuggestions() {
  const fonts = props.missingFonts.filter(Boolean)
  rows.value = fonts.map(blankRow)
  errorMessage.value = ''
  uploadedNote.value = false
  if (!fonts.length) return
  try {
    const resp = await apiFetch('/api/fonts/suggest', {
      method: 'POST',
      body: JSON.stringify({ fonts })
    })
    if (!resp.ok) throw new Error(await readError(resp))
    const suggestions = await resp.json()
    const byFont = new Map((suggestions || []).map(item => [item.font, item]))
    rows.value = rows.value.map(row => {
      const suggestion = byFont.get(row.font)
      return suggestion ? { ...row, ...suggestion, installing: false } : row
    })
  } catch (error) {
    // The names stay visible even when the suggestion lookup fails.
    errorMessage.value = error.message
  }
}

async function install(row) {
  row.installing = true
  errorMessage.value = ''
  try {
    const resp = await apiFetch('/api/fonts/install', {
      method: 'POST',
      body: JSON.stringify({ id: row.installId })
    })
    if (resp.status === 403) throw new Error(t('ui.font_missing_install_forbidden'))
    if (!resp.ok) throw new Error(await readError(resp))
    row.installed = true
  } catch (error) {
    errorMessage.value = error.message
  } finally {
    row.installing = false
  }
}

function triggerUpload() {
  uploadInput.value?.click()
}

// 商业字体没有可再分发的替代品，用户下载后可直接在这里上传。
async function onUpload(event) {
  const files = [...(event.target.files || [])]
  event.target.value = ''
  if (!files.length) return
  uploading.value = true
  errorMessage.value = ''
  uploadedNote.value = false
  try {
    const form = new FormData()
    for (const file of files) form.append('files', file)
    const resp = await apiFetch('/api/fonts/upload', { method: 'POST', body: form })
    if (resp.status === 403) throw new Error(t('ui.font_missing_install_forbidden'))
    if (!resp.ok) throw new Error(await readError(resp))
    await loadSuggestions()
    // loadSuggestions resets the note, so set it once the refreshed rows are in.
    uploadedNote.value = true
  } catch (error) {
    errorMessage.value = error.message
  } finally {
    uploading.value = false
  }
}

function onClose() {
  emit('update:open', false)
  emit('cancel')
}

function onRetry() {
  emit('update:open', false)
  emit('retry')
}

watch(() => [props.open, props.missingFonts], ([open]) => {
  if (open) loadSuggestions()
}, { immediate: true })
</script>
