<template>
  <div class="media-catalog space-y-8 px-4 py-5 sm:px-5">
    <section v-for="category in categories" :key="category.kind" class="space-y-5">
      <div class="flex items-center gap-2">
        <h3 class="font-semibold text-gray-900 dark:text-white">{{ t(`modelPlaza.media.categories.${category.kind}`) }}</h3>
        <span class="text-xs text-gray-400 dark:text-dark-500">{{ t('modelPlaza.media.modelCount', { count: category.count }) }}</span>
      </div>

      <section v-for="vendor in category.vendors" :key="vendor.name" class="space-y-2.5">
        <h4 class="text-sm font-medium text-gray-700 dark:text-dark-200">{{ vendor.name }}</h4>
        <div v-for="table in vendor.tables" :key="`${table.edition?.key ?? 'standard'}:${table.unit}`" class="media-price-section overflow-hidden rounded-xl border border-gray-200 dark:border-dark-700">
          <header class="space-y-2 border-b border-gray-100 bg-gray-50/70 px-4 py-3 text-xs text-gray-500 dark:border-dark-700 dark:bg-dark-800/50 dark:text-dark-400">
            <h5 v-if="table.edition" class="text-sm font-semibold text-gray-800 dark:text-gray-100">{{ t(`modelPlaza.media.editions.${table.edition.key}`) }}</h5>
            <div class="flex flex-wrap items-center gap-2">
              <span v-if="table.edition" :class="['rounded-md px-2 py-1 font-medium', table.edition.special ? 'bg-amber-50 text-amber-700 dark:bg-amber-900/20 dark:text-amber-300' : 'bg-cyan-50 text-cyan-700 dark:bg-cyan-900/20 dark:text-cyan-300']">{{ t(`modelPlaza.media.editionBadges.${table.edition.badge}`) }}</span>
              <span>{{ billingLabel(table.unit, category.kind) }}</span>
              <span v-if="table.unit === 'token'" class="text-gray-400 dark:text-dark-500">· {{ t('modelPlaza.table.paidPrice') }} {{ t('modelPlaza.table.unitPerMillion') }}</span>
              <span v-if="table.edition" data-official-result class="rounded-md bg-gray-100 px-2 py-1 text-gray-600 dark:bg-dark-700/70 dark:text-dark-300" :title="t('modelPlaza.media.officialResultHint')">{{ t(table.edition.officialResult ? 'modelPlaza.media.returnsOfficialResult' : 'modelPlaza.media.noOfficialResult') }}</span>
              <span v-if="table.edition?.faceReference" data-face-reference class="rounded-md bg-emerald-50 px-2 py-1 font-medium text-emerald-700 dark:bg-emerald-900/20 dark:text-emerald-300" :title="t('modelPlaza.media.faceReferenceHint')">{{ t('modelPlaza.media.faceReference') }}</span>
            </div>
          </header>
          <div class="overflow-x-auto">
            <table :class="['w-full table-fixed border-collapse text-sm tabular-nums', table.unit === 'token' ? (table.hasOfficial ? 'min-w-[940px]' : 'min-w-[720px]') : 'min-w-[560px]']">
              <colgroup>
                <col v-for="(width, index) in columnWidths(table)" :key="index" :style="{ width }" />
              </colgroup>
              <thead>
                <tr class="border-b border-gray-200 text-left text-xs font-medium text-gray-500 dark:border-dark-700 dark:text-dark-400">
                  <th scope="col" :rowspan="table.hasOfficial && table.unit === 'token' ? 2 : 1" class="px-4 py-3 font-medium">{{ t('modelPlaza.table.model') }}</th>
                  <th scope="col" :rowspan="table.hasOfficial && table.unit === 'token' ? 2 : 1" class="px-3 py-3 font-medium">{{ t('modelPlaza.media.specification') }}</th>
                  <template v-if="table.unit === 'token' && table.hasOfficial">
                    <th scope="colgroup" colspan="2" class="media-paid px-3 py-2 font-medium text-primary-600 dark:text-primary-400">{{ t('modelPlaza.media.sellingPrice') }}</th>
                    <th scope="colgroup" colspan="2" class="border-l border-gray-100 px-3 py-2 font-medium dark:border-dark-700" :title="t('modelPlaza.media.officialPriceHint')">{{ t('modelPlaza.media.officialPrice') }}</th>
                  </template>
                  <template v-else-if="table.unit === 'token'">
                    <th scope="col" class="media-paid px-3 py-3 font-medium">{{ t('modelPlaza.table.input') }}</th>
                    <th scope="col" class="media-paid px-3 py-3 font-medium">{{ t('modelPlaza.table.output') }}</th>
                  </template>
                  <template v-else>
                    <th scope="col" class="media-paid px-3 py-3 font-medium">{{ t('modelPlaza.media.sellingPrice') }}</th>
                    <th v-if="table.hasOfficial" scope="col" class="px-3 py-3 font-medium">{{ t('modelPlaza.media.officialPrice') }}</th>
                  </template>
                  <th v-if="table.unit === 'token'" scope="col" :rowspan="table.hasOfficial ? 2 : 1" class="px-3 py-3 font-medium" :title="t('modelPlaza.media.reserveHint')">{{ t('modelPlaza.media.reserve') }}</th>
                  <th scope="col" :rowspan="table.hasOfficial && table.unit === 'token' ? 2 : 1" class="px-4 py-3 text-right font-medium">{{ t(table.hasOfficial ? 'modelPlaza.media.discount' : 'modelPlaza.media.groupRateLabel') }}</th>
                </tr>
                <tr v-if="table.hasOfficial && table.unit === 'token'" class="border-b border-gray-200 text-left text-[11px] font-medium text-gray-400 dark:border-dark-700 dark:text-dark-400">
                  <th scope="col" class="media-paid px-3 py-2 font-medium">{{ t('modelPlaza.table.input') }}</th>
                  <th scope="col" class="media-paid px-3 py-2 font-medium">{{ t('modelPlaza.table.output') }}</th>
                  <th scope="col" class="border-l border-gray-100 px-3 py-2 font-medium dark:border-dark-700">{{ t('modelPlaza.table.input') }}</th>
                  <th scope="col" class="px-3 py-2 font-medium">{{ t('modelPlaza.table.output') }}</th>
                </tr>
              </thead>
              <tbody v-for="block in table.blocks" :key="block.key" class="border-b border-gray-200 last:border-b-0 dark:border-dark-700">
                <tr v-for="(price, index) in block.prices" :key="index" class="border-b border-gray-100 last:border-b-0 hover:bg-gray-50/70 dark:border-dark-800 dark:hover:bg-dark-800/40">
                  <td v-if="index === 0" :rowspan="block.prices.length" class="border-r border-gray-100 px-4 py-3 align-top dark:border-dark-700/60">
                    <div class="break-words font-medium leading-6 text-gray-900 dark:text-gray-100 [overflow-wrap:anywhere]">{{ block.entry.model.name }}</div>
                    <span v-if="block.reference != null" class="mt-1.5 inline-flex rounded-md bg-gray-100 px-2 py-1 text-[11px] leading-4 text-gray-600 dark:bg-dark-700/70 dark:text-dark-300">
                      {{ t(block.reference ? 'modelPlaza.media.uploadReference' : 'modelPlaza.media.noUploadReference') }}
                    </span>
                    <div v-if="block.entry.rate !== 1" class="mt-2 text-[11px] text-gray-400 dark:text-dark-500">{{ t('modelPlaza.media.groupRate', { rate: block.entry.rate }) }}</div>
                  </td>
                  <td class="px-3 py-3 text-xs text-gray-600 dark:text-dark-300">
                    <span>{{ price?.resolution || t('modelPlaza.media.standard') }}</span>
                    <div v-if="price?.duration || price?.version" class="mt-1 text-[11px] text-gray-400 dark:text-dark-500">{{ extraSpecification(price) }}</div>
                  </td>
                  <td data-selling-input class="media-paid px-3 py-3 font-mono font-semibold text-gray-900 dark:text-gray-50">
                    <template v-if="price">{{ amount(price.price, block.entry.rate) }}<span v-if="table.unit !== 'token'" class="ml-1 font-sans text-xs font-normal text-gray-400 dark:text-dark-500">{{ unitLabel(table.unit, category.kind) }}</span></template>
                    <span v-else class="font-sans text-xs font-normal text-gray-400 dark:text-dark-500">{{ t('modelPlaza.media.unconfigured') }}</span>
                  </td>
                  <template v-if="table.unit === 'token'">
                    <td class="media-paid px-3 py-3 font-mono font-semibold text-gray-900 dark:text-gray-50">{{ amount(price?.output_price, block.entry.rate) }}</td>
                  </template>
                  <template v-if="table.hasOfficial">
                    <td data-official-input class="border-l border-gray-100 px-3 py-3 font-mono text-gray-400 dark:border-dark-700 dark:text-dark-400">{{ amount(price?.official_price, 1) }}</td>
                    <td v-if="table.unit === 'token'" class="px-3 py-3 font-mono text-gray-400 dark:text-dark-400">{{ amount(price?.official_output_price, 1) }}</td>
                  </template>
                  <td v-if="table.unit === 'token'" class="px-3 py-3 text-[11px] text-gray-500 dark:text-dark-400" :title="t('modelPlaza.media.reserveHint')">{{ reserveLabel(price, block.entry.rate) }}</td>
                  <td data-discount class="border-l border-gray-100 px-4 py-3 text-right text-xs leading-6 dark:border-dark-700/60">
                    <div v-if="!table.hasOfficial && block.entry.originalRate != null" class="font-mono text-gray-400 line-through dark:text-dark-500">{{ block.entry.originalRate }}x</div>
                    <span v-for="(label, n) in table.hasOfficial ? discountLabels(price, block.entry.rate) : [`${block.entry.rate}x`]" :key="n" class="block font-medium text-primary-600 dark:text-primary-400">{{ label }}</span>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <p v-if="table.unit === 'token'" class="border-t border-gray-100 px-4 py-2.5 text-[11px] leading-5 text-gray-400 dark:border-dark-700 dark:text-dark-500">{{ t('modelPlaza.media.reserveHint') }}</p>
        </div>
      </section>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { PlazaModel } from '@/api/modelPlaza'
