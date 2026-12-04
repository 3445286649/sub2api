<template>
  <div ref="scroller" class="ticket-timeline-scroll" tabindex="0" :aria-label="t('tickets.conversation')" @scroll="handleScroll">
    <div v-if="hasMore" class="timeline-older">
      <button type="button" class="ticket-text-button" :disabled="loadingOlder" @click="emit('older')">
        <Icon :name="loadingOlder ? 'refresh' : 'chevronUp'" size="sm" :class="{ 'animate-spin motion-reduce:animate-none': loadingOlder }" />{{ t('tickets.older') }}
      </button>
    </div>
    <ol class="ticket-timeline" role="log" aria-live="polite" :aria-label="t('tickets.conversation')">
      <template v-for="group in groups" :key="group.key">
        <li class="timeline-day" role="presentation">
          <span>{{ group.label }}</span>
        </li>
        <li
          v-for="message in group.messages"
          :key="message.id"
          class="timeline-entry"
          :class="entryClass(message)"
          :data-message-id="message.id"
          :data-author-role="message.author_role"
        >
          <template v-if="message.kind === 'event'">
            <div class="timeline-event-chip">
              <span class="timeline-event-label">{{ eventText(message) }}</span>
              <time :datetime="message.created_at" :title="fullTime(message.created_at)">{{ timeOnly(message.created_at) }}</time>
            </div>
          </template>
          <template v-else>
            <span class="timeline-avatar" aria-hidden="true">{{ initial(message) }}</span>
            <article class="timeline-message">
              <div class="timeline-author">
                <strong>{{ author(message) }}</strong>
                <span class="timeline-role">{{ t(message.author_role === 'admin' ? 'tickets.admin' : 'tickets.user') }}</span>
                <time :datetime="message.created_at" :title="fullTime(message.created_at)">{{ timeOnly(message.created_at) }}</time>
              </div>
              <p v-if="showMessageText(message)">{{ message.content }}</p>
              <div v-if="message.attachments?.length" class="timeline-attachments">
                <TicketMessageImage
                  v-for="attachment in message.attachments"
                  :key="attachment.id"
                  :ticket-id="message.ticket_id"
                  :attachment="attachment"
                  :admin="admin"
                  @preview="openLightbox"
                />
              </div>
            </article>
          </template>
        </li>
      </template>
    </ol>
    <Teleport to="body">
      <div
        v-if="lightbox"
        class="ticket-lightbox"
        role="dialog"
        aria-modal="true"
        :aria-label="lightbox.attachment.file_name || t('tickets.imagePreview')"
        @click.self="closeLightbox"
      >
        <div class="ticket-lightbox-inner">
          <div class="ticket-lightbox-bar">
            <span class="ticket-lightbox-caption">
              {{ lightbox.attachment.file_name }}
              <small v-if="lightbox.attachment.width && lightbox.attachment.height">{{ lightbox.attachment.width }}×{{ lightbox.attachment.height }}</small>
            </span>
            <div class="ticket-lightbox-actions">
              <a
                class="ticket-lightbox-btn"
                :href="lightbox.url"
                :download="lightbox.attachment.file_name || 'image'"
                :title="t('tickets.imageDownload')"
                :aria-label="t('tickets.imageDownload')"
              >
                <Icon name="download" size="sm" />
              </a>
              <button
                type="button"
                class="ticket-lightbox-btn"
                :title="t('tickets.imageClosePreview')"
                :aria-label="t('tickets.imageClosePreview')"
                @click="closeLightbox"
              >
                <Icon name="x" size="sm" />
              </button>
            </div>
          </div>
          <img :src="lightbox.url" :alt="lightbox.attachment.file_name || t('tickets.imagePreview')" />
        </div>
      </div>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import TicketMessageImage from '@/components/tickets/TicketMessageImage.vue'
import type { TicketAttachment, TicketMessage } from '@/api/tickets'

