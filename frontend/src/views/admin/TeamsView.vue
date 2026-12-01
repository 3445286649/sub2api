<template>
  <AppLayout
    ><div class="space-y-6">
      <header class="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 class="text-2xl font-semibold">团队管理</h1>
          <p class="mt-1 text-sm text-gray-500">
            管理团队状态、成员和独立钱包。团队功能默认关闭。
          </p>
        </div>
        <button class="btn btn-secondary" :disabled="loading" @click="load">
          刷新
        </button>
      </header>
      <div
        v-if="error"
        class="rounded-lg bg-red-50 p-4 text-red-700"
        role="alert"
      >
        {{ error }}
      </div>
      <section class="card bg-white text-gray-900 dark:bg-dark-800 dark:text-gray-100 flex items-center justify-between p-5">
        <div>
          <h2 class="font-semibold">团队协作开关</h2>
          <p class="mt-1 text-sm text-gray-500">
            关闭后禁止新团队调用，不影响已产生费用的结算。
          </p>
        </div>
        <button
          class="btn"
          :class="enabled ? 'btn-secondary' : 'btn-primary'"
          @click="open('feature')"
        >
          {{ enabled ? "关闭功能" : "开启功能" }}
        </button>
      </section>
      <form
        class="flex gap-2"
        @submit.prevent="
          page = 1;
          load();
        "
      >
        <input
          v-model="search"
          class="input max-w-sm"
          placeholder="搜索团队名称、所有者或 ID"
          aria-label="搜索团队"
        /><button class="btn btn-secondary">搜索</button>
      </form>
      <div v-if="loading" role="status" class="py-8 text-center text-gray-500">
        加载中…
      </div>
      <section v-else class="card bg-white text-gray-900 dark:bg-dark-800 dark:text-gray-100 overflow-x-auto">
        <table class="team-admin-table">
          <thead>
            <tr>
              <th>团队</th>
              <th>所有者</th>
              <th>成员 / 密钥</th>
              <th>余额</th>
              <th>状态</th>
              <th>操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in teams" :key="item.id">
              <td>
                {{ item.name }}
                <span class="text-gray-400">#{{ item.id }}</span>
              </td>
              <td>{{ item.owner_username || item.owner_email }}</td>
              <td>{{ item.member_count }} / {{ item.api_key_count }}</td>
              <td>{{ money(item.balance) }}</td>
              <td>{{ item.status === "active" ? "正常" : "停用" }}</td>
              <td>
                <div class="flex gap-3">
                  <button class="text-primary-600" @click="showDetail(item.id)">
                    详情</button
                  ><button
                    class="text-primary-600"
                    @click="open('status', item)"
                  >
                    {{ item.status === "active" ? "停用" : "启用" }}</button
                  ><button
                    class="text-primary-600"
                    @click="open('balance', item)"
                  >
                    调整余额</button
                  ><button class="text-red-600" @click="open('dissolve', item)">
                    解散
                  </button>
                </div>
              </td>
            </tr>
            <tr v-if="!teams.length">
              <td colspan="6" class="text-center text-gray-500">暂无团队</td>
            </tr>
          </tbody>
        </table>
        <div class="flex justify-end gap-4 p-4">
          <button
            :disabled="page <= 1"
            @click="
              page--;
              load();
            "
          >
            上一页</button
          ><span>{{ page }}</span
          ><button
            :disabled="teams.length < 20"
            @click="
              page++;
              load();
            "
          >
            下一页
          </button>
        </div>
      </section>
    </div>
    <BaseDialog
      :show="!!detail"
      title="团队详情"
      width="wide"
      @close="detail = null"
      ><template v-if="detail"
        ><p class="mb-3 text-lg font-semibold">
          {{ detail.team.name }} · {{ money(detail.team.balance) }}
        </p>
        <h3 class="mb-2 font-medium">成员</h3>
        <div
          v-for="member in detail.members"
          :key="member.user_id"
          class="flex items-center justify-between border-t py-3"
        >
          <span
            >{{ member.username || member.user_id }} · {{ member.role }} ·
            {{ member.status }}</span
          ><button
            v-if="member.role !== 'owner'"
            class="text-red-600"
            @click="open('remove', detail.team, member.user_id)"
          >
            移除
          </button>
        </div>
        <h3 class="mb-2 mt-5 font-medium">
          近 30 天消费：{{ money(usage?.actual_cost) }}
        </h3>
        <h3 class="mb-2 mt-5 font-medium">未结清请求</h3>
        <p class="mb-2 text-xs text-gray-500">
          服务异常或结算结果不明时会保留请求。先核对用量、上游结果及账务，再解除转出限制；解除本身不调整余额。
        </p>
        <div
          v-for="hold in holds"
          :key="hold.id"
          class="flex items-center justify-between gap-3 border-t py-3 text-sm"
        >
          <span
            >{{ new Date(hold.created_at).toLocaleString() }} · Key #{{
              hold.api_key_id
            }}
            · {{ money(hold.amount) }}<br /><span
              class="break-all font-mono text-xs text-gray-500"
              >{{ hold.request_id || hold.id }}</span
            ></span
          ><button
            class="shrink-0 text-red-600"
            @click="
              selectedHold = hold.id;
              open('releaseHold', detail.team);
            "
          >
            核对后解除
          </button>
        </div>
        <p v-if="!holds.length" class="text-sm text-gray-500">
          没有未结清请求。
        </p>
        <h3 class="mb-2 mt-5 font-medium">最近余额流水</h3>
        <p
          v-for="entry in ledger"
          :key="entry.id"
          class="border-t py-2 text-sm"
        >
          {{ new Date(entry.created_at).toLocaleString() }} ·
          {{ entry.action }} · {{ money(entry.amount) }} · {{ entry.note }}
        </p></template
      ></BaseDialog
    >
    <BaseDialog :show="!!action" :title="actionTitle" @close="close"
      ><form id="team-admin-action" class="space-y-4" @submit.prevent="submit">
        <p>
          {{
            action === "feature"
              ? `确认${enabled ? "关闭" : "开启"}团队协作？`
              : `团队：${target?.name}`
          }}
        </p>
        <template v-if="action === 'balance'"
          ><label class="flex flex-col gap-2 text-sm"
            >调整金额（USD，负数扣减）<input
              v-model.number="amount"
              type="number"
              step="0.00000001"
              class="input"
              required /></label
          ><label class="flex flex-col gap-2 text-sm"
            >原因<input
              v-model="note"
              class="input"
              maxlength="500"
              required /></label></template
        ><label
          v-if="action === 'releaseHold'"
          class="flex flex-col gap-2 text-sm"
          >核对结论（解除不会自动补扣费用）<textarea
            v-model="note"
            class="input"
            minlength="4"
            maxlength="500"
            required
          />
        </label>
        <p v-if="action === 'dissolve'" class="text-sm text-red-600">
          解散后剩余余额退回所有者，在途消费未结清时会拒绝操作。
        </p>
        <label class="flex flex-col gap-2 text-sm"
          >登录密码<input
            v-model="password"
            class="input"
            type="password"
            autocomplete="current-password"
          /><span class="text-xs text-gray-500"
            >开启二次验证时使用当前会话验证。</span
          ></label
        >
        <p v-if="actionError" class="text-sm text-red-600" role="alert">
          {{ actionError }}
        </p>
      </form>
      <template #footer
        ><button class="btn btn-secondary" :disabled="busy" @click="close">
          取消</button
        ><button
          class="btn btn-primary"
          :disabled="busy"
          form="team-admin-action"
          type="submit"
        >
          {{ busy ? "处理中…" : "确认" }}
        </button></template
      ></BaseDialog
    ><TotpStepUpDialog :controller="stepUp" />
  </AppLayout>
