<template>
  <BaseDialog :show="kind !== null" :title="kind ? t(`teams.dialog.titles.${kind}`) : ''" @close="emit('close')">
    <form id="team-action-form" class="space-y-4" @submit.prevent="submit">
      <div
        v-if="kind === 'dissolve' || kind === 'transfer'"
        class="flex gap-2 rounded-xl border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700 dark:border-red-500/30 dark:bg-red-500/10 dark:text-red-300"
      >
        <Icon name="exclamationTriangle" size="sm" class="mt-0.5 shrink-0" />
        <span>{{ t(`teams.dialog.confirm.${kind}`) }}</span>
      </div>

      <div v-if="kind === 'member' && targetMember" class="flex items-center gap-3 rounded-xl bg-gray-50 px-4 py-3 dark:bg-dark-900/40">
        <TeamAvatar :name="targetMember.username || targetMember.email" :seed="targetMember.user_id" size="sm" rounded="full" />
        <div class="min-w-0">
          <p class="truncate text-sm font-medium text-gray-900 dark:text-white">{{ targetMember.username || targetMember.email }}</p>
          <p v-if="targetMember.email" class="truncate text-xs text-gray-500 dark:text-dark-400">{{ targetMember.email }}</p>
        </div>
      </div>

      <div v-if="kind === 'create' || kind === 'key' || kind === 'editKey'">
        <label class="input-label" for="team-form-name">{{ t('teams.dialog.name') }}</label>
        <input
          id="team-form-name"
          v-model="form.name"
          class="input"
          required
          maxlength="100"
          :placeholder="kind === 'create' ? t('teams.dialog.namePlaceholder') : t('teams.dialog.keyNamePlaceholder')"
        />
      </div>
      <div v-if="kind === 'create'">
        <label class="input-label" for="team-form-desc">{{ t('teams.dialog.description') }}</label>
        <textarea id="team-form-desc" v-model="form.description" class="input min-h-[5rem]" maxlength="1000" :placeholder="t('teams.dialog.descriptionPlaceholder')" />
      </div>

      <template v-if="kind === 'invite'">
        <div>
          <span class="input-label">{{ t('teams.dialog.inviteType') }}</span>
          <div class="grid grid-cols-2 gap-3">
            <button
              v-for="option in inviteTypes"
              :key="option.value"
              type="button"
              class="flex items-start gap-3 rounded-xl border p-3 text-left transition-colors"
              :class="form.invite_type === option.value
                ? 'border-primary-500 bg-primary-50/70 ring-1 ring-primary-500/30 dark:bg-primary-500/10'
                : 'border-gray-200 hover:border-gray-300 dark:border-dark-600 dark:hover:border-dark-500'"
              :aria-pressed="form.invite_type === option.value"
              @click="form.invite_type = option.value"
            >
              <Icon :name="option.icon" size="sm" class="mt-0.5" :class="form.invite_type === option.value ? 'text-primary-600 dark:text-primary-400' : 'text-gray-400'" />
              <span>
                <span class="block text-sm font-medium text-gray-900 dark:text-white">{{ option.label }}</span>
                <span class="block text-xs text-gray-500 dark:text-dark-400">{{ option.hint }}</span>
              </span>
            </button>
          </div>
        </div>
        <div v-if="form.invite_type === 'direct'">
          <label class="input-label" for="team-form-email">{{ t('teams.dialog.email') }}</label>
          <input id="team-form-email" v-model="form.email" class="input" type="email" required />
        </div>
        <div v-else>
          <label class="input-label" for="team-form-uses">{{ t('teams.dialog.maxUses') }}</label>
          <input id="team-form-uses" v-model.number="form.max_uses" class="input" type="number" min="1" max="1000" required />
        </div>
        <div>
          <span class="input-label">{{ t('teams.dialog.validity') }}</span>
          <div class="flex flex-wrap gap-2">
            <button
              v-for="preset in validityPresets"
              :key="preset.hours"
              type="button"
              class="rounded-lg border px-3 py-1.5 text-sm transition-colors"
              :class="form.hours === preset.hours
                ? 'border-primary-500 bg-primary-50 text-primary-700 dark:bg-primary-500/10 dark:text-primary-300'
                : 'border-gray-200 text-gray-600 hover:border-gray-300 dark:border-dark-600 dark:text-gray-300 dark:hover:border-dark-500'"
              @click="form.hours = preset.hours"
            >
              {{ preset.label }}
            </button>
          </div>
        </div>
      </template>

      <div v-if="(kind === 'member' || kind === 'invite') && owner">
        <span class="input-label">{{ t('teams.dialog.role') }}</span>
        <div class="tabs inline-flex">
          <button
            v-for="role in assignableRoles"
            :key="role"
            type="button"
            class="tab"
            :class="form.role === role && 'tab-active'"
            @click="form.role = role"
          >
            {{ t(`teams.roles.${role}`) }}
          </button>
        </div>
      </div>

      <div v-if="kind === 'member' || kind === 'editKey'" class="flex items-center justify-between rounded-xl border border-gray-100 px-4 py-3 dark:border-dark-700/60">
        <span class="text-sm font-medium text-gray-800 dark:text-gray-200">{{ t('teams.dialog.status') }}</span>
        <span class="flex items-center gap-3 text-sm text-gray-500 dark:text-dark-400">
          {{ form.status === 'active' ? t('teams.dialog.statusActive') : t('teams.dialog.statusDisabled') }}
          <Toggle :model-value="form.status === 'active'" @update:model-value="setActive" />
        </span>
      </div>

      <div v-if="kind === 'key'">
        <label class="input-label" for="team-form-group">{{ t('teams.dialog.group') }}</label>
        <select id="team-form-group" v-model.number="form.group_id" class="input" required>
          <option :value="0" disabled>{{ t('teams.dialog.groupPlaceholder') }}</option>
          <option v-for="group in groups" :key="group.id" :value="group.id">
            {{ group.name }} · {{ t('teams.dialog.rate', { rate: group.rate_multiplier }) }}
          </option>
        </select>
        <p class="input-hint">{{ t('teams.dialog.groupHint') }}</p>
      </div>

      <div v-if="kind === 'member' || kind === 'key' || kind === 'editKey'">
        <label class="input-label" for="team-form-quota">
          {{ kind === 'member' ? t('teams.dialog.memberQuota') : t('teams.dialog.keyQuota') }}
        </label>
        <div class="relative">
          <span class="team-money-prefix">$</span>
          <input id="team-form-quota" v-model.number="form.quota" class="input pl-7" type="number" min="0" step="0.00000001" required />
        </div>
        <p class="input-hint">{{ t('teams.dialog.quotaHint') }}</p>
      </div>

      <template v-if="kind === 'deposit' || kind === 'withdraw'">
        <div class="grid grid-cols-2 gap-3 rounded-xl bg-gray-50 p-4 text-sm dark:bg-dark-900/40">
          <div>
            <p class="text-xs text-gray-500 dark:text-dark-400">{{ t('teams.dialog.myBalance') }}</p>
            <p class="mt-0.5 font-semibold tabular-nums text-gray-900 dark:text-white">{{ money(personalBalance) }}</p>
          </div>
          <div>
            <p class="text-xs text-gray-500 dark:text-dark-400">
              {{ form.amount > 0 ? t('teams.dialog.teamBalanceAfter') : t('teams.dialog.teamBalanceNow') }}
            </p>
            <p class="mt-0.5 font-semibold tabular-nums text-gray-900 dark:text-white">{{ money(teamBalanceAfter) }}</p>
          </div>
        </div>
        <div>
          <label class="input-label" for="team-form-amount">{{ t('teams.dialog.amount') }}</label>
          <div class="relative">
            <span class="team-money-prefix">$</span>
            <input id="team-form-amount" v-model.number="form.amount" class="input pl-7" type="number" min="0.00000001" step="0.00000001" max="1000000000" required />
          </div>
        </div>
        <div>
          <label class="input-label" for="team-form-note">{{ t('teams.dialog.note') }}</label>
          <input id="team-form-note" v-model="form.note" class="input" maxlength="500" :placeholder="t('teams.dialog.notePlaceholder')" />
        </div>
      </template>

      <div v-if="kind === 'transfer'">
        <label class="input-label" for="team-form-target">{{ t('teams.dialog.newOwner') }}</label>
        <select id="team-form-target" v-model.number="form.target" class="input" required>
          <option :value="0" disabled>{{ t('teams.dialog.newOwnerPlaceholder') }}</option>
          <option v-for="member in transferable" :key="member.user_id" :value="member.user_id">
            {{ member.username || member.email || member.user_id }} · {{ t(`teams.roles.${member.role}`) }}
          </option>
        </select>
      </div>

      <div v-if="kind === 'withdraw' || kind === 'transfer' || kind === 'dissolve'">
        <label class="input-label" for="team-form-password">{{ t('teams.dialog.password') }}</label>
        <input id="team-form-password" v-model="form.password" class="input" type="password" autocomplete="current-password" />
        <p class="input-hint">{{ t('teams.dialog.passwordHint') }}</p>
      </div>

      <p v-if="error" class="flex items-center gap-2 rounded-lg bg-red-50 px-3 py-2 text-sm text-red-600 dark:bg-red-500/10 dark:text-red-400" role="alert">
        <Icon name="exclamationCircle" size="sm" class="shrink-0" />
        {{ error }}
      </p>
    </form>
    <template #footer>
      <div class="flex justify-end gap-3">
        <button type="button" class="btn btn-secondary" :disabled="busy" @click="emit('close')">{{ t('teams.dialog.cancel') }}</button>
        <button class="btn" :class="danger ? 'btn-danger' : 'btn-primary'" form="team-action-form" type="submit" :disabled="busy">
          {{ busy ? t('teams.dialog.processing') : t('teams.dialog.confirmAction') }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, reactive, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Toggle from '@/components/common/Toggle.vue'
import Icon from '@/components/icons/Icon.vue'
import type { Group } from '@/types'
import type { Team, TeamKey, TeamMember, TeamRole } from '@/api/teams'
import { formatTeamMoney as money } from '@/utils/teamMoney'
import TeamAvatar from './TeamAvatar.vue'
import type { TeamDialogKind } from './teamUi'

export interface TeamActionForm {
  name: string
  description: string
  role: TeamRole
  status: string
  quota: number
  invite_type: 'link' | 'direct'
  email: string
  max_uses: number
  hours: number
  amount: number
  note: string
  password: string
  group_id: number
  target: number
  ref_id: string
}

const props = defineProps<{
  kind: TeamDialogKind | null
  target: TeamMember | TeamKey | null
  team: Team | null
  members: TeamMember[]
  groups: Group[]
  owner: boolean
  busy: boolean
  error: string
  personalBalance: number
}>()
const emit = defineEmits<{ close: []; submit: [TeamActionForm] }>()
const { t } = useI18n()

const blank = (): TeamActionForm => ({
  name: '',
  description: '',
  role: 'member',
  status: 'active',
  quota: 0,
  invite_type: 'link',
  email: '',
  max_uses: 1,
  hours: 168,
  amount: 0,
  note: '',
  password: '',
  group_id: 0,
  target: 0,
  ref_id: crypto.randomUUID(),
})
const form = reactive<TeamActionForm>(blank())

watch(
  () => [props.kind, props.target] as const,
  ([kind, target]) => {
    if (!kind) {
      form.password = ''
      return
    }
    Object.assign(form, blank())
    if (kind === 'member' && target && 'role' in target) {
      form.role = target.role
      form.status = target.status
      form.quota = target.quota_limit || 0
    }
    if (kind === 'editKey' && target && 'quota' in target) {
      form.name = target.name
      form.quota = target.quota
      form.status = target.status
    }
  },
  { immediate: true },
)

const targetMember = computed(() => (props.target && 'role' in props.target ? props.target : null))
const danger = computed(() => props.kind === 'dissolve' || props.kind === 'transfer')
const assignableRoles: TeamRole[] = ['member', 'admin']
const inviteTypes = computed(() => [
  { value: 'link' as const, icon: 'link' as const, label: t('teams.dialog.inviteLink'), hint: t('teams.dialog.inviteLinkHint') },
  { value: 'direct' as const, icon: 'mail' as const, label: t('teams.dialog.inviteDirect'), hint: t('teams.dialog.inviteDirectHint') },
])
const validityPresets = computed(() => [
  { hours: 24, label: t('teams.dialog.hours', { count: 24 }) },
  { hours: 72, label: t('teams.dialog.days', { count: 3 }) },
  { hours: 168, label: t('teams.dialog.days', { count: 7 }) },
  { hours: 720, label: t('teams.dialog.days', { count: 30 }) },
])
const transferable = computed(() => props.members.filter((m) => m.role !== 'owner' && m.status === 'active'))
const teamBalanceAfter = computed(() => {
  const balance = props.team?.balance || 0
  const amount = form.amount > 0 ? form.amount : 0
  return props.kind === 'withdraw' ? balance - amount : balance + amount
})

function setActive(active: boolean) {
  form.status = active ? 'active' : props.kind === 'member' ? 'suspended' : 'disabled'
}
function submit() {
  emit('submit', { ...form })
}
</script>
