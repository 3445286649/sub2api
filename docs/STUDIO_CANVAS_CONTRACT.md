# 创作工作台：SubAPI 与画布对接契约

本文约定 SubAPI 侧实现，画布项目单独适配。所有生成都使用本站 API Key，不访问服务商站点，不导入上游密钥。本文件中的新协议与接口须经本地验收后才可作为已发布能力宣传。

## 入口与会话

- `/studio`：共用本站登录、功能开关和登录回跳的全屏宿主，使用 `sub2api.canvas` **v3**。
- `/infinite-canvas`：保留现有 **v2** 宿主，继续支持已有画布。v2 不发送音乐连接。
- v2 静态资源仍由 `VITE_INFINITE_CANVAS_PATH` 指定；v3 使用 `VITE_STUDIO_CANVAS_PATH`（默认 `/canvas/studio/`）。两者均限定同源 `/canvas/` 下的确定版本。部署新版工作台须配套 v3 画布，不自动降级协议。
- v3 流程继续是 `READY → INIT → ACK`，后续 `UPDATE → ACK`、`DISPOSE`；精确验证 origin/source/sessionId/revision，ACK 不触发生成、不等待模型选择。
- `config.connections` 的用途为 `image | text | video | audio`。连接格式：`{id: '<用途>-<Key ID>', apiKeyId, apiKey, capability, platform, name, groupId?, generationAllowed}`。`generationAllowed` 只是 Key 额度提示，不替代后端鉴权和余额检查；false 时仍可恢复已有任务查询。
- `config` 保留 `userScope/baseUrl/locale/theme/legacyImageKeyId?`，v3 增加 `entry: {view: 'canvas' | 'video', projectId?: string}`，对应宿主 `/studio?view=video` 或 `?project=<本地项目ID>`。不在 URL 放凭据。
- 凭据只保存在连接内存；项目、导出与浏览器存储只能保存 Key ID。移除连接禁止新生成，已有任务使用原连接恢复。退出/账号切换/会话失效必须清理凭据并停止前端请求。
- 画布侧仍须先验证 INIT，再初始化 `subapi-canvas-user-<userScope>` 本地存储。此改造不提供画布云同步。

## 模型发现与能力

`GET /v1/models` 保留 `{object:'list', data:[...]}`，新媒体条目保留 `id/object/owned_by/media_type/parameters`，增加 `presentation`、`capabilities`。

- `presentation`：`vendor`、`series`、可选 `edition: {key,badge,special,official_result,face_reference?}`。字段均为本站分类，不含路由模型和服务商地址。版别 key 与模型广场现有翻译 key 一致；未核实的真人参考和结果来源不作肯定标记。
- `capabilities.protocol = 'media-async'`；`version = 1`；`submit_endpoint` 为本站提交路径，`task_endpoint = '/v1/media/tasks/{id}'`，`quote_endpoint = '/v1/media/quote'`，`material_endpoint = '/v1/media/materials'`。
- `input_modes` 根据模型能力返回 `text/reference/frames/lyrics/description`；`constraints` 列出字段互斥、音频依赖视觉素材及歌词字段依赖；`materials` 给出本站上传格式、大小、时长和 Seedance 素材数量/时长限制；`outputs_per_task` 为当前实际交付数量。
- `parameters` 是实际允许提交的规则，枚举必须原样提交，不发送参数目录之外的旧 OpenAI 字段。首尾帧为 `first_image/last_image`；比例为 `aspect_ratio`；参考数组元素为素材 ID 或公网 URL 字符串。
- 没有公开的字段不得猜测启用；`draft_task`、回调、服务商任务 ID 等不开放给用户直传。素材审核由后台处理，`ready` 不等于内容审核通过。
- `GET /v1/video-capabilities?model=<公开模型>` 对 Video Key 返回对应视频的兼容 `profiles` 以及同源 `parameters/presentation/capabilities`；其他平台保留旧行为。

`parameters` 是 v3 表单与提交的依据。`profiles` 只概括兼容字段，时长范围不能取代 duration 枚举；例如 `video-720p` 只能提交 5/10/15 秒。分辨率枚举保留大小写及 `768p` 等实际值，不套用旧画布的固定分辨率列表。`returns_last_frame` 表示支持请求该参数，只有服务实际返回且本站转存成功后才交付尾帧。

## 报价与提交

继续使用 `POST /v1/media/quote`，请求体与生成完全相同。返回现有 `tariff/multiplier/quantity/amount`，增加 `quote_hash`。

- `tariff` 中的 `official_price/official_output_price` 仅作参考展示。实际价 = 售价 × multiplier；折扣 = 实际价 / 参考价，不能再乘一次折扣。
- Token `amount` 为预留，最终按实际输入/输出结算；非 Token 明确按次/秒/张/首。音乐当前一单两首。
- 工作台提交时同时带 `Idempotency-Key` 和 `X-Media-Quote-Hash`。后端重新报价，变化时返回 `409 quote_changed`；原幂等任务已存在则返回原快照，不因调价、素材到期或不同报价头重新创建。
- 旧 API 客户端可不传报价头，保留已有调用方式。前端不修改原幂等请求的参数重试；有意再次生成必须新建编号并重新确认报价。

