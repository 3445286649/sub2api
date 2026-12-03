<template>
  <span class="badge gap-1.5 whitespace-nowrap" :class="statusClass" :data-status="status">
    <span class="h-1.5 w-1.5 rounded-full bg-current" aria-hidden="true"></span>
    {{ t(`tickets.statuses.${status}`) }}
  </span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { TicketStatus } from '@/api/tickets'

const props = defineProps<{ status: TicketStatus }>()
const { t } = useI18n()

const statusClass = computed(() => {
  switch (props.status) {
    case 'open':
      return 'badge-warning'
    case 'in_progress':
      return 'badge-primary'
    case 'waiting_user':
      return 'badge-purple'
    case 'resolved':
      return 'badge-success'
    case 'closed':
    default:
      return 'badge-gray'
  }
})
</script>
