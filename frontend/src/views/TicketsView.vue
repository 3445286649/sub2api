<template>
  <AppLayout>
    <section class="tickets-page" :class="{ 'tickets-detail-open': selectedID }">
      <header class="tickets-heading">
        <div class="tickets-heading-title">
          <span class="tickets-heading-icon"><Icon :name="admin ? 'inbox' : 'chat'" size="lg" /></span>
          <div class="min-w-0">
            <h1>{{ t(admin ? 'tickets.adminTitle' : 'tickets.title') }}</h1>
            <p class="tabular-nums">
              {{ t('tickets.count', { count: stats.total }) }}
              <span v-if="stats.unread" class="tickets-unread-summary">{{ t('tickets.unread') }} {{ stats.unread }}</span>
            </p>
          </div>
        </div>
        <div class="tickets-heading-actions">
          <span v-if="syncFailed" class="tickets-sync tickets-sync-error" role="status"><span></span>{{ t('tickets.syncFailed') }}</span>
          <button
            class="ticket-icon-button tickets-heading-refresh"
            type="button"
            :disabled="refreshing"
            :title="t('tickets.refresh')"
            :aria-label="t('tickets.refresh')"
            @click="refresh(true)"
          >
            <Icon name="refresh" size="sm" :class="{ 'animate-spin motion-reduce:animate-none': refreshing }" />
          </button>
          <button
            v-if="!admin"
            class="btn btn-primary btn-md"
            type="button"
            data-testid="tickets-new-button"
            :disabled="!canCreateTicket || loading"
            @click="openNewTicket"
          >
            <Icon name="plus" size="sm" />{{ t('tickets.newTicket') }}
          </button>
          <button
            v-if="admin"
            class="btn btn-primary btn-md"
            type="button"
            @click="openProactive"
          >
            <Icon name="plus" size="sm" />{{ t('tickets.proactiveNew') }}
          </button>
        </div>
      </header>

      <div v-if="!admin && isBalanceInsufficient" class="tickets-quota tickets-quota-balance" data-testid="tickets-balance-notice" role="status">
        <div class="tickets-quota-balance-body">
          <Icon name="wallet" size="sm" />
          <span class="tickets-quota-balance-text">
            {{ balanceInsufficientMessage }}
            <span v-if="currentBalanceNotice" class="tickets-quota-balance-meta"> · {{ currentBalanceNotice }}</span>
          </span>
        </div>
        <router-link v-if="rechargeRoute" :to="rechargeRoute" class="ticket-text-button tickets-quota-action" data-testid="tickets-recharge-link">
          {{ t('tickets.goRecharge') }}<Icon name="arrowRight" size="xs" />
        </router-link>
      </div>
      <div v-else-if="!admin" class="tickets-quota" :class="{ 'tickets-quota-used': isDailyLimitReached }" data-testid="tickets-daily-quota">
        <Icon :name="isDailyLimitReached ? 'clock' : 'infoCircle'" size="sm" />
        <span>{{ t(isDailyLimitReached ? 'tickets.dailyUsed' : 'tickets.dailyLimit') }}</span>
        <time v-if="isDailyLimitReached && stats.next_create_at">{{ t('tickets.nextCreate', { time: quotaTime(stats.next_create_at) }) }}</time>
      </div>

      <nav class="tickets-status-tabs" :aria-label="t('tickets.status')">
        <button
          v-for="status in statusTabs"
          :key="status || 'all'"
          type="button"
          :aria-pressed="filters.status === status"
          :class="{ active: filters.status === status }"
          @click="filters.status = status"
        >
          {{ t(statusTabLabel(status)) }}
          <span :class="{ 'tab-badge-unread': status === 'unread' && stats.unread > 0 }">{{ statusTabCount(status) }}</span>
        </button>
      </nav>

      <div
        class="tickets-workspace"
        :class="{ 'has-context': showContext, 'tickets-context-open': contextOpen }"
      >
        <aside class="tickets-inbox" :aria-label="t(admin ? 'tickets.adminTitle' : 'tickets.title')">
          <div class="tickets-list-tools">
            <label class="tickets-search">
              <Icon name="search" size="sm" />
              <input
                v-model="filters.search"
                type="search"
                maxlength="160"
                :aria-label="t('tickets.search')"
                :placeholder="t(admin ? 'tickets.adminSearch' : 'tickets.search')"
              />
            </label>
            <div class="tickets-list-filters">
              <Select v-model="filters.category" :options="categoryOptions" :aria-label="t('tickets.category')" class="min-w-[8rem] flex-1" />
              <Select v-if="admin" v-model="filters.priority" :options="priorityFilterOptions" :aria-label="t('tickets.priority')" class="min-w-[7rem] flex-1" />
              <Select v-if="admin" v-model="filters.assigned_to" :options="assigneeFilterOptions" :aria-label="t('tickets.assignee')" class="min-w-[7rem] flex-1" />
            </div>
          </div>

          <div class="tickets-list" :aria-busy="loading">
            <div v-if="loading && !items.length" class="tickets-list-skeleton" role="status" :aria-label="t('tickets.loading')">
              <div v-for="i in 4" :key="i"><span></span><span></span><span></span></div>
            </div>
            <div v-else-if="listError" class="tickets-empty" role="alert">
              <Icon name="exclamationCircle" size="lg" />
              <p>{{ listError }}</p>
              <button type="button" class="ticket-text-button" @click="refresh(true)">{{ t('tickets.retry') }}</button>
            </div>
            <div v-else-if="!items.length" class="tickets-empty">
              <Icon name="inbox" size="xl" />
              <p>{{ t(emptyMessageKey) }}</p>
              <button v-if="hasFilters" type="button" class="ticket-text-button" @click="resetFilters">{{ t('tickets.resetFilters') }}</button>
              <button v-else-if="!admin && canCreateTicket" type="button" class="ticket-text-button" @click="openNewTicket">{{ t('tickets.newTicket') }}</button>
              <router-link v-else-if="!admin && isBalanceInsufficient && rechargeRoute" :to="rechargeRoute" class="ticket-text-button">{{ t('tickets.goRecharge') }}</router-link>
            </div>
            <template v-else>
              <TicketListRow
                v-for="item in items"
                :key="item.id"
                :item="item"
                :admin="admin"
                :selected="selectedID === item.id"
                @select="select"
              />
            </template>
          </div>

          <footer class="tickets-pagination">
            <span>{{ t('tickets.page', { page: filters.page, pages }) }}</span>
            <div>
              <button
                type="button"
                class="ticket-icon-button"
                :disabled="filters.page <= 1 || loading"
                :title="t('tickets.previous')"
                :aria-label="t('tickets.previous')"
                @click="changePage(filters.page - 1)"
              >
                <Icon name="chevronLeft" size="sm" />
              </button>
              <button
                type="button"
                class="ticket-icon-button"
                :disabled="filters.page >= pages || loading"
                :title="t('tickets.next')"
                :aria-label="t('tickets.next')"
                @click="changePage(filters.page + 1)"
              >
                <Icon name="chevronRight" size="sm" />
              </button>
            </div>
          </footer>
        </aside>

        <section class="tickets-detail" :aria-label="t('tickets.selectDetail')" :aria-busy="detailLoading">
          <div v-if="!selectedID" class="tickets-welcome">
            <Icon name="chat" size="xl" />
            <h2>{{ t('tickets.selectTicket') }}</h2>
          </div>
          <div v-else-if="detailLoading" class="tickets-empty" role="status">
            <Icon name="refresh" size="lg" class="animate-spin motion-reduce:animate-none" />
            <p>{{ t('tickets.loading') }}</p>
          </div>
          <div v-else-if="!detail" class="tickets-empty" role="alert">
            <Icon name="exclamationCircle" size="lg" />
            <p>{{ detailError || t('tickets.loadFailed') }}</p>
            <button type="button" class="ticket-text-button" @click="refresh(true)">{{ t('tickets.retry') }}</button>
            <button type="button" class="ticket-text-button" @click="back">{{ t('tickets.back') }}</button>
          </div>
          <template v-else>
            <TicketDetailHeader
              :detail="detail"
              :admin="admin"
              :mutating="mutating"
              :is-assigned-to-me="isAssignedToMe"
              :context-open="contextOpen"
              :priority-options="priorityOptions"
              @back="back"
              @resolve="update({ status: 'resolved' })"
              @close="closeDialogOpen = true"
              @claim="update({ assigned_to: 'me' })"
              @release="update({ assigned_to: 'unassigned' })"
              @toggle-context="contextOpen = !contextOpen"
              @priority-change="update({ priority: $event })"
            />

            <div v-if="detailError" class="ticket-inline-error" role="alert">
              {{ detailError }}
              <button type="button" class="ticket-text-button" @click="refresh(true)">{{ t('tickets.retry') }}</button>
            </div>

            <TicketTimeline
              ref="timeline"
              :messages="detail.messages"
              :admin="admin"
              :has-more="detail.has_more"
              :loading-older="loadingOlder"
              @older="loadOlder"
              @bottom="onBottom"
            />

            <div v-if="!atBottom && hasNewMessages" class="ticket-new-message-bar">
              <button type="button" class="btn btn-secondary btn-sm" @click="jumpToLatest">
                <Icon name="arrowDown" size="sm" />{{ t('tickets.newMessages') }}
              </button>
            </div>

            <footer v-if="detail.ticket.status === 'closed'" class="ticket-closed-bar">
              <span><Icon name="lock" size="sm" />{{ t('tickets.closed') }}</span>
              <button type="button" class="btn btn-secondary btn-sm" :disabled="mutating" @click="update({ status: 'open' })">
                <Icon name="refresh" size="sm" />{{ t('tickets.reopen') }}
              </button>
            </footer>
            <TicketComposer
              v-else
              ref="composer"
              v-model="draft"
              :attachments="draftAttachments"
              :can-send="canSend"
              :mutating="mutating"
              :uploading-images="uploadingImages"
              @send="sendReply"
              @add-images="addDraftImages"
              @remove-image="removeDraftImage"
            />
          </template>
        </section>

        <button
          v-if="showContext"
          type="button"
          class="tickets-context-scrim"
          :aria-label="t('tickets.close')"
          tabindex="-1"
          @click="contextOpen = false"
        ></button>
        <TicketContextPanel
          v-if="showContext && detail"
          :detail="detail"
          @close="contextOpen = false"
        />
      </div>
    </section>

    <BaseDialog :show="newTicketOpen" :title="t('tickets.newTicket')" width="normal" :close-on-escape="!mutating" :show-close-button="!mutating" @close="closeNewTicket">
      <form
        id="new-ticket-form"
        class="ticket-create-form"
        :class="{ 'drag-over': newTicketDragging }"
        @submit.prevent="submitTicket"
        @dragenter="onNewTicketDragEnter"
        @dragover="onNewTicketDragOver"
        @dragleave="onNewTicketDragLeave"
        @drop="onNewTicketDrop"
      >
        <div v-if="newTicketDragging" class="ticket-composer-drop-hint">{{ t('tickets.imageDropHint') }}</div>
        <div
          v-if="!admin"
          class="relative flex flex-col gap-2 overflow-hidden rounded-xl border px-3.5 py-2.5 text-xs sm:flex-row sm:items-center sm:justify-between"
          :class="
            vendorActiveIncidents.length > 0
              ? vendorWorstSeverity === 'outage'
                ? 'border-rose-500/30 bg-rose-500/5 text-gray-900 dark:border-rose-400/25 dark:text-gray-100'
                : 'border-amber-500/30 bg-amber-500/5 text-gray-900 dark:border-amber-400/25 dark:text-gray-100'
              : 'border-gray-200 bg-gray-50/70 text-gray-600 dark:border-dark-700 dark:bg-dark-800/60 dark:text-gray-300'
          "
          data-testid="tickets-vendor-status-hint"
          role="status"
        >
          <span
            v-if="vendorActiveIncidents.length > 0"
            class="pointer-events-none absolute inset-y-0 left-0 w-[3px]"
            :class="vendorWorstSeverity === 'outage' ? 'bg-rose-500' : 'bg-amber-500'"
            aria-hidden="true"
          />
          <div class="flex min-w-0 flex-1 items-start gap-2 sm:items-center">
            <span
              v-if="vendorActiveIncidents.length > 0"
              class="relative mt-1 flex h-2 w-2 shrink-0 sm:mt-0"
              aria-hidden="true"
            >
              <span
                class="absolute inline-flex h-full w-full animate-ping rounded-full opacity-60 motion-reduce:animate-none"
                :class="vendorWorstSeverity === 'outage' ? 'bg-rose-500' : 'bg-amber-500'"
              />
              <span
                class="relative inline-flex h-2 w-2 rounded-full"
                :class="vendorWorstSeverity === 'outage' ? 'bg-rose-500' : 'bg-amber-500'"
              />
            </span>
            <Icon v-else name="infoCircle" size="sm" class="mt-0.5 shrink-0 sm:mt-0" />
            <span class="min-w-0 leading-relaxed break-words">
              {{
                vendorActiveIncidents.length > 0
                  ? t('tickets.vendorStatusIncidentHint', { vendors: vendorIncidentNamesText })
                  : t('tickets.vendorStatusHint')
              }}
            </span>
          </div>
          <button
            type="button"
            class="inline-flex min-h-8 w-full shrink-0 items-center justify-center gap-1 rounded-lg border border-gray-200 bg-white px-2.5 py-1 text-xs font-medium text-primary-600 transition-colors hover:border-primary-400 hover:bg-primary-50 dark:border-dark-600 dark:bg-dark-800 dark:text-primary-400 dark:hover:border-primary-500/40 dark:hover:bg-primary-900/20 sm:min-h-7 sm:w-auto"
            data-testid="tickets-open-vendor-status"
            @click="openVendorStatusDrawer"
          >
            <span>{{ t('tickets.vendorStatusAction') }}</span>
            <Icon name="arrowRight" size="xs" />
          </button>
        </div>

        <div v-if="isBalanceInsufficient" class="ticket-create-note ticket-create-note-warning" data-testid="tickets-modal-balance-notice" role="status">
          <div class="tickets-quota-balance-body">
            <Icon name="wallet" size="sm" />
            <span class="tickets-quota-balance-text">
              {{ balanceInsufficientMessage }}
              <span v-if="currentBalanceNotice" class="tickets-quota-balance-meta"> · {{ currentBalanceNotice }}</span>
            </span>
          </div>
          <router-link v-if="rechargeRoute" :to="rechargeRoute" class="ticket-text-button tickets-quota-action" @click="closeNewTicket">
            {{ t('tickets.goRecharge') }}<Icon name="arrowRight" size="xs" />
          </router-link>
        </div>
        <div v-else-if="isDailyLimitReached" class="ticket-create-note tickets-quota-used"><Icon name="clock" size="sm" />{{ t('tickets.dailyUsed') }}</div>
        <div v-else class="ticket-create-note"><Icon name="clock" size="sm" />{{ t('tickets.dailyLimit') }}</div>

        <label for="ticket-subject">
          {{ t('tickets.subject') }}
          <input id="ticket-subject" v-model="newTicket.subject" class="input" maxlength="160" required :placeholder="t('tickets.subjectPlaceholder')" :disabled="mutating" />
        </label>
        <label for="ticket-category">
          {{ t('tickets.category') }}
          <Select id="ticket-category" v-model="newTicket.category" :options="newTicketCategoryOptions" :disabled="mutating" />
        </label>
        <label for="ticket-contact">
          {{ t('tickets.contact') }}
          <input id="ticket-contact" v-model="newTicket.contact" class="input" maxlength="200" :placeholder="t('tickets.contactPlaceholder')" :disabled="mutating" autocomplete="off" />
        </label>
        <label for="ticket-content">
          {{ t('tickets.content') }}
          <textarea
            id="ticket-content"
            v-model="newTicket.content"
            class="input"
            rows="6"
            maxlength="10000"
            :required="newTicketImages.length === 0"
            :placeholder="t('tickets.contentPlaceholder')"
            :disabled="mutating"
            @paste="onNewTicketPaste"
          ></textarea>
        </label>
        <div class="ticket-modal-attachments">
          <span class="ticket-modal-attachments-label">{{ t('tickets.imagesLabel', { max: TICKET_IMAGE_MAX_COUNT }) }}</span>
          <TicketImagePicker :items="newTicketImages" :disabled="mutating" :upload-disabled="!canCreateTicket" @select="files => uploadModalImages(newTicketImages, files)" @remove="id => removeModalImage(newTicketImages, id)" />
        </div>
        <span class="ticket-character-count">{{ newTicket.content.length }} / 10000</span>
      </form>
      <template #footer>
        <button class="btn btn-secondary ticket-dialog-btn" type="button" :disabled="mutating" @click="closeNewTicket">{{ t('tickets.cancel') }}</button>
        <button class="btn btn-primary ticket-dialog-btn" type="submit" form="new-ticket-form" :disabled="mutating || !canSubmitNewTicket || !canCreateTicket">
          <Icon :name="mutating ? 'refresh' : 'plus'" size="sm" :class="{ 'animate-spin motion-reduce:animate-none': mutating }" />
          {{ t('tickets.create') }}
        </button>
      </template>
    </BaseDialog>

    <BaseDialog :show="proactiveOpen" :title="t('tickets.proactiveTitle')" width="normal" :close-on-escape="!proactiveSending" :show-close-button="!proactiveSending" @close="closeProactive">
      <form
        id="proactive-ticket-form"
        class="ticket-create-form"
        :class="{ 'drag-over': proactiveDragging }"
        @submit.prevent="submitProactiveTicket"
        @dragenter="onProactiveDragEnter"
        @dragover="onProactiveDragOver"
        @dragleave="onProactiveDragLeave"
        @drop="onProactiveDrop"
      >
        <div v-if="proactiveDragging" class="ticket-composer-drop-hint">{{ t('tickets.imageDropHint') }}</div>
        <div class="ticket-create-note"><Icon name="infoCircle" size="sm" />{{ t('tickets.proactiveHint') }}</div>
        <label for="proactive-user">
          {{ t('tickets.proactiveUser') }}
          <input id="proactive-user" v-model="proactiveUserSearch" class="input" maxlength="120" :placeholder="t('tickets.proactiveUserPlaceholder')" :disabled="proactiveSending" autocomplete="off" @input="onProactiveSearchInput" />
        </label>
        <div v-if="proactiveSearching" class="px-3 py-2 text-sm text-gray-500 dark:text-dark-400">{{ t('tickets.proactiveSearching') }}</div>
        <div v-else-if="proactiveUsers.length" class="max-h-56 overflow-y-auto overscroll-contain rounded-xl border border-gray-200 bg-white divide-y divide-gray-100 shadow-lg dark:border-dark-700 dark:bg-dark-800 dark:divide-dark-700">
          <button
            v-for="candidate in proactiveUsers"
            :key="candidate.id"
            type="button"
            class="flex min-h-11 w-full items-center justify-between gap-3 px-3 py-2 text-left text-sm transition-colors hover:bg-gray-50 dark:hover:bg-dark-700"
            @click="pickProactiveUser(candidate)"
          >
            <span class="min-w-0 flex-1">
              <strong class="block truncate text-gray-900 dark:text-white">{{ candidate.username || '#' + candidate.id }}</strong>
              <span class="block truncate text-xs text-gray-500 dark:text-dark-400">{{ candidate.email }}</span>
            </span>
            <span class="shrink-0 text-xs tabular-nums text-gray-400">#{{ candidate.id }}</span>
          </button>
        </div>
        <p v-else-if="proactiveSearched && proactiveUserSearch.trim()" class="px-3 text-sm text-gray-500 dark:text-dark-400">{{ t('tickets.proactiveNoUsers') }}</p>
        <p v-if="proactiveUser" class="text-sm text-emerald-600 dark:text-emerald-400">{{ t('tickets.proactiveSelected', { user: proactiveUser.username || '#' + proactiveUser.id, email: proactiveUser.email }) }}</p>
        <label for="proactive-subject">
          {{ t('tickets.proactiveSubject') }}
          <input id="proactive-subject" v-model="proactiveSubject" class="input" maxlength="160" :placeholder="t('tickets.proactiveSubjectPlaceholder')" :disabled="proactiveSending" />
        </label>
        <label for="proactive-content">
          {{ t('tickets.proactiveContent') }}
          <textarea id="proactive-content" v-model="proactiveContent" class="input" rows="6" maxlength="10000" :required="proactiveImages.length === 0" :placeholder="t('tickets.proactiveContentPlaceholder')" :disabled="proactiveSending" @paste="onProactivePaste"></textarea>
        </label>
        <div class="ticket-modal-attachments">
          <span class="ticket-modal-attachments-label">{{ t('tickets.imagesLabel', { max: TICKET_IMAGE_MAX_COUNT }) }}</span>
          <TicketImagePicker :items="proactiveImages" :disabled="proactiveSending" @select="files => uploadModalImages(proactiveImages, files)" @remove="id => removeModalImage(proactiveImages, id)" />
        </div>
        <span class="ticket-character-count">{{ proactiveContent.length }} / 10000</span>
      </form>
      <template #footer>
        <button class="btn btn-secondary ticket-dialog-btn" type="button" :disabled="proactiveSending" @click="closeProactive">{{ t('tickets.cancel') }}</button>
        <button class="btn btn-primary ticket-dialog-btn" type="submit" form="proactive-ticket-form" :disabled="proactiveSending || !canSubmitProactive">
          <Icon :name="proactiveSending ? 'refresh' : 'arrowUp'" size="sm" :class="{ 'animate-spin motion-reduce:animate-none': proactiveSending }" />
          {{ t('tickets.proactiveSend') }}
        </button>
      </template>
    </BaseDialog>

    <ConfirmDialog :show="closeDialogOpen" :title="t('tickets.closeTitle')" :message="t('tickets.closeMessage')" :confirm-text="t('tickets.close')" @cancel="closeDialogOpen = false" @confirm="closeTicket" />
    <VendorStatusDrawer v-if="!admin && vendorStatusDrawerMounted" :open="vendorStatusDrawerOpen" @close="vendorStatusDrawerOpen = false" />
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, reactive, ref, toRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import Select from '@/components/common/Select.vue'
import TicketImagePicker from '@/components/tickets/TicketImagePicker.vue'
import TicketComposer from '@/components/tickets/TicketComposer.vue'
import TicketContextPanel from '@/components/tickets/TicketContextPanel.vue'
import TicketDetailHeader from '@/components/tickets/TicketDetailHeader.vue'
import TicketListRow from '@/components/tickets/TicketListRow.vue'
import TicketTimeline from '@/components/tickets/TicketTimeline.vue'
import VendorStatusDrawer from '@/components/user/monitor/VendorStatusDrawer.vue'
import { useVendorStatus } from '@/composables/useVendorStatus'
import {
  TICKET_IMAGE_MAX_COUNT,
  clearPendingImages,
  createObjectURLSafe,
  extractClipboardImages,
  hasDraggedFiles,
  hasErroredImages,
  hasUploadingImages,
  isTicketAbortError,
  readyAttachmentIDs,
  revokeObjectURLSafe,
  validateTicketImageFile,
  type PendingTicketImage
} from '@/components/tickets/ticketImages'
import { useTicketWorkspace } from '@/composables/useTicketWorkspace'
import { newClientID, ticketsAPI, ticketCategories, ticketPriorities, type CreateTicket } from '@/api/tickets'
import { usersAPI } from '@/api/admin/users'
import type { AdminUser } from '@/types'
import {
  TICKET_MIN_BALANCE_REQUIRED,
  extractApiErrorCode,
  extractI18nErrorMessage,
  formatTicketBalanceAmount
} from '@/utils/apiError'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'
import '@/styles/tickets.css'

