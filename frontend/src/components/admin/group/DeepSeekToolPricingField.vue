<template>
  <div class="space-y-3">
    <div v-for="tool in tools" :key="tool" class="border-t border-gray-200 pt-3 dark:border-dark-400">
      <div class="mb-2 text-sm font-medium text-gray-700 dark:text-gray-200">{{ t(`admin.groups.deepSeekTools.${tool}`) }}</div>
      <div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
        <div>
          <label class="input-label" :for="`${idPrefix}-${tool}-mode`">{{ t('admin.groups.deepSeekTools.rateMode') }}</label>
          <select :id="`${idPrefix}-${tool}-mode`" class="input" :value="value[tool]?.mode ?? 'group'" @change="update(tool, 'mode', ($event.target as HTMLSelectElement).value)">
            <option value="group">{{ t('admin.groups.deepSeekTools.rateGroup') }}</option>
            <option value="fixed">{{ t('admin.groups.deepSeekTools.rateFixed') }}</option>
            <option value="independent">{{ t('admin.groups.deepSeekTools.rateIndependent') }}</option>
          </select>
        </div>
        <div>
          <label class="input-label" :for="`${idPrefix}-${tool}-price`">{{ t(`admin.groups.deepSeekTools.${priceLabels[tool]}`) }}</label>
          <input :id="`${idPrefix}-${tool}-price`" class="input" type="text" inputmode="decimal" autocomplete="off" maxlength="32" :required="tool === 'search' || tool === 'fetch'" :value="drafts[tool].price" @input="updateNumber(tool, 'price', $event)" @blur="normalizeDraft(tool, 'price')" />
        </div>
        <div v-if="value[tool]?.mode === 'independent'">
          <label class="input-label" :for="`${idPrefix}-${tool}-rate`">{{ t('admin.groups.deepSeekTools.toolMultiplier') }}</label>
          <input :id="`${idPrefix}-${tool}-rate`" class="input" type="text" inputmode="decimal" autocomplete="off" maxlength="32" required :value="drafts[tool].rate_multiplier" @input="updateNumber(tool, 'rate_multiplier', $event)" @blur="normalizeDraft(tool, 'rate_multiplier')" />
        </div>
      </div>
      <p class="input-hint mt-1">{{ t('admin.groups.deepSeekTools.finalPrice', { price: finalPrice(tool) }) }}</p>
    </div>
    <p class="input-hint">{{ t('admin.groups.deepSeekTools.pricingHint') }}</p>
  </div>
</template>

<script setup lang="ts">
import { reactive, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { DeepSeekTool, DeepSeekToolPricing, DeepSeekToolPrice } from '@/types'

const { t } = useI18n()
const tools = ['search', 'fetch', 'asr', 'tts', 'ocr'] as const
const priceFields = { search: 'price_per_call', fetch: 'price_per_call', asr: 'price_per_hour', tts: 'price_per_million_chars', ocr: 'price_per_thousand_pages' } as const
const priceLabels = { search: 'pricePerCall', fetch: 'pricePerCall', asr: 'pricePerHour', tts: 'pricePerMillionChars', ocr: 'pricePerThousandPages' } as const
type NumericField = 'price' | 'rate_multiplier'
const props = defineProps<{ value: DeepSeekToolPricing; groupRate: number | string | null; idPrefix: string }>()
const emit = defineEmits<{ (event: 'update:value', value: DeepSeekToolPricing): void }>()
const displayValue = (value: number | null | undefined) => value == null ? '' : String(value)
const parseDecimal = (raw: string): number | null => {
  if (!/^(?:\d+(?:\.\d*)?|\.\d+)$/.test(raw)) return null
  const value = Number(raw)
  return Number.isFinite(value) ? value : null
}
const drafts = reactive(Object.fromEntries(tools.map(tool => [tool, {
  price: displayValue(props.value[tool]?.[priceFields[tool]]),
  rate_multiplier: displayValue(props.value[tool]?.rate_multiplier === undefined ? 1 : props.value[tool]?.rate_multiplier),
}])) as Record<DeepSeekTool, Record<NumericField, string>>)

watch(() => props.value, value => {
  for (const tool of tools) {
    for (const field of ['price', 'rate_multiplier'] as const) {
      const current = field === 'price' ? value[tool]?.[priceFields[tool]] : (value[tool]?.rate_multiplier === undefined ? 1 : value[tool]?.rate_multiplier)
      if (parseDecimal(drafts[tool][field]) !== current) drafts[tool][field] = displayValue(current)
    }
  }
}, { deep: true })

const update = (tool: DeepSeekTool, field: string, value: string | number | null) => {
  emit('update:value', {
    ...props.value,
    [tool]: { mode: 'group', ...props.value[tool], [field]: value } as DeepSeekToolPrice,
  })
}
const updateNumber = (tool: DeepSeekTool, field: NumericField, event: Event) => {
  const input = event.target as HTMLInputElement
  drafts[tool][field] = input.value
  update(tool, field === 'price' ? priceFields[tool] : field, parseDecimal(input.value))
}
const normalizeDraft = (tool: DeepSeekTool, field: NumericField) => {
  const value = parseDecimal(drafts[tool][field])
  if (value !== null) drafts[tool][field] = String(value)
}
const finalPrice = (tool: DeepSeekTool) => {
  const entry = props.value[tool]
  const price = entry?.[priceFields[tool]]
  if (price == null || !Number.isFinite(price)) return '-'
  const rate = entry?.mode === 'fixed' ? 1 : entry?.mode === 'independent' ? entry.rate_multiplier ?? 1 : Number(props.groupRate ?? 1)
  const amount = price * rate
  return Number.isFinite(amount) ? `$${amount.toLocaleString('en-US', { maximumFractionDigits: 12 })}` : '-'
}
</script>
