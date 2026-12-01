<template>
  <AppLayout>
    <div class="space-y-6">
      <header class="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 class="text-2xl font-semibold text-gray-900 dark:text-white">{{ t('teams.admin.title') }}</h1>
          <p class="mt-1 text-sm text-gray-500 dark:text-dark-400">{{ t('teams.admin.subtitle') }}</p>
        </div>
        <button class="btn btn-secondary btn-icon" :disabled="loading" :title="t('teams.refresh')" :aria-label="t('teams.refresh')" @click="load">
          <Icon name="refresh" size="sm" :class="loading && 'animate-spin'" />
        </button>
      </header>

      <div
        v-if="error"
        class="flex items-center gap-2 rounded-xl border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700 dark:border-red-500/30 dark:bg-red-500/10 dark:text-red-300"
        role="alert"
      >
        <Icon name="exclamationCircle" size="sm" />
        {{ error }}
      </div>

      <section class="card flex flex-wrap items-center gap-4 p-5">
        <div class="stat-icon" :class="enabled ? 'stat-icon-success' : 'bg-gray-100 text-gray-400 dark:bg-dark-700 dark:text-dark-400'">
          <Icon name="users" size="md" />
        </div>
        <div class="min-w-0 flex-1">
          <h2 class="flex items-center gap-2 font-semibold text-gray-900 dark:text-white">
            {{ t('teams.admin.featureTitle') }}
            <span class="badge" :class="enabled ? 'badge-success' : 'badge-gray'">
              {{ enabled ? t('teams.admin.featureOn') : t('teams.admin.featureOff') }}
            </span>
          </h2>
          <p class="mt-1 text-sm text-gray-500 dark:text-dark-400">{{ t('teams.admin.featureHint') }}</p>
        </div>
        <Toggle :model-value="enabled" :aria-label="t('teams.admin.featureTitle')" @update:model-value="open('feature')" />
      </section>

      <section class="card overflow-hidden">
        <form class="flex flex-wrap gap-2 border-b border-gray-100 px-5 py-4 dark:border-dark-700/60" @submit.prevent="search">
          <div class="relative w-full max-w-sm">
            <Icon name="search" size="sm" class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-gray-400" />
            <input v-model="keyword" class="input py-2 pl-9" :placeholder="t('teams.admin.search')" :aria-label="t('teams.admin.search')" />
          </div>
          <button class="btn btn-secondary">{{ t('common.search') }}</button>
        </form>
        <DataTable :columns="columns" :data="teams" row-key="id" :loading="loading" :sticky-first-column="false">
          <template #cell-team="{ row }">
            <div class="flex items-center gap-3">
              <TeamAvatar :name="row.name" :seed="row.id" size="sm" />
              <div class="min-w-0">
                <p class="truncate font-medium text-gray-900 dark:text-white">{{ row.name }}</p>
                <p class="text-xs text-gray-400 dark:text-dark-500">#{{ row.id }}</p>
              </div>
            </div>
          </template>
          <template #cell-owner="{ row }">
            <p class="text-sm">{{ row.owner_username || '—' }}</p>
            <p v-if="row.owner_email" class="text-xs text-gray-500 dark:text-dark-400">{{ row.owner_email }}</p>
          </template>
          <template #cell-counts="{ row }">
            <span class="tabular-nums">{{ row.member_count }} / {{ row.api_key_count ?? 0 }}</span>
          </template>
          <template #cell-balance="{ row }">
            <span class="font-medium tabular-nums text-gray-900 dark:text-white">{{ money(row.balance) }}</span>
          </template>
          <template #cell-status="{ row }">
            <span class="badge" :class="statusBadgeClass(row.status)">{{ statusLabel(row.status) }}</span>
          </template>
          <template #cell-actions="{ row }">
            <div class="flex items-center gap-1">
              <button class="team-icon-btn" :title="t('teams.admin.detail')" :aria-label="t('teams.admin.detail')" @click="showDetail(row.id)">
                <Icon name="eye" size="sm" />
              </button>
              <button
                class="team-icon-btn"
                :title="row.status === 'active' ? t('teams.admin.disable') : t('teams.admin.enable')"
                :aria-label="row.status === 'active' ? t('teams.admin.disable') : t('teams.admin.enable')"
                @click="open('status', row)"
              >
                <Icon :name="row.status === 'active' ? 'ban' : 'checkCircle'" size="sm" />
              </button>
              <button class="team-icon-btn" :title="t('teams.admin.adjustBalance')" :aria-label="t('teams.admin.adjustBalance')" @click="open('balance', row)">
                <Icon name="dollar" size="sm" />
              </button>
              <button class="team-icon-btn team-icon-btn-danger" :title="t('teams.admin.dissolve')" :aria-label="t('teams.admin.dissolve')" @click="open('dissolve', row)">
                <Icon name="trash" size="sm" />
              </button>
            </div>
          </template>
          <template #empty>
            <p class="py-10 text-center text-sm text-gray-500 dark:text-dark-400">{{ t('teams.admin.empty') }}</p>
          </template>
        </DataTable>
        <div v-if="total > PAGE_SIZE" class="border-t border-gray-100 px-4 py-3 dark:border-dark-700/60">
          <Pagination :total="total" :page="page" :page-size="PAGE_SIZE" :show-page-size-selector="false" @update:page="goPage" />
        </div>
      </section>
    </div>

    <BaseDialog :show="!!detail" :title="t('teams.admin.detailTitle')" width="wide" @close="detail = null">
      <div v-if="detail" class="space-y-6">
        <div class="flex flex-wrap items-center gap-4">
          <TeamAvatar :name="detail.team.name" :seed="detail.team.id" size="lg" />
          <div class="min-w-0 flex-1">
            <p class="flex items-center gap-2 text-lg font-semibold text-gray-900 dark:text-white">
              {{ detail.team.name }}
              <span class="badge" :class="statusBadgeClass(detail.team.status)">{{ statusLabel(detail.team.status) }}</span>
            </p>
            <p class="text-sm text-gray-500 dark:text-dark-400">{{ detail.owner_username || detail.owner_email }}</p>
          </div>
          <div class="grid grid-cols-2 gap-3">
            <div class="rounded-xl bg-gray-50 px-4 py-2 dark:bg-dark-900/40">
              <p class="text-xs text-gray-500 dark:text-dark-400">{{ t('teams.admin.balance') }}</p>
              <p class="font-semibold tabular-nums text-gray-900 dark:text-white">{{ money(detail.team.balance) }}</p>
            </div>
            <div class="rounded-xl bg-gray-50 px-4 py-2 dark:bg-dark-900/40">
              <p class="text-xs text-gray-500 dark:text-dark-400">{{ t('teams.admin.cost30d') }}</p>
              <p class="font-semibold tabular-nums text-gray-900 dark:text-white">{{ money(usage?.actual_cost) }}</p>
            </div>
          </div>
        </div>

        <section>
          <h3 class="team-admin-heading">{{ t('teams.admin.members') }} <span class="badge badge-gray">{{ detail.members.length }}</span></h3>
          <ul class="divide-y divide-gray-100 rounded-xl border border-gray-100 dark:divide-dark-700/60 dark:border-dark-700/60">
            <li v-for="member in detail.members" :key="member.user_id" class="flex items-center gap-3 px-4 py-3">
              <TeamAvatar :name="member.username || member.email" :seed="member.user_id" size="sm" rounded="full" />
              <span class="min-w-0 flex-1 truncate text-sm text-gray-900 dark:text-white">{{ member.username || member.email || `#${member.user_id}` }}</span>
              <span class="badge" :class="roleBadgeClass[member.role]">{{ t(`teams.roles.${member.role}`) }}</span>
              <span class="badge" :class="statusBadgeClass(member.status)">{{ statusLabel(member.status) }}</span>
              <button
                v-if="member.role !== 'owner'"
                class="team-icon-btn team-icon-btn-danger"
                :title="t('teams.admin.remove')"
                :aria-label="t('teams.admin.remove')"
                @click="open('remove', detail.team, member.user_id)"
              >
                <Icon name="trash" size="sm" />
              </button>
            </li>
          </ul>
        </section>

        <section>
          <h3 class="team-admin-heading">{{ t('teams.admin.holdsTitle') }} <span v-if="holds.length" class="badge badge-warning">{{ holds.length }}</span></h3>
          <p class="mb-3 text-xs text-gray-500 dark:text-dark-400">{{ t('teams.admin.holdsHint') }}</p>
          <ul v-if="holds.length" class="divide-y divide-gray-100 rounded-xl border border-amber-200 dark:divide-dark-700/60 dark:border-amber-500/30">
            <li v-for="hold in holds" :key="hold.id" class="flex flex-wrap items-center gap-3 px-4 py-3 text-sm">
              <div class="min-w-0 flex-1">
                <p class="text-gray-900 dark:text-white">
                  {{ formatDateTime(hold.created_at) }} · Key #{{ hold.api_key_id }} ·
                  <span class="font-medium tabular-nums">{{ money(hold.amount) }}</span>
                </p>
                <p class="break-all font-mono text-xs text-gray-500 dark:text-dark-400">{{ hold.request_id || hold.id }}</p>
              </div>
              <button class="btn btn-secondary btn-sm" @click="selectedHold = hold.id; open('releaseHold', detail.team)">
                {{ t('teams.admin.releaseHold') }}
              </button>
            </li>
          </ul>
          <p v-else class="text-sm text-gray-500 dark:text-dark-400">{{ t('teams.admin.holdsEmpty') }}</p>
        </section>

        <section>
          <h3 class="team-admin-heading">{{ t('teams.admin.ledgerTitle') }}</h3>
          <ul v-if="ledger.length" class="divide-y divide-gray-100 rounded-xl border border-gray-100 dark:divide-dark-700/60 dark:border-dark-700/60">
            <li v-for="entry in ledger" :key="entry.id" class="flex flex-wrap items-center gap-3 px-4 py-2.5 text-sm">
              <span class="w-40 shrink-0 text-gray-500 dark:text-dark-400">{{ formatDateTime(entry.created_at) }}</span>
              <span class="badge badge-gray">{{ ledgerLabel(entry.action) }}</span>
              <span
                class="font-medium tabular-nums"
                :class="entry.amount < 0 ? 'text-red-600 dark:text-red-400' : 'text-emerald-600 dark:text-emerald-400'"
              >{{ entry.amount > 0 ? '+' : '' }}{{ money(entry.amount) }}</span>
              <span class="min-w-0 flex-1 truncate text-gray-500 dark:text-dark-400">{{ entry.note }}</span>
            </li>
          </ul>
          <p v-else class="text-sm text-gray-500 dark:text-dark-400">{{ t('teams.admin.ledgerEmpty') }}</p>
        </section>
      </div>
    </BaseDialog>

    <BaseDialog :show="!!action" :title="action ? t(`teams.admin.titles.${action}`) : ''" @close="close">
      <form id="team-admin-action" class="space-y-4" @submit.prevent="submit">
        <p class="text-sm text-gray-700 dark:text-gray-300">{{ actionMessage }}</p>
        <div
          v-if="action === 'dissolve' || action === 'remove'"
          class="flex gap-2 rounded-xl border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700 dark:border-red-500/30 dark:bg-red-500/10 dark:text-red-300"
        >
          <Icon name="exclamationTriangle" size="sm" class="mt-0.5 shrink-0" />
          {{ action === 'dissolve' ? t('teams.admin.dissolveWarning') : t('teams.admin.removeWarning') }}
        </div>
        <template v-if="action === 'balance'">
          <div>
            <label class="input-label" for="team-admin-amount">{{ t('teams.admin.amount') }}</label>
            <div class="relative">
              <span class="team-money-prefix">$</span>
              <input id="team-admin-amount" v-model.number="amount" type="number" step="0.00000001" class="input pl-7" required />
            </div>
          </div>
          <div>
            <label class="input-label" for="team-admin-note">{{ t('teams.admin.reason') }}</label>
            <input id="team-admin-note" v-model="note" class="input" maxlength="500" required />
          </div>
        </template>
        <div v-if="action === 'releaseHold'">
          <label class="input-label" for="team-admin-conclusion">{{ t('teams.admin.conclusion') }}</label>
          <textarea id="team-admin-conclusion" v-model="note" class="input min-h-[5rem]" minlength="4" maxlength="500" required />
        </div>
        <div>
          <label class="input-label" for="team-admin-password">{{ t('teams.admin.password') }}</label>
          <input id="team-admin-password" v-model="password" class="input" type="password" autocomplete="current-password" />
          <p class="input-hint">{{ t('teams.admin.passwordHint') }}</p>
        </div>
        <p v-if="actionError" class="flex items-center gap-2 rounded-lg bg-red-50 px-3 py-2 text-sm text-red-600 dark:bg-red-500/10 dark:text-red-400" role="alert">
          <Icon name="exclamationCircle" size="sm" class="shrink-0" />
          {{ actionError }}
        </p>
      </form>
      <template #footer>
        <div class="flex justify-end gap-3">
          <button type="button" class="btn btn-secondary" :disabled="busy" @click="close">{{ t('teams.dialog.cancel') }}</button>
          <button
            class="btn"
            :class="action === 'dissolve' || action === 'remove' ? 'btn-danger' : 'btn-primary'"
            :disabled="busy"
            form="team-admin-action"
            type="submit"
          >
            {{ busy ? t('teams.dialog.processing') : t('teams.dialog.confirmAction') }}
          </button>
        </div>
      </template>
    </BaseDialog>
    <TotpStepUpDialog :controller="stepUp" />
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import DataTable from '@/components/common/DataTable.vue'
import Pagination from '@/components/common/Pagination.vue'
import Toggle from '@/components/common/Toggle.vue'
import Icon from '@/components/icons/Icon.vue'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import TeamAvatar from '@/components/teams/TeamAvatar.vue'
import { roleBadgeClass, statusBadgeClass } from '@/components/teams/teamUi'
import type { Column } from '@/components/common/types'
import { useStepUp } from '@/composables/useStepUp'
import { useAppStore } from '@/stores/app'
import { apiClient } from '@/api/client'
import type { Team, TeamMember, TeamLedger, TeamUsage } from '@/api/teams'
import { formatDateTime } from '@/utils/format'
import { formatTeamMoney as money } from '@/utils/teamMoney'

