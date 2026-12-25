<template>
  <UCard>
    <template #header>
      <h2 class="text-xl font-bold flex items-center gap-2">
        <UIcon name="i-lucide-file-down" class="w-5 h-5" />{{ t('ui.wasm_title') }}
      </h2>
    </template>
    <div class="space-y-4">
      <p class="text-sm text-muted">{{ t('ui.wasm_description') }}</p>
      <template v-if="info?.sha256">
        <div class="flex items-center gap-3 flex-wrap">
          <UBadge :color="info.installed ? 'success' : 'neutral'">
            {{ info.installed ? t('ui.wasm_ready') : t('ui.wasm_missing') }}
          </UBadge>
          <span class="text-sm">{{ formatFileSize(info.size) }}</span>
          <UButton size="sm" variant="ghost" icon="i-lucide-refresh-cw" :disabled="!!busy" @click="request('status')">
            {{ t('ui.wasm_refresh') }}
          </UButton>
        </div>
        <p class="text-xs font-mono break-all text-muted">SHA-256 {{ info.sha256 }}</p>
        <p v-if="info.offline" class="text-sm">{{ t('ui.wasm_offline') }}</p>
        <div v-else class="flex flex-wrap items-center gap-4">
          <UCheckbox :model-value="info.automatic" :label="t('ui.wasm_auto')" :disabled="!!busy"
            @update:model-value="automatic => request('configure', { method: 'PUT', body: JSON.stringify({ automatic }) })" />
          <UButton v-if="!info.installed" :disabled="!!busy" :loading="busy === 'download'"
            @click="request('download', { method: 'POST' })">{{ t('ui.wasm_install') }}</UButton>
        </div>
        <div class="border-t border-default pt-3 space-y-2">
          <p class="text-sm">{{ t('ui.wasm_help') }}</p>
          <div class="flex flex-wrap items-center gap-4">
            <USelect v-model="selectedURL" :items="downloadOptions" value-key="value" label-key="label" class="w-56"
              :aria-label="t('ui.wasm_source')" />
            <a :href="selectedURL || info.downloadURL" class="text-primary underline text-sm" target="_blank" rel="noopener noreferrer">
              {{ t('ui.wasm_link') }}
            </a>
            <input ref="picker" type="file" accept=".br" hidden @change="upload" />
            <UButton variant="outline" icon="i-lucide-upload" :disabled="!!busy" :loading="busy === 'upload'" @click="picker.click()">
              {{ t('ui.wasm_upload') }}
            </UButton>
          </div>
        </div>
      </template>
      <p v-else-if="info">{{ t('ui.wasm_no_manifest') }}</p>
      <p v-if="error" role="alert" class="text-sm text-error">{{ error }}</p>
      <UButton v-if="!info && error" @click="request('status')">{{ t('ui.wasm_refresh') }}</UButton>
    </div>
  </UCard>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { apiFetch } from '../utils/api.js'
import { formatFileSize } from '../utils/format.js'

const { t } = useI18n()
const picker = ref(null)
const info = ref(null)
const error = ref('')
const busy = ref('')
const selectedURL = ref('')

// Mirrors first, upstream last, exactly as the server would try them. Older
// servers only send downloadURL, which still yields a single choice.
const downloadOptions = computed(() => {
  const urls = info.value?.downloadURLs?.length ? info.value.downloadURLs : [info.value?.downloadURL].filter(Boolean)
  return urls.map(url => ({ value: url, label: hostOf(url) }))
})

function hostOf(url) {
  try {
    return new URL(url).host
  } catch {
    return url
  }
}

async function request(action, options = {}) {
  if (busy.value) return
  busy.value = action
  error.value = ''
  try {
    const suffix = ['download', 'upload'].includes(action) ? '/' + action : ''
    const response = await apiFetch('/api/admin/document-component' + suffix, options)
    if (response.status === 422) error.value = t('ui.wasm_wrong')
    else if (!response.ok) error.value = t('ui.wasm_failed')
    else {
      info.value = await response.json()
      // Keep a manual choice across refreshes; only fall back when it vanished.
      if (!downloadOptions.value.some(option => option.value === selectedURL.value)) {
        selectedURL.value = downloadOptions.value[0]?.value || ''
      }
    }
  } catch {
    error.value = t('ui.wasm_failed')
  } finally {
    busy.value = ''
  }
}

function upload(event) {
  const file = event.target.files[0]
  event.target.value = ''
  if (!file) return
  if (file.size !== info.value.size) {
    error.value = t('ui.wasm_wrong')
    return
  }
  request('upload', { method: 'POST', headers: { 'Content-Type': 'application/octet-stream' }, body: file })
}
onMounted(() => request('status'))
</script>
