<template>
  <div class="space-y-1 text-sm">
    <p v-if="invitation.invitee_email && !compact" class="break-all text-gray-600 dark:text-dark-300">{{ invitation.invitee_email }}</p>
    <button v-if="available" class="btn btn-secondary btn-sm" :disabled="busy || cooldown" @click="send">
      <Icon name="mail" size="sm" />{{ busy ? t('teams.email.sending') : sentAt ? t('teams.email.retry') : t('teams.email.send') }}
    </button>
    <span v-else class="text-xs text-gray-500">{{ t('teams.email.unavailable') }}</span>
    <p v-if="sentAt" role="status" class="text-xs text-emerald-600 dark:text-emerald-400">{{ t('teams.email.sent') }} · {{ formatDateTime(sentAt) }}</p>
    <p v-if="error" role="alert" class="text-xs text-red-600 dark:text-red-400">{{ error }}</p>
  </div>
</template>
<script setup lang="ts">
import { computed, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { teamsAPI, type TeamInvitation } from '@/api/teams'
import { formatDateTime } from '@/utils/format'
import Icon from '@/components/icons/Icon.vue'
const props = defineProps<{ teamId: number; invitation: TeamInvitation; compact?: boolean }>()
const { t } = useI18n()
const busy = ref(false)
const error = ref(props.invitation.email_status === 'failed' ? t('teams.email.failed') : '')
const sentAt = ref(props.invitation.email_sent_at)
const now = ref(Date.now())
const lastAttempt = ref(props.invitation.email_last_attempt_at ? Date.parse(props.invitation.email_last_attempt_at) : 0)
const timer = window.setInterval(() => { now.value = Date.now() }, 1000)
onUnmounted(() => clearInterval(timer))
const cooldown = computed(() => now.value - lastAttempt.value < 60000)
const available = computed(() => props.invitation.email_available && props.invitation.status === 'pending' && Date.parse(props.invitation.expires_at) > now.value)
async function send() {
  if (busy.value || cooldown.value || !available.value) return
  busy.value = true; error.value = ''; lastAttempt.value = Date.now()
  try { await teamsAPI.sendInvitationEmail(props.teamId, props.invitation.id); sentAt.value = new Date().toISOString() }
  catch { error.value = t('teams.email.failed') }
  finally { busy.value = false }
}
</script>
