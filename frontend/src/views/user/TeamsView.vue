<template>
  <AppLayout>
    <div class="space-y-6">
      <header v-if="!isWorkspace" class="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 class="text-2xl font-semibold text-gray-900 dark:text-white">{{ t('teams.pageTitle') }}</h1>
          <p class="mt-1 text-sm text-gray-500 dark:text-dark-400">{{ t('teams.subtitle') }}</p>
        </div>
        <div class="flex gap-2">
          <button class="btn btn-secondary btn-icon" :disabled="loading" :title="t('teams.refresh')" :aria-label="t('teams.refresh')" @click="load">
            <Icon name="refresh" size="sm" :class="loading && 'animate-spin'" />
          </button>
          <button v-if="enabled" class="btn btn-primary" @click="openDialog('create')">
            <Icon name="plus" size="sm" />
            {{ t('teams.create') }}
          </button>
        </div>
      </header>

      <div
        v-if="error"
        role="alert"
        class="flex flex-wrap items-center gap-3 rounded-xl border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700 dark:border-red-500/30 dark:bg-red-500/10 dark:text-red-300"
      >
        <Icon name="exclamationCircle" size="sm" />
        <span class="flex-1">{{ error }}</span>
        <RouterLink v-if="isWorkspace" to="/teams" class="btn btn-secondary btn-sm">{{ t('teams.backToList') }}</RouterLink>
        <button class="btn btn-secondary btn-sm" @click="load">{{ t('teams.retry') }}</button>
      </div>

      <div v-if="loading && !team" role="status" class="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <div v-for="i in isWorkspace ? 4 : 3" :key="i" class="card space-y-3 p-5">
          <div class="flex items-center gap-3">
            <div class="skeleton h-10 w-10 rounded-xl" />
            <div class="skeleton h-4 w-32" />
          </div>
          <div class="skeleton h-3 w-full" />
          <div class="skeleton h-3 w-2/3" />
        </div>
      </div>

      <div v-else-if="!enabled && !error" class="card py-6">
        <EmptyState :title="t('teams.disabled')" :description="t('teams.disabledHint')">
          <template #icon><Icon name="lock" size="xl" class="text-gray-400 dark:text-dark-400" /></template>
        </EmptyState>
      </div>

      <TeamListPanel
        v-else-if="!team && !error"
        :teams="teams"
        :invitations="mine"
        :busy="busy"
        @create="openDialog('create')"
        @accept="(id) => act(`/invitations/${id}/accept`)"
        @decline="(id) => act(`/invitations/${id}/decline`)"
      />

      <template v-else-if="team">
        <TeamHeader :team="team" :loading="loading" @refresh="load" />
        <TeamStats :team="team" :usage="usage" :manager="manager" />

        <nav class="-mx-1 overflow-x-auto px-1" :aria-label="t('teams.workspaceTitle')">
          <div class="tabs inline-flex min-w-max">
            <button
              v-for="item in tabs"
              :key="item.id"
              type="button"
              class="tab inline-flex items-center gap-2"
              :class="tab === item.id && 'tab-active'"
              :aria-current="tab === item.id ? 'page' : undefined"
              @click="selectTab(item.id)"
            >
              <Icon :name="item.icon" size="sm" />{{ item.label }}
            </button>
          </div>
        </nav>

        <TeamMembersPanel
          v-if="tab === 'members'"
          :members="members"
          :manager="manager"
          :owner="owner"
          :me-id="meId"
          @invite="openDialog('invite')"
          @edit="(m) => openDialog('member', m)"
          @reset="(m) => openConfirm('reset', m)"
          @remove="(m) => openConfirm('remove', m)"
        />
        <TeamKeysPanel
          v-else-if="tab === 'keys'"
          :team="team"
          :keys="keys"
          :manager="manager"
          :owner="owner"
          :me-id="meId"
          :member-roles="memberRoles"
          @create="openDialog('key')"
          @edit="(k) => openDialog('editKey', k)"
          @rotate="(k) => openConfirm('rotateKey', k)"
          @delete="(k) => openConfirm('deleteKey', k)"
        />
        <TeamUsagePanel
          v-else-if="tab === 'usage'"
          :usage="usage"
          :records="records"
          :total="recordsTotal"
          :page="recordsPage"
          :page-size="PAGE_SIZE"
          :busy="busy"
          :manager="manager"
          :member-names="memberNames"
          @page="loadRecords"
        />
        <TeamWalletPanel
          v-else-if="tab === 'wallet' && manager"
          :team="team"
          :ledger="ledger"
          :total="ledgerTotal"
          :page="ledgerPage"
          :page-size="PAGE_SIZE"
          :busy="busy"
          :owner="owner"
          @deposit="openDialog('deposit')"
          @withdraw="openDialog('withdraw')"
          @page="loadLedger"
        />
        <TeamInvitationsPanel
          v-else-if="tab === 'invitations' && manager"
          :invitations="invitations"
          @create="openDialog('invite')"
          @revoke="(i) => openConfirm('revoke', i)"
        />
        <TeamSettingsPanel
          v-else-if="tab === 'settings'"
          :team="team"
          :manager="manager"
          :owner="owner"
          :busy="busy"
          @save="saveSettings"
          @transfer="openDialog('transfer')"
          @dissolve="openDialog('dissolve')"
          @leave="openConfirm('leave')"
        />
      </template>
    </div>

    <TeamActionDialog
      :kind="dialog"
      :target="dialogTarget"
      :team="team"
      :members="members"
      :groups="groups"
      :owner="owner"
      :busy="busy"
      :error="dialogError"
      :personal-balance="auth.user?.balance || 0"
      @close="closeDialog"
      @submit="submit"
    />
    <ConfirmDialog
      :show="confirm !== null"
      :title="confirm ? t(`teams.dialog.titles.${confirm}`) : ''"
      :message="confirmMessage"
      :confirm-text="busy ? t('teams.dialog.processing') : t('teams.dialog.confirmAction')"
      :cancel-text="t('teams.dialog.cancel')"
      :danger="confirm !== 'reset'"
      @confirm="runConfirm"
      @cancel="confirm = null"
    />
    <TeamSecretDialog :value="secret" :kind="secretKind" :persistent="secretPersistent" @close="secret = ''" />
    <TotpStepUpDialog :controller="stepUp" />
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import EmptyState from '@/components/common/EmptyState.vue'
import Icon from '@/components/icons/Icon.vue'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import TeamListPanel from '@/components/teams/TeamListPanel.vue'
import TeamHeader from '@/components/teams/TeamHeader.vue'
import TeamStats from '@/components/teams/TeamStats.vue'
import TeamMembersPanel from '@/components/teams/TeamMembersPanel.vue'
import TeamKeysPanel from '@/components/teams/TeamKeysPanel.vue'
import TeamUsagePanel from '@/components/teams/TeamUsagePanel.vue'
import TeamWalletPanel from '@/components/teams/TeamWalletPanel.vue'
import TeamInvitationsPanel from '@/components/teams/TeamInvitationsPanel.vue'
import TeamSettingsPanel, { type TeamSettingsPayload } from '@/components/teams/TeamSettingsPanel.vue'
import TeamActionDialog, { type TeamActionForm } from '@/components/teams/TeamActionDialog.vue'
import TeamSecretDialog, { type TeamSecretKind } from '@/components/teams/TeamSecretDialog.vue'
import type { TeamConfirmKind, TeamDialogKind, TeamTab } from '@/components/teams/teamUi'
import { useStepUp } from '@/composables/useStepUp'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { userGroupsAPI } from '@/api/groups'
import {
  teamsAPI,
  type Team,
  type TeamMember,
  type TeamKey,
  type TeamInvitation,
  type TeamLedger,
  type TeamUsage,
  type TeamUsageRecord,
  type TeamRole,
} from '@/api/teams'
import type { Group } from '@/types'