const props = defineProps<{ messages: TicketMessage[]; admin: boolean; hasMore: boolean; loadingOlder: boolean }>()
const emit = defineEmits<{ older: []; bottom: [value: boolean] }>()
const { t, locale } = useI18n()
const scroller = ref<HTMLElement | null>(null)
const lightbox = ref<{ url: string; attachment: TicketAttachment } | null>(null)
const visibleMessages = computed(() => props.messages.filter(message => {
  if (message.kind !== 'event') return true
  if (message.event_type === 'assignment_changed' || message.event_type === 'priority_changed') return false
  if (message.event_type === 'status_changed') return message.event_data?.from === 'closed' || message.event_data?.to === 'closed'
  return true
}))
const showMessageText = (message: TicketMessage) => {
  if (!message.content) return false
  if (message.attachments?.length && message.event_data?.image_only) return false
  return true
}
const isSelf = (message: TicketMessage) => message.author_role === (props.admin ? 'admin' : 'user')
const author = (message: TicketMessage) => {
  if (!props.admin && message.author_role === 'admin') return t('tickets.team')
  return message.author_name || t(isSelf(message) ? 'tickets.you' : 'tickets.user')
}
const initial = (message: TicketMessage) => (author(message) || '?').trim().charAt(0).toUpperCase() || '?'
const entryClass = (message: TicketMessage) => {
  if (message.kind === 'event') return 'timeline-event'
  return isSelf(message) ? 'timeline-self' : 'timeline-other'
}
const eventText = (message: TicketMessage) => {
  if (message.event_type === 'status_changed') {
    return t(message.event_data?.to === 'closed' ? 'tickets.closed' : 'tickets.reopened')
  }
  return message.content
}
const timeFormat = computed(() => new Intl.DateTimeFormat(locale.value === 'zh' ? 'zh-CN' : 'en-GB', {
  month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false
}))
const clockFormat = computed(() => new Intl.DateTimeFormat(locale.value === 'zh' ? 'zh-CN' : 'en-GB', {
  hour: '2-digit', minute: '2-digit', hour12: false
}))
const fullTime = (value: string) => timeFormat.value.format(new Date(value))
const timeOnly = (value: string) => clockFormat.value.format(new Date(value))

// 按自然日分组：同一天的消息共享一个日期分隔条。
const dayKey = (value: string) => {
  const date = new Date(value)
  return `${date.getFullYear()}-${date.getMonth() + 1}-${date.getDate()}`
}
const dayLabel = (value: string) => {
  const date = new Date(value)
  const sameYear = date.getFullYear() === new Date().getFullYear()
  return new Intl.DateTimeFormat(locale.value === 'zh' ? 'zh-CN' : 'en-GB', {
    ...(sameYear ? {} : { year: 'numeric' }),
    month: 'short',
    day: 'numeric'
  }).format(date)
}
const groups = computed(() => {
  const out: Array<{ key: string; label: string; messages: TicketMessage[] }> = []
  for (const message of visibleMessages.value) {
    const key = dayKey(message.created_at)
    const last = out[out.length - 1]
    if (last && last.key === key) last.messages.push(message)
    else out.push({ key, label: dayLabel(message.created_at), messages: [message] })
  }
  return out
})

function onLightboxKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    closeLightbox()
  }
}
function openLightbox(payload: { url: string; attachment: TicketAttachment }) {
  lightbox.value = payload
  window.addEventListener('keydown', onLightboxKeydown)
}
function closeLightbox() {
  lightbox.value = null
  window.removeEventListener('keydown', onLightboxKeydown)
}
watch(visibleMessages, (messages) => {
  const openID = lightbox.value?.attachment.id
  if (!openID) return
  const stillPresent = messages.some((message) => message.attachments?.some((att) => att.id === openID))
  if (!stillPresent) closeLightbox()
})
onBeforeUnmount(() => { window.removeEventListener('keydown', onLightboxKeydown) })

function handleScroll() {
  const el = scroller.value
  if (el) emit('bottom', el.scrollHeight - el.scrollTop - el.clientHeight < 64)
}
async function scrollToBottom(smooth = false) {
  await nextTick()
  const el = scroller.value
  if (!el) return
  const reduced = window.matchMedia('(prefers-reduced-motion: reduce)').matches
  el.scrollTo({ top: el.scrollHeight, behavior: smooth && !reduced ? 'smooth' : 'instant' })
  handleScroll()
}
function capturePosition() {
  const el = scroller.value
  return el ? { height: el.scrollHeight, top: el.scrollTop } : null
}
async function restorePosition(position: ReturnType<typeof capturePosition>) {
  await nextTick()
  const el = scroller.value
  if (el && position) el.scrollTop = position.top + el.scrollHeight - position.height
}
defineExpose({ scrollToBottom, capturePosition, restorePosition })
</script>

<style scoped>
.ticket-timeline-scroll {
  position: relative;
  flex: 1;
  min-height: 140px;
  padding: 16px 20px 28px;
  overflow: auto;
  overscroll-behavior: contain;
  scrollbar-gutter: stable;
}

