<template>
  <div class="flex flex-wrap items-center gap-1.5 text-xs tabular-nums">
    <div
      v-for="(p, index) in prices"
      :key="index"
      :class="[
        'inline-flex flex-col gap-1',
        prices.length > 1 || specification(p)
          ? 'rounded-md bg-gray-100/80 px-2 py-1 dark:bg-dark-700/60'
          : 'py-0.5'
      ]"
    >
      <div class="flex flex-wrap items-center gap-x-1.5 gap-y-0.5 leading-5">
        <span v-if="specification(p)" class="text-gray-500 dark:text-dark-400">{{ specification(p) }}</span>
        <template v-if="p.unit === 'token'">
          <span class="text-gray-500 dark:text-dark-400">{{ t('modelPlaza.table.input') }}</span>
          <span class="font-mono font-semibold text-gray-900 dark:text-gray-50">{{ price(p.price) }}</span>
          <span class="text-gray-500 dark:text-dark-400">{{ t('modelPlaza.table.output') }}</span>
          <span class="font-mono font-semibold text-gray-900 dark:text-gray-50">{{ price(p.output_price) }}</span>
          <span class="text-gray-500 dark:text-dark-400">{{ t('modelPlaza.media.perMillionTokens') }}</span>
        </template>
        <template v-else>
          <span class="font-mono font-semibold text-gray-900 dark:text-gray-50">{{ price(p.price) }}</span>
          <span class="text-gray-500 dark:text-dark-400">{{ unitLabel(p) }}</span>
        </template>
      </div>
      <p v-if="p.unit === 'token' && p.reserve_per_second" class="text-[11px] leading-4 text-gray-500 dark:text-dark-400">
        {{ t('modelPlaza.media.reservePerSecond', { price: price(p.reserve_per_second) }) }}
      </p>
      <p v-else-if="p.unit === 'token' && p.max_cost != null" class="text-[11px] leading-4 text-gray-500 dark:text-dark-400">
        {{ t('modelPlaza.media.reserveFixed', { price: price(p.max_cost) }) }}
      </p>
    </div>
  </div>
</template>
<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { VedioPrice } from '@/api/admin/channels'
import { formatScaled } from '@/utils/pricing'

const props = defineProps<{ prices: VedioPrice[]; rate: number; music?: boolean }>()
const { t } = useI18n()

function price(value: number | undefined): string {
  return value == null ? '-' : formatScaled(value * props.rate, 1, 2)
}

function specification(p: VedioPrice): string {
  return [
    p.resolution,
    p.duration ? t('modelPlaza.media.duration', { seconds: p.duration }) : '',
    p.version,
    p.reference_video == null ? '' : t(p.reference_video ? 'modelPlaza.media.withReferenceVideo' : 'modelPlaza.media.withoutReferenceVideo')
  ].filter(Boolean).join(' · ')
}

function unitLabel(p: VedioPrice): string {
  if (p.unit === 'second') return t('modelPlaza.table.perUnitSecond')
  if (p.unit === 'item') return t(props.music ? 'modelPlaza.media.perSong' : 'modelPlaza.table.perUnitImage')
  return t('modelPlaza.table.perUnitRequest')
}
</script>
