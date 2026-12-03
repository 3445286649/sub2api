<template>
  <BaseDialog
    :show="open"
    :title="t('vendorStatus.drawerTitle')"
    width="wide"
    :close-on-click-outside="true"
    @close="emit('close')"
  >
    <div class="space-y-4" data-testid="vendor-status-drawer">
      <p class="text-xs leading-relaxed text-gray-500 dark:text-gray-400">
        {{ t('vendorStatus.drawerDescription') }}
      </p>

      <!-- Health summary + filter & refresh bar -->
      <div class="space-y-2.5 rounded-xl border border-gray-200 bg-gray-50/70 p-3 dark:border-dark-700 dark:bg-dark-800/60">
        <!-- Compact status overview -->
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="flex flex-wrap items-center gap-1.5 text-xs">
            <span
              v-if="summaryCounts.incidents > 0"
              class="inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-[11px] font-semibold tabular-nums"
              :class="
                summaryCounts.outages > 0
                  ? 'border-rose-500/30 bg-rose-500/10 text-rose-700 dark:border-rose-400/25 dark:bg-rose-500/15 dark:text-rose-200'
                  : 'border-amber-500/30 bg-amber-500/10 text-amber-800 dark:border-amber-400/25 dark:bg-amber-400/10 dark:text-amber-200'
              "
            >
              <span
                class="w-1.5 h-1.5 shrink-0 rounded-full"
                :class="summaryCounts.outages > 0 ? 'bg-rose-500' : 'bg-amber-500'"
                aria-hidden="true"
              />
              <span>{{ t('vendorStatus.summary.activeIncidents', { count: summaryCounts.incidents }) }}</span>
            </span>
            <span
              v-else-if="summaryCounts.operational > 0 && summaryCounts.maintenance === 0"
              class="inline-flex items-center gap-1.5 rounded-full border border-emerald-500/25 bg-emerald-500/10 px-2.5 py-0.5 text-[11px] font-medium text-emerald-700 dark:border-emerald-400/25 dark:bg-emerald-500/10 dark:text-emerald-300"
            >
              <span class="w-1.5 h-1.5 shrink-0 rounded-full bg-emerald-500" aria-hidden="true" />
              <span>{{ t('vendorStatus.summary.allOperational') }}</span>
            </span>

            <span
              v-if="summaryCounts.operational > 0"
              class="inline-flex items-center gap-1 rounded-full border border-gray-200 bg-white px-2 py-0.5 text-[11px] font-medium tabular-nums text-gray-500 dark:border-dark-700 dark:bg-dark-800 dark:text-gray-400"
            >
              <span class="w-1.5 h-1.5 shrink-0 rounded-full bg-emerald-500" aria-hidden="true" />
              <span>{{ t('vendorStatus.summary.operationalCount', { count: summaryCounts.operational }) }}</span>
            </span>

            <span
              v-if="summaryCounts.directory > 0"
              class="inline-flex items-center gap-1 rounded-full border border-gray-200 bg-white px-2 py-0.5 text-[11px] font-medium tabular-nums text-gray-400 dark:border-dark-700 dark:bg-dark-800 dark:text-gray-500"
            >
              <span>{{ t('vendorStatus.summary.directoryOnlyCount', { count: summaryCounts.directory }) }}</span>
            </span>
          </div>

          <div class="flex flex-wrap items-center gap-2 text-xs text-gray-500 dark:text-gray-400">
            <span class="tabular-nums">{{ updatedLabel }}</span>
            <button
              type="button"
              data-testid="vendor-status-refresh-btn"
              :disabled="refreshing"
              class="inline-flex items-center gap-1.5 rounded-lg border border-gray-200 bg-white px-2.5 py-1 text-xs font-medium text-gray-700 transition-colors hover:border-primary-400/60 hover:text-primary-600 disabled:opacity-50 dark:border-dark-700 dark:bg-dark-800 dark:text-gray-300 dark:hover:border-primary-400/50 dark:hover:text-primary-400"
              @click="refresh()"
            >
              <Icon name="refresh" size="sm" :class="refreshing ? 'animate-spin motion-reduce:animate-none' : ''" />
              <span>{{ refreshing ? t('vendorStatus.refreshing') : t('vendorStatus.refresh') }}</span>
            </button>
          </div>
        </div>

        <!-- Category segmented tabs -->
        <div
          class="flex flex-wrap items-center gap-1.5 border-t border-gray-200/70 pt-2.5 dark:border-dark-700/70"
          role="group"
          :aria-label="t('vendorStatus.categories.all')"
        >
          <button
            v-for="tab in categoryTabs"
            :key="tab.value"
            type="button"
            :data-testid="`vendor-category-tab-${tab.value}`"
            :aria-pressed="activeCategory === tab.value"
            class="inline-flex min-h-8 items-center gap-1.5 rounded-lg px-2.5 py-1 text-xs font-medium transition-colors"
            :class="
              activeCategory === tab.value
                ? 'bg-white text-gray-900 shadow-sm ring-1 ring-gray-200 dark:bg-dark-700 dark:text-white dark:ring-dark-600'
                : 'text-gray-500 hover:bg-white/70 hover:text-gray-700 dark:text-gray-400 dark:hover:bg-dark-700/60 dark:hover:text-gray-200'
            "
            @click="activeCategory = tab.value"
          >
            <span>{{ tab.label }}</span>
            <span
              class="rounded-md px-1.5 py-0.5 text-[10px] font-semibold tabular-nums"
              :class="
                activeCategory === tab.value
                  ? 'bg-primary-500/10 text-primary-600 dark:text-primary-400'
                  : 'bg-gray-100 text-gray-400 dark:bg-dark-700 dark:text-gray-500'
              "
            >
              {{ tab.count }}
            </span>
          </button>
        </div>
      </div>

      <!-- Quiet offline / fallback note -->
      <div
        v-if="loadFailed"
        class="flex items-center gap-2 rounded-xl border border-gray-200 bg-gray-100/70 px-3 py-2 text-xs text-gray-500 dark:border-dark-700 dark:bg-dark-800 dark:text-gray-400"
        role="status"
        data-testid="vendor-status-fallback-hint"
      >
        <Icon name="infoCircle" size="sm" class="shrink-0 text-gray-400 dark:text-gray-500" />
        <span>{{ t('vendorStatus.liveUnavailableHint') }}</span>
      </div>

      <!-- Grouped vendor cards -->
      <div class="space-y-5">
        <section
          v-for="group in visibleGroups"
          :key="group.category"
          class="space-y-2.5"
          :data-testid="`vendor-status-group-${group.category}`"
        >
          <header class="flex items-center gap-2 px-0.5">
            <h3 class="text-xs font-semibold uppercase tracking-wide text-gray-500 dark:text-gray-400">
              {{ group.label }}
            </h3>
            <span class="rounded-md bg-gray-100 px-1.5 py-0.5 text-[10px] font-semibold tabular-nums text-gray-400 dark:bg-dark-700 dark:text-gray-500">
              {{ group.items.length }}
            </span>
          </header>

          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <article
              v-for="item in group.items"
              :key="item.id"
              :data-testid="`vendor-card-${item.id}`"
              class="relative flex min-w-0 flex-col justify-between gap-3 overflow-hidden rounded-xl border bg-white p-3.5 shadow-sm transition-colors hover:border-gray-300 dark:bg-dark-800 dark:hover:border-dark-600"
              :class="cardSurfaceClass(item.status)"
            >
              <!-- Crisp 3px accent strip on active incident cards -->
              <span
                v-if="item.status === 'outage' || item.status === 'degraded'"
                class="pointer-events-none absolute inset-y-0 left-0 w-[3px]"
                :class="item.status === 'outage' ? 'bg-rose-500' : 'bg-amber-500'"
                aria-hidden="true"
              />

              <div class="space-y-2.5">
                <div class="flex items-start justify-between gap-2.5">
                  <div class="flex min-w-0 items-center gap-2.5">
                    <span
                      class="flex w-8 h-8 shrink-0 items-center justify-center rounded-lg border border-gray-200 bg-gray-50 dark:border-dark-700 dark:bg-dark-700/60"
                      aria-hidden="true"
                    >
                      <PlatformIcon
                        v-if="brandVisual(item.id).platform"
                        :platform="brandVisual(item.id).platform"
                        size="sm"
                      />
                      <Icon
                        v-else
                        :name="brandVisual(item.id).icon || 'globe'"
                        size="sm"
                        class="shrink-0"
                        :class="brandVisual(item.id).accentClass"
                      />
                    </span>

                    <div class="min-w-0">
                      <span class="block truncate text-sm font-semibold text-gray-900 dark:text-white">
                        {{ localizedName(item) }}
                      </span>
                      <span class="block truncate font-mono text-[11px] text-gray-400 dark:text-gray-500">
                        {{ displayHost(item.url) }}
                      </span>
                    </div>
                  </div>

                  <span
                    class="inline-flex shrink-0 items-center gap-1.5 rounded-full border px-2 py-0.5 text-[11px] font-medium leading-4"
                    :class="statusPillClass(item.status)"
                  >
                    <span
                      v-if="item.status === 'outage' || item.status === 'degraded'"
                      class="relative flex w-1.5 h-1.5 shrink-0"
                      aria-hidden="true"
                    >
                      <span
                        class="absolute inline-flex w-full h-full animate-ping rounded-full opacity-60 motion-reduce:animate-none"
                        :class="statusDotClass(item.status)"
                      />
                      <span
                        class="relative inline-flex w-1.5 h-1.5 rounded-full"
                        :class="statusDotClass(item.status)"
                      />
                    </span>
                    <span
                      v-else
                      class="w-1.5 h-1.5 shrink-0 rounded-full"
                      :class="statusDotClass(item.status)"
                      aria-hidden="true"
                    />
                    <span>{{ statusLabel(item.status) }}</span>
                  </span>
                </div>

                <p class="text-xs leading-relaxed text-gray-500 dark:text-gray-400">
                  {{ localizedDescription(item) }}
                </p>

                <!-- Active incident callout -->
                <div
                  v-if="item.incident_title && (item.status === 'degraded' || item.status === 'outage' || item.status === 'maintenance')"
                  class="rounded-lg border px-3 py-2.5 text-xs leading-snug"
                  :class="incidentBoxClass(item.status)"
                  :data-testid="`vendor-incident-${item.id}`"
                >
                  <div class="font-medium text-gray-900 break-words dark:text-white">
                    {{ item.incident_title }}
                  </div>
                  <a
                    v-if="incidentHref(item)"
                    :href="incidentHref(item)"
                    target="_blank"
                    rel="noopener noreferrer"
                    class="mt-2 inline-flex items-center gap-1 rounded-md border border-gray-200 bg-white px-2 py-1 text-[11px] font-medium text-gray-900 transition-colors hover:border-primary-400/60 hover:text-primary-600 dark:border-dark-700 dark:bg-dark-800 dark:text-white dark:hover:border-primary-400/50 dark:hover:text-primary-400"
                  >
                    <span>{{ t('vendorStatus.viewIncident') }}</span>
                    <Icon name="externalLink" size="xs" class="shrink-0 opacity-75" />
                  </a>
                </div>
              </div>

              <div class="flex items-center justify-between gap-2 border-t border-gray-200/70 pt-2.5 dark:border-dark-700/70">
                <span v-if="item.stale" class="text-[11px] text-gray-400 dark:text-gray-500">
                  {{ t('vendorStatus.staleTag') }}
                </span>
                <span v-else class="text-[11px] text-gray-400 dark:text-gray-500">
                  {{ item.status_description || '' }}
                </span>

                <a
                  v-if="officialHref(item)"
                  :href="officialHref(item)"
                  target="_blank"
                  rel="noopener noreferrer"
                  :data-testid="`vendor-link-${item.id}`"
                  class="inline-flex shrink-0 items-center gap-1 rounded-lg border border-gray-200 bg-gray-50 px-2.5 py-1 text-xs font-medium text-primary-600 transition-colors hover:border-primary-400/60 hover:bg-primary-50 dark:border-dark-700 dark:bg-dark-700/50 dark:text-primary-400 dark:hover:border-primary-400/50 dark:hover:bg-primary-500/10"
                >
                  <span>{{ t('vendorStatus.openOfficialPage') }}</span>
                  <Icon name="externalLink" size="sm" class="shrink-0" />
                </a>
              </div>
            </article>
          </div>
        </section>
      </div>
    </div>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import Icon from '@/components/icons/Icon.vue'