const props = defineProps<{ admin: boolean }>()
const { t, locale } = useI18n()
const app = useAppStore()
function tryUseAuthStore() {
  try {
    return useAuthStore()
  } catch {
    return null
  }
}
const auth = tryUseAuthStore()
const {
  filters, items, pages, stats, detail, selectedID, loading, detailLoading, loadingOlder, refreshing, mutating,
  listError, detailError, syncFailed, revision, draft, draftAttachments, uploadingImages, canSend,
  refresh, older, markRead, addDraftImages, removeDraftImage, send, update, create, resetFilters, select, back, changePage,
  syncBalanceGateFromError
} = useTicketWorkspace(toRef(props, 'admin'))

// 提问人信息在宽屏是第三栏，窄屏是覆盖式抽屉。
const contextOpen = ref(false)
const showContext = computed(() => props.admin && Boolean(detail.value?.requester))

const minCreateBalance = computed(() => {
  const raw = stats.value.min_create_balance
  return typeof raw === 'number' && Number.isFinite(raw) && raw > 0 ? raw : 0
})
const effectiveUserBalance = computed<number | null>(() => {
  if (typeof stats.value.current_balance === 'number' && Number.isFinite(stats.value.current_balance)) {
    return stats.value.current_balance
  }
  const storeBalance = auth?.user?.balance
  return typeof storeBalance === 'number' && Number.isFinite(storeBalance) ? storeBalance : null
})
const isBalanceInsufficient = computed(() => {
  if (props.admin) return false
  if (typeof stats.value.balance_insufficient === 'boolean') {
    return stats.value.balance_insufficient
  }
  if (auth?.isAdmin) return false
  if (minCreateBalance.value > 0 && effectiveUserBalance.value !== null) {
    return effectiveUserBalance.value < minCreateBalance.value
  }
  return false
})
const isDailyLimitReached = computed(() => {
  if (props.admin) return false
  if (stats.value.next_create_at) return true
  return stats.value.can_create === false && !isBalanceInsufficient.value
})
const canCreateTicket = computed(() => {
  if (props.admin) return true
  return stats.value.can_create !== false && !isBalanceInsufficient.value
})
const minCreateBalanceDisplay = computed(() =>
  minCreateBalance.value > 0 ? formatTicketBalanceAmount(minCreateBalance.value) : ''
)
const currentBalanceNotice = computed(() => {
  if (effectiveUserBalance.value === null) return ''
  const formatted = formatTicketBalanceAmount(effectiveUserBalance.value)
  if (!formatted) return ''
  if (formatted.startsWith('-')) {
    return t('tickets.balanceInsufficientCurrentNegative', { current: formatted.slice(1) })
  }
  return t('tickets.balanceInsufficientCurrent', { current: formatted })
})
const balanceInsufficientMessage = computed(() =>
  minCreateBalanceDisplay.value
    ? t('tickets.balanceInsufficient', { amount: minCreateBalanceDisplay.value })
    : t('tickets.errors.TICKET_MIN_BALANCE_REQUIRED_FALLBACK')
)
const rechargeRoute = computed(() => {
  if (props.admin) return ''
  if (!auth?.isSimpleMode && isFeatureFlagEnabled(FeatureFlags.payment)) return '/purchase'
  return ''
})
const statusTabs = ['', 'unread', 'active', 'closed'] as const
const hasFilters = computed(() => !!(filters.search || filters.status || filters.category || (props.admin && (filters.priority || (filters.assigned_to && filters.assigned_to !== 'all')))))
const emptyMessageKey = computed(() => {
  if (filters.status === 'unread' && !filters.search && !filters.category) return 'tickets.emptyUnread'
  return hasFilters.value ? 'tickets.emptyFiltered' : 'tickets.empty'
})
function statusTabLabel(status: typeof statusTabs[number]) {
  if (status === 'unread') return 'tickets.unreadTab'
  if (status === 'active') return 'tickets.notClosed'
  return status ? `tickets.statuses.${status}` : 'tickets.all'
}
function statusTabCount(status: typeof statusTabs[number]) {
  if (status === 'active') return Math.max(0, stats.value.total - stats.value.closed)
  if (status === 'unread') return stats.value.unread
  return status ? stats.value[status] : stats.value.total
}
const categoryOptions = computed(() => [
  { value: '', label: t('tickets.allCategories') },
  ...ticketCategories.map((category) => ({ value: category, label: t(`tickets.categories.${category}`) }))
])
const priorityFilterOptions = computed(() => [
  { value: '', label: t('tickets.allPriorities') },
  ...ticketPriorities.map((priority) => ({ value: priority, label: t(`tickets.priorities.${priority}`) }))
])
const assigneeFilterOptions = computed(() => [
  { value: 'all', label: t('tickets.allAssignees') },
  { value: 'me', label: t('tickets.mine') },
  { value: 'unassigned', label: t('tickets.unassigned') }
])
const priorityOptions = computed(() =>
  ticketPriorities.map((priority) => ({ value: priority, label: t(`tickets.priorities.${priority}`) }))
)
const newTicketCategoryOptions = computed(() =>
  ticketCategories.map((category) => ({ value: category, label: t(`tickets.categories.${category}`) }))
)

