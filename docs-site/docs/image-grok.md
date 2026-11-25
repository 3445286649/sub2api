# Grok 生图 API

适用已开放图片生成的 Grok 分组。先完成 [接入准备](/media-api)，下方示例沿用 `API_KEY`；模型 ID 请换成该 Key 实际可用的 Grok 生图模型。

## 文生图

```bash
curl -sS "https://codeplan.codes/v1/images/generations" \
  -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
  -d '{"model":"grok-imagine-image-quality","prompt":"夜晚城市街景","n":1,"response_format":"b64_json"}'
```

## 参考图编辑

可以直接上传本地文件：

```bash
curl -sS "https://codeplan.codes/v1/images/edits" -H "Authorization: Bearer $API_KEY" \
  -F 'model=grok-imagine-image-quality' -F 'prompt=改成水彩风格' \
  -F 'image=@reference.png'
```

也可以使用 JSON；Grok 的 `image` 是对象，地址可为可访问的 HTTPS 图片地址或 data URL：

```json
{"model":"grok-imagine-image-quality","prompt":"改成水彩风格","image":{"url":"https://example.com/reference.png","type":"image_url"},"response_format":"b64_json"}
```

响应的 `data[]` 可能包含 `b64_json` 或 `url`。可使用目标模型支持的 `aspect_ratio`、`resolution` 等参数；具体能力以实际模型为准。站点启用对象存储后也可使用 [异步生图](/image-openai#异步生图) 路径和查询方式，仍需使用 Grok 对应的请求体和原 Key。
