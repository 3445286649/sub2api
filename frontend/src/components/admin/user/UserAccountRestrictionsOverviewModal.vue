<template>
  <BaseDialog :show="show" :title="t('admin.users.restrictionOverview.title')" width="wide" @close="close">
    <div class="space-y-4">
      <p class="text-sm text-gray-500 dark:text-gray-400">{{ t('admin.users.restrictionOverview.hint') }}</p>
      <form class="flex gap-2" @submit.prevent="applyFilters">
        <input v-model="search" class="input min-w-0 flex-1" :aria-label="t('admin.users.restrictionOverview.search')" :placeholder="t('admin.users.restrictionOverview.search')" />
        <button type="submit" class="btn btn-secondary" :disabled="loading">{{ t('common.search') }}</button>
      </form>
      <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
        <input v-model="staleOnly" type="checkbox" class="h-4 w-4 rounded border-gray-300 text-primary-600" @change="applyFilters" />
        {{ t('admin.users.restrictionOverview.staleOnly') }}
      </label>
      <div class="max-h-96 overflow-y-auto rounded-lg border border-gray-200 dark:border-dark-600" :aria-busy="loading">
        <p v-if="loading" role="status" class="p-6 text-center text-sm">{{ t('common.loading') }}</p>
        <div v-else-if="loadError" role="alert" class="space-y-2 p-4 text-sm text-red-600 dark:text-red-400">
          <p>{{ loadError }}</p>
          <button type="button" class="btn btn-secondary" @click="load">{{ t('common.refresh') }}</button>
        </div>
        <p v-else-if="items.length === 0" class="p-6 text-center text-sm text-gray-500">{{ t('admin.users.restrictionOverview.empty') }}</p>
        <div v-for="item in items" v-else :key="keyOf(item)" class="flex items-center gap-3 border-b border-gray-100 p-3 last:border-0 dark:border-dark-700" data-test="restriction-row">
          <input v-model="selected" type="checkbox" :value="keyOf(item)" :disabled="restoring" :aria-label="item.user_email" class="h-4 w-4 shrink-0 rounded border-gray-300 text-primary-600" />
          <div class="min-w-0 flex-1">
            <p class="break-all text-sm text-gray-900 dark:text-white">{{ item.user_email }}</p>
            <p class="break-all text-xs text-gray-500">{{ item.group_name }} · {{ item.group_platform }}</p>
            <p class="break-all text-xs text-gray-500">#{{ item.account_id }} {{ item.account_name }} · {{ item.account_platform }} · {{ formatTime(item.created_at) }}</p>
            <div class="mt-1 flex flex-wrap gap-1">
              <span v-if="item.stale" class="rounded bg-red-100 px-1.5 py-0.5 text-xs text-red-700 dark:bg-red-900/30 dark:text-red-300">{{ t('admin.users.restrictionOverview.stale') }}</span>
              <span v-if="item.account_status !== 'active'" class="rounded bg-amber-100 px-1.5 py-0.5 text-xs text-amber-700 dark:bg-amber-900/30 dark:text-amber-300">{{ t('admin.users.restrictionOverview.accountInactive', { status: item.account_status }) }}</span>
              <span v-if="!item.account_schedulable" class="rounded bg-gray-100 px-1.5 py-0.5 text-xs text-gray-600 dark:bg-dark-700 dark:text-gray-300">{{ t('admin.users.restrictionOverview.unschedulable') }}</span>
            </div>
          </div>
          <button type="button" class="btn btn-secondary shrink-0" :disabled="restoring" @click="restore([item])">{{ t('admin.users.restrictionOverview.restore') }}</button>
        </div>
      </div>
      <div class="flex items-center justify-between gap-2 text-sm">
        <button type="button" class="btn btn-secondary" :disabled="page <= 1 || loading || restoring" @click="changePage(-1)">{{ t('admin.users.accountRestrictions.previousPage') }}</button>
        <span>{{ page }} / {{ totalPages }} · {{ t('admin.users.restrictionOverview.total', { count: total }) }}</span>
        <button type="button" class="btn btn-secondary" :disabled="page >= totalPages || loading || restoring" @click="changePage(1)">{{ t('admin.users.accountRestrictions.nextPage') }}</button>
      </div>
    </div>
    <template #footer>
      <div class="flex flex-wrap justify-end gap-3">
        <button type="button" class="btn btn-secondary" @click="close">{{ t('admin.users.restrictionOverview.close') }}</button>
        <button type="button" class="btn btn-primary" :disabled="restoring || selected.length === 0" @click="restore(selectedItems)">{{ t('admin.users.restrictionOverview.restoreSelected', { count: selected.length }) }}</button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import { useAppStore } from '@/stores/app'
import type { AccountRestrictionEntry } from '@/api/admin/users'
import BaseDialog from '@/components/common/BaseDialog.vue'

const props = defineProps<{ show: boolean }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const appStore = useAppStore()
const pageSize = 50
const items = ref<AccountRestrictionEntry[]>([])
const selected = ref<string[]>([])
const search = ref('')
const appliedSearch = ref('')
const staleOnly = ref(false)
const page = ref(1)
const total = ref(0)
const loading = ref(false)
const restoring = ref(false)
const loadError = ref('')
let controller: AbortController | undefined

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / pageSize)))
const selectedItems = computed(() => items.value.filter(item => selected.value.includes(keyOf(item))))

function keyOf(item: AccountRestrictionEntry) { return `${item.user_id}:${item.group_id}:${item.account_id}` }
function formatTime(value: string) { const date = new Date(value); return Number.isNaN(date.getTime()) ? value : date.toLocaleString() }
function close() { if (!restoring.value) emit('close') }

async function load() {
  controller?.abort()
  if (!props.show) return
  const current = new AbortController()
  controller = current
  loading.value = true
  loadError.value = ''
  selected.value = []
  try {
    const result = await adminAPI.users.listAccountRestrictionOverview({
      search: appliedSearch.value || undefined,
      stale_only: staleOnly.value || undefined,
      page: page.value,
      page_size: pageSize
    }, current.signal)
    if (current.signal.aborted) return
    items.value = result.items
    total.value = result.total
    // 恢复后当前页可能已空，退回到最后一页重新加载。
    if (result.items.length === 0 && result.total > 0 && page.value > 1) {
      page.value = Math.max(1, Math.ceil(result.total / pageSize))
      void load()
    }
  } catch {
    if (!current.signal.aborted) loadError.value = t('admin.users.restrictionOverview.loadError')
  } finally {
    if (!current.signal.aborted) loading.value = false
  }
}

function applyFilters() { appliedSearch.value = search.value.trim(); page.value = 1; void load() }
function changePage(delta: number) { page.value += delta; void load() }

async function restore(entries: AccountRestrictionEntry[]) {
  if (entries.length === 0 || restoring.value) return
  restoring.value = true
  try {
    const result = await adminAPI.users.removeAccountRestrictions(entries.map(item => ({
      user_id: item.user_id, group_id: item.group_id, account_id: item.account_id
    })))
    appStore.showSuccess(t('admin.users.restrictionOverview.restored', { count: result.removed }))
    await load()
  } catch {
    appStore.showError(t('admin.users.restrictionOverview.restoreError'))
  } finally {
    restoring.value = false
  }
}

watch(() => props.show, show => {
  if (show) {
    search.value = ''
    appliedSearch.value = ''
    staleOnly.value = false
    page.value = 1
    void load()
  } else {
    controller?.abort()
  }
}, { immediate: true })
onBeforeUnmount(() => controller?.abort())
</script>
