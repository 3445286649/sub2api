<template>
  <div class="space-y-4">
    <div class="card flex flex-wrap items-center justify-between gap-3 p-4">
      <DateRangePicker v-model:start-date="startDate" v-model:end-date="endDate" @change="loadSummary" />
      <span class="text-xs text-gray-500 dark:text-dark-400">{{ t('teams.reporting.utcRange') }}</span>
      <button class="btn btn-secondary btn-sm" :disabled="loading" @click="loadSummary">{{ t('common.refresh') }}</button>
    </div>
    <div class="grid gap-4 lg:grid-cols-5">
      <section class="card p-5 lg:col-span-2">
        <h2 class="font-semibold text-gray-900 dark:text-white">{{ t('teams.reporting.periodSummary') }}</h2>
        <dl class="mt-4 grid grid-cols-2 gap-3">
          <div v-for="item in summary" :key="item.label" class="rounded-xl bg-gray-50 px-4 py-3 dark:bg-dark-900/40">
            <dt class="text-xs text-gray-500 dark:text-dark-400">{{ item.label }}</dt>
            <dd class="mt-1 truncate text-lg font-semibold tabular-nums text-gray-900 dark:text-white">{{ item.value }}</dd>
          </div>
        </dl>
      </section>
      <section class="card p-5 lg:col-span-3">
        <h2 class="font-semibold text-gray-900 dark:text-white">{{ t('teams.usage.rankingTitle') }}</h2>
        <p class="mt-1 text-xs text-gray-500 dark:text-dark-400">
          {{ manager ? t('teams.usage.managerHint') : t('teams.usage.memberHint') }}
        </p>
        <ul v-if="ranking.length" class="mt-4 space-y-3">
          <li v-for="item in ranking" :key="item.user_id" class="flex items-center gap-3">
            <TeamAvatar :name="item.username" :seed="item.user_id" size="sm" rounded="full" />
            <div class="min-w-0 flex-1">
              <div class="flex items-baseline justify-between gap-2 text-sm">
                <span class="truncate font-medium text-gray-800 dark:text-gray-200">{{ item.username || `#${item.user_id}` }}</span>
                <span class="shrink-0 tabular-nums text-gray-900 dark:text-white">{{ money(item.actual_cost) }}</span>
              </div>
              <div class="mt-1.5 flex items-center gap-2">
                <div class="h-1.5 flex-1 overflow-hidden rounded-full bg-gray-200/80 dark:bg-dark-700">
                  <div class="h-full rounded-full bg-gradient-to-r from-primary-500 to-primary-400" :style="{ width: `${item.share}%` }" />
                </div>
                <span class="w-24 shrink-0 text-right text-xs tabular-nums text-gray-500 dark:text-dark-400">
                  {{ t('teams.stats.requests', { count: formatNumber(item.requests) }) }}
                </span>
              </div>
            </div>
          </li>
        </ul>
        <p v-else class="mt-6 text-center text-sm text-gray-500 dark:text-dark-400">{{ t('teams.usage.noUsage') }}</p>
      </section>
    </div>

    <section class="card overflow-hidden">
      <div class="flex flex-wrap items-center justify-between gap-3 border-b border-gray-100 px-5 py-4 dark:border-dark-700/60">
        <h2 class="font-semibold">{{ t('teams.reporting.summary') }}</h2>
        <button class="btn btn-secondary btn-sm" @click="openRecords()">{{ t('teams.reporting.details') }}</button>
      </div>
      <DataTable :columns="columns" :data="memberRows" row-key="user_id" :loading="loading" :sticky-first-column="false">
        <template #cell-username="{ row }"><span>{{ row.username || '#' + row.user_id }}</span><span v-if="row.status === 'removed'" class="badge badge-gray ml-2">{{ t('teams.reporting.departed') }}</span></template>
        <template #cell-requests="{ row }">{{ formatNumber(row.requests) }}</template>
        <template #cell-tokens="{ row }">{{ formatNumber(row.input_tokens || 0) }} / {{ formatNumber(row.output_tokens || 0) }}</template>
        <template #cell-actual_cost="{ row }"><span class="tabular-nums">{{ money(row.actual_cost) }}</span></template>
        <template #cell-share="{ row }">{{ periodUsage?.actual_cost ? (row.actual_cost / periodUsage.actual_cost * 100).toFixed(1) : '0.0' }}%</template>
        <template #cell-actions="{ row }"><button class="btn btn-ghost btn-sm" @click="openRecords(row.user_id)">{{ t('teams.reporting.details') }}</button></template>
      </DataTable>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import DateRangePicker from '@/components/common/DateRangePicker.vue'
