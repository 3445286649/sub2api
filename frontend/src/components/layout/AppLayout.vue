<template>
  <div class="bg-gray-50 dark:bg-dark-950" :class="fullHeight ? 'h-dvh overflow-hidden' : 'min-h-screen'">
    <!-- Background Decoration -->
    <div v-if="!fullScreen" class="pointer-events-none fixed inset-0 bg-mesh-gradient"></div>
    <!-- 右下角水墨樱花：浅色花开、深色收苞；放在内容之前，卡片会盖住它 -->
    <InkSakura v-if="!fullScreen" front />
    <!-- CSS 飘落花瓣：GPU 合成，不触发 canvas 重绘 -->
    <SakuraFallingPetals v-if="!fullScreen" />

    <!-- Sidebar -->
    <AppSidebar v-if="!fullScreen" />

    <!-- Main Content Area -->
    <div
      class="relative transition-all duration-300"
      :class="[fullScreen ? '' : sidebarCollapsed ? 'lg:ml-[72px]' : 'lg:ml-64', fullHeight ? 'flex h-dvh flex-col overflow-hidden' : 'min-h-screen']"
    >
      <!-- Header -->
      <AppHeader v-if="!hideHeader" class="shrink-0" />

      <!-- Main Content -->
      <main :class="fullHeight ? 'relative min-h-0 flex-1 overflow-hidden' : 'p-4 md:p-6 lg:p-8'">
        <slot />
      </main>
    </div>
  </div>
</template>

<script setup lang="ts">
import '@/styles/onboarding.css'
import { computed, onMounted } from 'vue'
import { useAppStore } from '@/stores'
import { useAuthStore } from '@/stores/auth'
import { useOnboardingTour } from '@/composables/useOnboardingTour'
import { useOnboardingStore } from '@/stores/onboarding'
import AppSidebar from './AppSidebar.vue'
import AppHeader from './AppHeader.vue'
import InkSakura from './InkSakura.vue'
import SakuraFallingPetals from './SakuraFallingPetals.vue'

const props = withDefaults(defineProps<{ fullHeight?: boolean; hideHeader?: boolean; fullScreen?: boolean }>(), { fullHeight: false, hideHeader: false, fullScreen: false })

const appStore = useAppStore()
const authStore = useAuthStore()
const sidebarCollapsed = computed(() => appStore.sidebarCollapsed)
const isAdmin = computed(() => authStore.user?.role === 'admin')

const { replayTour } = useOnboardingTour({
  storageKey: isAdmin.value ? 'admin_guide' : 'user_guide',
  autoStart: !props.fullScreen
})

const onboardingStore = useOnboardingStore()

onMounted(() => {
  onboardingStore.setReplayCallback(replayTour)
})

defineExpose({ replayTour })
</script>
