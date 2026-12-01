<template>
  <AppLayout>
    <div class="space-y-6">
      <header class="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 class="text-2xl font-semibold text-gray-900 dark:text-white">
            {{ team?.name || "团队协作" }}
          </h1>
          <p class="mt-1 text-sm text-gray-500">
            {{
              team?.description ||
              "与成员共享团队余额，独立管理密钥和消费额度。"
            }}
          </p>
        </div>
        <div class="flex gap-2">
          <button
            v-if="team"
            class="btn btn-secondary"
            @click="router.push('/teams')"
          >
            返回团队列表</button
          ><button class="btn btn-secondary" :disabled="loading" @click="load">
            刷新</button
          ><button
            v-if="enabled && !team"
            class="btn btn-primary"
            @click="open('create')"
          >
            创建团队
          </button>
        </div>
      </header>
      <div
        v-if="error"
        role="alert"
        class="rounded-lg border border-red-200 bg-red-50 p-4 text-red-700 dark:bg-red-950/20"
      >
        {{ error }} <button class="underline" @click="load">重试</button>
      </div>
      <div v-if="loading" role="status" class="py-12 text-center text-gray-500">
        加载中…
      </div>
      <template v-else-if="!enabled"
        ><div class="card bg-white text-gray-900 dark:bg-dark-800 dark:text-gray-100 p-8 text-center text-gray-500">
          团队协作暂未开放。
        </div></template
      >
      <template v-else-if="!team">
        <section v-if="mine.length" class="card bg-white text-gray-900 dark:bg-dark-800 dark:text-gray-100 p-5">
          <h2 class="mb-3 font-semibold">待处理邀请</h2>
          <div
            v-for="invite in mine"
            :key="invite.id"
            class="flex items-center justify-between gap-3 border-t border-gray-100 py-3 dark:border-dark-700"
          >
            <span>{{ invite.team_name }} · {{ roleName(invite.role) }}</span>
            <div class="flex gap-2">
              <button
                class="btn btn-primary"
                :disabled="busy"
                @click="act(`/invitations/${invite.id}/accept`)"
              >
                接受</button
              ><button
                class="btn btn-secondary"
                :disabled="busy"
                @click="act(`/invitations/${invite.id}/decline`)"
              >
                拒绝
              </button>
            </div>
          </div>
        </section>
        <div v-if="!teams.length" class="card bg-white text-gray-900 dark:bg-dark-800 dark:text-gray-100 p-12 text-center text-gray-500">
          还没有团队。创建团队或接受邀请后即可开始。
        </div>
        <div class="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
          <RouterLink
            v-for="item in teams"
            :key="item.id"
            :to="`/teams/${item.id}`"
            class="card bg-white text-gray-900 dark:bg-dark-800 dark:text-gray-100 space-y-3 p-5 transition-colors hover:border-primary-400"
            ><div class="flex justify-between gap-2">
              <h2 class="font-semibold">{{ item.name }}</h2>
              <span class="text-sm text-gray-500">{{
                roleName(item.my_role)
              }}</span>
            </div>
            <p class="truncate text-sm text-gray-500">
              {{ item.description || "暂无描述" }}
            </p>
            <div class="flex justify-between text-sm">
              <span>{{ item.member_count }} 位成员</span
              ><span>{{
                item.balance == null
                  ? `已用额度 ${money(item.my_quota_used)}`
                  : `团队余额 ${money(item.balance)}`
              }}</span>
            </div>
            <span v-if="item.status !== 'active'" class="text-sm text-amber-600"
              >已停用</span
            ></RouterLink
          >
        </div>
      </template>
      <template v-else>
        <div
          v-if="team.status !== 'active'"
          role="status"
          class="rounded-lg bg-amber-50 p-4 text-amber-700 dark:bg-amber-950/20"
        >
          团队已停用，无法使用团队密钥。
        </div>
        <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          <div class="card bg-white text-gray-900 dark:bg-dark-800 dark:text-gray-100 p-5">
            <p class="text-sm text-gray-500">
              {{ manager ? "团队余额" : "我的累计额度" }}
            </p>
            <p class="mt-2 text-2xl font-semibold">
              {{ manager ? money(team.balance) : quota(team.my_quota_limit) }}
            </p>
          </div>
          <div class="card bg-white text-gray-900 dark:bg-dark-800 dark:text-gray-100 p-5">
            <p class="text-sm text-gray-500">我的已用额度</p>
            <p class="mt-2 text-2xl font-semibold">
              {{ money(team.my_quota_used) }}
            </p>
          </div>
          <div class="card bg-white text-gray-900 dark:bg-dark-800 dark:text-gray-100 p-5">
            <p class="text-sm text-gray-500">成员</p>
            <p class="mt-2 text-2xl font-semibold">
              {{ team.member_count }} / {{ team.max_members }}
            </p>
          </div>
          <div class="card bg-white text-gray-900 dark:bg-dark-800 dark:text-gray-100 p-5">
            <p class="text-sm text-gray-500">近 30 天消费</p>
            <p class="mt-2 text-2xl font-semibold">
              {{ money(usage?.actual_cost) }}
            </p>
          </div>
        </div>
        <nav
          class="flex gap-1 overflow-x-auto border-b border-gray-200 dark:border-dark-700"
          aria-label="团队功能"
        >
          <button
            v-for="item in tabs"
            :key="item.id"
            class="whitespace-nowrap border-b-2 px-4 py-3 text-sm"
            :class="
              tab === item.id
                ? 'border-primary-500 text-primary-600'
                : 'border-transparent text-gray-500'
            "
            :aria-current="tab === item.id ? 'page' : undefined"
            @click="selectTab(item.id)"
          >
            {{ item.label }}
          </button>
        </nav>
        <section v-if="tab === 'members'" class="card bg-white text-gray-900 dark:bg-dark-800 dark:text-gray-100 overflow-hidden">
          <div class="flex items-center justify-between p-4">
            <h2 class="font-semibold">团队成员</h2>
            <button
              v-if="manager"
              class="btn btn-primary"
              @click="open('invite')"
            >
              邀请成员
            </button>
          </div>
          <div class="overflow-x-auto">
            <table class="team-table">
              <thead>
                <tr>
                  <th>成员</th>
                  <th>角色</th>
                  <th>状态</th>
                  <th>已用 / 累计额度</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="member in members" :key="member.user_id">
                  <td>
                    {{ member.username || member.email || member.user_id }}
                  </td>
                  <td>{{ roleName(member.role) }}</td>
                  <td>{{ member.status === "active" ? "正常" : "已暂停" }}</td>
                  <td>
                    {{
                      member.quota_used == null
                        ? "—"
                        : `${money(member.quota_used)} / ${quota(member.quota_limit)}`
                    }}
                  </td>
                  <td>
                    <div v-if="canManage(member)" class="flex gap-3">
                      <button
                        class="text-primary-600"
                        @click="open('member', member)"
                      >
                        编辑</button
                      ><button
                        class="text-primary-600"
                        @click="open('reset', member)"
                      >
                        重置额度</button
                      ><button
                        class="text-red-600"
                        @click="open('remove', member)"
                      >
                        移除
                      </button>
                    </div>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>
        <section v-if="tab === 'keys'" class="card bg-white text-gray-900 dark:bg-dark-800 dark:text-gray-100 overflow-hidden">
          <div class="flex items-center justify-between p-4">
            <div>
              <h2 class="font-semibold">团队 API Key</h2>
              <p class="mt-1 text-xs text-gray-500">
                仅扣团队余额，使用分组价格；密钥只在创建时显示一次。
              </p>
            </div>
            <button
              v-if="manager || team.allow_member_key_creation"
              class="btn btn-primary"
              @click="open('key')"
            >
              创建密钥
            </button>
          </div>
          <div class="overflow-x-auto">
            <table class="team-table">
              <thead>
                <tr>
                  <th>名称</th>
                  <th>成员 ID</th>
                  <th>状态</th>
                  <th>已用 / 密钥额度</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="key in keys" :key="key.id">
                  <td>{{ key.name }}</td>
                  <td>{{ key.user_id }}</td>
                  <td>{{ key.status }}</td>
                  <td>{{ money(key.quota_used) }} / {{ quota(key.quota) }}</td>
                  <td>
                    <div class="flex gap-3">
                      <button
                        class="text-primary-600"
                        @click="open('editKey', key)"
                      >
                        编辑</button
                      ><button
                        class="text-red-600"
                        @click="open('deleteKey', key)"
                      >
                        删除
                      </button>
                    </div>
                  </td>
                </tr>
                <tr v-if="!keys.length">
                  <td colspan="5" class="text-center text-gray-500">
                    暂无密钥
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>
        <section v-if="tab === 'wallet'" class="space-y-4">
          <div
            class="card bg-white text-gray-900 dark:bg-dark-800 dark:text-gray-100 flex flex-wrap items-center justify-between gap-4 p-5"
          >
            <div>
              <h2 class="font-semibold">钱包流水</h2>
              <p class="mt-1 text-sm text-gray-500">
                转入和转出均为站内余额划转。在途请求或冻结任务完成前无法转出。
              </p>
            </div>
            <div class="flex gap-2">
              <button
                v-if="manager"
                class="btn btn-primary"
                @click="open('deposit')"
              >
                从本人余额转入</button
              ><button
                v-if="owner"
                class="btn btn-secondary"
                @click="open('withdraw')"
              >
                转回本人余额
              </button>
            </div>
          </div>
          <div class="card bg-white text-gray-900 dark:bg-dark-800 dark:text-gray-100 overflow-x-auto">
            <table class="team-table">
              <thead>
                <tr>
                  <th>时间</th>
                  <th>操作</th>
                  <th>金额</th>
                  <th>操作后余额</th>
                  <th>备注</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="entry in ledger" :key="entry.id">
                  <td>{{ new Date(entry.created_at).toLocaleString() }}</td>
                  <td>{{ ledgerAction(entry.action) }}</td>
                  <td>{{ money(entry.amount) }}</td>
                  <td>{{ money(entry.team_balance_after) }}</td>
                  <td>{{ entry.note }}</td>
                </tr>
                <tr v-if="!ledger.length">
                  <td colspan="5" class="text-center text-gray-500">
                    暂无流水
                  </td>
                </tr>
              </tbody>
            </table>
            <div class="flex justify-end gap-3 p-4">
              <button
                :disabled="ledgerPage <= 1 || busy"
                @click="loadLedger(ledgerPage - 1)"
              >
                上一页</button
              ><span>{{ ledgerPage }}</span
              ><button
                :disabled="ledger.length < 20 || busy"
                @click="loadLedger(ledgerPage + 1)"
              >
                下一页
              </button>
            </div>
          </div>
        </section>
        <section v-if="tab === 'usage'" class="card bg-white text-gray-900 dark:bg-dark-800 dark:text-gray-100 overflow-x-auto">
          <div class="p-4">
            <h2 class="font-semibold">近 30 天成员消费</h2>
            <p class="mt-1 text-sm text-gray-500">
              {{
                manager
                  ? "团队消费与个人账单分开统计，不计入个人消费返利。"
                  : "仅展示你本人的团队消费。"
              }}
            </p>
          </div>
          <table class="team-table">
            <thead>
              <tr>
                <th>成员</th>
                <th>请求数</th>
                <th>消费</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="item in usage?.members || []" :key="item.user_id">
                <td>{{ item.username || item.user_id }}</td>
                <td>{{ item.requests }}</td>
                <td>{{ money(item.actual_cost) }}</td>
              </tr>
            </tbody>
          </table>
        </section>
        <section v-if="tab === 'usage'" class="card bg-white text-gray-900 dark:bg-dark-800 dark:text-gray-100 overflow-hidden">
          <h2 class="p-4 font-semibold">请求明细</h2>
          <div class="overflow-x-auto">
            <table class="team-table">
              <thead>
                <tr>
                  <th>时间</th>
                  <th>成员 ID</th>
                  <th>模型</th>
                  <th>输入 / 输出 Token</th>
                  <th>消费</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="row in records" :key="row.id">
                  <td>{{ new Date(row.created_at).toLocaleString() }}</td>
                  <td>{{ row.user_id }}</td>
                  <td>{{ row.model }}</td>
                  <td>{{ row.input_tokens }} / {{ row.output_tokens }}</td>
                  <td>{{ money(row.actual_cost) }}</td>
                </tr>
                <tr v-if="!records.length">
                  <td colspan="5" class="text-center text-gray-500">
                    暂无消费记录
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <div class="flex items-center justify-end gap-3 p-4">
            <span class="text-sm text-gray-500"
              >共 {{ recordsTotal }} 条 · 第 {{ recordsPage }} 页</span
            ><button
              class="btn btn-secondary"
              :disabled="busy || recordsPage <= 1"
              @click="loadRecords(recordsPage - 1)"
            >
              上一页</button
            ><button
              class="btn btn-secondary"
              :disabled="busy || recordsPage * 20 >= recordsTotal"
              @click="loadRecords(recordsPage + 1)"
            >
              下一页
            </button>
          </div>
        </section>
        <section
          v-if="tab === 'invitations' && manager"
          class="card bg-white text-gray-900 dark:bg-dark-800 dark:text-gray-100 overflow-x-auto"
        >
          <div class="flex items-center justify-between p-4">
            <h2 class="font-semibold">邀请管理</h2>
            <button class="btn btn-primary" @click="open('invite')">
              创建邀请
            </button>
          </div>
          <table class="team-table">
            <thead>
              <tr>
                <th>类型</th>
                <th>角色</th>
                <th>使用次数</th>
                <th>到期</th>
                <th>状态</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="invite in invitations" :key="invite.id">
                <td>
                  {{ invite.invite_type === "link" ? "邀请链接" : "定向邀请" }}
                </td>
                <td>{{ roleName(invite.role) }}</td>
                <td>{{ invite.used_count }} / {{ invite.max_uses }}</td>
                <td>{{ new Date(invite.expires_at).toLocaleString() }}</td>
                <td>{{ invite.status }}</td>
                <td>
                  <button
                    v-if="invite.status === 'pending'"
                    class="text-red-600"
                    @click="open('revoke', invite)"
                  >
                    撤销
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
        </section>
        <section v-if="tab === 'settings'" class="card bg-white text-gray-900 dark:bg-dark-800 dark:text-gray-100 space-y-5 p-5">
          <template v-if="manager"
            ><h2 class="font-semibold">团队设置</h2>
            <p class="text-sm text-gray-500">
              预算按 24 小时 / 30 天窗口计算。0 表示不限额，成员额度为累计额度。
            </p>
            <button class="btn btn-secondary" @click="open('settings')">
              编辑设置
            </button></template
          >
          <div class="border-t border-gray-200 pt-5 dark:border-dark-700">
            <template v-if="owner"
              ><button class="btn btn-secondary mr-3" @click="open('transfer')">
                转让所有权</button
              ><button class="btn btn-danger" @click="open('dissolve')">
                解散团队
              </button></template
            ><button v-else class="btn btn-danger" @click="open('leave')">
              退出团队
            </button>
          </div>
        </section>
      </template>
    </div>
    <BaseDialog :show="dialog !== ''" :title="dialogTitle" @close="closeDialog">
      <form id="team-action" class="space-y-4" @submit.prevent="submit">
        <p v-if="destructive" class="text-sm text-red-600">{{ confirmText }}</p>
        <label
          v-if="['create', 'settings', 'key', 'editKey'].includes(dialog)"
          class="team-field"
          >名称<input
            v-model="form.name"
            class="input"
            required
            maxlength="100"
        /></label>
        <label v-if="['create', 'settings'].includes(dialog)" class="team-field"
          >描述<textarea
            v-model="form.description"
            class="input"
            maxlength="1000"
          />
        </label>
        <template v-if="dialog === 'settings'"
          ><label class="team-field"
            >成员上限<input
              v-model.number="form.max_members"
              class="input"
              type="number"
              min="1"
              max="10000"
              required /></label
          ><label class="team-field"
            >密钥上限<input
              v-model.number="form.max_api_keys"
              class="input"
              type="number"
              min="1"
              max="10000"
              required /></label
          ><label class="team-field"
            >24 小时预算（USD）<input
              v-model.number="form.daily_limit_usd"
              class="input"
              type="number"
              min="0"
              step="0.00000001" /></label
          ><label class="team-field"
            >30 天预算（USD）<input
              v-model.number="form.monthly_limit_usd"
              class="input"
              type="number"
              min="0"
              step="0.00000001" /></label
          ><label class="flex gap-2"
            ><input
              v-model="form.allow_member_key_creation"
              type="checkbox"
            />允许普通成员创建密钥</label
          ></template
        >
        <template v-if="dialog === 'invite'"
          ><label class="team-field"
            >邀请类型<select v-model="form.invite_type" class="input">
              <option value="link">链接邀请</option>
              <option value="direct">定向邮箱邀请</option>
            </select></label
          ><label v-if="form.invite_type === 'direct'" class="team-field"
            >邮箱<input
              v-model="form.email"
              class="input"
              type="email"
              required /></label
          ><label v-else class="team-field"
            >最多使用次数<input
              v-model.number="form.max_uses"
              class="input"
              type="number"
              min="1"
              max="1000"
              required /></label
          ><label class="team-field"
            >有效时长（小时）<input
              v-model.number="form.hours"
              class="input"
              type="number"
              min="1"
              max="720"
              required /></label
        ></template>
        <label
          v-if="['member', 'invite'].includes(dialog) && owner"
          class="team-field"
          >角色<select v-model="form.role" class="input">
            <option value="member">成员</option>
            <option value="admin">管理员</option>
          </select></label
        >
        <label v-if="['member', 'editKey'].includes(dialog)" class="team-field"
          >状态<select v-model="form.status" class="input">
            <option value="active">正常</option>
            <option :value="dialog === 'member' ? 'suspended' : 'disabled'">
              停用
            </option>
          </select></label
        >
        <label
          v-if="['member', 'key', 'editKey'].includes(dialog)"
          class="team-field"
          >{{ dialog === "member" ? "成员累计额度" : "密钥额度" }}（USD，0
          不限）<input
            v-model.number="form.quota"
            class="input"
            type="number"
            min="0"
            step="0.00000001"
            required
        /></label>
        <label v-if="dialog === 'key'" class="team-field"
          >分组<select v-model.number="form.group_id" class="input" required>
            <option :value="0" disabled>请选择标准分组</option>
            <option v-for="group in groups" :key="group.id" :value="group.id">
              {{ group.name }} · {{ group.rate_multiplier }} 倍
            </option></select
          ><span class="text-xs text-gray-500"
            >团队不共享个人订阅和个人专属价格。</span
          ></label
        >
        <template v-if="['deposit', 'withdraw'].includes(dialog)"
          ><label class="team-field"
            >金额（USD）<input
              v-model.number="form.amount"
              class="input"
              type="number"
              min="0.00000001"
              step="0.00000001"
              max="1000000000"
              required /></label
          ><label class="team-field"
            >备注<input
              v-model="form.note"
              class="input"
              maxlength="500" /></label
        ></template>
        <label v-if="dialog === 'transfer'" class="team-field"
          >新所有者<select v-model.number="form.target" class="input" required>
            <option :value="0" disabled>请选择成员</option>
            <option
              v-for="member in members.filter(
                (m) => m.role !== 'owner' && m.status === 'active',
              )"
              :key="member.user_id"
              :value="member.user_id"
            >
              {{ member.username || member.user_id }}
            </option>
          </select></label
        >
        <label
          v-if="['withdraw', 'transfer', 'dissolve'].includes(dialog)"
          class="team-field"
          >登录密码<input
            v-model="form.password"
            class="input"
            type="password"
            autocomplete="current-password"
          /><span class="text-xs text-gray-500"
            >已开启二次验证时，将使用当前会话的二次验证。</span
          ></label
        >
        <p v-if="dialogError" class="text-sm text-red-600" role="alert">
          {{ dialogError }}
        </p>
      </form>
      <template #footer
        ><button
          class="btn btn-secondary"
          :disabled="busy"
          @click="closeDialog"
        >
          取消</button
        ><button
          class="btn"
          :class="destructive ? 'btn-danger' : 'btn-primary'"
          form="team-action"
          type="submit"
          :disabled="busy"
        >
          {{ busy ? "处理中…" : "确认" }}
        </button></template
      >
    </BaseDialog>
    <BaseDialog
      :show="!!secret"
      :title="secretKind === 'key' ? '团队密钥已创建' : '邀请已创建'"
      @close="secret = ''"
      ><p class="mb-3 text-sm text-gray-500">
        {{
          secretKind === "key"
            ? "请立即保存密钥，关闭后无法再次查看。"
            : "将链接发送给需要加入团队的人。"
        }}
      </p>
      <textarea
        :value="secret"
        class="input min-h-24 font-mono"
        readonly
        aria-label="新建的密钥或邀请链接"
      /><template #footer
        ><button class="btn btn-primary" @click="copySecret">复制</button
        ><button class="btn btn-secondary" @click="secret = ''">
          关闭
        </button></template
      ></BaseDialog
    >
    <TotpStepUpDialog :controller="stepUp" />
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import AppLayout from "@/components/layout/AppLayout.vue";
import BaseDialog from "@/components/common/BaseDialog.vue";
import TotpStepUpDialog from "@/components/auth/TotpStepUpDialog.vue";
import { useStepUp } from "@/composables/useStepUp";
import { useAppStore } from "@/stores/app";
import { userGroupsAPI } from "@/api/groups";
import {
  teamsAPI,
  type Team,
  type TeamMember,
  type TeamKey,
  type TeamInvitation,
  type TeamLedger,
  type TeamUsage,
  type TeamUsageRecord,
  type TeamRole,
} from "@/api/teams";
import type { Group } from "@/types";
const route = useRoute(),
  router = useRouter(),
  app = useAppStore(),
  stepUp = useStepUp();
