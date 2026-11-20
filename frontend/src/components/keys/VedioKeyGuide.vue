<template>
  <div class="min-w-0 space-y-4 text-sm">
    <p>此分组支持视频、图片与音乐生成。先在模型广场查看售价，使用相同参数查询报价后再提交；提交返回任务编号，之后每隔 8 秒查询一次。</p>
    <dl class="grid grid-cols-1 gap-2 rounded-lg bg-fuchsia-50 p-3 dark:bg-fuchsia-950/30 [&_code]:whitespace-normal [&_code]:break-all">
      <div><dt class="font-medium">模型与参数</dt><dd><code>GET {{ base }}/models</code></dd></div>
      <div><dt class="font-medium">报价</dt><dd><code>POST {{ base }}/media/quote</code></dd></div>
      <div><dt class="font-medium">提交生成</dt><dd><code>POST {{ base }}/videos</code>、<code>/images/generations</code>、<code>/music/generations</code></dd></div>
      <div><dt class="font-medium">查询结果</dt><dd><code>GET {{ base }}/media/tasks/{id}</code></dd></div>
      <div><dt class="font-medium">上传参考素材</dt><dd><code>POST {{ base }}/media/materials</code>，请求体直接发送文件字节</dd></div>
      <div><dt class="font-medium">查询／删除素材</dt><dd><code>GET / DELETE {{ base }}/media/materials/{id}</code></dd></div>
    </dl>
    <p>所有请求使用 <code>Authorization: Bearer &lt;你的 API Key&gt;</code>。同一任务重试提交时，请保持 <code>Idempotency-Key</code> 和请求参数一致。</p>
    <pre class="max-w-full overflow-x-auto rounded-lg bg-gray-100 p-3 text-xs dark:bg-dark-800">{{ example }}</pre>
    <p>本地文件上传后，将返回的 <code>material_…</code> 填入模型支持的 <code>reference_images</code>、<code>reference_videos</code>、<code>reference_audios</code> 或首尾帧字段。素材只供原用户、原 API Key 和原分组使用；最长保存 24 小时，以返回的过期时间为准。生成任务可能先进入 <code>preparing</code>，请继续查询原任务。</p>
    <p>上传支持 PNG／JPEG／WebP 图片（小于 30 MiB，宽高 300–6000）、MP4 视频（小于 50 MiB，2–15 秒，24–60 帧）和 PCM WAV 音频（小于 15 MiB，2–15 秒）。每用户每天最多 100 次上传、保留素材合计不超过 500 MiB。也可继续传入公网素材地址；各模型可用的素材类型以参数说明为准。</p>
    <p>视频、图片与音乐均使用余额预留，失败项退回预留金额。音乐一次返回两首结果，按各自交付情况结算。任务为 <code>uncertain</code> 或 <code>manual_required</code> 时，请保留本站任务编号联系支持，避免重复生成。</p>
  </div>
</template>
<script setup lang="ts">
import { computed } from 'vue'
const props = defineProps<{ baseUrl: string }>()
const base = computed(() => `${(props.baseUrl || window.location.origin).replace(/\/v1\/?$/, '').replace(/\/+$/, '')}/v1`)
const example = computed(() => `# 视频请求示例；报价和生成使用同一个 JSON 请求体\nPOST ${base.value}/videos\nContent-Type: application/json\nAuthorization: Bearer <你的 API Key>\nIdempotency-Key: <每个新任务使用唯一编号>\n\n${JSON.stringify({ model: 'video-720p', prompt: '阳光下缓缓流动的河水', duration: 5, aspect_ratio: '16:9' }, null, 2)}\n\n# 音乐请求示例\nPOST ${base.value}/music/generations\n${JSON.stringify({ model: 'suno-music', mv: 'chirp-hawk', gpt_description_prompt: '舒缓温暖的钢琴配乐', make_instrumental: true }, null, 2)}`)
</script>
