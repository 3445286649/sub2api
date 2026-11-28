---
pageClass: deepseek-tools-page
---

# 语音识别 ASR

上传音频，获取识别文字与音频时长。先完成 [接入准备](/deepseek-tools#接入准备)，使用已开启 ASR 的 DeepSeek 分组 Key。

`POST https://codeplan.codes/v1/tools/asr`

## 请求参数

使用 `multipart/form-data` 上传单个文件，客户端自动生成 Content-Type 和 boundary。

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `file` | file | 是 | PCM WAV 或 Ogg Opus，最大8 MiB，最长120秒 |

WAV 要求16位 PCM，采样率支持8000、16000、22050、24000、32000、44100和48000 Hz，声道数为1或2。双声道识别左声道。Ogg 文件应使用 Opus 编码。

## 调用示例

将 `audio.wav` 放到当前目录，或替换为实际文件路径。上传 Ogg Opus 时将文件名改为 `audio.ogg`，媒体类型改为 `audio/ogg`。

::: code-group

```bash [cURL]
curl --fail-with-body --silent --show-error \
  'https://codeplan.codes/v1/tools/asr' \
  -H "Authorization: Bearer $API_KEY" \
  -F 'file=@audio.wav;type=audio/wav'
```

```python [Python]
import os
import requests

with open("audio.wav", "rb") as audio:
    response = requests.post(
        "https://codeplan.codes/v1/tools/asr",
        headers={"Authorization": f"Bearer {os.environ['API_KEY']}"},
        files={"file": ("audio.wav", audio, "audio/wav")},
        timeout=(15, 190),
    )
response.raise_for_status()
data = response.json()
if data.get("error") is not None:
    raise RuntimeError(data["error"])
print(data["text"])
print(f"音频时长 {data['duration_ms']} ms")
```

```javascript [Node.js]
import { readFile } from 'node:fs/promises'

const apiKey = process.env.API_KEY
if (!apiKey) throw new Error('请先设置 API_KEY')

const form = new FormData()
form.append('file', new Blob([await readFile('audio.wav')], { type: 'audio/wav' }), 'audio.wav')
const response = await fetch('https://codeplan.codes/v1/tools/asr', {
  method: 'POST',
  headers: { Authorization: `Bearer ${apiKey}` },
  body: form,
  signal: AbortSignal.timeout(190_000),
})
if (!response.ok) throw new Error(`HTTP ${response.status}: ${await response.text()}`)
const data = await response.json()
if (data.error != null) throw new Error(JSON.stringify(data.error))
console.log(data.text)
console.log(`音频时长 ${data.duration_ms} ms`)
```

:::

## 响应处理

成功响应包含请求标识 `request_id`、识别文字 `text` 和毫秒时长 `duration_ms`。以下为示意响应。

```json
{
  "request_id": "example-asr-id",
  "text": "你好，欢迎使用。",
  "duration_ms": 3200
}
```

## 计费与限制

按返回的时长向上取整为秒，再按分组每小时单价与倍率计费。示例中的3200毫秒计4秒。

提交前，WAV 按解析得到的时长预占，Ogg Opus 按120秒上限预占。成功后按实际返回时长结算并释放差额。上传完成后，已提交的识别在客户端断开时继续处理，成功结果照常计费。

上传期限最长10分钟，上传完成后的网关处理期限为180秒。示例客户端使用更短的等待时间，慢速上传时可按需要调整。站点代理和网关配置也可能设置更低的请求上限。

`400` 时检查编码、采样率、声道和时长，`413` 时检查文件大小。其他错误见 [工具调用失败](/troubleshooting#deepseek-工具调用失败)。
