<template>
  <form
    class="ticket-composer"
    :class="{ 'drag-over': dragging }"
    @submit.prevent="emit('send')"
    @keydown="handleComposeKey"
    @dragenter="onDragEnter"
    @dragover="onDragOver"
    @dragleave="onDragLeave"
    @drop="onDrop"
  >
    <div v-if="dragging" class="ticket-composer-drop-hint">{{ t('tickets.imageDropHint') }}</div>
    <TicketImagePicker
      ref="picker"
      :items="attachments"
      :disabled="mutating"
      :show-trigger="false"
      @select="files => emit('add-images', files)"
      @remove="id => emit('remove-image', id)"
    />
    <label class="sr-only" for="ticket-reply">{{ t('tickets.reply') }}</label>
    <div class="ticket-composer-field">
      <textarea
        id="ticket-reply"
        ref="input"
        :value="modelValue"
        maxlength="10000"
        :disabled="mutating"
        :placeholder="t('tickets.replyPlaceholder')"
        rows="1"
        @input="onInput"
        @paste="onPaste"
      ></textarea>
      <div class="ticket-composer-actions">
        <div class="ticket-composer-tools">
          <button
            type="button"
            class="ticket-icon-button ticket-attach-button"
            :disabled="mutating || attachments.length >= TICKET_IMAGE_MAX_COUNT"
            :title="t('tickets.imageHint')"
            :aria-label="t('tickets.addImage')"
            @click="picker?.openPicker()"
          >
            <svg class="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="1.5" aria-hidden="true">
              <path stroke-linecap="round" stroke-linejoin="round" d="M2.25 15.75l5.159-5.159a2.25 2.25 0 013.182 0l5.159 5.159m-1.5-1.5l1.409-1.409a2.25 2.25 0 013.182 0l2.909 2.909M3.75 19.5h16.5A2.25 2.25 0 0022.5 17.25V6.75A2.25 2.25 0 0020.25 4.5H3.75A2.25 2.25 0 001.5 6.75v10.5A2.25 2.25 0 003.75 19.5zm10.5-11.25h.008v.008h-.008V8.25zm.375 0a.375.375 0 11-.75 0 .375.375 0 01.75 0z" />
            </svg>
          </button>
          <span v-if="nearLimit" class="ticket-character-count" :class="{ 'is-full': modelValue.length >= MAX_LENGTH }" aria-live="off">{{ modelValue.length }} / {{ MAX_LENGTH }}</span>
        </div>
        <button type="submit" class="btn btn-primary btn-sm" :disabled="!canSend">
          <Icon :name="mutating || uploadingImages ? 'refresh' : 'arrowUp'" size="sm" :class="{ 'animate-spin motion-reduce:animate-none': mutating || uploadingImages }" />
          {{ t('tickets.send') }}
        </button>
      </div>
    </div>
  </form>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import TicketImagePicker from '@/components/tickets/TicketImagePicker.vue'
import { TICKET_IMAGE_MAX_COUNT, extractClipboardImages, hasDraggedFiles, type PendingTicketImage } from '@/components/tickets/ticketImages'
import { isComposerSendKey } from '@/utils/ticketComposer'

const props = defineProps<{
  modelValue: string
  attachments: PendingTicketImage[]
  canSend: boolean
  mutating: boolean
  uploadingImages: boolean
}>()

const emit = defineEmits<{
  'update:modelValue': [value: string]
  send: []
  'add-images': [files: File[]]
  'remove-image': [localID: string]
}>()

const { t } = useI18n()

const MAX_LENGTH = 10000
// 字数只在接近上限时出现，平时不占视觉空间。
const nearLimit = computed(() => props.modelValue.length >= MAX_LENGTH * 0.8)

const picker = ref<InstanceType<typeof TicketImagePicker> | null>(null)
const input = ref<HTMLTextAreaElement | null>(null)
const dragging = ref(false)
let dragDepth = 0

// 高度随内容增长，上限由样式里的 max-height 控制，超出后出现滚动条。
function resize() {
  const el = input.value
  if (!el) return
  el.style.height = 'auto'
  const next = el.scrollHeight
  el.style.height = next ? next + 'px' : ''
}

watch(() => props.modelValue, () => { void nextTick(resize) })
onMounted(resize)

function onInput(event: Event) {
  emit('update:modelValue', (event.target as HTMLTextAreaElement).value)
}

function handleComposeKey(event: KeyboardEvent) {
  if (!isComposerSendKey(event)) return
  event.preventDefault()
  if (!props.canSend) return
  emit('send')
}

function onPaste(event: ClipboardEvent) {
  if (props.mutating) return
  const images = extractClipboardImages(event)
  if (!images.length) return
  event.preventDefault()
  emit('add-images', images)
}

function onDragEnter(event: DragEvent) {
  if (props.mutating || !hasDraggedFiles(event)) return
  event.preventDefault()
  dragDepth += 1
  dragging.value = true
}

function onDragOver(event: DragEvent) {
  if (props.mutating || !hasDraggedFiles(event)) return
  event.preventDefault()
}

function onDragLeave(event: DragEvent) {
  if (!hasDraggedFiles(event)) return
  dragDepth = Math.max(0, dragDepth - 1)
  if (dragDepth === 0) dragging.value = false
}

function onDrop(event: DragEvent) {
  if (!hasDraggedFiles(event)) return
  event.preventDefault()
  dragDepth = 0
  dragging.value = false
  if (props.mutating) return
  const files = event.dataTransfer?.files ? Array.from(event.dataTransfer.files) : []
  if (files.length) emit('add-images', files)
}

function focus() {
  input.value?.focus()
}

function resetDrag() {
  dragDepth = 0
  dragging.value = false
}

defineExpose({ focus, resetDrag })
</script>
