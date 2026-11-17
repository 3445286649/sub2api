<template>
  <BaseDialog :show="show" :title="t('monitorCommon.sortTitle')" @close="close">
    <p class="mb-4 text-sm text-gray-500 dark:text-gray-400">{{ t('monitorCommon.sortHint') }}</p>
    <div v-if="loading" class="py-10 text-center text-sm" role="status">{{ t('common.loading') }}</div>
    <div v-else-if="error" class="space-y-3 text-sm text-red-600 dark:text-red-400" role="alert">
      {{ error }}
      <button type="button" class="btn btn-secondary" @click="load">{{ t('common.refresh') }}</button>
    </div>
    <VueDraggable v-else v-model="items" :animation="150" handle=".monitor-sort-handle" :disabled="saving" class="space-y-2" :aria-label="t('monitorCommon.sortTitle')">
      <div v-for="(item, index) in items" :key="item.id" class="flex items-center gap-3 rounded-xl border border-gray-200 bg-gray-50 p-3 dark:border-dark-600 dark:bg-dark-700">
        <span class="monitor-sort-handle cursor-grab select-none text-gray-400" aria-hidden="true">☰</span>
        <div class="min-w-0 flex-1">
          <div class="break-words text-sm font-medium text-gray-900 dark:text-gray-100">{{ item.name }}</div>
          <div class="mt-1 flex flex-wrap gap-2 text-xs text-gray-500 dark:text-gray-400">
            <span>{{ item.display_category || item.provider }}</span>
            <span>#{{ item.id }}</span>
            <span v-if="!item.enabled">{{ t('common.disabled') }}</span>
          </div>
        </div>
        <div class="flex shrink-0 gap-1">
          <button type="button" class="btn btn-secondary !px-2" :disabled="saving || index === 0" :aria-label="`${t('monitorCommon.moveUp')} ${item.name}`" @click="move(index, -1)">↑</button>
          <button type="button" class="btn btn-secondary !px-2" :disabled="saving || index === items.length - 1" :aria-label="`${t('monitorCommon.moveDown')} ${item.name}`" @click="move(index, 1)">↓</button>
        </div>
      </div>
    </VueDraggable>
    <template #footer>
      <button type="button" class="btn btn-secondary" :disabled="saving" @click="close">{{ t('common.cancel') }}</button>
      <button type="button" class="btn btn-primary" :disabled="loading || saving || !!error || items.length === 0" @click="save">{{ saving ? t('common.saving') : t('common.save') }}</button>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { VueDraggable } from 'vue-draggable-plus'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { getSortOrder, saveSortOrder, type MonitorOrderItem } from '@/api/admin/channelMonitor'
import { extractApiErrorMessage } from '@/utils/apiError'
import { useAppStore } from '@/stores/app'

const props = defineProps<{ show: boolean }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const { t } = useI18n()
const appStore = useAppStore()
const items = ref<MonitorOrderItem[]>([])
const version = ref('')
const loading = ref(false)
const saving = ref(false)
const error = ref('')
let requestVersion = 0
async function load() {
  const current = ++requestVersion
  loading.value = true
  error.value = ''
  try {
    const data = await getSortOrder()
    if (current !== requestVersion || !props.show) return
    items.value = data.items
    version.value = data.version
  } catch (e) {
    if (current === requestVersion) error.value = extractApiErrorMessage(e) || t('monitorCommon.sortLoadFailed')
  } finally {
    if (current === requestVersion) loading.value = false
  }
}
function close() { if (!saving.value) { requestVersion++; emit('close') } }
function move(index: number, offset: number) {
  const target = index + offset
  if (target < 0 || target >= items.value.length) return
  const [item] = items.value.splice(index, 1)
  items.value.splice(target, 0, item)
}
async function save() {
  saving.value = true
  try {
    await saveSortOrder(items.value.map(item => item.id), version.value)
    appStore.showSuccess(t('monitorCommon.sortSaved'))
    emit('saved')
    emit('close')
  } catch (e) {
    error.value = extractApiErrorMessage(e) || t('monitorCommon.sortSaveFailed')
  } finally { saving.value = false }
}
watch(() => props.show, show => { if (show) void load(); else requestVersion++ }, { immediate: true })
</script>
