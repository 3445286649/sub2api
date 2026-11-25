# OpenAI 生图 API

适用已开放图片生成的 OpenAI 分组。先完成 [接入准备](/media-api)，下方示例沿用 `API_KEY`。模型 ID 请换成该 Key 实际可用的 OpenAI 生图模型。

## 文生图

```bash
curl -sS "https://codeplan.codes/v1/images/generations" \
  -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
  -d '{"model":"gpt-image-2","prompt":"一张白底产品摄影图","n":1}'
```

## 用本地图片编辑

```bash
curl -sS "https://codeplan.codes/v1/images/edits" -H "Authorization: Bearer $API_KEY" \
  -F 'model=gpt-image-2' -F 'prompt=保持产品形状，改成蓝色背景' \
  -F 'image=@reference.png'
```

也可发送 JSON，使用 `images` 数组，图片可以是可访问的 HTTPS 地址或 `data:image/png;base64,...`：

```json
{"model":"gpt-image-2","prompt":"改成蓝色背景","images":[{"image_url":"https://example.com/reference.png"}]}
```

本地文件通过 multipart 直接上传，不需要你先转成公网地址。模型、尺寸、张数等以分组和上游支持为准。响应中的 `data[]` 可能包含 `b64_json` 或 `url`：前者需 Base64 解码保存，后者可下载图片，不要假设一定返回 URL。

## 异步生图

如果站点已启用异步生图及对象存储，可将上述路径分别替换为 `/v1/images/generations/async`、`/v1/images/edits/async`；请求体保持对应同步接口格式。提交返回 `202` 和任务 ID，用同一把 Key 查询：

```bash
export TASK_ID='替换成返回的任务ID'
curl -sS "https://codeplan.codes/v1/images/tasks/$TASK_ID" -H "Authorization: Bearer $API_KEY"
```

等待 `completed` 或 `failed`，成功结果在 `result.data[].url`。接口返回未启用或 404 时，请联系站点管理员确认存储配置。错误排查和计费见 [接入准备](/media-api)。
