<template>
  <div
    class="overflow-hidden rounded-full bg-gray-200/80 dark:bg-dark-700"
    :class="thin ? 'h-1.5' : 'h-2'"
    role="progressbar"
    :aria-valuenow="Math.round(percent)"
    aria-valuemin="0"
    aria-valuemax="100"
  >
    <div
      class="h-full rounded-full bg-gradient-to-r transition-all duration-500"
      :class="progressTone(percent)"
      :style="{ width: `${percent}%` }"
    />
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { progressTone, usagePercent } from './teamUi'

const props = defineProps<{ used?: number; limit?: number; thin?: boolean }>()
const percent = computed(() => usagePercent(props.used, props.limit))
</script>
