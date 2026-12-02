<template>
  <div class="w-full sm:w-auto sm:min-w-[180px]">
    <label class="input-label">{{ t('teams.reporting.payer') }}</label>
    <Select :model-value="modelValue.payer || 'all'" :options="payerOptions" @update:model-value="changePayer" />
  </div>
  <div v-if="modelValue.payer !== 'personal'" class="w-full sm:w-auto sm:min-w-[200px]">
    <label class="input-label">{{ t('teams.reporting.team') }}</label>
    <Select :model-value="modelValue.team_id ?? null" :options="teamOptions" searchable @update:model-value="changeTeam" />
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Select from '@/components/common/Select.vue'
import type { UsageQueryParams } from '@/types'
import type { UsageChoice } from '@/api/usageReporting'
const props = defineProps<{ modelValue: UsageQueryParams; teams: UsageChoice[] }>()
const emit = defineEmits<{ 'update:modelValue': [UsageQueryParams]; change: [] }>()
const { t } = useI18n()
const payerOptions = computed(() => ['all', 'personal', 'team'].map(value => ({ value, label: t(`teams.reporting.${value === 'team' ? 'teamPayer' : value}`) })))
const teamOptions = computed(() => [{ value: null as number | null, label: t('teams.reporting.allTeams') }, ...props.teams.map(team => {
  const name = team.name || `#${team.id}`
  const status = team.history_status === 'dissolved' ? t('teams.reporting.dissolved')
    : team.history_status === 'former' ? t('teams.reporting.departed') : ''
  return { value: team.id, label: status ? `${name} · ${status}` : name }
})])
function changePayer(value: unknown) {
  emit('update:modelValue', { ...props.modelValue, payer: value as UsageQueryParams['payer'], team_id: undefined, api_key_id: undefined, view: 'mine', user_id: props.modelValue.view === 'team' ? undefined : props.modelValue.user_id })
  emit('change')
}
function changeTeam(value: unknown) {
  emit('update:modelValue', { ...props.modelValue, team_id: value ? Number(value) : undefined, payer: value ? 'team' : props.modelValue.payer, api_key_id: undefined, view: 'mine', user_id: props.modelValue.view === 'team' ? undefined : props.modelValue.user_id })
  emit('change')
}
</script>
