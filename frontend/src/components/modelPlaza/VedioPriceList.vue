<template>
  <div class="space-y-2 text-xs">
    <div v-for="(p, index) in prices" :key="index" class="rounded bg-fuchsia-50 p-2 dark:bg-fuchsia-950/30">
      <div class="text-gray-500">{{ [p.resolution, p.duration ? `${p.duration} 秒` : '', p.version, p.reference_video == null ? '' : p.reference_video ? '含参考视频' : '无参考视频'].filter(Boolean).join(' · ') || '通用规格' }}</div>
      <strong>${{ format(p.price * rate) }} / {{ units[p.unit] }}</strong>
      <template v-if="p.unit === 'token'"> · 输出 ${{ format((p.output_price || 0) * rate) }} / 百万 Token<template v-if="p.reserve_per_second"> · 每秒预留 ${{ format(p.reserve_per_second * rate) }}，完成后按 Token 结算</template><template v-else> · 预留上限 ${{ format((p.max_cost || 0) * rate) }}</template></template>
      <div v-if="p.unit === 'second'" class="mt-1 flex items-center gap-2"><label>估算秒数 <input v-model.number="seconds" class="w-16 rounded border bg-transparent px-1" type="number" min="1" max="600" /></label><span>预计 ${{ format(p.price * rate * (p.duration || Math.max(1, seconds || 1))) }}</span></div>
      <div v-if="music && p.unit === 'item'">一次生成两首，预计 ${{ format(p.price * rate * 2) }}</div>
    </div>
  </div>
</template>
<script setup lang="ts">
import { ref } from 'vue'
import type { VedioPrice } from '@/api/admin/channels'
defineProps<{ prices: VedioPrice[]; rate: number; music?: boolean }>()
const seconds = ref(5)
const units = { request: '次', second: '秒', item: '张／首', token: '百万输入 Token' }
function format(value: number) { return value.toFixed(8).replace(/\.?0+$/, '') || '0' }
</script>