.timeline-older {
  margin-bottom: 18px;
  text-align: center;
}

.ticket-timeline {
  display: flex;
  flex-direction: column;
  gap: 14px;
  margin: 0;
  padding: 0;
  list-style: none;
}

.timeline-day {
  display: flex;
  align-items: center;
  gap: 12px;
  margin: 6px 0 2px;
  color: var(--t-muted);
  font-size: 11px;
  line-height: 1.6;
}

.timeline-day::before,
.timeline-day::after {
  content: '';
  flex: 1;
  height: 1px;
  background: var(--t-line);
}

.timeline-day > span {
  flex-shrink: 0;
  font-variant-numeric: tabular-nums;
}

.timeline-entry {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  animation: ticket-entry-in 180ms cubic-bezier(0.23, 1, 0.32, 1);
}

.timeline-self {
  flex-direction: row-reverse;
}

.timeline-avatar {
  display: grid;
  place-items: center;
  flex: 0 0 30px;
  width: 30px;
  height: 30px;
  margin-top: 2px;
  border: 1px solid var(--t-line);
  border-radius: 9px;
  background: var(--t-surface-alt);
  color: var(--t-muted);
  font-size: 12px;
  font-weight: 650;
  line-height: 1;
  user-select: none;
}

.timeline-self .timeline-avatar {
  border-color: color-mix(in srgb, var(--t-accent) 26%, var(--t-line));
  background: linear-gradient(
    135deg,
    color-mix(in srgb, var(--t-accent) 18%, transparent),
    color-mix(in srgb, var(--t-accent) 5%, transparent)
  );
  color: var(--t-accent-text);
}

.timeline-message {
  min-width: 0;
  max-width: min(78%, 660px);
  padding: 12px 14px;
  border: 1px solid var(--t-line);
  border-radius: 14px 14px 14px 4px;
  background: var(--t-surface);
  box-shadow: 0 1px 2px rgba(15, 23, 42, 0.04);
}

.timeline-self .timeline-message {
  border-color: color-mix(in srgb, var(--t-accent) 22%, var(--t-line));
  border-radius: 14px 14px 4px 14px;
  background: color-mix(in srgb, var(--t-accent) 9%, var(--t-surface));
}

.timeline-author {
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  gap: 4px 8px;
  margin-bottom: 6px;
  overflow-wrap: anywhere;
}

.timeline-author strong {
  color: var(--t-text);
  font-size: 12px;
  font-weight: 600;
}

.timeline-author .timeline-role {
  color: var(--t-muted);
  font-size: 10.5px;
}

.timeline-author time {
  margin-left: auto;
  color: var(--t-muted);
  font-size: 10.5px;
  font-variant-numeric: tabular-nums;
  line-height: 1.6;
}

.timeline-message p {
  margin: 0;
  color: var(--t-text);
  font-size: 14px;
  line-height: 1.75;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.timeline-attachments {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin: 0;
}

.timeline-message p + .timeline-attachments {
  margin-top: 10px;
}

.timeline-event {
  justify-content: center;
}

.timeline-event-chip {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  max-width: 92%;
  padding: 4px 12px;
  border: 1px solid var(--t-line);
  border-radius: 999px;
  background: var(--t-surface-alt);
  color: var(--t-muted);
  font-size: 11px;
  line-height: 1.7;
  overflow-wrap: anywhere;
}

.timeline-event-chip time {
  flex-shrink: 0;
  color: var(--t-muted);
  font-variant-numeric: tabular-nums;
  opacity: 0.75;
}

@keyframes ticket-entry-in {
  from {
    opacity: 0;
    transform: translateY(5px);
  }
  to {
    opacity: 1;
    transform: translateY(0);
  }
}

@keyframes ticket-entry-fade {
  from {
    opacity: 0;
  }
  to {
    opacity: 1;
  }
}

@media (prefers-reduced-motion: reduce) {
  .timeline-entry {
    animation: ticket-entry-fade 120ms ease;
  }
}

@media (max-width: 640px) {
  .ticket-timeline-scroll {
    padding: 12px 10px 20px;
  }

  .ticket-timeline {
    gap: 12px;
  }

  .timeline-message {
    max-width: 84%;
    padding: 10px 12px;
  }

  .timeline-message p {
    font-size: 13.5px;
    line-height: 1.7;
  }

  .timeline-avatar {
    flex-basis: 26px;
    width: 26px;
    height: 26px;
    font-size: 11px;
  }
}
</style>
