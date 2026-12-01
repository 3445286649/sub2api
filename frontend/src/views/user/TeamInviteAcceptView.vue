<template>
  <AppLayout>
    <div class="mx-auto max-w-lg py-10">
      <div class="card overflow-hidden">
        <div class="relative bg-gradient-to-br from-primary-500/10 via-transparent to-transparent px-6 pb-6 pt-8 text-center dark:from-primary-500/15">
          <div v-if="loading" role="status" class="flex flex-col items-center gap-3 py-6">
            <div class="skeleton h-14 w-14 rounded-2xl" />
            <div class="skeleton h-4 w-40" />
            <p class="text-sm text-gray-500 dark:text-dark-400">{{ t('teams.join.checking') }}</p>
          </div>
          <template v-else-if="preview">
            <TeamAvatar class="mx-auto" :name="preview.team_name" :seed="preview.team_name" size="lg" />
            <p class="mt-4 text-sm text-gray-500 dark:text-dark-400">{{ t('teams.join.invitedTo') }}</p>
            <h1 class="mt-1 text-2xl font-semibold text-gray-900 dark:text-white">{{ preview.team_name }}</h1>
          </template>
          <div v-else class="py-6">
            <span class="mx-auto flex h-14 w-14 items-center justify-center rounded-2xl bg-gray-100 text-gray-400 dark:bg-dark-700 dark:text-dark-400">
              <Icon name="users" size="lg" />
            </span>
            <h1 class="mt-4 text-xl font-semibold text-gray-900 dark:text-white">{{ t('teams.joinTitle') }}</h1>
          </div>
        </div>

        <div class="space-y-4 px-6 pb-6">
          <p
            v-if="error"
            class="flex items-center gap-2 rounded-xl border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700 dark:border-red-500/30 dark:bg-red-500/10 dark:text-red-300"
            role="alert"
          >
            <Icon name="exclamationCircle" size="sm" class="shrink-0" />
            {{ error }}
          </p>
          <template v-if="!loading && preview">
            <p
              v-if="!preview.valid"
              class="flex items-center gap-2 rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-700 dark:border-amber-500/30 dark:bg-amber-500/10 dark:text-amber-300"
            >
              <Icon name="exclamationTriangle" size="sm" class="shrink-0" />
              {{ t('teams.join.invalid') }}
            </p>
            <p
              v-else-if="preview.already_member"
              class="flex items-center gap-2 rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-700 dark:border-emerald-500/30 dark:bg-emerald-500/10 dark:text-emerald-300"
            >
              <Icon name="checkCircle" size="sm" class="shrink-0" />
              {{ t('teams.join.alreadyMember') }}
            </p>
            <template v-else>
              <p class="text-center text-sm text-gray-500 dark:text-dark-400">{{ t('teams.join.benefit') }}</p>
              <button v-if="auth.isAuthenticated" class="btn btn-primary w-full" :disabled="busy" @click="accept">
                <Icon name="check" size="sm" />
                {{ busy ? t('teams.join.accepting') : t('teams.join.accept') }}
              </button>
              <RouterLink v-else class="btn btn-primary w-full" :to="{ path: '/login', query: { redirect: route.fullPath } }">
                <Icon name="login" size="sm" />
                {{ t('teams.join.loginToAccept') }}
              </RouterLink>
            </template>
          </template>
          <RouterLink
            v-if="auth.isAuthenticated"
            to="/teams"
            class="flex items-center justify-center gap-1 text-sm text-primary-600 hover:text-primary-700 dark:text-primary-400 dark:hover:text-primary-300"
          >
            <Icon name="arrowLeft" size="xs" />
            {{ t('teams.backToList') }}
          </RouterLink>
        </div>
      </div>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import TeamAvatar from '@/components/teams/TeamAvatar.vue'
import { useAuthStore } from '@/stores/auth'
import { teamsAPI } from '@/api/teams'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const { t } = useI18n()
const preview = ref<Awaited<ReturnType<typeof teamsAPI.preview>> | null>(null)
const loading = ref(true)
const busy = ref(false)
const error = ref('')

let revision = 0
watch(
  () => route.params.token,
  async (token) => {
    const current = ++revision
    loading.value = true
    error.value = ''
    try {
      const result = await teamsAPI.preview(String(token))
      if (current === revision) preview.value = result
    } catch (err) {
      if (current === revision) error.value = (err as { message?: string }).message || t('teams.join.readFailed')
    } finally {
      if (current === revision) loading.value = false
    }
  },
  { immediate: true },
)

async function accept() {
  busy.value = true
  try {
    const member = await teamsAPI.accept(String(route.params.token))
    await router.replace(`/teams/${member.team_id}`)
  } catch (err) {
    error.value = (err as { message?: string }).message || t('teams.join.joinFailed')
  } finally {
    busy.value = false
  }
}
</script>