const PAGE_SIZE = 20
const TAB_IDS: TeamTab[] = ['members', 'keys', 'usage', 'wallet', 'invitations', 'settings']

const route = useRoute()
const router = useRouter()
const app = useAppStore()
const auth = useAuthStore()
const stepUp = useStepUp()
const { t } = useI18n()

const enabled = ref(false)
const loading = ref(true)
const busy = ref(false)
const error = ref('')
const teams = ref<Team[]>([])
const mine = ref<TeamInvitation[]>([])
const team = ref<Team | null>(null)
const members = ref<TeamMember[]>([])
const keys = ref<TeamKey[]>([])
const usage = ref<TeamUsage | null>(null)
const invitations = ref<TeamInvitation[]>([])
const records = ref<TeamUsageRecord[]>([])
const recordsPage = ref(1)
const recordsTotal = ref(0)
const ledger = ref<TeamLedger[]>([])
const ledgerPage = ref(1)
const ledgerTotal = ref(0)
const groups = ref<Group[]>([])
const tab = ref<TeamTab>('members')

const dialog = ref<TeamDialogKind | null>(null)
const dialogTarget = ref<TeamMember | TeamKey | null>(null)
const dialogError = ref('')
const confirm = ref<TeamConfirmKind | null>(null)
const confirmTarget = ref<TeamMember | TeamKey | TeamInvitation | null>(null)
const secret = ref('')
const secretKind = ref<TeamSecretKind>('key')
const secretPersistent = ref(false)

