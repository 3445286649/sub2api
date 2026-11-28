---
pageClass: deepseek-tools-page
---

# DeepSeek 工具 API

通过 CodePlan 的 DeepSeek 分组调用网页搜索、网页抓取、语音与文档工具。按需求选择下面的教程，每项工具均提供 cURL、Python 和 Node.js 示例。

| 需求 | 工具 | 调用地址 |
| --- | --- | --- |
| 搜索网页信息 | [网页搜索 Search](/deepseek-search) | `POST /v1/tools/search` |
| 获取指定网页正文 | [网页抓取 Fetch](/deepseek-fetch) | `POST /v1/tools/fetch` |
| 将音频转为文字 | [语音识别 ASR](/deepseek-asr) | `POST /v1/tools/asr` |
| 将文字合成为音频 | [语音合成 TTS](/deepseek-tts) | `POST /v1/tools/tts` |
| 提取图片或文档内容 | [文档识别 OCR](/deepseek-ocr) | `POST /v1/tools/ocr` |

## 接入准备

1. 在 [API 密钥](https://codeplan.codes/keys) 创建 Key，选择已开放所需工具的 **DeepSeek 平台分组**。分组权限见 [模型与分组](/models-and-groups#用-deepseek-工具)。
2. 确认管理员已开启对应工具，余额或套餐额度可以覆盖本次预占金额。
3. 在本机设置 `API_KEY`，各页面示例都从环境变量读取本站密钥。

::: code-group

```bash [Bash]
export API_KEY='替换成你的本站API密钥'
```

```powershell [PowerShell]
$env:API_KEY = '替换成你的本站API密钥'
```

:::

所有示例使用本站接入地址 `https://codeplan.codes/v1`，请求认证头为 `Authorization: Bearer <API_KEY>`。接入地址填写规则见 [API Key 与接入地址](/api-key)。

独立工具入口检查 Key 的入口分组平台。使用组合路由或其他平台入口时，即使关联了 DeepSeek 后备分组，也可能返回 `404`。每个工具还需具备对应的分组开关和可用上游账号。

## 运行示例

- **cURL** 示例使用 Bash，适用于 macOS、Linux 和 Windows Git Bash，要求 cURL 7.83 或更新版本。PowerShell 中可选择 Python、Node.js 示例。
- **Python** 示例使用 Python 3.10 或更新版本，先运行 `python -m pip install requests`。
- **Node.js** 示例使用 Node.js 22 或更新版本，保存为 `.mjs` 后通过 `node 文件名.mjs` 运行，使用内置 `fetch`、`FormData` 和 `Blob`。
- 文件上传示例从当前目录读取素材。TTS 示例将成功下载的音频保存为当前目录下的 `speech.wav`。

工具通过各自的 HTTP 路径直接调用。JSON 和表单字段以各页参数表为准，每个字段提交一次。上传文件时，由 HTTP 客户端自动生成 multipart boundary。

## 计费与预占

工具单价及倍率以当前分组配置为准，费用以 USD 计。分组可配置跟随用户或分组的生效倍率、固定价（倍率为1）、独立倍率。

| 工具 | 最终计费 | 提交前预占 |
| --- | --- | --- |
| Search | HTTP 200 且 `results` 数组非空时计1次 | 按1次估算，适用站点在途预占配置 |
| Fetch | HTTP 200 且 `content` 正文非空时计1次 | 按1次估算，适用站点在途预占配置 |
| ASR | `ceil(duration_ms / 1000) ÷ 3600 × 每小时单价 × 倍率` | WAV 按解析时长，Ogg Opus 按120秒上限 |
| TTS | `计费字符数 ÷ 1000000 × 每百万字符单价 × 倍率` | 按请求原文的准确计费字符数 |
| OCR | `page_count ÷ 1000 × 每千页单价 × 倍率` | 按1000页上限 |

ASR、TTS 和 OCR 的预占会检查账户余额、Key 额度和适用的订阅额度，完成结算后释放差额。例如 OCR 每千页单价为1 USD、倍率为1时，需要覆盖1 USD的预占，实际成功2页的费用为0.002 USD。此数值用于演示公式，实际单价由分组配置决定。

## 响应与使用记录

Search、Fetch、ASR 返回 JSON。OCR 处理期间可能先返回换行保活，客户端需要读完整个响应，再解析最终 JSON 并检查 `error`。TTS 逐段返回音频，客户端持续读取直到结束。

ASR、OCR 上传完成后，已提交的识别在客户端断开时继续处理，成功结果照常计费。TTS 在完整读取上游音频后结算，客户端接收失败时仍可能存在已完成的合成。遇到超时或下载中断，先核对 [使用记录](https://codeplan.codes/usage)，再决定是否重新提交。

使用记录中的工具标识包括 `deepseek-tool-search`、`deepseek-tool-fetch`、`deepseek-tool-asr`、`deepseek-tool-tts` 和 `deepseek-tool-ocr`。语音和文档工具的费用详情包含数量、单位单价与倍率。更多入口见 [计费、余额与使用记录](/billing)。

## 常见问题

| 状态或现象 | 处理方式 |
| --- | --- |
| `401` | 检查本站 Key 和认证头 |
| `404` | 检查完整路径、入口分组平台和工具开关 |
| `400` / `413` | 检查参数、素材格式和大小限制 |
| `403` | 检查余额、Key 限额、套餐额度及预占金额 |
| `429` | 降低请求并发，按错误提示等待 |
| `502` / `503` | 联系管理员确认工具价格、可用账号和上游状态 |

详细处理见 [DeepSeek 工具调用失败](/troubleshooting#deepseek-工具调用失败)。
