<template>
  <div class="space-y-3">
    <nav class="flex items-center gap-1.5 text-sm text-gray-500 dark:text-dark-400" aria-label="breadcrumb">
      <RouterLink to="/teams" class="inline-flex items-center gap-1 hover:text-primary-600 dark:hover:text-primary-400">
        <Icon name="arrowLeft" size="xs" />
        {{ t('teams.pageTitle') }}
      </RouterLink>
      <Icon name="chevronRight" size="xs" class="text-gray-300 dark:text-dark-500" />
      <span class="truncate text-gray-700 dark:text-gray-300">{{ team.name }}</span>
    </nav>
    <div class="card flex flex-wrap items-center gap-4 p-5">
      <TeamAvatar :name="team.name" :seed="team.id" size="lg" />
      <div class="min-w-0 flex-1">
        <div class="flex flex-wrap items-center gap-2">
          <h1 class="truncate text-xl font-semibold text-gray-900 dark:text-white">{{ team.name }}</h1>
          <span class="badge" :class="roleBadgeClass[team.my_role]">{{ t(`teams.roles.${team.my_role}`) }}</span>
          <span class="badge" :class="statusBadgeClass(team.status)">{{ statusLabel(team.status) }}</span>
        </div>
        <p class="mt-1 line-clamp-2 text-sm text-gray-500 dark:text-dark-400">
          {{ team.description || t('teams.subtitle') }}
        </p>
      </div>
      <div class="flex items-center gap-2">
        <button
          class="btn btn-secondary btn-icon"
          :disabled="loading"
          :title="t('teams.refresh')"
          :aria-label="t('teams.refresh')"
          @click="emit('refresh')"
        >
          <Icon name="refresh" size="sm" :class="loading && 'animate-spin'" />
        </button>
      </div>
    </div>
    <div
      v-if="team.status !== 'active'"
      role="status"
      class="flex items-center gap-2 rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-700 dark:border-amber-500/30 dark:bg-amber-500/10 dark:text-amber-300"
    >
      <Icon name="exclamationTriangle" size="sm" />
      {{ t('teams.teamDisabledNotice') }}
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import type { Team } from '@/api/teams'
import TeamAvatar from './TeamAvatar.vue'
import { roleBadgeClass, statusBadgeClass } from './teamUi'

defineProps<{ team: Team; loading: boolean }>()
const emit = defineEmits<{ refresh: [] }>()
const { t, te } = useI18n()
const statusLabel = (status: string) => (te(`teams.status.${status}`) ? t(`teams.status.${status}`) : status)
</script>