const isWorkspace = computed(() => Number(route.params.id) > 0)
const meId = computed(() => auth.user?.id)
const owner = computed(() => team.value?.my_role === 'owner')
const manager = computed(() => owner.value || team.value?.my_role === 'admin')
const tabs = computed(() => [
  { id: 'members' as const, label: t('teams.tabs.members'), icon: 'users' as const },
  { id: 'keys' as const, label: t('teams.tabs.keys'), icon: 'key' as const },
  { id: 'usage' as const, label: t('teams.tabs.usage'), icon: 'chartBar' as const },
  ...(manager.value
    ? [
        { id: 'wallet' as const, label: t('teams.tabs.wallet'), icon: 'creditCard' as const },
        { id: 'invitations' as const, label: t('teams.tabs.invitations'), icon: 'mail' as const },
      ]
    : []),
  { id: 'settings' as const, label: t('teams.tabs.settings'), icon: 'cog' as const },
])
const memberRoles = computed(() => Object.fromEntries(members.value.map((m) => [m.user_id, m.role])) as Record<number, TeamRole>)
const memberNames = computed(
  () => Object.fromEntries(members.value.map((m) => [m.user_id, m.username || m.email || `#${m.user_id}`])) as Record<number, string>,
)
const confirmMessage = computed(() => {
  if (!confirm.value) return ''
  const target = confirmTarget.value
  const name = target && 'name' in target ? target.name : target && 'user_id' in target ? memberNames.value[target.user_id] || '' : ''
  return t(`teams.dialog.confirm.${confirm.value}`, { name })
})

function message(err: unknown) {
  return err instanceof Error ? err.message : (err as { message?: string })?.message || t('teams.loadFailed')
}

function initialTab(): TeamTab {
  const value = String(route.query?.tab || '')
  return (TAB_IDS as string[]).includes(value) ? (value as TeamTab) : 'members'
}

let generation = 0
async function load() {
  const current = ++generation
  loading.value = true
  error.value = ''
  try {
    const isEnabled = await teamsAPI.enabled()
    if (current !== generation) return
    enabled.value = isEnabled
    if (!isEnabled) {
      team.value = null
      return
    }
    const id = Number(route.params.id)
    if (!id) {
      const [list, invites] = await Promise.all([teamsAPI.list(), teamsAPI.mine()])
      if (current !== generation) return
      team.value = null
      teams.value = list
      mine.value = invites
      return
    }
    const detail = await teamsAPI.get(id)
    const [memberList, keyList, summary] = await Promise.all([teamsAPI.members(id), teamsAPI.keys(id), teamsAPI.usage(id)])
    if (current !== generation) return
    team.value = detail
    members.value = memberList
    keys.value = keyList
    usage.value = summary
    if (!tabs.value.some((item) => item.id === tab.value)) tab.value = 'members'
    await loadTab(id, current)
  } catch (err) {
    if (current === generation) {
      error.value = message(err)
      team.value = null
    }
  } finally {
    if (current === generation) loading.value = false
  }
}