type AdminTeam = Team & { owner_username?: string; owner_email?: string; api_key_count?: number }
type AdminAction = 'feature' | 'status' | 'balance' | 'dissolve' | 'remove' | 'releaseHold'
type Hold = { id: string; api_key_id: number; request_id: string; amount: number; created_at: string }

const PAGE_SIZE = 20
const { t, te } = useI18n()
const app = useAppStore()
const stepUp = useStepUp()

const enabled = ref(false)
const loading = ref(true)
const busy = ref(false)
const error = ref('')
const keyword = ref('')
const page = ref(1)
const total = ref(0)
const teams = ref<AdminTeam[]>([])
const detail = ref<{ team: AdminTeam; members: TeamMember[]; owner_username?: string; owner_email?: string } | null>(null)
const ledger = ref<TeamLedger[]>([])
const usage = ref<TeamUsage | null>(null)
const holds = ref<Hold[]>([])
const selectedHold = ref('')
const target = ref<AdminTeam | null>(null)
const action = ref<AdminAction | null>(null)
const actionError = ref('')
const password = ref('')
const amount = ref(0)
const note = ref('')
const memberID = ref(0)
const refID = ref('')

const columns = computed<Column[]>(() => [
  { key: 'team', label: t('teams.admin.team') },
  { key: 'owner', label: t('teams.admin.owner') },
  { key: 'counts', label: t('teams.admin.membersKeys') },
  { key: 'balance', label: t('teams.admin.balance') },
  { key: 'status', label: t('teams.admin.status') },
  { key: 'actions', label: t('teams.admin.actions') },
])
const statusLabel = (status: string) => (te(`teams.status.${status}`) ? t(`teams.status.${status}`) : status)
const ledgerLabel = (value: string) => (te(`teams.wallet.actions.${value}`) ? t(`teams.wallet.actions.${value}`) : value)
const actionMessage = computed(() => {
  const name = target.value?.name || ''
  switch (action.value) {
    case 'feature':
      return enabled.value ? t('teams.admin.confirmFeatureOff') : t('teams.admin.confirmFeatureOn')
    case 'status':
      return target.value?.status === 'active' ? t('teams.admin.confirmStatusOff', { name }) : t('teams.admin.confirmStatusOn', { name })
    default:
      return `${t('teams.admin.team')}：${name}`
  }
})
const message = (err: unknown) => (err as { message?: string })?.message || t('teams.loadFailed')

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [flag, result] = await Promise.all([
      apiClient.get<{ enabled: boolean }>('/admin/teams/feature'),
      apiClient.get<{ items: AdminTeam[]; pagination?: { Total?: number; total?: number } }>('/admin/teams', {
        params: { page: page.value, page_size: PAGE_SIZE, search: keyword.value },
      }),
    ])
    enabled.value = flag.data.enabled
    teams.value = result.data.items
    total.value = result.data.pagination?.Total ?? result.data.pagination?.total ?? result.data.items.length
  } catch (err) {
    error.value = message(err)
  } finally {
    loading.value = false
  }
}

