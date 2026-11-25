# Gemini / Banana 生图 API

适用包含目标图片模型的 Gemini 分组。Banana 是 Gemini 生图模型或站内映射名，调用同一类接口；具体模型 ID 以 Key 可用列表为准。先完成 [接入准备](/media-api)，下方示例沿用 `API_KEY`。

## 文生图

将 `MODEL` 替换成实际可用的模型 ID。模型放在 URL 路径中，图像输出通过 `responseModalities` 请求：

```bash
export MODEL='gemini-2.5-flash-image'
curl -sS "https://codeplan.codes/v1beta/models/$MODEL:generateContent" \
  -H "x-goog-api-key: $API_KEY" -H 'Content-Type: application/json' \
  -d '{"contents":[{"role":"user","parts":[{"text":"生成一张白底产品摄影图"}]}],"generationConfig":{"responseModalities":["TEXT","IMAGE"],"imageConfig":{"aspectRatio":"1:1"}}}'
```

## 带参考图

同样调用 `generateContent`，在 `parts` 中加入图片。将下面内容保存为 `gemini-edit.json`，把 `data` 替换为图片原始字节的 Base64；不要带 `data:image/...;base64,` 前缀，`mimeType` 要与图片格式一致。

```json
{"contents":[{"role":"user","parts":[{"text":"保持主体，改为水彩画"},{"inlineData":{"mimeType":"image/png","data":"替换成图片Base64"}}]}],"generationConfig":{"responseModalities":["TEXT","IMAGE"]}}
```

```bash
curl -sS "https://codeplan.codes/v1beta/models/$MODEL:generateContent" \
  -H "x-goog-api-key: $API_KEY" -H 'Content-Type: application/json' \
  --data-binary @gemini-edit.json
```

本地图片通过 Base64 随请求发送，无需先变成公网链接。返回结构与 OpenAI 不同：遍历 `candidates[].content.parts[]`，找到 `inlineData`，按其 `mimeType` 解码 `data` 保存图片；同一响应还可能包含文字，不要只读取第一个 part。本站也接受 Bearer 认证。参数支持情况以目标模型为准；常见错误见 [接入准备](/media-api)。