async function loadTab(id: number, current = generation) {
  try {
    if (tab.value === 'usage') await loadRecords(recordsPage.value || 1)
    if (tab.value === 'wallet' && manager.value) await loadLedger(ledgerPage.value || 1)
    if (tab.value === 'invitations' && manager.value) {
      const result = await teamsAPI.invitations(id)
      if (current === generation) invitations.value = result
    }
  } catch (err) {
    if (current === generation) app.showError(message(err))
  }
}

function selectTab(value: TeamTab) {
  tab.value = value
  router.replace?.({ query: { ...route.query, tab: value === 'members' ? undefined : value } })
  if (team.value) void loadTab(team.value.id)
}

async function loadRecords(page: number) {
  if (!team.value) return
  const current = generation
  const id = team.value.id
  busy.value = true
  try {
    const result = await teamsAPI.records(id, page)
    if (current === generation) {
      records.value = result.items
      recordsTotal.value = result.total
      recordsPage.value = page
    }
  } catch (err) {
    if (current === generation) app.showError(message(err))
  } finally {
    if (current === generation) busy.value = false
  }
}

async function loadLedger(page: number) {
  if (!team.value) return
  const current = generation
  busy.value = true
  try {
    const result = await teamsAPI.ledger(team.value.id, page)
    if (current !== generation) return
    ledger.value = result.items
    ledgerTotal.value = result.total || 0
    ledgerPage.value = page
  } catch (err) {
    if (current === generation) app.showError(message(err))
  } finally {
    if (current === generation) busy.value = false
  }
}

function openDialog(kind: TeamDialogKind, target: TeamMember | TeamKey | null = null) {
  dialog.value = kind
  dialogTarget.value = target
  dialogError.value = ''
  if (kind === 'key') {
    userGroupsAPI
      .getAvailable()
      .then((items) => {
        groups.value = items.filter((g) => g.subscription_type !== 'subscription')
      })
      .catch((err) => {
        dialogError.value = message(err)
      })
  }
}

function closeDialog() {
  if (!busy.value) dialog.value = null
}

function openConfirm(kind: TeamConfirmKind, target: TeamMember | TeamKey | TeamInvitation | null = null) {
  confirm.value = kind
  confirmTarget.value = target
}

function showSecret(value: string, kind: TeamSecretKind, persistent: boolean) {
  secretKind.value = kind
  secretPersistent.value = persistent
  secret.value = value
}

async function act(path: string) {
  busy.value = true
  try {
    await teamsAPI.mutate('post', path)
    await load()
  } catch (err) {
    app.showError(message(err))
  } finally {
    busy.value = false
  }
}

type MutationResult = { id?: number; key?: string; token?: string; revealable?: boolean } | undefined