import type { VedioPrice } from '@/api/admin/channels'
import { formatScaled } from '@/utils/pricing'

interface Entry {
  model: PlazaModel
  rate: number
  originalRate?: number
}
type Kind = 'video' | 'audio' | 'image'
type Unit = VedioPrice['unit']
interface Block {
  key: string
  entry: Entry
  reference: boolean | undefined
  prices: (VedioPrice | null)[]
}
interface Edition {
  key: string
  badge: 'full' | 'special' | 'relay' | 'relaySpecial'
  special: boolean
  officialResult: boolean
  faceReference?: boolean
  models: string[]
}
interface PriceTable { unit: Unit; edition?: Edition; blocks: Block[]; hasOfficial: boolean }
interface Vendor { name: string; tables: PriceTable[] }

const props = defineProps<{ entries: Entry[] }>()
const { t } = useI18n()

// 与模型中心的 Seedance 分组对应；不根据 Token/按秒计费推断版本或站点能力。
// 来源：模型价格树 groupName/groupDes 与对应模型的返回约定。
const editions: Edition[] = [
  { key: 'seedance25Full', badge: 'full', special: false, officialResult: true, models: ['seedance-2.5', 'seedance-2.5-fast'] },
  { key: 'seedance25Special', badge: 'special', special: true, officialResult: false, models: ['seedance-2.5-value', 'seedance-2.5-fast-value'] },
  { key: 'seedance25Relay', badge: 'relay', special: false, officialResult: true, faceReference: true, models: ['seedance-2.5-relay'] },
  { key: 'seedance25RelaySpecial', badge: 'relaySpecial', special: true, officialResult: false, models: ['seedance-2.5-relay-value'] },
  { key: 'seedance20Full', badge: 'full', special: false, officialResult: true, models: ['seedance-2.0', 'seedance-2.0-fast', 'seedance-2.0-mini'] },
  { key: 'seedance20Special', badge: 'special', special: true, officialResult: false, models: ['seedance-2.0-value', 'seedance-2.0-fast-value', 'seedance-2.0-mini-value'] }
]

