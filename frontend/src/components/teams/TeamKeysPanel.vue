<template>
  <section class="card overflow-hidden">
    <div class="flex flex-wrap items-center gap-3 border-b border-gray-100 px-5 py-4 dark:border-dark-700/60">
      <div class="mr-auto min-w-0">
        <h2 class="flex items-center gap-2 font-semibold text-gray-900 dark:text-white">
          {{ t('teams.keys.title') }}
          <span class="badge badge-gray">{{ t('teams.keys.count', { count: keys.length, max: team.max_api_keys }) }}</span>
        </h2>
        <p class="mt-1 text-xs text-gray-500 dark:text-dark-400">{{ t('teams.keys.subtitle') }}</p>
      </div>
      <button v-if="canCreate" class="btn btn-primary" @click="emit('create')">
        <Icon name="plus" size="sm" />
        {{ t('teams.keys.create') }}
      </button>
    </div>
    <DataTable :columns="columns" :data="keys" row-key="id" :sticky-first-column="false">
      <template #cell-name="{ row }">
        <div class="min-w-[8rem]">
          <p class="truncate font-medium text-gray-900 dark:text-white">{{ row.name }}</p>
          <p v-if="row.group_name" class="mt-1">
            <span class="badge badge-gray">{{ row.group_name }}</span>
          </p>
        </div>
      </template>
      <template #cell-key="{ row }">
        <div class="flex items-center gap-1">
          <code
            class="max-w-[13rem] truncate rounded-lg bg-gray-100 px-2 py-1 font-mono text-xs text-gray-700 dark:bg-dark-700/70 dark:text-gray-200"
            :class="revealed[row.id] && 'select-all'"
            :title="revealed[row.id] ? t('teams.keys.autoHide') : undefined"
          >{{ revealed[row.id] || row.key_hint || 'stk_••••' }}</code>
          <template v-if="canView(row)">
            <button
              class="team-icon-btn"
              :disabled="pending[row.id]"
              :title="revealed[row.id] ? t('teams.keys.hide') : t('teams.keys.show')"
              :aria-label="revealed[row.id] ? t('teams.keys.hide') : t('teams.keys.show')"
              @click="toggle(row)"
            >
              <Icon :name="revealed[row.id] ? 'eyeOff' : 'eye'" size="sm" />
            </button>
            <button
              class="team-icon-btn"
              :disabled="pending[row.id]"
              :title="t('teams.keys.copy')"
              :aria-label="t('teams.keys.copy')"
              @click="copy(row)"
            >
              <Icon :name="copiedId === row.id ? 'check' : 'copy'" size="sm" :class="copiedId === row.id && 'text-emerald-500'" />
            </button>
          </template>
          <span
            v-else-if="!row.revealable && privileged(row)"
            class="badge badge-warning cursor-help"
            :title="t('teams.keys.legacyHint')"
          >{{ t('teams.keys.legacy') }}</span>
        </div>
      </template>
      <template #cell-holder="{ row }">
        <div class="flex items-center gap-2">
          <TeamAvatar :name="row.username" :seed="row.user_id" size="sm" rounded="full" />
          <span class="truncate text-sm">{{ row.username || `#${row.user_id}` }}</span>
        </div>
      </template>
      <template #cell-status="{ row }">
        <span class="badge" :class="statusBadgeClass(row.status)">{{ statusLabel(row.status) }}</span>
      </template>
      <template #cell-quota="{ row }">
        <div class="min-w-[9rem]">
          <p class="tabular-nums text-sm">
            {{ money(row.quota_used) }}
            <span class="text-gray-400 dark:text-dark-500">/ {{ row.quota ? money(row.quota) : t('teams.unlimited') }}</span>
          </p>
          <TeamProgress v-if="row.quota" class="mt-1.5" :used="row.quota_used" :limit="row.quota" thin />
        </div>
      </template>
      <template #cell-last_used_at="{ row }">
        <span class="whitespace-nowrap text-sm text-gray-500 dark:text-dark-400">
          {{ row.last_used_at ? formatRelativeTime(row.last_used_at) : t('teams.keys.neverUsed') }}
        </span>
      </template>
      <template #cell-actions="{ row }">
        <div class="flex items-center gap-1">
          <button v-if="canEdit(row)" class="team-icon-btn" :title="t('teams.keys.edit')" :aria-label="t('teams.keys.edit')" @click="emit('edit', row)">
            <Icon name="edit" size="sm" />
          </button>
          <button
            v-if="canRotate(row)"
            class="team-icon-btn"
            :class="!row.revealable && 'text-amber-600 dark:text-amber-400'"
            :title="t('teams.keys.rotate')"
            :aria-label="t('teams.keys.rotate')"
            @click="emit('rotate', row)"
          >
            <Icon name="swap" size="sm" />
          </button>
          <button v-if="canEdit(row)" class="team-icon-btn team-icon-btn-danger" :title="t('teams.keys.delete')" :aria-label="t('teams.keys.delete')" @click="emit('delete', row)">
            <Icon name="trash" size="sm" />
          </button>
        </div>
      </template>
      <template #empty>
        <div class="flex flex-col items-center py-12 text-center">
          <span class="mb-3 flex h-12 w-12 items-center justify-center rounded-2xl bg-gray-100 text-gray-400 dark:bg-dark-700 dark:text-dark-400">
            <Icon name="key" size="lg" />
          </span>
          <p class="font-medium text-gray-700 dark:text-gray-300">{{ t('teams.keys.empty') }}</p>
          <p class="mt-1 text-sm text-gray-500 dark:text-dark-400">{{ t('teams.keys.emptyHint') }}</p>
        </div>
      </template>
    </DataTable>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import DataTable from '@/components/common/DataTable.vue'