async function submit(form: TeamActionForm) {
  if (busy.value || !dialog.value) return
  const current = generation
  const kind = dialog.value
  const id = team.value?.id
  const target = dialogTarget.value
  busy.value = true
  dialogError.value = ''
  const update = (method: 'post' | 'patch' | 'delete', path: string, payload: unknown = {}) =>
    teamsAPI.mutate(method, path, payload) as Promise<MutationResult>
  const sensitive = (method: 'post' | 'delete', path: string, payload: Record<string, unknown> = {}) =>
    stepUp.run(() => update(method, path, { ...payload, password: form.password }))
  try {
    let result: MutationResult
    switch (kind) {
      case 'create':
        result = await update('post', '', { name: form.name, description: form.description })
        break
      case 'invite':
        result = await update('post', `/${id}/invitations`, {
          invite_type: form.invite_type,
          invitee_email: form.email,
          max_uses: form.max_uses,
          expires_in_hours: form.hours,
          role: owner.value ? form.role : 'member',
        })
        break
      case 'member':
        await update('patch', `/${id}/members/${(target as TeamMember).user_id}`, {
          ...(owner.value ? { role: form.role } : {}),
          status: form.status,
          quota_limit: form.quota,
        })
        break
      case 'key':
        if (!form.group_id) throw new Error(t('teams.dialog.groupRequired'))
        result = await update('post', `/${id}/api-keys`, { name: form.name, group_id: form.group_id, quota: form.quota })
        break
      case 'editKey':
        await update('patch', `/${id}/api-keys/${(target as TeamKey).id}`, { name: form.name, quota: form.quota, status: form.status })
        break
      case 'deposit':
        await update('post', `/${id}/wallet/deposit`, { amount: form.amount, note: form.note, ref_id: form.ref_id })
        void auth.refreshUser().catch(() => undefined)
        break
      case 'withdraw':
        await sensitive('post', `/${id}/wallet/withdraw`, { amount: form.amount, note: form.note, ref_id: form.ref_id })
        void auth.refreshUser().catch(() => undefined)
        break
      case 'transfer':
        if (!form.target) throw new Error(t('teams.dialog.newOwnerRequired'))
        await sensitive('post', `/${id}/transfer-ownership`, { target_user_id: form.target })
        break
      case 'dissolve':
        await sensitive('delete', `/${id}`)
        dialog.value = null
        await router.push('/teams')
        return
    }
    if (current !== generation) return
    dialog.value = null
    if (result?.key) showSecret(result.key, 'key', !!result.revealable)
    if (result?.token) showSecret(`${location.origin}/teams/invite/${encodeURIComponent(result.token)}`, 'invite', true)
    app.showSuccess(t('teams.operationSuccess'))
    if (kind === 'create' && result?.id) {
      await router.push(`/teams/${result.id}`)
      return
    }
    await load()
  } catch (err) {
    dialogError.value = message(err)
  } finally {
    busy.value = false
  }
}

async function runConfirm() {
  const kind = confirm.value
  const target = confirmTarget.value
  const id = team.value?.id
  if (!kind || busy.value) return
  busy.value = true
  try {
    switch (kind) {
      case 'leave':
        await teamsAPI.mutate('post', `/${id}/leave`)
        confirm.value = null
        await router.push('/teams')
        return
      case 'remove':
        await teamsAPI.mutate('delete', `/${id}/members/${(target as TeamMember).user_id}`)
        break
      case 'reset':
        await teamsAPI.mutate('post', `/${id}/members/${(target as TeamMember).user_id}/reset-quota`)
        break
      case 'revoke':
        await teamsAPI.mutate('delete', `/${id}/invitations/${(target as TeamInvitation).id}`)
        break
      case 'deleteKey':
        await teamsAPI.mutate('delete', `/${id}/api-keys/${(target as TeamKey).id}`)
        break
      case 'rotateKey': {
        const rotated = await teamsAPI.rotateKey(id as number, (target as TeamKey).id)
        showSecret(rotated.key, 'rotated', true)
        break
      }
    }
    confirm.value = null
    app.showSuccess(t('teams.operationSuccess'))
    await load()
  } catch (err) {
    app.showError(message(err))
  } finally {
    busy.value = false
  }
}

async function saveSettings(payload: TeamSettingsPayload) {
  if (!team.value || busy.value) return
  busy.value = true
  try {
    await teamsAPI.mutate('patch', `/${team.value.id}`, payload)
    app.showSuccess(t('teams.operationSuccess'))
    await load()
  } catch (err) {
    app.showError(message(err))
  } finally {
    busy.value = false
  }
}

watch(
  () => route.params.id,
  () => {
    dialog.value = null
    confirm.value = null
    secret.value = ''
    busy.value = false
    records.value = []
    recordsPage.value = 1
    ledger.value = []
    ledgerPage.value = 1
    tab.value = initialTab()
    void load()
  },
  { immediate: true },
)
onBeforeUnmount(() => {
  generation++
  secret.value = ''
})
</script>
