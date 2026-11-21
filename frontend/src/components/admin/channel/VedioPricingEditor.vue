<template>
  <div class="mt-3 space-y-3">
    <p class="text-xs text-gray-500">按规格配置媒体售价。留空的规格匹配所有值，更具体的规则优先。官方参考价与售价使用相同的本站余额单位；填写几折可换算售价，直接修改售价也会更新折扣。官方价留空时不展示对比。</p>
    <div v-for="(price, index) in modelValue" :key="index" class="grid grid-cols-2 gap-2 rounded border border-fuchsia-200 p-3 dark:border-fuchsia-900 md:grid-cols-4">
      <label class="text-xs">分辨率<input class="input mt-1" :value="price.resolution" placeholder="全部" @input="change(index, 'resolution', value($event))" /></label>
      <label class="text-xs">时长（秒）<input class="input mt-1" type="number" min="0" max="600" :value="price.duration || ''" placeholder="全部" @input="change(index, 'duration', Number(value($event)))" /></label>
      <label class="text-xs">音乐版本<select class="input mt-1" :value="price.version || ''" @change="change(index, 'version', value($event))"><option value="">全部</option><option value="chirp-hawk">V6</option><option value="chirp-hawk-wild">V6-wild</option><option value="chirp-goose">V6-mini</option></select></label>
      <label class="text-xs">参考视频<select class="input mt-1" :value="price.reference_video == null ? '' : String(price.reference_video)" @change="change(index, 'reference_video', value($event) === '' ? undefined : value($event) === 'true')"><option value="">全部</option><option value="true">有参考视频</option><option value="false">无参考视频</option></select></label>
      <label class="text-xs">计费单位<select class="input mt-1" :value="price.unit" @change="changeUnit(index, value($event) as VedioPrice['unit'])"><option value="request">每次</option><option value="second">每秒</option><option value="item">每张／每首</option><option value="token">每百万 Token</option></select></label>
      <label class="text-xs">{{ price.unit === 'token' ? '输入价格（USD）' : '单价（USD）' }}<input class="input mt-1" type="number" min="0" step="0.00000001" :value="price.price" @input="change(index, 'price', Number(value($event)))" /></label>
      <label v-if="price.unit === 'token'" class="text-xs">输出价格（USD）<input class="input mt-1" type="number" min="0" step="0.00000001" :value="price.output_price || 0" @input="change(index, 'output_price', Number(value($event)))" /></label>
      <label class="text-xs">{{ price.unit === 'token' ? '官方输入参考价（USD / 百万 Token）' : '官方参考单价（USD）' }}<input class="input mt-1" data-official-price type="number" min="0.00000001" step="0.00000001" :value="price.official_price ?? ''" placeholder="不展示" @input="change(index, 'official_price', optionalNumber($event))" /></label>
      <label v-if="price.unit === 'token'" class="text-xs">官方输出参考价（USD / 百万 Token）<input class="input mt-1" data-official-output-price type="number" min="0.00000001" step="0.00000001" :value="price.official_output_price ?? ''" placeholder="不展示" @input="change(index, 'official_output_price', optionalNumber($event))" /></label>
      <label class="text-xs">{{ price.unit === 'token' ? '输入售价折扣（折）' : '售价折扣（折）' }}<input class="input mt-1" data-input-discount type="number" min="0" step="0.01" :value="discount(price.price, price.official_price)" :disabled="!price.official_price" placeholder="先填官方参考价" @input="setDiscount(index, false, value($event))" /></label>
      <label v-if="price.unit === 'token'" class="text-xs">输出售价折扣（折）<input class="input mt-1" data-output-discount type="number" min="0" step="0.01" :value="discount(price.output_price ?? 0, price.official_output_price)" :disabled="!price.official_output_price" placeholder="先填官方参考价" @input="setDiscount(index, true, value($event))" /></label>
      <label v-if="price.unit === 'token'" class="text-xs">固定预留金额（USD，与按秒预留二选一）<input class="input mt-1" type="number" min="0" step="0.01" :value="price.max_cost || 0" @input="change(index, 'max_cost', Number(value($event)))" /></label>
      <label v-if="price.unit === 'token'" class="text-xs">每秒预留金额（USD，完成后按 Token 结算）<input class="input mt-1" type="number" min="0" step="0.00000001" :value="price.reserve_per_second || 0" @input="change(index, 'reserve_per_second', Number(value($event)))" /></label>
      <button type="button" class="text-sm text-red-500" @click="emit('update:modelValue', modelValue.filter((_, i) => i !== index))">删除规格</button>
    </div>
    <button type="button" class="btn btn-secondary" @click="emit('update:modelValue', [...modelValue, { unit: 'request', price: 0 }])">添加媒体价格</button>
  </div>
</template>

<script setup lang="ts">
import type { VedioPrice } from '@/api/admin/channels'
const props = defineProps<{ modelValue: VedioPrice[] }>()
const emit = defineEmits<{ 'update:modelValue': [value: VedioPrice[]] }>()
function value(event: Event) { return (event.target as HTMLInputElement).value }
function optionalNumber(event: Event) { return value(event) === '' ? undefined : Number(value(event)) }
function discount(selling: number, official?: number) {
  return official && official > 0 ? Number((selling / official * 10).toFixed(4)) : ''
}
function setDiscount(index: number, output: boolean, raw: string) {
  const official = output ? props.modelValue[index]?.official_output_price : props.modelValue[index]?.official_price
  const factor = Number(raw)
  if (!official || raw === '' || !Number.isFinite(factor) || factor < 0) return
  const selling = Number((official * factor / 10).toFixed(8))
  if (Number.isFinite(selling)) change(index, output ? 'output_price' : 'price', selling)
}
function changeUnit(index: number, unit: VedioPrice['unit']) {
  emit('update:modelValue', props.modelValue.map((entry, i) => {
    if (i !== index) return entry
    return { ...entry, unit, ...(unit === 'token' ? {} : { official_output_price: undefined, output_price: undefined, reserve_per_second: undefined, max_cost: undefined }) }
  }))
}
function change(index: number, key: keyof VedioPrice, value: string | number | boolean | undefined) {
  emit('update:modelValue', props.modelValue.map((entry, i) => i === index ? { ...entry, [key]: value } : entry))
}
</script>