import {
  isSafeExternalStatusUrl,
  type VendorHealthStatus,
  type VendorStatusCategory,
  type VendorStatusItem,
} from '@/api/vendorStatus'
import { useVendorStatus } from '@/composables/useVendorStatus'
import { resolveVendorBrandVisual, type VendorBrandVisual } from './vendorIcon'

const props = defineProps<{
  open: boolean
}>()

const emit = defineEmits<{
  close: []
}>()

const { t, locale } = useI18n()
const { snapshot, vendors, refreshing, loadFailed, load, refresh } = useVendorStatus()

const activeCategory = ref<'all' | VendorStatusCategory>('all')

watch(
  () => props.open,
  (isOpen) => {
    if (isOpen) {
      void load(false)
    }
  },
  { immediate: true },
)

const isZh = computed(() => (locale.value || 'zh').toLowerCase().startsWith('zh'))

function brandVisual(id: string): VendorBrandVisual {
  return resolveVendorBrandVisual(id)
}

function localizedName(item: VendorStatusItem): string {
  return isZh.value ? item.name_zh : item.name_en
}

function localizedDescription(item: VendorStatusItem): string {
  return isZh.value ? item.description_zh : item.description_en
}

const categoryOrder: VendorStatusCategory[] = ['overseas', 'domestic', 'gateway']