import Icon from '@/components/icons/Icon.vue'
import type { Column } from '@/components/common/types'
import { teamsAPI, type Team, type TeamKey, type TeamRole } from '@/api/teams'
import { useAppStore } from '@/stores/app'
import { useClipboard } from '@/composables/useClipboard'
import { formatRelativeTime } from '@/utils/format'
import { formatTeamMoney as money } from '@/utils/teamMoney'
import TeamAvatar from './TeamAvatar.vue'
import TeamProgress from './TeamProgress.vue'
import { statusBadgeClass } from './teamUi'

const REVEAL_MS = 30_000

const props = defineProps<{
  team: Team
  keys: TeamKey[]
  manager: boolean
  owner: boolean
  meId?: number
  memberRoles: Record<number, TeamRole>
}>()
const emit = defineEmits<{ create: []; edit: [TeamKey]; rotate: [TeamKey]; delete: [TeamKey] }>()
const { t, te } = useI18n()
const app = useAppStore()
const { copyToClipboard } = useClipboard()

const revealed = reactive<Record<number, string>>({})
const pending = reactive<Record<number, boolean>>({})
const copiedId = ref<number | null>(null)
const timers = new Map<number, ReturnType<typeof setTimeout>>()

const columns = computed<Column[]>(() => [
  { key: 'name', label: t('teams.keys.name') },
  { key: 'key', label: t('teams.keys.key') },
  ...(props.manager ? [{ key: 'holder', label: t('teams.keys.holder') }] : []),
  { key: 'status', label: t('teams.keys.status') },
  { key: 'quota', label: t('teams.keys.quota') },
  { key: 'last_used_at', label: t('teams.keys.lastUsed'), class: 'whitespace-nowrap' },
  { key: 'actions', label: t('teams.keys.actions') },
])
const canCreate = computed(() => props.manager || props.team.allow_member_key_creation)
const statusLabel = (status: string) => (te(`teams.status.${status}`) ? t(`teams.status.${status}`) : status)

// Mirrors the backend: holders, the owner, and admins for regular members' keys.
function privileged(key: TeamKey) {
  if (key.user_id === props.meId || props.owner) return true
  const holderRole = props.memberRoles[key.user_id]
  return props.manager && holderRole !== 'owner' && holderRole !== 'admin'
}
const canView = (key: TeamKey) => !!key.revealable && privileged(key)
const canEdit = (key: TeamKey) => props.manager || (key.user_id === props.meId && props.team.allow_member_key_creation)
const canRotate = (key: TeamKey) => privileged(key) && canEdit(key)

function hide(id: number) {
  delete revealed[id]
  const timer = timers.get(id)
  if (timer) clearTimeout(timer)
  timers.delete(id)
}

async function fetchKey(key: TeamKey): Promise<string | null> {
  if (revealed[key.id]) return revealed[key.id]
  pending[key.id] = true
  try {
    const result = await teamsAPI.revealKey(props.team.id, key.id)
    revealed[key.id] = result.key
    const timer = timers.get(key.id)
    if (timer) clearTimeout(timer)
    timers.set(key.id, setTimeout(() => hide(key.id), REVEAL_MS))
    return result.key
  } catch (err) {
    app.showError((err as { message?: string })?.message || t('teams.loadFailed'))
    return null
  } finally {
    pending[key.id] = false
  }
}

async function toggle(key: TeamKey) {
  if (revealed[key.id]) hide(key.id)
  else await fetchKey(key)
}

async function copy(key: TeamKey) {
  const value = await fetchKey(key)
  if (!value) return
  if (await copyToClipboard(value, t('teams.copied'))) {
    copiedId.value = key.id
    setTimeout(() => {
      if (copiedId.value === key.id) copiedId.value = null
    }, 1500)
  }
}

// Drop cached plaintext when the key list changes (rotation, deletion, team switch).
watch(
  () => props.keys,
  () => {
    for (const id of Object.keys(revealed)) hide(Number(id))
  },
)
onBeforeUnmount(() => {
  for (const id of Object.keys(revealed)) hide(Number(id))
})
</script>
