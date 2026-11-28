---
pageClass: deepseek-tools-page
---

# 文档识别 OCR

上传图片或文档，提取文字或识别丰富版面。先完成 [接入准备](/deepseek-tools#接入准备)，使用已开启 OCR 的 DeepSeek 分组 Key。

`POST https://codeplan.codes/v1/tools/ocr`

## 请求参数

使用 `multipart/form-data`，客户端自动生成 Content-Type 和 boundary。

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `file` | file | 是 | 单个图片或文档，最大100 MiB，最多1000页 |
| `purpose` | string | 是 | `text_recognition` 文字识别，`rich_layout_recognition` 丰富版面识别 |

支持 PDF、Word、PowerPoint，以及 PNG、JPEG、WebP、GIF、BMP、TIFF 图片。每个字段提交一次。

## 调用示例

将 `document.pdf` 放到当前目录，或替换为实际路径。上传图片时，可将文件名和媒体类型分别改为 `picture.png` 和 `image/png`。需要保留丰富版面时，将 `purpose` 改为 `rich_layout_recognition`。

::: code-group

```bash [cURL]
curl --fail-with-body --silent --show-error --no-buffer \
  --max-time 190 \
  'https://codeplan.codes/v1/tools/ocr' \
  -H "Authorization: Bearer $API_KEY" \
  -F 'file=@document.pdf;type=application/pdf' \
  -F 'purpose=text_recognition'
```

```python [Python]
import json
import os
import requests

with open("document.pdf", "rb") as document:
    response = requests.post(
        "https://codeplan.codes/v1/tools/ocr",
        headers={"Authorization": f"Bearer {os.environ['API_KEY']}"},
        files={"file": ("document.pdf", document, "application/pdf")},
        data={"purpose": "text_recognition"},
        timeout=(15, 190),
    )
response.raise_for_status()
data = response.json()
if data.get("error") is not None:
    raise RuntimeError(data["error"])
print(f"识别页数 {data['page_count']}")
print(json.dumps(data["pages"], ensure_ascii=False, indent=2))
```

```javascript [Node.js]
import { readFile } from 'node:fs/promises'

const apiKey = process.env.API_KEY
if (!apiKey) throw new Error('请先设置 API_KEY')

const form = new FormData()
form.append(
  'file',
  new Blob([await readFile('document.pdf')], { type: 'application/pdf' }),
  'document.pdf',
)
form.append('purpose', 'text_recognition')
const response = await fetch('https://codeplan.codes/v1/tools/ocr', {
  method: 'POST',
  headers: { Authorization: `Bearer ${apiKey}` },
  body: form,
  signal: AbortSignal.timeout(190_000),
})
if (!response.ok) throw new Error(`HTTP ${response.status}: ${await response.text()}`)
const data = await response.json()
if (data.error != null) throw new Error(JSON.stringify(data.error))
console.log(`识别页数 ${data.page_count}`)
console.log(JSON.stringify(data.pages, null, 2))
```

:::

## 响应处理

处理期间响应中可能先出现换行保活。Python 的 `response.json()` 和 Node.js 的 `response.json()` 会在完整读取响应后解析 JSON。cURL 使用 `--no-buffer`，可以看到逐步返回的保活数据。

| 字段 | 说明 |
| --- | --- |
| `id` | 本次识别标识 |
| `page_count` | 成功识别的页数，用于结算 |
| `pages` | 每页识别结果，具体内容随识别用途和上游响应而定 |
| `usage` | 上游提供的用量信息 |
| `error` | 失败信息，读取后检查其是否存在且非 null |

HTTP 200 的响应也可能包含 `error`。遇到识别失败，应保留脱敏后的错误信息用于排查。工具费用按成功页数计算。

## 计费与预占

费用为成功页数除以1000，再乘每千页单价与生效倍率。`usage` 中的 token 字段用于查看上游用量。

网关在提交前按 **1000页上限** 预占余额及适用额度，成功后按 `page_count` 结算并释放差额。即使只提交1页，余额也需要覆盖上限预占。计算示例见 [计费与预占](/deepseek-tools#计费与预占)。

## 限制与常见错误

上传需在120秒内完成，上传空闲期限为30秒。总处理期限从网关接收请求开始计算为180秒。上传完成后，已提交的识别在客户端断开时继续处理，成功结果照常计费。超时后先核对使用记录，避免重复提交同一文件。

`400` 时检查文件类型、必填的 `purpose`、重复字段及额外字段，`413` 时检查文件大小，`403` 时检查余额与额度是否覆盖上限预占。代理和网关还可能配置更低的上传限制。其他状态见 [工具调用失败](/troubleshooting#deepseek-工具调用失败)。