const isAssignedToMe = computed(() => {
  const assignedTo = detail.value?.ticket.assignee_id
  const currentUserID = auth?.user?.id
  return Boolean(assignedTo && currentUserID && assignedTo === currentUserID)
})

const newTicketOpen = ref(false)
const vendorStatusDrawerMounted = ref(false)
const vendorStatusDrawerOpen = ref(false)
function openVendorStatusDrawer() {
  vendorStatusDrawerMounted.value = true
  vendorStatusDrawerOpen.value = true
}
const {
  activeIncidents: vendorActiveIncidents,
  worstIncidentSeverity: vendorWorstSeverity,
  load: loadVendorStatus,
} = useVendorStatus()
const vendorIncidentNamesText = computed(() => {
  const isZh = (locale.value || 'zh').toLowerCase().startsWith('zh')
  return vendorActiveIncidents.value
    .map((item) => (isZh ? item.name_zh : item.name_en))
    .join(isZh ? '、' : ', ')
})
const ticketAPI = computed(() => ticketsAPI(props.admin))
const proactiveOpen = ref(false)
const proactiveUserSearch = ref('')
const proactiveUsers = ref<AdminUser[]>([])
const proactiveSearched = ref(false)
const proactiveSearching = ref(false)
const proactiveUser = ref<AdminUser | null>(null)
const proactiveSubject = ref('')
const proactiveContent = ref('')
const proactiveSending = ref(false)
const proactiveImages = reactive<PendingTicketImage[]>([])
let proactiveSearchTimer: number | undefined
const closeDialogOpen = ref(false)
const composer = ref<InstanceType<typeof TicketComposer> | null>(null)
const newTicketDragging = ref(false)
let newTicketDragDepth = 0
const proactiveDragging = ref(false)
let proactiveDragDepth = 0
const modalUploadControllers = new Map<string, AbortController>()
let mounted = true
const timeline = ref<InstanceType<typeof TicketTimeline> | null>(null)
const atBottom = ref(true)
const hasNewMessages = ref(false)
const newTicket = reactive<CreateTicket>({ subject: '', content: '', contact: '', category: 'api', priority: 'normal', client_id: newClientID() })
const newTicketImages = reactive<PendingTicketImage[]>([])
let lastTicketID = 0
let lastMessageID = 0
let createFingerprint = ''

