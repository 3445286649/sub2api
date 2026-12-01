<template>
  <div class="space-y-4">
    <form class="card divide-y divide-gray-100 dark:divide-dark-700/60" @submit.prevent="save">
      <p v-if="!manager" class="flex items-center gap-2 px-5 py-3 text-sm text-gray-500 dark:text-dark-400">
        <Icon name="lock" size="sm" />
        {{ t('teams.settings.readOnly') }}
      </p>
      <fieldset :disabled="!manager || busy" class="team-settings-section">
        <legend class="sr-only">{{ t('teams.settings.basicTitle') }}</legend>
        <div class="team-settings-intro">
          <h3 class="team-settings-title">{{ t('teams.settings.basicTitle') }}</h3>
          <p class="input-hint">{{ t('teams.settings.basicHint') }}</p>
        </div>
        <div class="space-y-4">
          <div>
            <label class="input-label" for="team-settings-name">{{ t('teams.settings.name') }}</label>
            <input id="team-settings-name" v-model="form.name" class="input" required maxlength="100" />
          </div>
          <div>
            <label class="input-label" for="team-settings-desc">{{ t('teams.settings.description') }}</label>
            <textarea id="team-settings-desc" v-model="form.description" class="input min-h-[5rem]" maxlength="1000" />
          </div>
        </div>
      </fieldset>
      <fieldset :disabled="!manager || busy" class="team-settings-section">
        <legend class="sr-only">{{ t('teams.settings.limitsTitle') }}</legend>
        <div class="team-settings-intro">
          <h3 class="team-settings-title">{{ t('teams.settings.limitsTitle') }}</h3>
          <p class="input-hint">{{ t('teams.settings.limitsHint') }}</p>
        </div>
        <div class="space-y-4">
          <div class="grid gap-4 sm:grid-cols-2">
            <div>
              <label class="input-label" for="team-settings-members">{{ t('teams.settings.maxMembers') }}</label>
              <input id="team-settings-members" v-model.number="form.max_members" class="input" type="number" min="1" max="10000" required />
            </div>
            <div>
              <label class="input-label" for="team-settings-keys">{{ t('teams.settings.maxKeys') }}</label>
              <input id="team-settings-keys" v-model.number="form.max_api_keys" class="input" type="number" min="1" max="10000" required />
            </div>
          </div>
          <div class="flex items-start justify-between gap-4 rounded-xl border border-gray-100 px-4 py-3 dark:border-dark-700/60">
            <div>
              <p class="text-sm font-medium text-gray-800 dark:text-gray-200">{{ t('teams.settings.allowMemberKeys') }}</p>
              <p class="input-hint">{{ t('teams.settings.allowMemberKeysHint') }}</p>
            </div>
            <Toggle v-model="form.allow_member_key_creation" :class="!manager && 'pointer-events-none opacity-60'" />
          </div>
        </div>
      </fieldset>
      <fieldset :disabled="!manager || busy" class="team-settings-section">
        <legend class="sr-only">{{ t('teams.settings.budgetTitle') }}</legend>
        <div class="team-settings-intro">
          <h3 class="team-settings-title">{{ t('teams.settings.budgetTitle') }}</h3>
          <p class="input-hint">{{ t('teams.settings.budgetHint') }}</p>
        </div>
        <div class="grid gap-4 sm:grid-cols-2">
          <div>
            <label class="input-label" for="team-settings-daily">{{ t('teams.settings.dailyLimit') }}</label>
            <div class="relative">
              <span class="team-money-prefix">$</span>
              <input id="team-settings-daily" v-model.number="form.daily_limit_usd" class="input pl-7" type="number" min="0" step="0.00000001" />
            </div>
            <p class="input-hint">{{ t('teams.settings.used', { amount: money(team.daily_usage_usd) }) }}</p>
          </div>
          <div>
            <label class="input-label" for="team-settings-monthly">{{ t('teams.settings.monthlyLimit') }}</label>
            <div class="relative">
              <span class="team-money-prefix">$</span>
              <input id="team-settings-monthly" v-model.number="form.monthly_limit_usd" class="input pl-7" type="number" min="0" step="0.00000001" />
            </div>
            <p class="input-hint">{{ t('teams.settings.used', { amount: money(team.monthly_usage_usd) }) }}</p>
          </div>
        </div>
      </fieldset>
      <div v-if="manager" class="flex justify-end px-5 py-4">
        <button type="submit" class="btn btn-primary" :disabled="busy || !dirty">
          <Icon name="check" size="sm" />
          {{ t('teams.settings.save') }}
        </button>
      </div>
    </form>

    <section class="card overflow-hidden border-red-200 dark:border-red-500/30">
      <h3 class="border-b border-red-100 bg-red-50/70 px-5 py-3 text-sm font-semibold text-red-700 dark:border-red-500/20 dark:bg-red-500/10 dark:text-red-300">
        {{ t('teams.settings.dangerTitle') }}
      </h3>
      <div class="divide-y divide-gray-100 dark:divide-dark-700/60">
        <template v-if="owner">
          <div class="team-danger-row">
            <div>
              <p class="team-danger-title">{{ t('teams.settings.transfer') }}</p>
              <p class="input-hint">{{ t('teams.settings.transferHint') }}</p>
            </div>
            <button class="btn btn-secondary" @click="emit('transfer')">{{ t('teams.settings.transfer') }}</button>
          </div>
          <div class="team-danger-row">
            <div>
              <p class="team-danger-title">{{ t('teams.settings.dissolve') }}</p>
              <p class="input-hint">{{ t('teams.settings.dissolveHint') }}</p>
            </div>
            <button class="btn btn-danger" @click="emit('dissolve')">{{ t('teams.settings.dissolve') }}</button>
          </div>
        </template>
        <div v-else class="team-danger-row">
          <div>
            <p class="team-danger-title">{{ t('teams.settings.leave') }}</p>
            <p class="input-hint">{{ t('teams.settings.leaveHint') }}</p>
          </div>
          <button class="btn btn-danger" @click="emit('leave')">{{ t('teams.settings.leave') }}</button>
        </div>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import Toggle from '@/components/common/Toggle.vue'
