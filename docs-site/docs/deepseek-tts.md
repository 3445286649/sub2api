---
pageClass: deepseek-tools-page
---

# 语音合成 TTS

提交文本，持续接收合成音频并保存到本地。先完成 [接入准备](/deepseek-tools#接入准备)，使用已开启 TTS 的 DeepSeek 分组 Key。

`POST https://codeplan.codes/v1/tools/tts`

## 请求参数

请求体为 JSON，最大64 KiB。

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `text` | string | 是 | 非空、可朗读文本，最多10000个计费字符 |
| `voice_id` | string | 否 | `stella` 默认女声，`tide` 男声，默认为 `stella` |
| `format` | string | 否 | `wav` 或 `pcm`，默认为 `wav` |
| `filter_markdown` | boolean | 否 | 是否过滤 Markdown 标记以便朗读，默认为 `true` |

计费字符按请求原文计算，汉字计2，其余 Unicode 字符计1，空格和标点也计入。例如“你好 A”计6个字符。Markdown 过滤前的原文用于计费。

## 调用示例

示例以 `stella` 音色生成 WAV，保存为 `speech.wav`，下载失败时清理本次不完整文件。Python 和 Node.js 先写入临时文件，完整下载成功后再保存。同目录已有同名输出时会被替换。

::: code-group

```bash [cURL]
curl --fail-with-body --remove-on-error --silent --show-error --no-buffer \
  --max-time 1900 \
  'https://codeplan.codes/v1/tools/tts' \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  --output speech.wav \
  --data-binary @- <<'JSON'
{"text":"你好，欢迎使用。","voice_id":"stella","format":"wav","filter_markdown":true}
JSON
```

```python [Python]
import os
from pathlib import Path
import requests

temporary = Path("speech.wav.part")
try:
    with requests.post(
        "https://codeplan.codes/v1/tools/tts",
        headers={"Authorization": f"Bearer {os.environ['API_KEY']}"},
        json={
            "text": "你好，欢迎使用。",
            "voice_id": "stella",
            "format": "wav",
            "filter_markdown": True,
        },
        stream=True,
        timeout=(15, 1900),
    ) as response:
        response.raise_for_status()
        content_type = response.headers.get("Content-Type", "")
        if not content_type.startswith(("audio/", "application/octet-stream")):
            raise RuntimeError("服务返回了非音频内容，请检查响应和分组配置")
        with temporary.open("wb") as output:
            for chunk in response.iter_content(chunk_size=32768):
                output.write(chunk)
    temporary.replace("speech.wav")
except Exception:
    temporary.unlink(missing_ok=True)
    raise
print("已保存 speech.wav")
```

```javascript [Node.js]
import { createWriteStream } from 'node:fs'
import { rename, rm } from 'node:fs/promises'
import { Readable } from 'node:stream'
import { pipeline } from 'node:stream/promises'

const apiKey = process.env.API_KEY
if (!apiKey) throw new Error('请先设置 API_KEY')

const temporary = 'speech.wav.part'
try {
  const response = await fetch('https://codeplan.codes/v1/tools/tts', {
    method: 'POST',
    headers: {
      Authorization: `Bearer ${apiKey}`,
      'Content-Type': 'application/json',
    },
    body: JSON.stringify({
      text: '你好，欢迎使用。',
      voice_id: 'stella',
      format: 'wav',
      filter_markdown: true,
    }),
    signal: AbortSignal.timeout(1_900_000),
  })
  if (!response.ok) throw new Error(`HTTP ${response.status}: ${await response.text()}`)
  const contentType = response.headers.get('content-type') ?? ''
  if (!contentType.startsWith('audio/') && !contentType.startsWith('application/octet-stream')) {
    throw new Error('服务返回了非音频内容，请检查响应和分组配置')
  }
  if (!response.body) throw new Error('音频响应为空')
  await pipeline(Readable.fromWeb(response.body), createWriteStream(temporary))
  await rename(temporary, 'speech.wav')
} catch (error) {
  await rm(temporary, { force: true })
  throw error
}
console.log('已保存 speech.wav')
```

:::

## 音频响应

成功响应为音频字节，随合成进度逐段返回。客户端应持续读取，直到响应结束。WAV 带有文件头，可以保存后播放。PCM 为24 kHz、16位、单声道原始音频，播放或转封装时需要指定这些参数。

如需 PCM，将请求中的 `format` 改为 `pcm`，同时把示例的临时文件和最终文件名分别改为 `speech.pcm.part`、`speech.pcm`。

单次最多输出30分钟音频，网关处理期限为31分钟。示例为合成和下载预留了等待时间。下载中断时，本次临时文件会被清理。

## 计费与常见错误

费用为原文计费字符数除以1000000，再乘每百万字符单价与生效倍率。提交前按准确字符数预占，完整读取上游音频后结算。客户端接收失败时，仍可能存在已完成的上游合成，可先查看 [使用记录](https://codeplan.codes/usage)。

`400` 时检查文本长度、音色、格式及布尔字段类型，`413` 时检查整个 JSON 是否超过64 KiB。参数表之外的字段会触发参数校验错误。其他状态见 [工具调用失败](/troubleshooting#deepseek-工具调用失败)。
