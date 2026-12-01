<template>
  <div class="space-y-4">
    <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
      <div class="card p-5">
        <div class="flex items-start gap-4">
          <div class="stat-icon stat-icon-primary"><Icon name="dollar" size="md" /></div>
          <div class="min-w-0 flex-1">
            <p class="stat-label">{{ manager ? t('teams.stats.balance') : t('teams.stats.myQuota') }}</p>
            <p class="stat-value mt-1 tabular-nums" :title="manager ? money(team.balance) : quota(team.my_quota_limit)">
              {{ manager ? money(team.balance) : quota(team.my_quota_limit) }}
            </p>
            <p v-if="manager && team.frozen_balance" class="mt-1 text-xs text-amber-600 dark:text-amber-400">
              {{ t('teams.stats.frozen', { amount: money(team.frozen_balance) }) }}
            </p>
          </div>
        </div>
      </div>
      <div class="card p-5">
        <div class="flex items-start gap-4">
          <div class="stat-icon stat-icon-success"><Icon name="chartBar" size="md" /></div>
          <div class="min-w-0 flex-1">
            <p class="stat-label">{{ t('teams.stats.myUsed') }}</p>
            <p class="stat-value mt-1 tabular-nums">{{ money(team.my_quota_used) }}</p>
            <template v-if="team.my_quota_limit">
              <TeamProgress class="mt-2" :used="team.my_quota_used" :limit="team.my_quota_limit" thin />
              <p class="mt-1 text-xs text-gray-500 dark:text-dark-400">
                {{ t('teams.stats.ofLimit', { limit: money(team.my_quota_limit) }) }}
              </p>
            </template>
          </div>
        </div>
      </div>
      <div class="card p-5">
        <div class="flex items-start gap-4">
          <div class="stat-icon bg-violet-100 text-violet-600 dark:bg-violet-900/30 dark:text-violet-400"><Icon name="users" size="md" /></div>
          <div class="min-w-0 flex-1">
            <p class="stat-label">{{ t('teams.stats.members') }}</p>
            <p class="stat-value mt-1 tabular-nums">{{ team.member_count }} / {{ team.max_members }}</p>
            <TeamProgress class="mt-2" :used="team.member_count" :limit="team.max_members" thin />
            <p class="mt-1 text-xs text-gray-500 dark:text-dark-400">
              {{ t('teams.stats.seats', { count: Math.max(0, team.max_members - team.member_count) }) }}
            </p>
          </div>
        </div>
      </div>
      <div class="card p-5">
        <div class="flex items-start gap-4">
          <div class="stat-icon stat-icon-warning"><Icon name="trendingUp" size="md" /></div>
          <div class="min-w-0 flex-1">
            <p class="stat-label">{{ t('teams.stats.cost30d') }}</p>
            <p class="stat-value mt-1 tabular-nums">{{ money(usage?.actual_cost) }}</p>
            <p class="mt-1 text-xs text-gray-500 dark:text-dark-400">
              {{ t('teams.stats.requests', { count: formatNumber(usage?.requests || 0) }) }}
            </p>
          </div>
        </div>
      </div>
    </div>

    <div v-if="team.daily_limit_usd || team.monthly_limit_usd" class="card grid gap-5 p-5 md:grid-cols-2">
      <div v-for="item in budgets" :key="item.label">
        <div class="mb-2 flex items-baseline justify-between gap-2 text-sm">
          <span class="font-medium text-gray-700 dark:text-gray-300">{{ item.label }}</span>
          <span class="tabular-nums text-gray-500 dark:text-dark-400">
            {{ money(item.used) }} / {{ quota(item.limit) }}
          </span>
        </div>
        <TeamProgress :used="item.used" :limit="item.limit" />
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import type { Team, TeamUsage } from '@/api/teams'
import { formatNumber } from '@/utils/format'
import { formatTeamMoney as money } from '@/utils/teamMoney'
import TeamProgress from './TeamProgress.vue'

const props = defineProps<{ team: Team; usage: TeamUsage | null; manager: boolean }>()
const { t } = useI18n()
const quota = (value?: number) => (value ? money(value) : t('teams.unlimited'))
const budgets = computed(() => [
  { label: t('teams.stats.dailyBudget'), used: props.team.daily_usage_usd || 0, limit: props.team.daily_limit_usd || 0 },
  { label: t('teams.stats.monthlyBudget'), used: props.team.monthly_usage_usd || 0, limit: props.team.monthly_limit_usd || 0 },
])
</script>
