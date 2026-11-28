---
pageClass: deepseek-tools-page
---

# 网页抓取 Fetch

读取指定网页的正文。先完成 [接入准备](/deepseek-tools#接入准备)，使用已开启 Fetch 的 DeepSeek 分组 Key。

`POST https://codeplan.codes/v1/tools/fetch`

## 请求参数

请求体为 JSON，最大1 MiB。

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `url` | string | 是 | 完整 HTTP 或 HTTPS 网页地址，最多8192个字符，URL 中的用户名和密码字段需留空 |

## 调用示例

将示例中的 `https://example.com` 替换为要抓取的网页地址。Python 和 Node.js 将正文输出到终端。

::: code-group

```bash [cURL]
curl --fail-with-body --silent --show-error \
  'https://codeplan.codes/v1/tools/fetch' \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"url":"https://example.com"}'
```

```python [Python]
import os
import requests

response = requests.post(
    "https://codeplan.codes/v1/tools/fetch",
    headers={"Authorization": f"Bearer {os.environ['API_KEY']}"},
    json={"url": "https://example.com"},
    timeout=(15, 180),
)
response.raise_for_status()
data = response.json()
if data.get("error") is not None:
    raise RuntimeError(data["error"])
print(data.get("content", ""))
```

```javascript [Node.js]
const apiKey = process.env.API_KEY
if (!apiKey) throw new Error('请先设置 API_KEY')

const response = await fetch('https://codeplan.codes/v1/tools/fetch', {
  method: 'POST',
  headers: {
    Authorization: `Bearer ${apiKey}`,
    'Content-Type': 'application/json',
  },
  body: JSON.stringify({ url: 'https://example.com' }),
  signal: AbortSignal.timeout(180_000),
})
if (!response.ok) throw new Error(`HTTP ${response.status}: ${await response.text()}`)
const data = await response.json()
if (data.error != null) throw new Error(JSON.stringify(data.error))
console.log(data.content ?? '')
```

:::

## 响应处理

`content` 为抓取到的正文字符串，其他字段按上游响应读取。以下为示意响应。

```json
{
  "content": "这里是提取到的网页正文。"
}
```

正文为空时，确认目标网页是否公开可访问，必要时换一个页面测试。

## 计费与常见错误

HTTP 200 且 `content` 为非空白正文时计1次成功调用，费用为每次单价乘以生效倍率。空正文费用为0。价格模式见 [计费与预占](/deepseek-tools#计费与预占)。

`400` 时检查 URL 的协议、主机名及长度。`404` 时确认入口分组为 DeepSeek 且已开启 Fetch。抓取失败或上游暂时异常的处理见 [工具调用失败](/troubleshooting#deepseek-工具调用失败)。
