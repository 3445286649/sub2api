<template>
  <AppLayout
    ><div class="mx-auto max-w-xl space-y-5 py-10">
      <h1 class="text-2xl font-semibold">加入团队</h1>
      <div class="card bg-white text-gray-900 dark:bg-dark-800 dark:text-gray-100 space-y-4 p-6">
        <p v-if="loading" role="status">正在检查邀请…</p>
        <p v-else-if="error" class="text-red-600" role="alert">{{ error }}</p>
        <template v-else-if="preview"
          ><h2 class="text-xl font-semibold">{{ preview.team_name }}</h2>
          <p v-if="!preview.valid" class="text-amber-600">
            邀请已失效、被撤销，或已达到使用次数上限。
          </p>
          <p v-else-if="preview.already_member">你已是该团队成员。</p>
          <template v-else
            ><p class="text-sm text-gray-500">
              加入后可使用团队分配的额度和团队 API Key。
            </p>
            <button
              v-if="auth.isAuthenticated"
              class="btn btn-primary"
              :disabled="busy"
              @click="accept"
            >
              {{ busy ? "加入中…" : "接受邀请" }}</button
            ><RouterLink
              v-else
              class="btn btn-primary"
              :to="{ path: '/login', query: { redirect: route.fullPath } }"
              >登录后接受邀请</RouterLink
            ></template
          ></template
        ><RouterLink
          v-if="auth.isAuthenticated"
          to="/teams"
          class="block text-sm text-primary-600"
          >返回团队列表</RouterLink
        >
      </div>
    </div></AppLayout
  >
</template>
<script setup lang="ts">
import { ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import AppLayout from "@/components/layout/AppLayout.vue";
import { useAuthStore } from "@/stores/auth";
import { teamsAPI } from "@/api/teams";
const route = useRoute(),
  router = useRouter(),
  auth = useAuthStore();
const preview = ref<Awaited<ReturnType<typeof teamsAPI.preview>> | null>(null),
  loading = ref(true),
  busy = ref(false),
  error = ref("");
let revision = 0;
watch(
  () => route.params.token,
  async (token) => {
    const current = ++revision;
    loading.value = true;
    error.value = "";
    try {
      const result = await teamsAPI.preview(String(token));
      if (current === revision) preview.value = result;
    } catch (err) {
      if (current === revision)
        error.value = (err as { message?: string }).message || "无法读取邀请";
    } finally {
      if (current === revision) loading.value = false;
    }
  },
  { immediate: true },
);
async function accept() {
  busy.value = true;
  try {
    const member = await teamsAPI.accept(String(route.params.token));
    await router.replace(`/teams/${member.team_id}`);
  } catch (err) {
    error.value = (err as { message?: string }).message || "加入失败";
  } finally {
    busy.value = false;
  }
}
</script>