const enabled = ref(false),
  loading = ref(true),
  busy = ref(false),
  error = ref(""),
  dialogError = ref("");
const teams = ref<Team[]>([]),
  team = ref<Team | null>(null),
  members = ref<TeamMember[]>([]),
  keys = ref<TeamKey[]>([]);
const mine = ref<TeamInvitation[]>([]),
  invitations = ref<TeamInvitation[]>([]),
  ledger = ref<TeamLedger[]>([]),
  usage = ref<TeamUsage | null>(null);
const records = ref<TeamUsageRecord[]>([]),
  recordsPage = ref(1),
  recordsTotal = ref(0);
const groups = ref<Group[]>([]),
  ledgerPage = ref(1),
  tab = ref("members"),
  dialog = ref(""),
  target = ref<{ id?: number; user_id?: number }>({});
const secret = ref(""),
  secretKind = ref("key");
const owner = computed(() => team.value?.my_role === "owner"),
  manager = computed(() => owner.value || team.value?.my_role === "admin");
const tabs = computed(() => [
  { id: "members", label: "成员" },
  { id: "keys", label: "API Key" },
  { id: "usage", label: "消费统计" },
  ...(manager.value
    ? [
        { id: "wallet", label: "钱包" },
        { id: "invitations", label: "邀请" },
      ]
    : []),
  { id: "settings", label: "设置" },
]);
const form = reactive({
  name: "",
  description: "",
  role: "member",
  status: "active",
  quota: 0,
  invite_type: "link",
  email: "",
  max_uses: 1,
  hours: 168,
  amount: 0,
  note: "",
  password: "",
  group_id: 0,
  target: 0,
  max_members: 20,
  max_api_keys: 50,
  allow_member_key_creation: true,
  daily_limit_usd: 0,
  monthly_limit_usd: 0,
  ref_id: "",
});
const titles: Record<string, string> = {
  create: "创建团队",
  settings: "团队设置",
  invite: "邀请成员",
  member: "编辑成员",
  key: "创建团队密钥",
  editKey: "编辑密钥",
  deposit: "转入团队",
  withdraw: "转出团队",
  transfer: "转让所有权",
  dissolve: "解散团队",
  leave: "退出团队",
  remove: "移除成员",
  reset: "重置成员额度",
  revoke: "撤销邀请",
  deleteKey: "删除密钥",
};
const dialogTitle = computed(() => titles[dialog.value] || "");
const destructive = computed(() =>
  [
    "dissolve",
    "leave",
    "remove",
    "reset",
    "revoke",
    "deleteKey",
    "transfer",
  ].includes(dialog.value),
);
const confirmText = computed(() =>
  dialog.value === "dissolve"
    ? "团队将被解散，剩余余额退回所有者。存在在途消费时会拒绝解散。"
    : "确认执行此操作？相关成员或密钥的后续调用可能被停止。",
);
const ledgerAction = (value: string) =>
  (
    ({
      deposit: "转入",
      withdraw: "转出",
      admin_adjust: "管理员调整",
      hold_release: "异常请求核对",
    }) as Record<string, string>
  )[value] || value;
