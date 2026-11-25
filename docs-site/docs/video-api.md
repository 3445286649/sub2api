# 视频生成 API

适用 **Video 平台的视频模型分组**。生成任务异步运行：先报价，再提交一次，保存任务 ID，用同一把 Key 查询，完成后下载。模型的能力、时长、分辨率和参考素材限制以该 Key 的模型目录与能力接口为准。

先完成 [接入准备](/media-api)，下方示例沿用 `API_KEY`。把模型 ID 换成你的 Key 实际可用的视频模型；不要直接照搬示例参数到其他模型。

## 查看模型和能力

```bash
curl -sS "https://codeplan.codes/v1/models" -H "Authorization: Bearer $API_KEY"
curl -sS -G "https://codeplan.codes/v1/video-capabilities" \
  -H "Authorization: Bearer $API_KEY" --data-urlencode 'model=你的模型ID'
```

## 文生视频：报价、提交和查询

先把下面的 JSON 保存为 `video-request.json`，按实际模型修改参数：

```json
{"model":"替换成可用视频模型ID","prompt":"阳光下缓缓流动的河水","duration":5,"aspect_ratio":"16:9"}
```

报价不会创建生成任务：

```bash
curl -sS "https://codeplan.codes/v1/media/quote" -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' --data-binary @video-request.json
```

确认报价后提交。每个新任务使用一个唯一的 `Idempotency-Key`；不确定是否受理时，用同一个编号和完全相同的请求体重试，不能换编号盲目重发。

```bash
export REQUEST_ID='替换成此任务唯一编号'
curl -sS "https://codeplan.codes/v1/videos" -H "Authorization: Bearer $API_KEY" \
  -H "Idempotency-Key: $REQUEST_ID" -H 'Content-Type: application/json' \
  --data-binary @video-request.json
```

接受后返回 `202` 和本站任务 ID。保存返回内容，将 ID 填入下面的 `TASK_ID`。建议约每 8 秒查询一次，直至完成、失败或需要核查；查询使用提交时的同一把 Key。

```bash
export TASK_ID='替换成返回的任务ID'
curl -sS "https://codeplan.codes/v1/media/tasks/$TASK_ID" -H "Authorization: Bearer $API_KEY"
```

完成后查看响应中的结果和下载地址。也可以按返回的结果 ID 通过本站鉴权接口下载：

```bash
export RESULT_ID='替换成结果ID'
curl -fL "https://codeplan.codes/v1/media/tasks/$TASK_ID/results/$RESULT_ID/content" \
  -H "Authorization: Bearer $API_KEY" -o video.mp4
```

遇到 `uncertain` 或需要人工核查的状态，保留任务 ID 联系站点管理员；不要新建任务重复扣费。

## 带参考图与首尾帧

参考素材可以使用模型支持的公网 HTTP(S) 地址，或先上传文件取得本站 `material_...` ID。本站上传依赖可用的对象存储；如果上传失败，请先确认站点已启用存储。素材 ID 绑定当前用户、Key 和分组，有有效期，查询和生成要使用同一把 Key。

```bash
curl -sS "https://codeplan.codes/v1/media/materials" -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/octet-stream' --data-binary @reference.jpg
```

上传成功返回 `201`，从响应取得 `id`。图片支持 JPEG、PNG、WebP，小于 30 MiB，宽高均为 300–6000 像素、宽高比为 0.4–2.5。支持参考图的模型可使用：

```json
{"model":"替换成支持参考图的模型ID","prompt":"人物缓缓转身","duration":5,"reference_images":["material_替换成上传返回的ID"]}
```

支持首尾帧的模型可使用以下格式；仅首帧时省略 `last_image`。先查模型能力，不要假定所有模型都支持首尾帧。

```json
{"model":"替换成支持首尾帧的模型ID","prompt":"平滑过渡","duration":5,"first_image":"material_首帧ID","last_image":"material_尾帧ID"}
```

将对应 JSON 保存到 `video-request.json`，按上面的步骤报价、提交和查询。部分模型对参考素材的组合有限制，请查看能力接口及错误信息；公网地址还需能被模型服务访问。
