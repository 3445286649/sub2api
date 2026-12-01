<template>
  <section class="card overflow-hidden">
    <div class="flex flex-wrap items-center gap-3 border-b border-gray-100 px-5 py-4 dark:border-dark-700/60">
      <div class="mr-auto">
        <h2 class="flex items-center gap-2 font-semibold text-gray-900 dark:text-white">
          {{ t('teams.members.title') }}
          <span class="badge badge-gray">{{ members.length }}</span>
        </h2>
      </div>
      <div class="relative w-full sm:w-56">
        <Icon name="search" size="sm" class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-gray-400" />
        <input v-model="query" class="input py-2 pl-9" :placeholder="t('teams.members.search')" :aria-label="t('teams.members.search')" />
      </div>
      <button v-if="manager" class="btn btn-primary" @click="emit('invite')">
        <Icon name="userPlus" size="sm" />
        {{ t('teams.members.invite') }}
      </button>
    </div>
    <DataTable :columns="columns" :data="filtered" row-key="user_id" :sticky-first-column="false">
      <template #cell-member="{ row }">
        <div class="flex items-center gap-3">
          <TeamAvatar :name="row.username || row.email" :seed="row.user_id" size="sm" rounded="full" />
          <div class="min-w-0">
            <p class="flex items-center gap-1.5 truncate font-medium text-gray-900 dark:text-white">
              {{ row.username || row.email || `#${row.user_id}` }}
              <span v-if="row.user_id === meId" class="badge badge-primary">{{ t('teams.members.you') }}</span>
            </p>
            <p v-if="row.email && row.username" class="truncate text-xs text-gray-500 dark:text-dark-400">{{ row.email }}</p>
          </div>
        </div>
      </template>
      <template #cell-role="{ row }">
        <span class="badge" :class="roleBadgeClass[row.role as TeamRole]">{{ t(`teams.roles.${row.role}`) }}</span>
      </template>
      <template #cell-status="{ row }">
        <span class="badge" :class="statusBadgeClass(row.status)">{{ statusLabel(row.status) }}</span>
      </template>
      <template #cell-quota="{ row }">
        <span v-if="row.quota_used == null" class="text-gray-400 dark:text-dark-500">—</span>
        <div v-else class="min-w-[9rem]">
          <p class="tabular-nums text-sm">
            {{ money(row.quota_used) }}
            <span class="text-gray-400 dark:text-dark-500">/ {{ quota(row.quota_limit) }}</span>
          </p>
          <TeamProgress v-if="row.quota_limit" class="mt-1.5" :used="row.quota_used" :limit="row.quota_limit" thin />
        </div>
      </template>
      <template #cell-actions="{ row }">
        <div v-if="canManage(row)" class="flex items-center gap-1">
          <button class="team-icon-btn" :title="t('teams.members.edit')" :aria-label="t('teams.members.edit')" @click="emit('edit', row)">
            <Icon name="edit" size="sm" />
          </button>
          <button class="team-icon-btn" :title="t('teams.members.resetQuota')" :aria-label="t('teams.members.resetQuota')" @click="emit('reset', row)">
            <Icon name="sync" size="sm" />
          </button>
          <button class="team-icon-btn team-icon-btn-danger" :title="t('teams.members.remove')" :aria-label="t('teams.members.remove')" @click="emit('remove', row)">
            <Icon name="trash" size="sm" />
          </button>
        </div>
      </template>
      <template #empty>
        <p class="py-10 text-center text-sm text-gray-500 dark:text-dark-400">{{ t('teams.members.empty') }}</p>
      </template>
    </DataTable>
  </section>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import DataTable from '@/components/common/DataTable.vue'
import Icon from '@/components/icons/Icon.vue'
import type { Column } from '@/components/common/types'
import type { TeamMember, TeamRole } from '@/api/teams'
import { formatTeamMoney as money } from '@/utils/teamMoney'
import TeamAvatar from './TeamAvatar.vue'
import TeamProgress from './TeamProgress.vue'
import { roleBadgeClass, statusBadgeClass } from './teamUi'

const props = defineProps<{ members: TeamMember[]; manager: boolean; owner: boolean; meId?: number }>()
const emit = defineEmits<{ invite: []; edit: [TeamMember]; reset: [TeamMember]; remove: [TeamMember] }>()
const { t, te } = useI18n()
const query = ref('')

const columns = computed<Column[]>(() => [
  { key: 'member', label: t('teams.members.member') },
  { key: 'role', label: t('teams.members.role') },
  { key: 'status', label: t('teams.members.status') },
  { key: 'quota', label: t('teams.members.quota') },
  ...(props.manager ? [{ key: 'actions', label: t('teams.members.actions') }] : []),
])
const rolePriority: Record<string, number> = { owner: 0, admin: 1, member: 2 }
const filtered = computed(() => {
  const q = query.value.trim().toLowerCase()
  return props.members
    .filter((m) => !q || [m.username, m.email, String(m.user_id)].some((v) => v?.toLowerCase().includes(q)))
    .sort((a, b) => (rolePriority[a.role] ?? 9) - (rolePriority[b.role] ?? 9))
})
const quota = (value?: number) => (value ? money(value) : t('teams.unlimited'))
const statusLabel = (status: string) => (te(`teams.status.${status}`) ? t(`teams.status.${status}`) : status)
function canManage(member: TeamMember) {
  return props.manager && (props.owner ? member.role !== 'owner' : member.role === 'member')
}
</script>