function search() {
  page.value = 1
  void load()
}
function goPage(value: number) {
  page.value = value
  void load()
}

async function showDetail(id: number) {
  try {
    const [d, l, u, h] = await Promise.all([
      apiClient.get<{ team: AdminTeam; members: TeamMember[]; owner_username?: string; owner_email?: string }>(`/admin/teams/${id}`),
      apiClient.get<{ items: TeamLedger[] }>(`/admin/teams/${id}/ledger`),
      apiClient.get<TeamUsage>(`/admin/teams/${id}/usage`),
      apiClient.get<Hold[]>(`/admin/teams/${id}/holds`),
    ])
    holds.value = h.data
    detail.value = d.data
    ledger.value = l.data.items
    usage.value = u.data
  } catch (err) {
    app.showError(message(err))
  }
}

function open(kind: AdminAction, item?: AdminTeam, userID = 0) {
  action.value = kind
  target.value = item || null
  memberID.value = userID
  password.value = ''
  amount.value = 0
  note.value = ''
  actionError.value = ''
  refID.value = crypto.randomUUID()
}

function close() {
  if (!busy.value) {
    action.value = null
    password.value = ''
  }
}

async function submit() {
  if (busy.value) return
  busy.value = true
  actionError.value = ''
  try {
    const id = target.value?.id
    await stepUp.run(async () => {
      switch (action.value) {
        case 'feature':
          await apiClient.put('/admin/teams/feature', { enabled: !enabled.value, password: password.value })
          break
        case 'status':
          await apiClient.patch(`/admin/teams/${id}`, {
            status: target.value?.status === 'active' ? 'disabled' : 'active',
            password: password.value,
          })
          break
        case 'balance':
          await apiClient.post(`/admin/teams/${id}/balance`, {
            amount: amount.value,
            note: note.value,
            ref_id: refID.value,
            password: password.value,
          })
          break
        case 'remove':
          await apiClient.delete(`/admin/teams/${id}/members/${memberID.value}`, { data: { password: password.value } })
          break
        case 'releaseHold':
          await apiClient.post(`/admin/teams/${id}/holds/${selectedHold.value}/release`, { note: note.value, password: password.value })
          break
        case 'dissolve':
          await apiClient.delete(`/admin/teams/${id}`, { data: { password: password.value } })
          detail.value = null
          break
      }
    })
    action.value = null
    password.value = ''
    app.showSuccess(t('teams.operationSuccess'))
    await load()
    if (detail.value) await showDetail(detail.value.team.id)
  } catch (err) {
    actionError.value = message(err)
  } finally {
    busy.value = false
  }
}

onMounted(load)
</script>

<style scoped>
.team-admin-heading {
  @apply mb-2 flex items-center gap-2 text-sm font-semibold text-gray-900 dark:text-white;
}
</style>