const money = (value?: number) => `$${Number(value || 0).toFixed(4)}`;
const quota = (value?: number) => (value ? money(value) : "不限额");
const roleName = (role: TeamRole) =>
  ({ owner: "所有者", admin: "管理员", member: "成员" })[role];
function message(err: unknown) {
  return err instanceof Error
    ? err.message
    : (err as { message?: string })?.message || "操作失败，请重试";
}
function canManage(member: TeamMember) {
  return (
    manager.value &&
    (owner.value ? member.role !== "owner" : member.role === "member")
  );
}
let generation = 0;
async function load() {
  const current = ++generation;
  loading.value = true;
  error.value = "";
  try {
    const isEnabled = await teamsAPI.enabled();
    if (current !== generation) return;
    enabled.value = isEnabled;
    if (!isEnabled) {
      team.value = null;
      return;
    }
    const id = Number(route.params.id);
    if (!id) {
      const result = await Promise.all([teamsAPI.list(), teamsAPI.mine()]);
      if (current !== generation) return;
      team.value = null;
      [teams.value, mine.value] = result;
    } else {
      const detail = await teamsAPI.get(id);
      const result = await Promise.all([
        teamsAPI.members(id),
        teamsAPI.keys(id),
        teamsAPI.usage(id),
      ]);
      if (current !== generation) return;
      team.value = detail;
      [members.value, keys.value, usage.value] = result;
      if (!tabs.value.some((t) => t.id === tab.value)) tab.value = "members";
      await loadTab(id, current);
    }
  } catch (err) {
    if (current === generation) {
      error.value = message(err);
      team.value = null;
    }
  } finally {
    if (current === generation) loading.value = false;
  }
}
async function loadTab(id: number, current = generation) {
  try {
    if (tab.value === "usage") await loadRecords(1);
    if (tab.value === "wallet" && manager.value) {
      const result = await teamsAPI.ledger(id);
      if (current === generation) {
        ledger.value = result.items;
        ledgerPage.value = 1;
      }
    }
    if (tab.value === "invitations" && manager.value) {
      const result = await teamsAPI.invitations(id);
      if (current === generation) invitations.value = result;
    }
  } catch (err) {
    if (current === generation) app.showError(message(err));
  }
}
function selectTab(value: string) {
  tab.value = value;
  if (team.value) void loadTab(team.value.id);
}
async function loadRecords(page: number) {
  if (!team.value) return;
  const current = generation,
    id = team.value.id;
  busy.value = true;
  try {
    const result = await teamsAPI.records(id, page);
    if (current === generation) {
      records.value = result.items;
      recordsTotal.value = result.total;
      recordsPage.value = page;
    }
  } catch (err) {
    if (current === generation) app.showError(message(err));
  } finally {
    if (current === generation) busy.value = false;
  }
}
async function loadLedger(page: number) {
  if (!team.value) return;
  busy.value = true;
  try {
    const current = generation;
    const result = await teamsAPI.ledger(team.value.id, page);
    if (current !== generation) return;
    ledger.value = result.items;
    ledgerPage.value = page;
  } catch (err) {
    app.showError(message(err));
  } finally {
    busy.value = false;
  }
}
function open(kind: string, item?: TeamMember | TeamKey | TeamInvitation) {
  dialog.value = kind;
  target.value = item || {};
  dialogError.value = "";
  form.password = "";
  form.ref_id = crypto.randomUUID();
  form.name = "";
  form.description = "";
  form.group_id = 0;
  form.quota = 0;
  form.status = "active";
  form.role = "member";
  form.target = 0;
  form.amount = 0;
  form.note = "";
  form.email = "";
  if (kind === "member" && item && "quota_limit" in item) {
    form.role = item.role;
    form.status = item.status;
    form.quota = item.quota_limit || 0;
  }
  if (kind === "editKey" && item && "quota" in item) {
    form.name = item.name;
    form.quota = item.quota;
    form.status = item.status;
  }
  if (kind === "settings" && team.value)
    Object.assign(form, {
      name: team.value.name,
      description: team.value.description,
      max_members: team.value.max_members,
      max_api_keys: team.value.max_api_keys,
      allow_member_key_creation: team.value.allow_member_key_creation,
      daily_limit_usd: team.value.daily_limit_usd || 0,
      monthly_limit_usd: team.value.monthly_limit_usd || 0,
    });
  if (kind === "key")
    void userGroupsAPI
      .getAvailable()
      .then((items) => {
        groups.value = items.filter(
          (g) => g.subscription_type !== "subscription",
        );
      })
      .catch((err) => {
        dialogError.value = message(err);
      });
}
function closeDialog() {
  if (!busy.value) {
    dialog.value = "";
    form.password = "";
  }
}
async function act(path: string) {
  busy.value = true;
  try {
    await teamsAPI.mutate("post", path);
    await load();
  } catch (err) {
    app.showError(message(err));
  } finally {
    busy.value = false;
  }
}
async function submit() {
 const current=generation;
  if (busy.value) return;
  busy.value = true;
  dialogError.value = "";
  const id = team.value?.id,
    kind = dialog.value;
  try {
    let result: { key?: string; token?: string } | undefined;
    const update = (
      method: "post" | "patch" | "delete",
      path: string,
      payload: unknown = {},
    ) => teamsAPI.mutate(method, path, payload);
    const sensitive = (
      method: "post" | "delete",
      path: string,
      payload: Record<string, unknown> = {},
    ) =>
      stepUp.run(() =>
        update(method, path, { ...payload, password: form.password }),
      );
    switch (kind) {
      case "create":
        await update("post", "", {
          name: form.name,
          description: form.description,
        });
        break;
      case "settings":
        await update("patch", `/${id}`, {
          name: form.name,
          description: form.description,
          max_members: form.max_members,
          max_api_keys: form.max_api_keys,
          allow_member_key_creation: form.allow_member_key_creation,
          daily_limit_usd: form.daily_limit_usd,
          monthly_limit_usd: form.monthly_limit_usd,
        });
        break;
      case "invite":
        result = await update("post", `/${id}/invitations`, {
          invite_type: form.invite_type,
          invitee_email: form.email,
          max_uses: form.max_uses,
          expires_in_hours: form.hours,
          role: owner.value ? form.role : "member",
        });
        break;
      case "member":
        await update("patch", `/${id}/members/${target.value.user_id}`, {
          ...(owner.value ? { role: form.role } : {}),
          status: form.status,
          quota_limit: form.quota,
        });
        break;
      case "reset":
        await update(
          "post",
          `/${id}/members/${target.value.user_id}/reset-quota`,
        );
        break;
      case "remove":
        await update("delete", `/${id}/members/${target.value.user_id}`);
        break;
      case "revoke":
        await update("delete", `/${id}/invitations/${target.value.id}`);
        break;
      case "key":
        if (!form.group_id) throw new Error("请选择标准分组");
        result = await update("post", `/${id}/api-keys`, {
          name: form.name,
          group_id: form.group_id,
          quota: form.quota,
        });
        break;
      case "editKey":
        await update("patch", `/${id}/api-keys/${target.value.id}`, {
          name: form.name,
          quota: form.quota,
          status: form.status,
        });
        break;
      case "deleteKey":
        await update("delete", `/${id}/api-keys/${target.value.id}`);
        break;
      case "deposit":
        await update("post", `/${id}/wallet/deposit`, {
          amount: form.amount,
          note: form.note,
          ref_id: form.ref_id,
        });
        break;
      case "withdraw":
        await sensitive("post", `/${id}/wallet/withdraw`, {
          amount: form.amount,
          note: form.note,
          ref_id: form.ref_id,
        });
        break;
      case "transfer":
        if (!form.target) throw new Error("请选择新所有者");
        await sensitive("post", `/${id}/transfer-ownership`, {
          target_user_id: form.target,
        });
        break;
      case "dissolve":
        await sensitive("delete", `/${id}`);
        await router.push("/teams");
        break;
      case "leave":
        await update("post", `/${id}/leave`);
        await router.push("/teams");
        break;
    }
    if(current!==generation)return;
    if (result?.key) {
      secretKind.value = "key";
      secret.value = result.key;
    }
    if (result?.token) {
      secretKind.value = "invite";
      secret.value = `${location.origin}/teams/invite/${encodeURIComponent(result.token)}`;
    }
    dialog.value = "";
    form.password = "";
    app.showSuccess("操作成功");
    await load();
  } catch (err) {
    dialogError.value = message(err);
  } finally {
    busy.value = false;
  }
}
async function copySecret() {
  try {
    await navigator.clipboard.writeText(secret.value);
    app.showSuccess("已复制");
  } catch {
    app.showError("复制失败，请手动复制");
  }
}
watch(
  () => route.params.id,
  () => {
    dialog.value = "";
    secret.value = "";
    form.password="";
    busy.value=false;
    records.value=[];
    void load();
  },
  { immediate: true },
);
onBeforeUnmount(() => {
  generation++;
  secret.value = "";
  form.password = "";
});
</script>

<style scoped>
.team-table {
  @apply w-full text-left text-sm;
}
.team-table th {
  @apply whitespace-nowrap bg-gray-50 px-4 py-3 font-medium text-gray-500 dark:bg-dark-800;
}
.team-table td {
  @apply border-t border-gray-100 px-4 py-3 dark:border-dark-700;
}
.team-field {
  @apply flex flex-col gap-2 text-sm font-medium;
}
</style>