</template>
<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import AppLayout from "@/components/layout/AppLayout.vue";
import BaseDialog from "@/components/common/BaseDialog.vue";
import TotpStepUpDialog from "@/components/auth/TotpStepUpDialog.vue";
import { useStepUp } from "@/composables/useStepUp";
import { useAppStore } from "@/stores/app";
import { apiClient } from "@/api/client";
import type { Team, TeamMember, TeamLedger, TeamUsage } from "@/api/teams";
type AdminTeam = Team & {
  owner_username?: string;
  owner_email?: string;
  api_key_count?: number;
};
const app = useAppStore(),
  stepUp = useStepUp();
const enabled = ref(false),
  loading = ref(true),
  busy = ref(false),
  error = ref(""),
  search = ref(""),
  page = ref(1);
const teams = ref<AdminTeam[]>([]),
  detail = ref<{ team: AdminTeam; members: TeamMember[] } | null>(null),
  ledger = ref<TeamLedger[]>([]),
  usage = ref<TeamUsage | null>(null);
const holds = ref<
    {
      id: string;
      api_key_id: number;
      request_id: string;
      amount: number;
      created_at: string;
    }[]
  >([]),
  selectedHold = ref("");
const target = ref<AdminTeam | null>(null),
  action = ref(""),
  actionError = ref(""),
  password = ref(""),
  amount = ref(0),
  note = ref(""),
  memberID = ref(0),
  refID = ref("");