import type { Team } from '@/api/teams'
import { formatTeamMoney as money } from '@/utils/teamMoney'

export interface TeamSettingsPayload {
  name: string
  description: string
  max_members: number
  max_api_keys: number
  allow_member_key_creation: boolean
  daily_limit_usd: number
  monthly_limit_usd: number
}

const props = defineProps<{ team: Team; manager: boolean; owner: boolean; busy: boolean }>()
const emit = defineEmits<{ save: [TeamSettingsPayload]; transfer: []; dissolve: []; leave: [] }>()
const { t } = useI18n()

const snapshot = (team: Team): TeamSettingsPayload => ({
  name: team.name,
  description: team.description || '',
  max_members: team.max_members,
  max_api_keys: team.max_api_keys,
  allow_member_key_creation: team.allow_member_key_creation,
  daily_limit_usd: team.daily_limit_usd || 0,
  monthly_limit_usd: team.monthly_limit_usd || 0,
})
const form = reactive<TeamSettingsPayload>(snapshot(props.team))
watch(() => props.team, (team) => Object.assign(form, snapshot(team)))
const dirty = computed(() => JSON.stringify(snapshot(props.team)) !== JSON.stringify({ ...form }))

function save() {
  emit('save', { ...form })
}
</script>

<style scoped>
.team-settings-section {
  @apply grid gap-4 px-5 py-5 md:grid-cols-3 md:gap-8;
}
.team-settings-section > :last-child {
  @apply md:col-span-2;
}
.team-settings-title {
  @apply text-sm font-semibold text-gray-900 dark:text-white;
}
.team-danger-row {
  @apply flex flex-wrap items-center justify-between gap-4 px-5 py-4;
}
.team-danger-title {
  @apply text-sm font-medium text-gray-900 dark:text-white;
}
</style>
