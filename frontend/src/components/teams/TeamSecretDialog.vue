<template>
  <BaseDialog :show="!!value" :title="title" @close="emit('close')">
    <div class="space-y-4">
      <TeamInvitationEmailButton v-if="kind === 'invite' && invitation?.invite_type === 'direct'" :key="invitation.id" :team-id="teamId!" :invitation="invitation" />
      <div
        class="flex gap-2 rounded-xl px-4 py-3 text-sm"
        :class="persistent
          ? 'border border-primary-200 bg-primary-50 text-primary-700 dark:border-primary-500/30 dark:bg-primary-500/10 dark:text-primary-300'
          : 'border border-amber-200 bg-amber-50 text-amber-700 dark:border-amber-500/30 dark:bg-amber-500/10 dark:text-amber-300'"
      >
        <Icon :name="persistent ? 'infoCircle' : 'exclamationTriangle'" size="sm" class="mt-0.5 shrink-0" />
        <span>{{ message }}</span>
      </div>
      <div class="flex items-stretch overflow-hidden rounded-xl border border-gray-200 bg-gray-50 dark:border-dark-600 dark:bg-dark-900/60">
        <code class="min-w-0 flex-1 select-all break-all px-4 py-3 font-mono text-sm text-gray-800 dark:text-gray-100" :aria-label="title">{{ value }}</code>
        <button
          type="button"
          class="flex shrink-0 items-center gap-1.5 border-l border-gray-200 px-4 text-sm font-medium text-primary-600 transition-colors hover:bg-primary-50 dark:border-dark-600 dark:text-primary-400 dark:hover:bg-primary-500/10"
          @click="copy"
        >
          <Icon :name="copied ? 'check' : 'copy'" size="sm" />
          {{ copied ? t('teams.copied') : t('teams.secret.copy') }}
        </button>
      </div>
    </div>
    <template #footer>
      <div class="flex justify-end">
        <button class="btn btn-secondary" @click="emit('close')">{{ t('teams.secret.close') }}</button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import TeamInvitationEmailButton from './TeamInvitationEmailButton.vue'
import type { TeamInvitation } from '@/api/teams'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import { useClipboard } from '@/composables/useClipboard'

export type TeamSecretKind = 'key' | 'rotated' | 'invite'

const props = defineProps<{ value: string; kind: TeamSecretKind; persistent: boolean; invitation?: TeamInvitation | null; teamId?: number }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const { copyToClipboard } = useClipboard()
const copied = ref(false)

const title = computed(() =>
  props.kind === 'invite' ? t('teams.secret.inviteTitle') : props.kind === 'rotated' ? t('teams.secret.rotatedTitle') : t('teams.secret.keyTitle'),
)
const message = computed(() =>
  props.kind === 'invite' ? t('teams.secret.inviteHint') : props.persistent ? t('teams.secret.keySaved') : t('teams.secret.keyOnce'),
)
watch(() => props.value, () => (copied.value = false))

async function copy() {
  copied.value = await copyToClipboard(props.value, t('teams.copied'))
}
</script>