const actionTitle = computed(
  () =>
    (
      ({
        feature: "团队功能开关",
        status: "修改团队状态",
        balance: "调整团队余额",
        dissolve: "解散团队",
        remove: "移除团队成员",
        releaseHold: "核对并解除请求限制",
      }) as Record<string, string>
    )[action.value] || "",
);
const money = (v?: number) => `$${Number(v || 0).toFixed(4)}`;
const message = (err: unknown) =>
  (err as { message?: string })?.message || "操作失败";
async function load() {
  loading.value = true;
  error.value = "";
  try {
    const [flag, result] = await Promise.all([
      apiClient.get<{ enabled: boolean }>("/admin/teams/feature"),
      apiClient.get<{ items: AdminTeam[] }>("/admin/teams", {
        params: { page: page.value, page_size: 20, search: search.value },
      }),
    ]);
    enabled.value = flag.data.enabled;
    teams.value = result.data.items;
  } catch (err) {
    error.value = message(err);
  } finally {
    loading.value = false;
  }
}
async function showDetail(id: number) {
  try {
    const [d, l, u, h] = await Promise.all([
      apiClient.get<{ team: AdminTeam; members: TeamMember[] }>(
        `/admin/teams/${id}`,
      ),
      apiClient.get<{ items: TeamLedger[] }>(`/admin/teams/${id}/ledger`),
      apiClient.get<TeamUsage>(`/admin/teams/${id}/usage`),
      apiClient.get<typeof holds.value>(`/admin/teams/${id}/holds`),
    ]);
    holds.value = h.data;
    detail.value = d.data;
    ledger.value = l.data.items;
    usage.value = u.data;
  } catch (err) {
    app.showError(message(err));
  }
}
function open(kind: string, item?: AdminTeam, userID = 0) {
  action.value = kind;
  target.value = item || null;
  memberID.value = userID;
  password.value = "";
  amount.value = 0;
  note.value = "";
  actionError.value = "";
  refID.value = crypto.randomUUID();
}
function close() {
  if (!busy.value) {
    action.value = "";
    password.value = "";
  }
}
async function submit() {
  if (busy.value) return;
  busy.value = true;
  actionError.value = "";
  try {
    const id = target.value?.id;
    await stepUp.run(async () => {
      switch (action.value) {
        case "feature":
          await apiClient.put("/admin/teams/feature", {
            enabled: !enabled.value,
            password: password.value,
          });
          break;
        case "status":
          await apiClient.patch(`/admin/teams/${id}`, {
            status: target.value?.status === "active" ? "disabled" : "active",
            password: password.value,
          });
          break;
        case "balance":
          await apiClient.post(`/admin/teams/${id}/balance`, {
            amount: amount.value,
            note: note.value,
            ref_id: refID.value,
            password: password.value,
          });
          break;
        case "remove":
          await apiClient.delete(
            `/admin/teams/${id}/members/${memberID.value}`,
            { data: { password: password.value } },
          );
          break;
        case "releaseHold":
          await apiClient.post(
            `/admin/teams/${id}/holds/${selectedHold.value}/release`,
            { note: note.value, password: password.value },
          );
          break;
        case "dissolve":
          await apiClient.delete(`/admin/teams/${id}`, {
            data: { password: password.value },
          });
          detail.value = null;
          break;
      }
    });
    action.value = "";
    password.value = "";
    app.showSuccess("操作成功");
    await load();
    if (detail.value) await showDetail(detail.value.team.id);
  } catch (err) {
    actionError.value = message(err);
  } finally {
    busy.value = false;
  }
}
onMounted(load);
</script>
<style scoped>
.team-admin-table {
  @apply w-full text-left text-sm;
}
.team-admin-table th {
  @apply whitespace-nowrap bg-gray-50 px-4 py-3 font-medium text-gray-500 dark:bg-dark-800;
}
.team-admin-table td {
  @apply border-t border-gray-100 px-4 py-3 dark:border-dark-700;
}
</style>
