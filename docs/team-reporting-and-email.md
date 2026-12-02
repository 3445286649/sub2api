# 团队记录整合与邀请邮件

## 展示和权限

使用记录列表默认包含个人和团队调用。payer=all/personal/team 控制消费归属，team_id 限定团队；按 user_id 筛选不再隐含个人消费。

普通用户强制限定本人。view=team 必须提供 team_id，并由服务端重新验证团队角色；所有者/管理员可以查询该团队成员，普通成员仍只能查询本人。用户离开团队后保留本人历史记录读取权，管理权限立即失效。团队查询中的关联用户/Key只保留显示所需信息，不返回其他成员余额、密钥或订阅。

管理员使用记录的列表、统计、图表、用户排行及导出传递相同的归属范围。统计缓存区分 payer 和 team_id。团队名称来自 teams 表，软删除后仍可显示历史名称。Key选项包含历史Key；团队标记与个人消费并列展示。

个人钱包、返利、首页既有个人统计不因本次整合更改语义。使用记录页显式传 payer=all；历史调用方未传归属时保留原查询默认值。实时并发控制不变。

团队消费页保留固定30天顶部概览；下方独立日期选择控制成员汇总。汇总沿用现有 team_usage_daily 的 UTC 自然日口径，页面明确标示，跳转 /usage 同时携带 timezone=UTC，避免用户本地时区造成日期边界偏移。已退出且有用量的成员保留，当前成员无用量时显示0。查看记录携带团队、成员、时间和权限范围。Key用量页仍是当前用户自己的Key汇总，包含团队Key并标记团队。返回我的记录会清除其他成员、团队和Key筛选并更新地址。

团队日汇总与逐条 usage_logs 是已有的两种持久化数据；日志被清理或历史写入缺失时，不能凭页面整合保证历史数字完全一致，本次不回填、不补造调用明细。

错误请求按记录绑定的不可变Key归属过滤；无法关联Key的旧错误不猜测所属团队。团队管理者读取错误详情仍验证团队和Key归属并使用普通用户脱敏投影。

## 邀请邮件

迁移282向 team_invitations 添加可空加密令牌和发送状态/时间/尝试次数。历史邀请无需回填，仍可凭已有链接接受；没有加密令牌时不能重发邮件，需重新创建邀请。

创建新邮箱邀请时用现有 AES 加密器保存令牌副本，接受仍校验原来的哈希。副本保存失败不丢弃已生成的邀请，复制链接继续可用，返回 email_available=false。

POST /teams/:id/invitations/:invite_id/email 只接受保存的邀请标识；收件人、团队名称、角色和令牌均从后端读取。普通成员无发送权限；团队管理员仅能发送成员角色邀请。已接受、撤销、过期及次数耗尽的邀请不能发送。

发送前锁团队和收件邮箱，检查60秒冷却和团队频率预算（最近24小时有发送行为的邀请累计尝试次数，最多100，属于保守限额）。SMTP操作不占用数据库事务。写入发送中、已发送或失败状态；服务重启留下发送中时，冷却后可人工重试。

邮件复用 NotificationEmailService 和 SMTP 设置，提供中英文 team.invitation 模板。链接只使用后端配置的HTTPS前端地址，不采用请求Host或任意前端传入链接。GET链接只是查看邀请，不直接加入团队。

发送成功表示SMTP接受，不表示对方已收件。SMTP接受后连接断开或结果写库失败时，可能无法确认结果；人工重试可能产生重复邮件，但不能重复接受同一份单次邀请。不宣称邮件严格只投递一次。

加密配置必须保持稳定；数据库备份包含令牌密文，需要按现有敏感数据备份权限处理。

## 验证与发布

本次未自动部署、commit或push。部署前备份测试库和加密配置，先应用扩展迁移282，随后按已有蓝绿流程更新。旧版忽略新增列，回退保留结构和数据。

验证命令：

```powershell
# backend，Windows需Git的sh在PATH，GOTMPDIR使用足够空间的目录
go test ./internal/repository ./internal/handler ./internal/handler/admin ./internal/service ./internal/server/routes ./internal/handler/dto
go test -tags unit ./internal/service -run TestTeamInvitation -count=1
go build ./cmd/server
# frontend
pnpm run build
pnpm exec vitest run src/api/__tests__/client.spec.ts src/views/user/__tests__/TeamsView.spec.ts src/views/user/__tests__/UsageView.spec.ts src/views/admin/__tests__/UsageView.spec.ts src/components/teams/__tests__/TeamInvitationEmailButton.spec.ts src/components/admin/usage/__tests__/UserTokenRanking.spec.ts src/components/admin/usage/__tests__/UsageCleanupDialog.spec.ts
```

数据库查询测试使用SQL mock，邮件测试使用本地SMTP服务；浏览器布局使用mock API。没有新建隔离数据库，没有向真实邮箱发信。迁移282在真实PostgreSQL执行、真实SMTP投递/收件和线上数据对账仍须部署验收。

本地结果：相关六个后端包回归通过；最后修改后的 handler 包重新完整通过，邀请邮件 unit 测试通过，服务构建通过。前端7个测试文件、84项测试通过，包含UTC筛选保留、返回本人范围、邀请发送/失败/过期禁用；修改文件ESLint与前端生产构建检查。浏览器检查覆盖明暗主题、390px布局、团队标记、成员汇总和邀请按钮（mock API）。

## Review

Findings: 本地已验证范围内未发现阻塞问题；上述真实环境验证未完成，不据此认定可直接生产上线。

- 范围：记录整合、原页面UI、团队成员汇总和邀请邮件；无资金计费规则变动。
- 兼容：保留未显式指定payer的旧查询口径、旧邀请链接和旧Key历史记录。
- 异常：越权、角色撤销、过期邀请、冷却、SMTP失败、结果不明均有拒绝或明确状态。
- 重复逻辑：复用现有表格、主题、邮件模板/SMTP和加密器；归属筛选共用查询助手。
- 验证：后端权限/SQL查询/模板与SMTP测试、前端交互测试、编译及浏览器布局检查；真实部署验收另行执行。

安全五关：登录身份、团队与平台角色授权、归属/ID/邮箱/时间参数检查、按用户和团队组合限定数据、参数化SQL与邮件模板转义。发送不信任客户端提供的收件人或链接。
