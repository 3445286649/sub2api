---
pageClass: deepseek-tools-page
---

# 网页搜索 Search

搜索网页信息并读取结果列表。先完成 [接入准备](/deepseek-tools#接入准备)，使用已开启 Search 的 DeepSeek 分组 Key。

`POST https://codeplan.codes/v1/tools/search`

## 请求参数

请求体为 JSON，最大1 MiB。以下可选字段省略时沿用上游默认值。

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `query` | string | 是 | 搜索词，去除首尾空白后1～128个字符 |
| `count` | integer | 否 | 结果数量，1～50 |
| `ori_question` | string / null | 否 | 原始问题，字符串长度1～128个字符 |
| `localization` | string | 否 | 地区或语言偏好，取值按上游支持范围填写 |
| `need_content` | boolean | 否 | 是否需要结果正文 |

## 调用示例

示例请求5条结果。Python 和 Node.js 均检查 HTTP 状态与响应中的 `error`，再输出结果列表。

::: code-group

```bash [cURL]
curl --fail-with-body --silent --show-error \
  'https://codeplan.codes/v1/tools/search' \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{"query":"DeepSeek 最新动态","count":5,"need_content":true}
JSON
```

```python [Python]
import json
import os
import requests

response = requests.post(
    "https://codeplan.codes/v1/tools/search",
    headers={"Authorization": f"Bearer {os.environ['API_KEY']}"},
    json={"query": "DeepSeek 最新动态", "count": 5, "need_content": True},
    timeout=(15, 180),
)
response.raise_for_status()
data = response.json()
if data.get("error") is not None:
    raise RuntimeError(data["error"])
print(json.dumps(data.get("results", []), ensure_ascii=False, indent=2))
```

```javascript [Node.js]
const apiKey = process.env.API_KEY
if (!apiKey) throw new Error('请先设置 API_KEY')

const response = await fetch('https://codeplan.codes/v1/tools/search', {
  method: 'POST',
  headers: {
    Authorization: `Bearer ${apiKey}`,
    'Content-Type': 'application/json',
  },
  body: JSON.stringify({ query: 'DeepSeek 最新动态', count: 5, need_content: true }),
  signal: AbortSignal.timeout(180_000),
})
if (!response.ok) throw new Error(`HTTP ${response.status}: ${await response.text()}`)
const data = await response.json()
if (data.error != null) throw new Error(JSON.stringify(data.error))
console.log(JSON.stringify(data.results ?? [], null, 2))
```

:::

## 响应处理

成功响应的 `results` 为数组，每条结果的详细字段由上游返回。可以先打印完整结果，再按业务需要选取字段。以下仅示意结果列表的结构。

```json
{
  "results": [
    { "title": "示例网页标题" }
  ]
}
```

`results` 为空数组时表示本次搜索返回空结果，可以调整搜索词后再查。

## 计费与常见错误

HTTP 200 且 `results` 数组非空时计1次成功调用，费用为每次单价乘以生效倍率。空结果费用为0。价格模式与使用记录见 [计费与预占](/deepseek-tools#计费与预占)。

`400` 时检查搜索词长度、`count` 是否为整数，以及布尔字段类型。`404` 时确认入口分组为 DeepSeek 且已开启 Search。其他状态见 [工具调用失败](/troubleshooting#deepseek-工具调用失败)。