function family(name: string): { kind: Kind; vendor: string } {
  if (name.startsWith('seedream-')) return { kind: 'image', vendor: 'Seedream · 字节跳动' }
  if (name.startsWith('suno-')) return { kind: 'audio', vendor: 'Suno' }
  if (name.startsWith('seedance-')) return { kind: 'video', vendor: 'Seedance · 字节跳动' }
  if (name.startsWith('wan-')) return { kind: 'video', vendor: 'Wan · 通义万相' }
  if (name.startsWith('minimax-')) return { kind: 'video', vendor: 'MiniMax · 海螺' }
  if (name.startsWith('kling-')) return { kind: 'video', vendor: 'Kling · 可灵' }
  if (name.startsWith('happyhorse-')) return { kind: 'video', vendor: 'HappyHorse' }
  return { kind: 'video', vendor: t('modelPlaza.media.otherVendor') }
}

/** 只对清晰度排序，不合并不同参考视频、时长、版本或预留价格的价卡。 */
function resolutionRank(resolution?: string): number {
  const value = resolution?.trim().toLowerCase()
  if (!value) return 0
  const match = /^(\d+(?:\.\d+)?)\s*(p|k)$/.exec(value)
  return match ? Number(match[1]) * (match[2] === 'k' ? 1000 : 1) : Number.MAX_SAFE_INTEGER
}

