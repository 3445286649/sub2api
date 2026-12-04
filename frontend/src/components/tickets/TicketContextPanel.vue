<template>
  <aside class="ticket-context" :aria-label="t('tickets.requester')">
    <header class="ticket-context-head">
      <span class="ticket-context-avatar" aria-hidden="true">{{ initial }}</span>
      <div class="ticket-context-identity">
        <strong>{{ displayName }}</strong>
        <span class="ticket-requester-id">#{{ requester.id }}</span>
      </div>
      <span
        class="ticket-context-status"
        :class="isActive ? 'is-active' : 'is-inactive'"
      >{{ isActive ? t('tickets.active') : t('tickets.disabled') }}</span>
      <button
        type="button"
        class="ticket-icon-button ticket-context-close"
        :title="t('tickets.close')"
        :aria-label="t('tickets.close')"
        @click="emit('close')"
      >
        <Icon name="x" size="sm" />
      </button>
    </header>

    <div class="ticket-context-body">
      <dl class="ticket-requester-stats">
        <div>
          <dt>{{ t('tickets.todayTokens') }}</dt>
          <dd :title="requester.usage_stats_available ? undefined : t('tickets.statsUnavailable')">
            {{ requester.usage_stats_available ? formatTokensK(requester.today_tokens ?? 0) : '—' }}
          </dd>
        </div>
        <div>
          <dt>{{ t('tickets.todayCost') }}</dt>
          <dd class="ticket-user-balance" :title="requester.usage_stats_available ? undefined : t('tickets.statsUnavailable')">
            {{ requester.usage_stats_available ? formatCurrency(requester.today_cost ?? 0) : '—' }}
          </dd>
        </div>
        <div>
          <dt :title="t('tickets.rechargeStatsHint')">{{ t('tickets.recharged14d') }}</dt>
          <dd class="ticket-user-balance" :title="requester.recharge_stats_available ? undefined : t('tickets.statsUnavailable')">
            {{ requester.recharge_stats_available ? formatCurrency(requester.recharged_14d ?? 0) : '—' }}
          </dd>
        </div>
      </dl>

      <dl class="ticket-requester-info">
        <div>
          <dt>{{ t('tickets.balance') }}</dt>
          <dd class="ticket-user-balance">{{ formatCurrency(requester.balance) }}</dd>
        </div>
        <div>
          <dt>{{ t('tickets.contact') }}</dt>
          <dd>{{ detail.ticket.contact || t('tickets.noContact') }}</dd>
        </div>
        <div class="ticket-requester-email">
          <dt>{{ t('common.email') }}</dt>
          <dd>{{ requester.email }}</dd>
        </div>
        <div class="ticket-requester-registered">
          <dt>{{ t('tickets.registered') }}</dt>
          <dd>{{ formatTicketShortDate(requester.created_at, locale) }}</dd>
        </div>
      </dl>
    </div>
  </aside>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { formatTicketShortDate } from '@/components/tickets/ticketUi'
import { formatCurrency, formatTokensK } from '@/utils/format'
import type { TicketDetail } from '@/api/tickets'

type Requester = NonNullable<TicketDetail['requester']>

const props = defineProps<{ detail: TicketDetail }>()

const emit = defineEmits<{ close: [] }>()

const { t, locale } = useI18n()

// 面板只在详情带有提问人时挂载，这里做一次收窄，模板中可直接访问字段。
const requester = computed(() => props.detail.requester as Requester)

const displayName = computed(
  () => requester.value.username || props.detail.ticket.user_name || `#${requester.value.id}`,
)
const initial = computed(() => displayName.value.trim().charAt(0).toUpperCase() || '#')
const isActive = computed(() => requester.value.status === 'active')
</script>
