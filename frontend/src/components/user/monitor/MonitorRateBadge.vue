<template>
  <span v-if="formatted !== null" class="group/rate relative inline-flex h-6 shrink-0 items-center gap-1 rounded-md border border-slate-200 bg-slate-100 px-2 text-slate-600 dark:border-slate-600 dark:bg-slate-700/60 dark:text-slate-200" :aria-describedby="hintId">
    <span class="text-[11px]">{{ t('monitorCommon.groupRate') }}</span>
    <span class="text-[13px] font-semibold tabular-nums">{{ formatted }}×</span>
    <span :id="hintId" role="tooltip" class="pointer-events-none absolute right-0 top-full z-30 mt-2 hidden w-56 rounded-lg bg-gray-900 p-2 text-xs font-normal leading-relaxed text-white shadow-lg group-hover/rate:block group-focus:block dark:bg-slate-700">{{ t('monitorCommon.groupRateHint') }}</span>
  </span>
</template>
<script setup lang="ts">
import { computed, useId } from 'vue'
import { useI18n } from 'vue-i18n'
const props = defineProps<{ rate?: number | null }>()
const { t } = useI18n()
const hintId = useId()
const formatted = computed(() => typeof props.rate === 'number' && Number.isFinite(props.rate) && props.rate >= 0 ? String(props.rate) : null)
</script>