const categories = computed(() => {
  const grouped: { kind: Kind; count: number; vendors: Vendor[] }[] = []
  for (const kind of ['video', 'audio', 'image'] as const) {
    const entries = props.entries.filter(e => family(e.model.name).kind === kind)
    if (!entries.length) continue
    const vendors: Vendor[] = []
    for (const entry of entries) {
      const name = family(entry.model.name).vendor
      let vendor = vendors.find(v => v.name === name)
      if (!vendor) { vendor = { name, tables: [] }; vendors.push(vendor) }
      const prices = entry.model.pricing?.media_prices ?? []
      const units = prices.length ? [...new Set(prices.map(p => p.unit))] : ['request' as const]
      const edition = editions.find(edition => edition.models.includes(entry.model.name))
      for (const unit of units) {
        let table = vendor.tables.find(v => v.unit === unit && v.edition === edition)
        if (!table) { table = { unit, edition, blocks: [], hasOfficial: false }; vendor.tables.push(table) }
        const matching = prices.filter(p => p.unit === unit)
        table.hasOfficial ||= matching.some(p => p.official_price != null || (unit === 'token' && p.official_output_price != null))
        for (const reference of [true, false, undefined]) {
          const selected = matching.filter(p => (p.reference_video ?? undefined) === reference)
          if (!selected.length && (prices.length || reference !== undefined)) continue
          const sorted = [...selected].sort((a, b) => resolutionRank(a.resolution) - resolutionRank(b.resolution) || (a.duration ?? 0) - (b.duration ?? 0) || (a.version ?? '').localeCompare(b.version ?? '', undefined, { numeric: true }))
          table.blocks.push({ key: `${entry.model.name}:${reference}`, entry, reference, prices: sorted.length ? sorted : [null] })
        }
      }
    }
    // 固定展示次序，防止价格 API 返回顺序变化时小表格跳动。
    const vendorOrder = ['Seedance', 'Wan', 'Kling', 'MiniMax', 'HappyHorse']
    const vendorRank = (name: string) => {
      const index = vendorOrder.findIndex(prefix => name.startsWith(prefix))
      return index < 0 ? vendorOrder.length : index
    }
    vendors.sort((a, b) => vendorRank(a.name) - vendorRank(b.name) || a.name.localeCompare(b.name))
    const editionRank = (edition?: Edition) => edition ? editions.indexOf(edition) : editions.length
    for (const vendor of vendors) vendor.tables.sort((a, b) => editionRank(a.edition) - editionRank(b.edition) || ['token', 'second', 'request', 'item'].indexOf(a.unit) - ['token', 'second', 'request', 'item'].indexOf(b.unit))
    grouped.push({ kind, count: entries.length, vendors })
  }
  return grouped
})

