<template>
  <div class="space-y-4">
    <div class="grid gap-4 lg:grid-cols-5">
      <section class="card p-5 lg:col-span-2">
        <h2 class="font-semibold text-gray-900 dark:text-white">{{ t('teams.usage.summaryTitle') }}</h2>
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
      <div class="border-b border-gray-100 px-5 py-4 dark:border-dark-700/60">
        <h2 class="font-semibold text-gray-900 dark:text-white">{{ t('teams.usage.recordsTitle') }}</h2>
      </div>
      <DataTable :columns="columns" :data="records" row-key="id" :loading="busy" :sticky-first-column="false">
        <template #cell-created_at="{ row }">
          <span class="whitespace-nowrap text-sm text-gray-600 dark:text-gray-300">{{ formatDateTime(row.created_at) }}</span>
        </template>
        <template #cell-member="{ row }">
          <span class="text-sm">{{ memberNames[row.user_id] || `#${row.user_id}` }}</span>
        </template>
        <template #cell-model="{ row }">
          <span class="inline-flex items-center gap-1.5">
            <ModelIcon :model="row.model" size="16px" />
            <span class="font-mono text-xs">{{ row.model }}</span>
          </span>
        </template>
        <template #cell-tokens="{ row }">
          <span class="whitespace-nowrap tabular-nums text-sm">
            {{ formatNumber(row.input_tokens) }}
            <span class="text-gray-400 dark:text-dark-500">/</span>
            {{ formatNumber(row.output_tokens) }}
          </span>
        </template>
        <template #cell-actual_cost="{ row }">
          <span class="font-medium tabular-nums text-gray-900 dark:text-white">{{ money(row.actual_cost) }}</span>
        </template>
        <template #empty>
          <p class="py-10 text-center text-sm text-gray-500 dark:text-dark-400">{{ t('teams.usage.noRecords') }}</p>
        </template>
      </DataTable>
      <div v-if="total > pageSize" class="border-t border-gray-100 px-4 py-3 dark:border-dark-700/60">
        <Pagination :total="total" :page="page" :page-size="pageSize" :show-page-size-selector="false" @update:page="emit('page', $event)" />
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import DataTable from '@/components/common/DataTable.vue'
import Pagination from '@/components/common/Pagination.vue'
import ModelIcon from '@/components/common/ModelIcon.vue'
import type { Column } from '@/components/common/types'
import type { TeamUsage, TeamUsageRecord } from '@/api/teams'
import { formatDateTime, formatNumber } from '@/utils/format'
import { formatTeamMoney as money } from '@/utils/teamMoney'
import TeamAvatar from './TeamAvatar.vue'

const props = defineProps<{
  usage: TeamUsage | null
  records: TeamUsageRecord[]
  total: number
  page: number
  pageSize: number
  busy: boolean
  manager: boolean
  memberNames: Record<number, string>
}>()
const emit = defineEmits<{ page: [number] }>()
const { t } = useI18n()

const summary = computed(() => [
  { label: t('teams.usage.requests'), value: formatNumber(props.usage?.requests || 0) },
  { label: t('teams.usage.cost'), value: money(props.usage?.actual_cost) },
  { label: t('teams.usage.inputTokens'), value: formatNumber(props.usage?.input_tokens || 0) },
  { label: t('teams.usage.outputTokens'), value: formatNumber(props.usage?.output_tokens || 0) },
])
const ranking = computed(() => {
  const members = [...(props.usage?.members || [])].sort((a, b) => b.actual_cost - a.actual_cost)
  const top = members[0]?.actual_cost || 0
  return members.map((m) => ({ ...m, share: top > 0 ? Math.max(2, (m.actual_cost / top) * 100) : 0 }))
})
const columns = computed<Column[]>(() => [
  { key: 'created_at', label: t('teams.usage.time') },
  ...(props.manager ? [{ key: 'member', label: t('teams.usage.member') }] : []),
  { key: 'model', label: t('teams.usage.model') },
  { key: 'tokens', label: t('teams.usage.tokens') },
  { key: 'actual_cost', label: t('teams.usage.cost') },
])
</script>
