<template>
  <button
    type="button"
    class="ticket-list-item"
    :class="{ selected, unread: item.unread_count > 0 }"
    :aria-current="selected ? 'true' : undefined"
    @click="emit('select', item.id)"
  >
    <span class="ticket-item-top">
      <span class="ticket-number">#{{ item.id }}</span>
      <time :datetime="item.last_message_at" :title="formatTicketDate(item.last_message_at, locale)">{{ formatTicketShortDate(item.last_message_at, locale) }}</time>
    </span>
    <span class="ticket-item-subject">
      <strong>{{ item.subject }}</strong>
      <span v-if="item.unread_count" class="ticket-unread" :aria-label="t('tickets.unread')">{{ item.unread_count > 99 ? '99+' : item.unread_count }}</span>
    </span>
    <span class="ticket-item-preview">{{ item.last_message_preview }}</span>
    <span class="ticket-item-bottom">
      <TicketStatusBadge :status="item.status" />
      <span v-if="item.priority !== 'normal'" class="badge" :class="priorityBadgeClass(item.priority)">
        {{ t(`tickets.priorities.${item.priority}`) }}
      </span>
      <span class="ticket-item-category">{{ admin ? item.user_name || item.user_email : t(`tickets.categories.${item.category}`) }}</span>
    </span>
  </button>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import TicketStatusBadge from '@/components/tickets/TicketStatusBadge.vue'
import { formatTicketDate, formatTicketShortDate, priorityBadgeClass } from '@/components/tickets/ticketUi'
import type { Ticket } from '@/api/tickets'

defineProps<{
  item: Ticket
  admin: boolean
  selected: boolean
}>()

const emit = defineEmits<{ select: [id: number] }>()

const { t, locale } = useI18n()
</script>