const STATUS_SORT_WEIGHT: Record<VendorHealthStatus, number> = {
  outage: 0,
  degraded: 1,
  maintenance: 2,
  operational: 3,
  unknown: 4,
}

const summaryCounts = computed(() => {
  let outages = 0
  let degraded = 0
  let maintenance = 0
  let operational = 0
  let directory = 0
  for (const v of vendors.value) {
    if (v.status === 'outage') outages += 1
    else if (v.status === 'degraded') degraded += 1
    else if (v.status === 'maintenance') maintenance += 1
    else if (v.status === 'operational') operational += 1
    else if (v.status === 'unknown') directory += 1
  }
  return {
    outages,
    incidents: outages + degraded,
    maintenance,
    operational,
    directory,
  }
})

const categoryTabs = computed(() => {
  const counts: Record<VendorStatusCategory, number> = {
    overseas: 0,
    domestic: 0,
    gateway: 0,
  }
  for (const v of vendors.value) {
    if (v.category in counts) {
      counts[v.category] += 1
    }
  }
  return [
    { value: 'all' as const, label: t('vendorStatus.categoryTabs.all'), count: vendors.value.length },
    { value: 'overseas' as const, label: t('vendorStatus.categoryTabs.overseas'), count: counts.overseas },
    { value: 'domestic' as const, label: t('vendorStatus.categoryTabs.domestic'), count: counts.domestic },
    { value: 'gateway' as const, label: t('vendorStatus.categoryTabs.gateway'), count: counts.gateway },
  ]
})

