<template>
  <span
    class="inline-flex shrink-0 select-none items-center justify-center bg-gradient-to-br font-semibold text-white shadow-sm"
    :class="[avatarGradient(seed), sizeClass]"
    aria-hidden="true"
  >
    {{ initial(name) }}
  </span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { avatarGradient, initial } from './teamUi'

const props = withDefaults(
  defineProps<{ name?: string | null; seed: number | string; size?: 'sm' | 'md' | 'lg'; rounded?: 'full' | 'xl' }>(),
  { size: 'md', rounded: 'xl' },
)

const sizeClass = computed(() => {
  const size = { sm: 'h-8 w-8 text-xs', md: 'h-10 w-10 text-sm', lg: 'h-14 w-14 text-xl' }[props.size]
  const radius = props.rounded === 'full' ? 'rounded-full' : props.size === 'lg' ? 'rounded-2xl' : 'rounded-xl'
  return `${size} ${radius}`
})
</script>