const canSubmitNewTicket = computed(() =>
  !hasUploadingImages(newTicketImages) &&
  !hasErroredImages(newTicketImages) &&
  Boolean(newTicket.subject.trim()) &&
  (Boolean(newTicket.content.trim()) || readyAttachmentIDs(newTicketImages).length > 0)
)
const canSubmitProactive = computed(() =>
  !hasUploadingImages(proactiveImages) &&
  !hasErroredImages(proactiveImages) &&
  Boolean(proactiveUser.value) &&
  (Boolean(proactiveContent.value.trim()) || readyAttachmentIDs(proactiveImages).length > 0)
)

const dateLocale = computed(() => locale.value === 'zh' ? 'zh-CN' : 'en-GB')
const quotaTime = (value: string) => new Intl.DateTimeFormat(dateLocale.value, { timeZone: 'Asia/Shanghai', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false }).format(new Date(value))

watch(revision, async () => {
  if (!detail.value) return
  const id = detail.value.ticket.id
  const messageID = detail.value.messages.at(-1)?.id || 0
  const initial = lastTicketID !== id
  const shouldScroll = initial || atBottom.value
  if (!initial && messageID > lastMessageID && !atBottom.value) hasNewMessages.value = true
  lastTicketID = id
  lastMessageID = messageID
  await nextTick()
  if (shouldScroll) { await timeline.value?.scrollToBottom(); void markRead() }
})
watch(selectedID, () => { closeDialogOpen.value = false; atBottom.value = true; hasNewMessages.value = false; contextOpen.value = false; composer.value?.resetDrag() })

