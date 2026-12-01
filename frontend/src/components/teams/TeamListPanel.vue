<template>
  <div class="space-y-6">
    <section
      v-if="invitations.length"
      class="card overflow-hidden border-primary-200/70 dark:border-primary-500/30"
      :aria-label="t('teams.invites.pendingTitle')"
    >
      <div class="flex items-center gap-2 border-b border-primary-100 bg-primary-50/70 px-5 py-3 dark:border-primary-500/20 dark:bg-primary-500/10">
        <Icon name="mail" size="sm" class="text-primary-600 dark:text-primary-400" />
        <h2 class="text-sm font-semibold text-primary-700 dark:text-primary-300">
          {{ t('teams.invites.pendingTitle') }}
        </h2>
        <span class="badge badge-primary ml-auto">{{ invitations.length }}</span>
      </div>
      <ul class="divide-y divide-gray-100 dark:divide-dark-700/60">
        <li
          v-for="invite in invitations"
          :key="invite.id"
          class="flex flex-wrap items-center gap-3 px-5 py-4"
        >
          <TeamAvatar :name="invite.team_name" :seed="invite.team_id" />
          <div class="min-w-0 flex-1">
            <p class="truncate text-sm text-gray-900 dark:text-white">
              <span class="font-semibold">{{ invite.team_name }}</span>
              <span class="text-gray-500 dark:text-dark-400">
                {{ t('teams.invites.pendingLine', { role: t(`teams.roles.${invite.role}`) }) }}
              </span>
            </p>
            <p class="mt-0.5 text-xs text-gray-500 dark:text-dark-400">
              {{ t('teams.invites.expiresAt', { time: formatDateTime(invite.expires_at) }) }}
            </p>
          </div>
          <div class="flex gap-2">
            <button class="btn btn-secondary btn-sm" :disabled="busy" @click="emit('decline', invite.id)">
              {{ t('teams.invites.decline') }}
            </button>
            <button class="btn btn-primary btn-sm" :disabled="busy" @click="emit('accept', invite.id)">
              <Icon name="check" size="xs" />
              {{ t('teams.invites.accept') }}
            </button>
          </div>
        </li>
      </ul>
    </section>

    <div v-if="!teams.length" class="card py-6">
      <EmptyState
        :title="t('teams.emptyTitle')"
        :description="t('teams.emptyDescription')"
        :action-text="t('teams.create')"
        @action="emit('create')"
      >
        <template #icon><Icon name="users" size="xl" class="text-gray-400 dark:text-dark-400" /></template>
      </EmptyState>
    </div>

    <section v-else>
      <h2 class="mb-3 flex items-center gap-2 text-sm font-semibold text-gray-700 dark:text-gray-300">
        {{ t('teams.myTeams') }}
        <span class="badge badge-gray">{{ teams.length }}</span>
      </h2>
      <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
        <RouterLink
          v-for="item in teams"
          :key="item.id"
          :to="`/teams/${item.id}`"
          class="card card-hover group flex flex-col p-5 focus:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/50"
        >
          <div class="flex items-start gap-3">
            <TeamAvatar :name="item.name" :seed="item.id" />
            <div class="min-w-0 flex-1">
              <h3 class="truncate font-semibold text-gray-900 group-hover:text-primary-600 dark:text-white dark:group-hover:text-primary-400">
                {{ item.name }}
              </h3>
              <div class="mt-1 flex flex-wrap gap-1.5">
                <span class="badge" :class="roleBadgeClass[item.my_role]">{{ t(`teams.roles.${item.my_role}`) }}</span>
                <span v-if="item.status !== 'active'" class="badge badge-warning">{{ t('teams.teamDisabled') }}</span>
              </div>
            </div>
            <Icon name="chevronRight" size="sm" class="mt-1 text-gray-300 transition-transform group-hover:translate-x-0.5 group-hover:text-primary-500 dark:text-dark-500" />
          </div>
          <p class="mt-3 line-clamp-2 min-h-[2.5rem] text-sm text-gray-500 dark:text-dark-400">
            {{ item.description || t('teams.noDescription') }}
          </p>
          <div class="mt-4 flex items-end justify-between border-t border-gray-100 pt-4 dark:border-dark-700/60">
            <span class="inline-flex items-center gap-1.5 text-sm text-gray-600 dark:text-gray-300">
              <Icon name="users" size="sm" class="text-gray-400 dark:text-dark-400" />
              {{ t('teams.memberCount', { count: item.member_count }) }}
            </span>
            <div class="text-right">
              <p class="text-xs text-gray-500 dark:text-dark-400">
                {{ item.balance == null ? t('teams.myQuotaUsed') : t('teams.teamBalance') }}
              </p>
              <p class="font-semibold tabular-nums text-gray-900 dark:text-white">
                {{ money(item.balance == null ? item.my_quota_used : item.balance) }}
              </p>
            </div>
          </div>
        </RouterLink>
        <button
          type="button"
          class="flex min-h-[11rem] flex-col items-center justify-center gap-2 rounded-2xl border-2 border-dashed border-gray-200 bg-white/40 p-5 text-gray-500 transition-colors hover:border-primary-400 hover:text-primary-600 dark:border-dark-700 dark:bg-dark-800/30 dark:text-dark-400 dark:hover:border-primary-500/60 dark:hover:text-primary-400"
          @click="emit('create')"
        >
          <span class="flex h-10 w-10 items-center justify-center rounded-xl bg-gray-100 dark:bg-dark-700">
            <Icon name="plus" size="md" />
          </span>
          <span class="text-sm font-medium">{{ t('teams.create') }}</span>
          <span class="text-xs">{{ t('teams.createHint') }}</span>
        </button>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import EmptyState from '@/components/common/EmptyState.vue'
import Icon from '@/components/icons/Icon.vue'
import type { Team, TeamInvitation } from '@/api/teams'
import { formatDateTime } from '@/utils/format'
import { formatTeamMoney as money } from '@/utils/teamMoney'
import TeamAvatar from './TeamAvatar.vue'
import { roleBadgeClass } from './teamUi'

defineProps<{ teams: Team[]; invitations: TeamInvitation[]; busy: boolean }>()
const emit = defineEmits<{ create: []; accept: [id: number]; decline: [id: number] }>()
const { t } = useI18n()
</script>