import { teamsAPI } from '@/api/teams'
import { useAppStore } from '@/stores/app'
import { useI18n } from 'vue-i18n'
import DataTable from '@/components/common/DataTable.vue'
import type { Column } from '@/components/common/types'
import type { TeamUsage, TeamMember } from '@/api/teams'
import { formatNumber } from '@/utils/format'
import { formatTeamMoney as money } from '@/utils/teamMoney'
import TeamAvatar from './TeamAvatar.vue'

const props = defineProps<{ usage: TeamUsage | null; teamId: number; members: TeamMember[]; manager: boolean }>()
const { t } = useI18n()
const router = useRouter()
const app = useAppStore()
const utcDate = (date: Date) => date.toISOString().slice(0, 10)
const startDate = ref(utcDate(new Date(Date.now() - 29 * 86400000)))
const endDate = ref(utcDate(new Date()))
const periodUsage = ref(props.usage)
const loading = ref(false)
let sequence = 0
async function loadSummary() {
  const current = ++sequence
  loading.value = true
  try {
    const value = await teamsAPI.usage(props.teamId, startDate.value, endDate.value)
    if (current === sequence) periodUsage.value = value
  } catch { if (current === sequence) app.showError(t('teams.loadFailed')) }
  finally { if (current === sequence) loading.value = false }
}
watch(() => props.teamId, () => { periodUsage.value = null; void loadSummary() }, { immediate: true })
const memberRows = computed(() => {
  const rows = [...(periodUsage.value?.members || [])]
  if (props.manager) for (const m of props.members) if (!rows.some(r => r.user_id === m.user_id)) rows.push({ user_id: m.user_id, username: m.username, status: m.status, requests: 0, actual_cost: 0, input_tokens: 0, output_tokens: 0 })
  return rows.sort((a, b) => b.actual_cost - a.actual_cost)
})
function openRecords(userId?: number) {
  router.push({ path: '/usage', query: { payer: 'team', team_id: props.teamId, view: props.manager ? 'team' : 'mine', user_id: userId, start_date: startDate.value, end_date: endDate.value, timezone: 'UTC' } })
}

const summary = computed(() => [
  { label: t('teams.usage.requests'), value: formatNumber(periodUsage.value?.requests || 0) },
  { label: t('teams.usage.cost'), value: money(periodUsage.value?.actual_cost) },
  { label: t('teams.usage.inputTokens'), value: formatNumber(periodUsage.value?.input_tokens || 0) },
  { label: t('teams.usage.outputTokens'), value: formatNumber(periodUsage.value?.output_tokens || 0) },
])
const ranking = computed(() => {
  const members = [...(periodUsage.value?.members || [])].sort((a, b) => b.actual_cost - a.actual_cost)
  const top = members[0]?.actual_cost || 0
  return members.map((m) => ({ ...m, share: top > 0 ? Math.max(2, (m.actual_cost / top) * 100) : 0 }))
})
const columns = computed<Column[]>(() => [
  { key: 'username', label: t('teams.usage.member') },
  { key: 'requests', label: t('teams.usage.requests') },
  { key: 'tokens', label: t('teams.usage.tokens') },
  { key: 'actual_cost', label: t('teams.usage.cost') },
  { key: 'share', label: t('teams.reporting.share') },
  { key: 'actions', label: t('teams.keys.actions') },
])
</script>