function onBottom(bottom: boolean) {
  atBottom.value = bottom
  if (bottom) { hasNewMessages.value = false; void markRead() }
}
async function jumpToLatest() { await timeline.value?.scrollToBottom(true); void markRead() }
async function loadOlder() {
  const id = selectedID.value
  const position = timeline.value?.capturePosition()
  await older()
  if (id === selectedID.value && position) await timeline.value?.restorePosition(position)
}
async function sendReply() {
  const id = selectedID.value
  if (await send()) {
    if (id === selectedID.value) { await timeline.value?.scrollToBottom(true); composer.value?.focus() }
  }
}
function openNewTicket() {
  if (!canCreateTicket.value || loading.value) return
  newTicketOpen.value = true
  void loadVendorStatus()
}
function closeNewTicket() {
  if (mutating.value) return
  newTicketOpen.value = false
  newTicketDragging.value = false
  newTicketDragDepth = 0
}
function onNewTicketDragEnter(event: DragEvent) {
  if (mutating.value || !canCreateTicket.value || !hasDraggedFiles(event)) return
  event.preventDefault()
  newTicketDragDepth += 1
  newTicketDragging.value = true
}
function onNewTicketDragOver(event: DragEvent) {
  if (mutating.value || !canCreateTicket.value || !hasDraggedFiles(event)) return
  event.preventDefault()
}
function onNewTicketDragLeave(event: DragEvent) {
  if (!hasDraggedFiles(event)) return
  newTicketDragDepth = Math.max(0, newTicketDragDepth - 1)
  if (newTicketDragDepth === 0) newTicketDragging.value = false
}
function onNewTicketDrop(event: DragEvent) {
  if (!hasDraggedFiles(event)) return
  event.preventDefault()
  newTicketDragDepth = 0
  newTicketDragging.value = false
  if (mutating.value || !canCreateTicket.value) return
  const files = event.dataTransfer?.files ? Array.from(event.dataTransfer.files) : []
  if (files.length) void uploadModalImages(newTicketImages, files)
}
function onProactiveDragEnter(event: DragEvent) {
  if (proactiveSending.value || !hasDraggedFiles(event)) return
  event.preventDefault()
  proactiveDragDepth += 1
  proactiveDragging.value = true
}
function onProactiveDragOver(event: DragEvent) {
  if (proactiveSending.value || !hasDraggedFiles(event)) return
  event.preventDefault()
}
function onProactiveDragLeave(event: DragEvent) {
  if (!hasDraggedFiles(event)) return
  proactiveDragDepth = Math.max(0, proactiveDragDepth - 1)
  if (proactiveDragDepth === 0) proactiveDragging.value = false
}
function onProactiveDrop(event: DragEvent) {
  if (!hasDraggedFiles(event)) return
  event.preventDefault()
  proactiveDragDepth = 0
  proactiveDragging.value = false
  if (proactiveSending.value) return
  const files = event.dataTransfer?.files ? Array.from(event.dataTransfer.files) : []
  if (files.length) void uploadModalImages(proactiveImages, files)
}
async function uploadModalImages(target: PendingTicketImage[], files: File[]) {
  if (target === newTicketImages && !canCreateTicket.value) {
    if (isBalanceInsufficient.value) {
      app.showError(balanceInsufficientMessage.value)
    }
    return
  }
  const currentAPI = ticketAPI.value
  const remaining = TICKET_IMAGE_MAX_COUNT - target.length
  if (remaining <= 0) {
    app.showError(t('tickets.imageMaxCount', { max: TICKET_IMAGE_MAX_COUNT }))
    return
  }
  const validFiles: File[] = []
  for (const file of files) {
    const invalid = validateTicketImageFile(file)
    if (invalid === 'type') {
      app.showError(t('tickets.imageUnsupportedType'))
      continue
    }
    if (invalid === 'size') {
      app.showError(t('tickets.imageTooLarge'))
      continue
    }
    validFiles.push(file)
  }
  if (validFiles.length === 0) return
  if (validFiles.length > remaining) {
    app.showError(t('tickets.imageMaxCount', { max: TICKET_IMAGE_MAX_COUNT }))
  }
  const candidates = validFiles.slice(0, remaining)
  let balanceGateNotified = false
  await Promise.all(candidates.map(async (file) => {
    const localID = newClientID()
    const controller = new AbortController()
    modalUploadControllers.set(localID, controller)
    const pending: PendingTicketImage = reactive({
      localID,
      fileName: file.name || 'image.png',
      previewURL: createObjectURLSafe(file),
      status: 'uploading'
    })
    target.push(pending)
    try {
      const uploaded = await currentAPI.uploadAttachment(file, controller.signal)
      if (!mounted || controller.signal.aborted || !target.includes(pending)) {
        if (uploaded?.id) void currentAPI.deletePendingAttachment?.(uploaded.id)?.catch(() => {})
        return
      }
      pending.attachment = uploaded
      pending.status = 'ready'
    } catch (error) {
      if (!mounted || controller.signal.aborted || !target.includes(pending) || isTicketAbortError(error)) return
      const isMinBalanceErr = !props.admin && extractApiErrorCode(error) === TICKET_MIN_BALANCE_REQUIRED
      pending.status = 'error'
      pending.error = extractI18nErrorMessage(error, t, 'tickets.errors', t('tickets.imageUploadFailed'))
      if (isMinBalanceErr) {
        if (!balanceGateNotified) {
          balanceGateNotified = true
          syncBalanceGateFromError(error)
          app.showError(pending.error)
        }
      } else {
        app.showError(pending.error)
      }
    } finally {
      if (modalUploadControllers.get(localID) === controller) modalUploadControllers.delete(localID)
    }
  }))
}
function removeModalImage(target: PendingTicketImage[], localID: string) {
  modalUploadControllers.get(localID)?.abort()
  modalUploadControllers.delete(localID)
  const index = target.findIndex((item) => item.localID === localID)
  if (index === -1) return
  const [removed] = target.splice(index, 1)
  revokeObjectURLSafe(removed.previewURL)
  if (removed.status === 'ready' && removed.attachment?.id) {
    void ticketAPI.value.deletePendingAttachment?.(removed.attachment.id)?.catch(() => {})
  }
}
function onNewTicketPaste(event: ClipboardEvent) {
  if (mutating.value || !canCreateTicket.value) return
  const images = extractClipboardImages(event)
  if (!images.length) return
  event.preventDefault()
  void uploadModalImages(newTicketImages, images)
}
function onProactivePaste(event: ClipboardEvent) {
  if (proactiveSending.value) return
  const images = extractClipboardImages(event)
  if (!images.length) return
  event.preventDefault()
  void uploadModalImages(proactiveImages, images)
}
function openProactive() {
  proactiveOpen.value = true
  proactiveUsers.value = []
  proactiveSearched.value = false
}
function closeProactive() {
  if (!proactiveSending.value) {
    proactiveOpen.value = false
    proactiveDragging.value = false
    proactiveDragDepth = 0
  }
}
function onProactiveSearchInput() {
  proactiveUser.value = null
  window.clearTimeout(proactiveSearchTimer)
  proactiveSearchTimer = window.setTimeout(() => void searchProactiveUsers(), 300)
}
async function searchProactiveUsers() {
  const query = proactiveUserSearch.value.trim()
  proactiveSearched.value = false
  if (!query) {
    proactiveUsers.value = []
    return
  }
  proactiveSearching.value = true
  try {
    const result = await usersAPI.list(1, 10, { search: query })
    proactiveUsers.value = result.items || []
    proactiveSearched.value = true
  } catch {
    proactiveUsers.value = []
  } finally {
    proactiveSearching.value = false
  }
}
function pickProactiveUser(user: AdminUser) {
  proactiveUser.value = user
  proactiveUserSearch.value = `${user.username || '#' + user.id}${user.email ? ' · ' + user.email : ''}`
  proactiveUsers.value = []
  proactiveSearched.value = false
}
async function submitProactiveTicket() {
  if (!proactiveUser.value) {
    app.showError(t('tickets.proactiveSelectUser'))
    return
  }
  if (hasUploadingImages(proactiveImages)) {
    app.showError(t('tickets.imageUploadingWait'))
    return
  }
  if (hasErroredImages(proactiveImages)) {
    app.showError(t('tickets.imageRemoveFailedFirst'))
    return
  }
  const attachmentIDs = readyAttachmentIDs(proactiveImages)
  if (!proactiveContent.value.trim() && attachmentIDs.length === 0) {
    app.showError(t('tickets.proactiveContentRequired'))
    return
  }
  proactiveSending.value = true
  try {
    const created = await ticketAPI.value.proactiveCreate({
      user_id: proactiveUser.value.id,
      subject: proactiveSubject.value.trim(),
      content: proactiveContent.value.trim(),
      ...(attachmentIDs.length ? { attachment_ids: attachmentIDs } : {})
    })
    proactiveOpen.value = false
    proactiveUser.value = null
    proactiveUserSearch.value = ''
    proactiveUsers.value = []
    proactiveSubject.value = ''
    proactiveContent.value = ''
    clearPendingImages(proactiveImages)
    await refresh(true)
    if (created?.ticket?.id) select(created.ticket.id)
    app.showSuccess(t('tickets.proactiveCreated'))
  } catch (error) {
    app.showError(extractI18nErrorMessage(error, t, 'tickets.errors', t('tickets.failed')))
  } finally {
    proactiveSending.value = false
  }
}
async function closeTicket() {
  closeDialogOpen.value = false
  await update({ status: 'closed' })
}
async function submitTicket() {
  if (!canCreateTicket.value) {
    if (isBalanceInsufficient.value) {
      app.showError(balanceInsufficientMessage.value)
    }
    return
  }
  if (hasUploadingImages(newTicketImages)) {
    app.showError(t('tickets.imageUploadingWait'))
    return
  }
  if (hasErroredImages(newTicketImages)) {
    app.showError(t('tickets.imageRemoveFailedFirst'))
    return
  }
  const attachmentIDs = readyAttachmentIDs(newTicketImages)
  if (!newTicket.subject.trim() || (!newTicket.content.trim() && attachmentIDs.length === 0)) {
    app.showError(t('tickets.required'))
    return
  }
  const fingerprint = JSON.stringify([newTicket.subject, newTicket.content, newTicket.contact, newTicket.category, newTicket.priority, attachmentIDs])
  if (fingerprint !== createFingerprint) { newTicket.client_id = newClientID(); createFingerprint = fingerprint }
  const payload: CreateTicket = {
    ...newTicket,
    subject: newTicket.subject.trim(),
    content: newTicket.content.trim(),
    contact: newTicket.contact.trim(),
    ...(attachmentIDs.length ? { attachment_ids: attachmentIDs } : {})
  }
  if (await create(payload)) {
    newTicketOpen.value = false
    Object.assign(newTicket, { subject: '', content: '', contact: '', category: 'api', priority: 'normal', client_id: newClientID() })
    clearPendingImages(newTicketImages)
    createFingerprint = ''
  }
}
onBeforeUnmount(() => {
  mounted = false
  window.clearTimeout(proactiveSearchTimer)
  modalUploadControllers.forEach((controller) => controller.abort())
  modalUploadControllers.clear()
  clearPendingImages(newTicketImages)
  clearPendingImages(proactiveImages)
})
</script>