const visibleGroups = computed(() => {
  const targets = activeCategory.value === 'all' ? categoryOrder : [activeCategory.value]
  return targets
    .map((category) => ({
      category,
      label: t(`vendorStatus.categories.${category}`),
      items: vendors.value
        .filter((item) => item.category === category)
        .sort((a, b) => STATUS_SORT_WEIGHT[a.status] - STATUS_SORT_WEIGHT[b.status]),
    }))
    .filter((group) => group.items.length > 0)
})

const updatedLabel = computed(() => {
  const raw = snapshot.value.updated_at
  if (!raw) return t('vendorStatus.notUpdatedYet')
  const parsed = Date.parse(raw)
  if (!Number.isFinite(parsed)) return t('vendorStatus.notUpdatedYet')
  const formatted = new Intl.DateTimeFormat(locale.value || undefined, {
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false,
  }).format(new Date(parsed))
  return t('vendorStatus.updatedAt', { time: formatted })
})

function statusLabel(status: VendorHealthStatus): string {
  return t(`vendorStatus.status.${status}`)
}

function statusDotClass(status: VendorHealthStatus): string {
  switch (status) {
    case 'operational':
      return 'bg-emerald-500'
    case 'degraded':
      return 'bg-amber-500'
    case 'outage':
      return 'bg-rose-500'
    case 'maintenance':
      return 'bg-sky-500'
    default:
      return 'bg-zinc-400 dark:bg-zinc-500'
  }
}

