<template>
  <section class="card overflow-hidden">
    <div class="flex flex-wrap items-center gap-3 border-b border-gray-100 px-5 py-4 dark:border-dark-700/60">
      <h2 class="mr-auto flex items-center gap-2 font-semibold text-gray-900 dark:text-white">
        {{ t('teams.invitations.title') }}
        <span class="badge badge-gray">{{ invitations.length }}</span>
      </h2>
      <button class="btn btn-primary" @click="emit('create')">
        <Icon name="userPlus" size="sm" />
        {{ t('teams.invitations.create') }}
      </button>
    </div>
    <DataTable :columns="columns" :data="invitations" row-key="id" :sticky-first-column="false">
      <template #cell-invite_type="{ row }">
        <span class="inline-flex items-center gap-2 text-sm">
          <span class="flex h-7 w-7 items-center justify-center rounded-lg bg-gray-100 text-gray-500 dark:bg-dark-700 dark:text-dark-300">
            <Icon :name="row.invite_type === 'link' ? 'link' : 'mail'" size="xs" />
          </span>
          {{ row.invite_type === 'link' ? t('teams.invitations.link') : t('teams.invitations.direct') }}
        </span>
      </template>
      <template #cell-recipient="{ row }"><span class="text-sm">{{ row.invitee_email || '—' }}</span></template>
      <template #cell-email="{ row }"><TeamInvitationEmailButton v-if="row.invite_type === 'direct'" :team-id="teamId" :invitation="row" compact /></template>
      <template #cell-role="{ row }">
        <span class="badge" :class="roleBadgeClass[row.role as TeamRole]">{{ t(`teams.roles.${row.role}`) }}</span>
      </template>
      <template #cell-uses="{ row }">
        <div class="min-w-[6rem]">
          <p class="tabular-nums text-sm">{{ row.used_count }} / {{ row.max_uses }}</p>
          <TeamProgress v-if="displayStatus(row) === 'pending'" class="mt-1.5" :used="row.used_count" :limit="row.max_uses" thin />
        </div>
      </template>
      <template #cell-expires_at="{ row }">
        <p class="whitespace-nowrap text-sm text-gray-700 dark:text-gray-300">{{ formatDateTime(row.expires_at) }}</p>
        <p class="text-xs" :class="isExpired(row) ? 'text-amber-600 dark:text-amber-400' : 'text-gray-500 dark:text-dark-400'">
          {{ isExpired(row) ? t('teams.invitations.expired') : remaining(row.expires_at) }}
        </p>
      </template>
      <template #cell-status="{ row }">
        <span class="badge" :class="statusBadgeClass(displayStatus(row))">{{ statusLabel(displayStatus(row)) }}</span>
      </template>
      <template #cell-actions="{ row }">
        <button
          v-if="row.status === 'pending' && !isExpired(row)"
          class="btn btn-ghost btn-sm text-red-600 hover:bg-red-50 dark:text-red-400 dark:hover:bg-red-500/10"
          @click="emit('revoke', row)"
        >
          <Icon name="ban" size="xs" />
          {{ t('teams.invitations.revoke') }}
        </button>
      </template>
      <template #empty>
        <p class="py-10 text-center text-sm text-gray-500 dark:text-dark-400">{{ t('teams.invitations.empty') }}</p>
      </template>
    </DataTable>
  </section>
</template>

<script setup lang="ts">
import TeamInvitationEmailButton from './TeamInvitationEmailButton.vue'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import DataTable from '@/components/common/DataTable.vue'
import Icon from '@/components/icons/Icon.vue'
import type { Column } from '@/components/common/types'
import type { TeamInvitation, TeamRole } from '@/api/teams'
import { formatDateTime } from '@/utils/format'
import TeamProgress from './TeamProgress.vue'
import { roleBadgeClass, statusBadgeClass } from './teamUi'

defineProps<{ invitations: TeamInvitation[]; teamId: number }>()
const emit = defineEmits<{ create: []; revoke: [TeamInvitation] }>()
const { t, te } = useI18n()

const columns = computed<Column[]>(() => [
  { key: 'invite_type', label: t('teams.invitations.type') },
  { key: 'recipient', label: t('teams.dialog.email') },
  { key: 'email', label: t('teams.email.delivery') },
  { key: 'role', label: t('teams.invitations.role') },
  { key: 'uses', label: t('teams.invitations.uses') },
  { key: 'expires_at', label: t('teams.invitations.expires') },
  { key: 'status', label: t('teams.invitations.status') },
  { key: 'actions', label: t('teams.invitations.actions') },
])
const isExpired = (row: TeamInvitation) => new Date(row.expires_at).getTime() < Date.now()
const displayStatus = (row: TeamInvitation) => (row.status === 'pending' && isExpired(row) ? 'expired' : row.status)
function remaining(expiresAt: string) {
  const hours = Math.max(1, Math.ceil((new Date(expiresAt).getTime() - Date.now()) / 3_600_000))
  const time = hours >= 48 ? t('teams.dialog.days', { count: Math.floor(hours / 24) }) : t('teams.dialog.hours', { count: hours })
  return t('teams.invitations.remaining', { time })
}
const statusLabel = (status: string) => (te(`teams.status.${status}`) ? t(`teams.status.${status}`) : status)
</script>