提交路径不变：视频 `/v1/videos`，图片 `/v1/images/generations`，音乐 `/v1/music/generations`，均为异步 `202`。每次新任务只提交一次，禁止对不确定状态自动新建付费任务。

## 任务记录、恢复与交付

- `GET /v1/media/tasks/{id}`：原用户、原 Key 查询，余额/Key 额度耗尽仍可查询；禁用用户/撤销 Key 仍拒绝。
- `GET /v1/media/tasks?limit=20&before=<任务ID>&status=<状态>&media_type=<video|image|audio>`：仅本人当前 Key 的任务，响应 `{object:'list',data:[公开任务],has_more,next_cursor}`；limit 1–100。过滤字段可省略。
- `POST /v1/media/tasks/lookup`，体 `{idempotency_key:'原编号'}`：只查询，不创建或重发，返回公开任务；不存在/越权统一 `404 task_not_found`。可用于创建响应丢失后的找回。
- 公开任务保留 `id/object/model/status/created/results/quote/cost/error_code`，增加 `request_id/api_key_id/group_id/billing`。不回传原始请求体、服务商任务编号或原始错误。`results` 仅 completed 项含转存后的 url，可含 cover_url、last_frame_url。
- `billing` 给出 `currency/status/reserved/actual/released/input_tokens/output_tokens`；actual/released 仅终态具有最终含义，usage 只来自已确认的用量。按部分成功结算。
- `GET /v1/media/tasks/{id}/results/{result_id}/content?part=media|cover|last_frame`：通过任务归属验证下载本站对象，支持 Range，不接受任意 URL。结果 URL 到期可重新查询任务获取更新链接；旧对象定位信息缺失时不伪造恢复成功。
- `created/preparing/submitting/processing/settling` 继续等待；`uncertain/manual_required` 进入待核查，不当成普通失败、不重新生成。停止前端等待不等于取消任务或免单。轮询沿用 8 秒或 Retry-After，不阻断服务端任务。
- result 的 `delivering` 表示转存中，继续查询原任务。主视频已保存、尾帧暂时转存失败时，后台仅重试尾帧，不重发生成，不重复保存主视频；超过既有 24 小时处理窗口仍转人工核查。封面沿用既有尽力转存策略。
- 多个作品按 results[].id 去重导入。恢复原任务不更换 Key，不把素材 ID 跨 Key/分组复用。

结果定位信息只存服务端。刷新签名和下载要求当前存储身份匹配原存储；切换存储或轮换 Access Key ID 后，不自动假设旧对象仍在当前存储。新建任务具有对象定位信息，历史任务仅有 URL 时保留旧行为，下载接口返回明确错误，不推测对象 key。生成签名链接不等于对象存在性验证；对象丢失时下载返回本站错误。结果转存与下载沿用 256 MiB 上限及 60 秒超时。

## v3 消息与恢复示例

以下省略真实凭据，revision 从 1 开始，UPDATE 递增。ACK 必须匹配当前 sessionId/revision。

```json
{
  "protocol": "sub2api.canvas",
  "version": 3,
  "type": "INIT",
  "sessionId": "opaque-session",
  "revision": 1,
  "config": {
    "userScope": "123",
    "baseUrl": "https://your-site.example",
    "locale": "zh",
    "theme": "light",
    "connections": [{
      "id": "video-456", "apiKeyId": 456, "apiKey": "<runtime-only>",
      "capability": "video", "platform": "vedio", "name": "光影创作",
      "groupId": 12, "generationAllowed": true
    }],
    "entry": {"view": "video", "projectId": "local-project-1"}
  }
}
```

```json
{"protocol":"sub2api.canvas","version":3,"type":"ACK","sessionId":"opaque-session","revision":1}
```

`platform: 'vedio'` 为既有后端兼容标识，用户界面显示 Video，不能在本次协议对接中自行改成 `video`。连接用途 `capability: 'video'` 使用正确拼写。

同一连接先 POST `/v1/media/quote` 获取 `quote_hash`，再向模型的 `submit_endpoint` 发送完全相同 JSON，附 `Idempotency-Key: <本次请求编号>` 与 `X-Media-Quote-Hash: <quote_hash>`。响应丢失时，向 `/v1/media/tasks/lookup` 发送 `{"idempotency_key":"<本次请求编号>"}`。恢复 GET/lookup 无需重新报价，额度耗尽可继续查询，凭据撤销仍会拒绝。

## 对接验收

先用 fixture 验证 v3 握手、模型表单、素材、报价变化、响应丢失、刷新恢复、部分成功、待核查、下载与错误边界；再进行明确约定预算的真实生成。须分别记录模拟验证、实际画布联调和真实付费测试，不能互相替代。

本次只修改 SubAPI 仓库。未新增草稿续接、编辑接口、画布项目云同步或素材库自动上传；未公开的参数不得作为已实现能力展示。独立画布完成 v3 后，仍须按上述契约进行双方联调，宿主 fixture 通过不能替代真实画布验收。
