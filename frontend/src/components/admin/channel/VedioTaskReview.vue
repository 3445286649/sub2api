<template>
  <div>
    <TotpStepUpDialog :controller="stepUp" />
    <button class="btn btn-secondary" @click="open = true; load()">媒体任务核查</button>
    <BaseDialog :show="open" title="媒体任务核查" width="wide" @close="open = false">
      <p class="mb-4 text-sm text-gray-500">仅列出待核查任务（最多 100 条）。请先核对原任务。恢复查询不会再次提交生成；结束未完成项后，按成功交付的数量结算并退回剩余预留金额。</p>
      <p v-if="error" role="alert" class="mb-3 text-sm text-red-500">{{ error }}</p>
      <button class="btn btn-secondary mb-3" :disabled="busy" @click="load">刷新</button>
      <p v-if="!tasks.length && !busy" class="text-sm text-gray-500">没有待核查的媒体任务。</p>
      <div v-for="task in tasks" :key="task.id" class="mb-3 space-y-2 rounded-lg border border-gray-200 p-3 dark:border-dark-600">
        <p class="break-all text-sm font-medium">{{ task.id }} · {{ task.model }} · {{ task.status }}</p>
        <p class="text-xs text-gray-500">用户 {{ task.user_id }} · 账号 {{ task.account_id }} · 预留 ${{ task.quote.amount }} · {{ task.error_code }}</p>
        <p class="break-all text-xs text-gray-500">原任务编号：{{ task.upstream_task_ids.join(', ') || '尚未确认' }}</p>
        <label class="block text-xs">恢复任务编号（仅在缺失时填写，每行一个）<textarea v-model="recovery[task.id]" class="input mt-1" rows="2" /></label>
        <div class="flex flex-wrap gap-2">
          <button class="btn btn-secondary" :disabled="busy" @click="resolve(task, 'resume')">恢复查询</button>
          <button class="btn btn-secondary text-red-600" :disabled="busy" @click="resolve(task, 'settle')">结束未完成项并结算</button>
        </div>
      </div>
    </BaseDialog>
  </div>
</template>
<script setup lang="ts">
import { ref } from 'vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import apiClient from '@/api/client'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import { useStepUp } from '@/composables/useStepUp'
const stepUp = useStepUp()
interface Task { id: string; model: string; status: string; user_id: number; account_id: number; error_code: string; upstream_task_ids: string[]; quote: { amount: number } }
const open = ref(false)
const busy = ref(false)
const error = ref('')
const tasks = ref<Task[]>([])
const recovery = ref<Record<string, string>>({})
async function load() {
  busy.value = true; error.value = ''
  try { tasks.value = (await apiClient.get<{ tasks: Task[] }>('/admin/vedio/tasks/review')).data.tasks }
  catch { error.value = '无法读取任务，请稍后重试。' }
  finally { busy.value = false }
}
async function resolve(task: Task, action: 'resume' | 'settle') {
  if (!window.confirm(action === 'resume' ? '已核对原任务，确认恢复查询？此操作不会重新生成。' : '确认已核查未完成项？将终止这些项，保留已交付结果并按成功数量结算。')) return
  busy.value = true; error.value = ''
  try {
    await stepUp.run(() => apiClient.post(`/admin/vedio/tasks/${encodeURIComponent(task.id)}/resolve`, { action, task_ids: (recovery.value[task.id] || '').split(/[\n,]+/).map(x => x.trim()).filter(Boolean), confirmed: true }))
    await load()
  } catch { error.value = '处理失败，请刷新检查任务状态或完成管理员安全验证后重试。' }
  finally { busy.value = false }
}
</script>
