<template>
  <div class="min-w-0 space-y-4 text-sm">
    <p>此分组支持视频、图片与音乐生成。先在模型广场查看售价，使用相同参数查询报价后再提交；提交返回任务编号，之后每隔 8 秒查询一次。</p>
    <dl class="grid grid-cols-1 gap-2 rounded-lg bg-fuchsia-50 p-3 dark:bg-fuchsia-950/30 [&_code]:whitespace-normal [&_code]:break-all">
      <div><dt class="font-medium">模型与参数</dt><dd><code>GET {{ base }}/models</code></dd></div>
      <div><dt class="font-medium">报价</dt><dd><code>POST {{ base }}/media/quote</code></dd></div>
      <div><dt class="font-medium">提交生成</dt><dd><code>POST {{ base }}/videos</code>、<code>/images/generations</code>、<code>/music/generations</code></dd></div>
      <div><dt class="font-medium">查询结果</dt><dd><code>GET {{ base }}/media/tasks/{id}</code></dd></div>
    </dl>
    <p>所有请求使用 <code>Authorization: Bearer &lt;你的 API Key&gt;</code>。同一任务重试提交时，请保持 <code>Idempotency-Key</code> 和请求参数一致。</p>
    <pre class="max-w-full overflow-x-auto rounded-lg bg-gray-100 p-3 text-xs dark:bg-dark-800">{{ example }}</pre>
    <p>视频、图片与音乐均使用余额预留，失败项退回预留金额。音乐一次返回两首结果，按各自交付情况结算。任务为 <code>uncertain</code> 或 <code>manual_required</code> 时，请保留本站任务编号联系支持，避免重复生成。</p>
  </div>
</template>
<script setup lang="ts">
import { computed } from 'vue'
const props = defineProps<{ baseUrl: string }>()
const base = computed(() => `${(props.baseUrl || window.location.origin).replace(/\/v1\/?$/, '').replace(/\/+$/, '')}/v1`)
const example = computed(() => `# 视频请求示例；报价和生成使用同一个 JSON 请求体\nPOST ${base.value}/videos\nContent-Type: application/json\nAuthorization: Bearer <你的 API Key>\nIdempotency-Key: <每个新任务使用唯一编号>\n\n${JSON.stringify({ model: 'video-720p', prompt: '阳光下缓缓流动的河水', duration: 5, aspect_ratio: '16:9' }, null, 2)}\n\n# 音乐请求示例\nPOST ${base.value}/music/generations\n${JSON.stringify({ model: 'suno-music', mv: 'chirp-hawk', gpt_description_prompt: '舒缓温暖的钢琴配乐', make_instrumental: true }, null, 2)}`)
</script>