function amount(value: number | undefined, rate: number): string {
  return value == null ? '-' : formatScaled(value * rate, 1, 2)
}
function columnWidths(table: PriceTable): string[] {
  if (table.unit === 'token') return table.hasOfficial
    ? ['22%', '10%', '12%', '12%', '12%', '12%', '10%', '10%']
    : ['30%', '16%', '16%', '16%', '12%', '10%']
  return table.hasOfficial ? ['30%', '16%', '22%', '20%', '12%'] : ['38%', '16%', '34%', '12%']
}
function discountLabel(selling: number | undefined, official: number | undefined, rate: number): string | undefined {
  if (selling == null || official == null || official <= 0) return undefined
  const ratio = selling * rate / official
  if (!Number.isFinite(ratio)) return undefined
  if (ratio === 0) return t('modelPlaza.media.free')
  if (Math.abs(ratio - 1) < 1e-8) return t('modelPlaza.media.fullPrice')
  const formatted = Number((ratio * (ratio < 1 ? 10 : 1)).toFixed(2))
  return ratio < 1 ? t('modelPlaza.media.discountValue', { value: formatted }) : `${formatted}x`
}
function discountLabels(price: VedioPrice | null, rate: number): string[] {
  if (!price) return ['-']
  const input = discountLabel(price.price, price.official_price, rate)
  if (price.unit !== 'token') return [input ?? '-']
  const output = discountLabel(price.output_price ?? 0, price.official_output_price, rate)
  if (input === output) return [input ?? '-']
  return [input && `${t('modelPlaza.table.input')} ${input}`, output && `${t('modelPlaza.table.output')} ${output}`].filter((v): v is string => !!v)
}
function extraSpecification(price: VedioPrice): string {
  return [price.duration ? t('modelPlaza.media.duration', { seconds: price.duration }) : '', price.version].filter(Boolean).join(' · ')
}
function reserveLabel(price: VedioPrice | null, rate: number): string {
  if (price?.reserve_per_second) return t('modelPlaza.media.reserveSecondShort', { price: amount(price.reserve_per_second, rate) })
  if (price?.max_cost != null) return t('modelPlaza.media.reserveFixedShort', { price: amount(price.max_cost, rate) })
  return '-'
}
function billingLabel(unit: Unit, kind: Kind): string {
  if (unit === 'token') return t('modelPlaza.media.perToken')
  if (unit === 'second') return t('modelPlaza.table.perVideo')
  if (unit === 'item') return t(kind === 'audio' ? 'modelPlaza.media.perSongBilling' : 'modelPlaza.table.perImage')
  return t('modelPlaza.table.perRequest')
}
function unitLabel(unit: Unit, kind: Kind): string {
  if (unit === 'second') return t('modelPlaza.table.perUnitSecond')
  if (unit === 'item') return t(kind === 'audio' ? 'modelPlaza.media.perSong' : 'modelPlaza.table.perUnitImage')
  return t('modelPlaza.table.perUnitRequest')
}
</script>

<style scoped>
.media-paid {
  background-color: color-mix(in srgb, var(--plaza-accent) 5%, transparent);
}
.dark .media-paid {
  background-color: color-mix(in srgb, var(--plaza-accent) 6%, transparent);
}
</style>