function statusPillClass(status: VendorHealthStatus): string {
  switch (status) {
    case 'operational':
      return 'border-emerald-500/25 bg-emerald-500/10 text-emerald-700 dark:border-emerald-400/25 dark:bg-emerald-500/10 dark:text-emerald-300'
    case 'degraded':
      return 'border-amber-500/30 bg-amber-500/10 text-amber-800 dark:border-amber-400/25 dark:bg-amber-400/10 dark:text-amber-200'
    case 'outage':
      return 'border-rose-500/30 bg-rose-500/10 text-rose-700 dark:border-rose-400/25 dark:bg-rose-500/15 dark:text-rose-200'
    case 'maintenance':
      return 'border-sky-500/30 bg-sky-500/10 text-sky-700 dark:border-sky-400/25 dark:bg-sky-500/10 dark:text-sky-200'
    default:
      return 'border-gray-200 bg-gray-100/70 text-gray-500 dark:border-dark-700 dark:bg-dark-700/60 dark:text-gray-400'
  }
}

function cardSurfaceClass(status: VendorHealthStatus): string {
  switch (status) {
    case 'outage':
      return 'border-rose-500/35 dark:border-rose-400/30'
    case 'degraded':
      return 'border-amber-500/35 dark:border-amber-400/25'
    default:
      return 'border-gray-200 dark:border-dark-700'
  }
}

function incidentBoxClass(status: VendorHealthStatus): string {
  switch (status) {
    case 'outage':
      return 'border-gray-200 border-l-2 border-l-rose-500 bg-gray-50 dark:border-dark-700 dark:bg-dark-700/50'
    case 'degraded':
      return 'border-gray-200 border-l-2 border-l-amber-500 bg-gray-50 dark:border-dark-700 dark:bg-dark-700/50'
    default:
      return 'border-gray-200 border-l-2 border-l-sky-500 bg-gray-50 dark:border-dark-700 dark:bg-dark-700/50'
  }
}

function officialHref(item: VendorStatusItem): string {
  return isSafeExternalStatusUrl(item.url) ? item.url : ''
}

function incidentHref(item: VendorStatusItem): string {
  if (isSafeExternalStatusUrl(item.incident_url)) return item.incident_url!
  return officialHref(item)
}

function displayHost(raw: string): string {
  try {
    return new URL(raw).host
  } catch {
    return raw
  }
}
</script>
