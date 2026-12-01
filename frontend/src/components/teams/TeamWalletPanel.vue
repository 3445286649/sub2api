<template>
  <div class="space-y-4">
    <section class="card relative overflow-hidden p-6">
      <div class="pointer-events-none absolute -right-16 -top-16 h-48 w-48 rounded-full bg-primary-400/10 blur-2xl dark:bg-primary-500/10" />
      <div class="relative flex flex-wrap items-end justify-between gap-6">
        <div>
          <p class="flex items-center gap-2 text-sm text-gray-500 dark:text-dark-400">
            <Icon name="creditCard" size="sm" />
            {{ t('teams.wallet.balance') }}
          </p>
          <p class="mt-2 text-3xl font-bold tabular-nums text-gray-900 dark:text-white">{{ money(team.balance) }}</p>
          <p v-if="team.frozen_balance" class="mt-1 text-sm text-amber-600 dark:text-amber-400">
            {{ t('teams.wallet.frozen') }} {{ money(team.frozen_balance) }}
          </p>
          <p class="mt-3 max-w-xl text-xs text-gray-500 dark:text-dark-400">{{ t('teams.wallet.hint') }}</p>
        </div>
        <div class="flex flex-wrap gap-2">
          <button v-if="owner" class="btn btn-secondary" @click="emit('withdraw')">
            <Icon name="arrowUp" size="sm" />
            {{ t('teams.wallet.withdraw') }}
          </button>
          <button class="btn btn-primary" @click="emit('deposit')">
            <Icon name="arrowDown" size="sm" />
            {{ t('teams.wallet.deposit') }}
          </button>
        </div>
      </div>
    </section>

    <section class="card overflow-hidden">
      <div class="border-b border-gray-100 px-5 py-4 dark:border-dark-700/60">
        <h2 class="font-semibold text-gray-900 dark:text-white">{{ t('teams.wallet.ledgerTitle') }}</h2>
      </div>
      <DataTable :columns="columns" :data="ledger" row-key="id" :loading="busy" :sticky-first-column="false">
        <template #cell-created_at="{ row }">
          <span class="whitespace-nowrap text-sm text-gray-600 dark:text-gray-300">{{ formatDateTime(row.created_at) }}</span>
        </template>
        <template #cell-action="{ row }">
          <span class="badge" :class="actionClass(row.action)">{{ actionLabel(row.action) }}</span>
        </template>
        <template #cell-amount="{ row }">
          <span
            class="font-medium tabular-nums"
            :class="row.amount < 0 ? 'text-red-600 dark:text-red-400' : 'text-emerald-600 dark:text-emerald-400'"
          >{{ row.amount > 0 ? '+' : '' }}{{ money(row.amount) }}</span>
        </template>
        <template #cell-team_balance_after="{ row }">
          <span class="tabular-nums">{{ money(row.team_balance_after) }}</span>
        </template>
        <template #cell-note="{ row }">
          <span class="text-sm text-gray-500 dark:text-dark-400">{{ row.note || '—' }}</span>
        </template>
        <template #empty>
          <p class="py-10 text-center text-sm text-gray-500 dark:text-dark-400">{{ t('teams.wallet.empty') }}</p>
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
import Icon from '@/components/icons/Icon.vue'
import type { Column } from '@/components/common/types'
import type { Team, TeamLedger } from '@/api/teams'
import { formatDateTime } from '@/utils/format'
import { formatTeamMoney as money } from '@/utils/teamMoney'

defineProps<{
  team: Team
  ledger: TeamLedger[]
  total: number
  page: number
  pageSize: number
  busy: boolean
  owner: boolean
}>()
const emit = defineEmits<{ deposit: []; withdraw: []; page: [number] }>()
const { t, te } = useI18n()

const columns = computed<Column[]>(() => [
  { key: 'created_at', label: t('teams.wallet.time') },
  { key: 'action', label: t('teams.wallet.action') },
  { key: 'amount', label: t('teams.wallet.amount') },
  { key: 'team_balance_after', label: t('teams.wallet.balanceAfter') },
  { key: 'note', label: t('teams.wallet.note') },
])
const actionTone: Record<string, string> = {
  deposit: 'badge-success',
  withdraw: 'badge-warning',
  admin_adjust: 'badge-purple',
  dissolve_refund: 'badge-warning',
}
const actionClass = (action: string) => actionTone[action] || 'badge-gray'
const actionLabel = (action: string) => (te(`teams.wallet.actions.${action}`) ? t(`teams.wallet.actions.${action}`) : action)
</script>
