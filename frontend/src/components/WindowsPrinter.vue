<template>
  <UButton class="ms-2" icon="i-lucide-monitor" variant="outline" :disabled="busy" @click="open = true">
    {{ t('ui.smb_add') }}
  </UButton>
  <UModal v-model:open="open" :title="t('ui.smb_add')" :dismissible="!pending" :close="!pending">
    <template #body>
      <form class="space-y-4" @submit.prevent="submit">
        <p class="text-sm text-muted">{{ t('ui.smb_notice') }}</p>
        <fieldset class="grid grid-cols-1 sm:grid-cols-2 gap-3" :disabled="pending">
          <UFormField :label="t('ui.smb_server')" required>
            <UInput v-model.trim="form.server" class="w-full" placeholder="192.0.2.50" required />
          </UFormField>
          <UFormField :label="t('ui.smb_share')" required>
            <UInput v-model.trim="form.share" class="w-full" placeholder="EPSON-L380" required />
          </UFormField>
          <UFormField :label="t('ui.smb_domain')">
            <UInput v-model.trim="form.domain" class="w-full" placeholder="WINPC" />
          </UFormField>
          <UFormField :label="t('ui.username')" required>
            <UInput v-model.trim="form.username" class="w-full" autocomplete="off" placeholder="cups_print" required />
          </UFormField>
          <UFormField class="sm:col-span-2" :label="t('ui.password')" required>
            <UInput v-model="form.password" class="w-full" type="password" autocomplete="new-password" required />
          </UFormField>
        </fieldset>
        <div class="flex items-center flex-wrap gap-2">
          <UButton type="button" variant="outline" :loading="action === 'test'" :disabled="pending || !ready" @click="testConnection">
            {{ t('ui.smb_test') }}
          </UButton>
          <span v-if="tested" role="status" class="text-success text-sm">{{ t('ui.smb_connected') }}</span>
        </div>
        <USeparator />
        <UFormField :label="t('ui.smb_queue')" required>
          <UInput v-model.trim="queue" class="w-full" placeholder="EPSON-L380" maxlength="127" :disabled="pending" required />
        </UFormField>
        <UFormField :label="t('ui.smb_driver')" required>
          <div class="flex gap-2">
            <UInput v-model="query" class="flex-1" placeholder="L380" maxlength="128" :disabled="pending" @keydown.enter.prevent="search" />
            <UButton type="button" variant="outline" :loading="action === 'search'" :disabled="pending || !query.trim()" @click="search">{{ t('ui.search') }}</UButton>
          </div>
        </UFormField>
        <USelect v-if="models.length" v-model="model" class="w-full" :items="models" :placeholder="t('ui.select_driver')" :disabled="pending" />
        <UAlert v-if="error" color="error" variant="subtle" :title="error" />
        <div class="flex justify-end gap-2">
          <UButton type="button" color="neutral" variant="ghost" :disabled="pending" @click="open = false">{{ t('ui.cancel') }}</UButton>
          <UButton type="submit" :loading="action === 'setup'" :disabled="pending || busy || !ready || !queue || !model">{{ t('ui.confirm_and_add') }}</UButton>
        </div>
      </form>
    </template>
  </UModal>
</template>

<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { apiFetch, readError } from '../utils/api'

const props = defineProps({ busy: Boolean, setup: { type: Function, required: true } })
const emit = defineEmits(['logout'])
const { t, te } = useI18n()
const open = ref(false)
const form = reactive({ server: '', share: '', domain: '', username: '', password: '' })
const queue = ref('')
const query = ref('')
const models = ref([])
const model = ref()
const action = ref('')
const tested = ref(false)
const error = ref('')
const pending = computed(() => !!action.value)
const ready = computed(() => !!(form.server && form.share && form.username && form.password))

watch(form, () => { tested.value = false })
watch(query, () => { models.value = []; model.value = undefined })
watch(open, (value) => {
  if (value) return
  form.password = ''
  error.value = ''
  tested.value = false
})

async function run(kind, fn) {
  if (pending.value) return
  action.value = kind
  error.value = ''
  try {
    await fn()
  } catch (err) {
    const key = 'ui.' + err.message
    error.value = te(key) ? t(key) : err.message
  } finally {
    action.value = ''
  }
}

async function request(path, options = {}) {
  const response = await apiFetch('/api/admin/drivers/smb/' + path, {
    ...options, signal: AbortSignal.timeout(30000)
  }, () => emit('logout'))
  if (!response.ok) throw new Error(await readError(response))
  return response.json()
}

function testConnection() {
  run('test', async () => {
    tested.value = false
    await request('test', { method: 'POST', body: JSON.stringify(form) })
    tested.value = true
  })
}

function search() {
  if (!query.value.trim()) return
  run('search', async () => {
    model.value = undefined
    models.value = (await request('models?q=' + encodeURIComponent(query.value.trim())))
      .map(item => ({ ...item, label: item.label + ' · ' + item.value }))
    if (!models.value.length) error.value = t('ui.smb_no_model')
  })
}

function submit() {
  if (props.busy || !ready.value || !model.value || !queue.value) return
  run('setup', async () => {
    await props.setup({ ...form, queue: queue.value, model: model.value })
    open.value = false
    queue.value = ''
    query.value = ''
  })
}
</script>
