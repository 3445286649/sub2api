<template>
  <header class="ticket-detail-header">
    <div class="ticket-detail-title-row">
      <button
        type="button"
        class="ticket-icon-button tickets-mobile-back"
        :title="t('tickets.back')"
        :aria-label="t('tickets.back')"
        @click="emit('back')"
      >
        <Icon name="arrowLeft" size="sm" />
      </button>
      <div class="ticket-detail-title">
        <div>
          <span class="ticket-number">#{{ detail.ticket.id }}</span>
          <TicketStatusBadge :status="detail.ticket.status" />
          <span v-if="detail.ticket.priority !== 'normal'" class="badge" :class="priorityBadgeClass(detail.ticket.priority)">
            {{ t(`tickets.priorities.${detail.ticket.priority}`) }}
          </span>
        </div>
        <h2>{{ detail.ticket.subject }}</h2>
      </div>
      <div class="ticket-detail-actions">
        <button
          v-if="admin && detail.ticket.status !== 'resolved' && detail.ticket.status !== 'closed'"
          type="button"
          class="btn btn-success btn-sm"
          data-testid="ticket-admin-resolve"
          :disabled="mutating"
          @click="emit('resolve')"
        >
          <Icon name="checkCircle" size="sm" />{{ t('tickets.resolve') }}
        </button>
        <button
          v-if="admin && detail.requester"
          type="button"
          class="ticket-icon-button ticket-context-toggle"
          data-testid="ticket-context-toggle"
          :aria-expanded="contextOpen ? 'true' : 'false'"
          :title="t('tickets.requester')"
          :aria-label="t('tickets.requester')"
          @click="emit('toggle-context')"
        >
          <Icon name="userCircle" size="md" />
        </button>
        <button
          v-if="detail.ticket.status !== 'closed'"
          type="button"
          class="ticket-icon-button"
          :disabled="mutating"
          :title="t('tickets.close')"
          :aria-label="t('tickets.close')"
          @click="emit('close')"
        >
          <Icon name="xCircle" size="md" />
        </button>
      </div>
    </div>

    <div class="ticket-detail-meta">
      <span>{{ t(`tickets.categories.${detail.ticket.category}`) }}</span>
      <span v-if="admin && detail.ticket.assignee_name" class="badge badge-gray">
        {{ t('tickets.assignee') }}: {{ detail.ticket.assignee_name }}
      </span>
      <time :datetime="detail.ticket.created_at">{{ formatTicketDate(detail.ticket.created_at, locale) }}</time>
    </div>

    <div v-if="admin" class="ticket-admin-toolbar" data-testid="ticket-admin-toolbar">
      <button
        v-if="isAssignedToMe"
        type="button"
        class="btn btn-secondary btn-sm"
        data-testid="ticket-admin-release"
        :disabled="mutating"
        @click="emit('release')"
      >
        <Icon name="user" size="sm" />{{ t('tickets.release') }}
      </button>
      <button
        v-else
        type="button"
        class="btn btn-secondary btn-sm"
        data-testid="ticket-admin-claim"
        :disabled="mutating"
        @click="emit('claim')"
      >
        <Icon name="userPlus" size="sm" />{{ t('tickets.claim') }}
      </button>
      <div class="flex items-center gap-2">
        <span class="text-xs text-gray-500 dark:text-dark-400">{{ t('tickets.priority') }}</span>
        <Select
          :model-value="detail.ticket.priority"
          :options="priorityOptions"
          :disabled="mutating"
          :aria-label="t('tickets.priority')"
          class="min-w-[7.5rem]"
          @update:model-value="onPriorityChange"
        />
      </div>
    </div>

    <div v-if="!admin && detail.ticket.contact" class="ticket-user-contact">
      <Icon name="userCircle" size="sm" />
      <span>{{ t('tickets.contact') }}: {{ detail.ticket.contact }}</span>
    </div>
  </header>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import Select from '@/components/common/Select.vue'
import TicketStatusBadge from '@/components/tickets/TicketStatusBadge.vue'
import { formatTicketDate, priorityBadgeClass } from '@/components/tickets/ticketUi'
import type { TicketDetail, TicketPriority } from '@/api/tickets'

const props = defineProps<{
  detail: TicketDetail
  admin: boolean
  mutating: boolean
  isAssignedToMe: boolean
  contextOpen: boolean
  priorityOptions: Array<{ value: string; label: string }>
}>()

const emit = defineEmits<{
  back: []
  resolve: []
  close: []
  claim: []
  release: []
  'toggle-context': []
  'priority-change': [value: TicketPriority]
}>()

const { t, locale } = useI18n()

function onPriorityChange(value: string | number | boolean | null) {
  if (typeof value !== 'string') return
  if (value === props.detail.ticket.priority) return
  emit('priority-change', value as TicketPriority)
}
</script>
