# 管理后台路由参考

从原 AGENTS.md 迁出的开发参考；修改对应功能前按 AGENTS 索引读取相关章节，无需每次通读。验证、授权和通用行为以当前 AGENTS.md 为准；实现细节以源码和最新接口文档为准。

表中路由迁自原规则；新增或修改接口以 internal/admin/routes.go 与 permissions.go 为权威，并更新相关 API 分册。

## 目录

- [路由清单（与 `routes.go` 对齐）](#路由清单与-routesgo-对齐)
- [后台账号新增路由](#后台账号新增路由)

## 路由清单（与 `routes.go` 对齐）

| 方法 | 路径 | 鉴权 | 说明 |
|------|------|------|------|
| GET | `/admin/realtime.html`、`/admin/api/realtime/summary`、`/admin/api/realtime/clients`、`/admin/api/realtime/events` | realtime 查看权限 | 实时通信观测、实际连接与近期异常，只读；见 [协议](api/admin-realtime.md) |
| GET | `/admin/api/realtime/network`、`/admin/api/realtime/network/room` | realtime 查看权限；同行网络及房间详情另需 companions 查看权限 | 在线用户私信连线、同行房间大圈与房主标记、房间群聊/成员事件记录；见 [网络协议](api/admin-realtime.md#在线关系图) |
| GET | `/admin/api/realtime/clients/detail` | realtime 查看权限；房间弹幕另需 companions 查看权限 | 采样连接详情、联系人与账号私信流首屏 / 房间弹幕，业务存储记录；见 [详情协议](api/admin-realtime.md#连接详情与消息内容) |
| GET | `/admin/api/realtime/clients/conversations`、`/admin/api/realtime/clients/messages` | realtime 查看权限 | 联系人分页、全部私信流 / 单联系人筛选的历史与增量，头像与昵称批量投影；见 [详情协议](api/admin-realtime.md#消息连接响应与分页) |
| GET | `/admin/`、`/admin` | 公开 | 302 跳转 `/admin/login.html` |
| GET | `/admin/login.html` | 公开 | 登录页 |
| GET | `/admin/announcements.html` | announcements读取 | 活动&通知页 |
| GET / POST | `/admin/api/announcements` | announcements读/写 | 通知分页可按状态筛选，或新建通知 |
| GET / PUT | `/admin/api/announcements/:notice_id` | announcements读/写 | 通知详情、修改或按已保存版本撤回，CAS保存 |
| GET | `/admin/index.html` | 会话 | 管理首页，服务端返回 HTML 前校验会话 |
| GET | `/admin/dashboard.html` | 会话 | 响应式运营工作台，服务端返回 HTML 前校验会话 |
| GET | `/admin/more.html` | 会话 | 移动端低频功能入口，服务端返回 HTML 前校验会话 |
| GET | `/admin/route_groups.html` | 会话 | 聚合路线运营页，服务端返回 HTML 前校验会话 |
| GET | `/admin/scenic_spot_detail.html?spot_id=<id>` | 景点查看 | 单个景点的只读详情，复用景点详情接口与后台图片权限 |
| GET | `/admin/track_submissions.html` | 会话 | 轨迹投稿审核页，服务端返回 HTML 前校验会话 |
| GET | `/admin/static/*filepath` | 公开 | 内置静态资源 |
| GET | `/admin/ai_usage.html` | AI 使用查看 | AI 统计、任务、控制与价格估算页面 |
| GET | `/admin/api/ai/tasks` | AI 使用查看 | 任务筛选/实时列表与游标分页 |
| GET | `/admin/api/ai/statistics` | AI 使用查看 | Token/费用/成功率及功能/模型/日期分组 |
| GET | `/admin/api/ai/quotas` | AI 使用查看 | 独立实时配额快照（今日已用、剩余、并发槽位） |
| PUT | `/admin/api/ai/policies/:feature/quota` | AI 配置操作 + AI 查看 | 只调整每日配额，保留计数与其他配置 |
| GET | `/admin/api/ai/settings` | AI 使用查看 | 持久化状态、功能策略、模型价格和今天用量 |
| GET | `/admin/api/ai/tasks/:task_id` | AI 使用查看 | 任务及请求明细、业务结果和重试关联 |
| POST | `/admin/api/ai/tasks/:task_id/cancel` | AI 任务操作 + AI 查看 | 登记中断，保存阶段拒绝；消耗保留 |
| POST | `/admin/api/ai/tasks/:task_id/retry` | AI 任务操作 + AI 查看 + 源业务操作 | 重读当前资料并创建关联重试任务 |
| PUT | `/admin/api/ai/policies/:feature` | AI 配置操作 + AI 查看 | CAS保存自动暂停、请求预算（0不限）/并发和提醒阈值 |
| PUT | `/admin/api/ai/prices` | AI 配置操作 + AI 查看 | CAS保存仅对未来请求生效的估算价格 |
| POST | `/admin/api/login` | 公开 | bcrypt 校验，成功后下发 `admin_session` cookie |
| POST | `/admin/api/logout` | 公开 | 删除 session + 清 cookie |
| GET | `/admin/api/me` | 公开 | 返回当前会话；未登录返回 401 |
| GET | `/admin/api/releases` | 鉴权 | 列出发布记录，支持 `platform` / `status` 过滤 |
| GET | `/admin/api/dashboard` | 鉴权 | 业务库即时统计；`period=day|week|month`，返回同进度上周期对比、用户转化、审核/反馈效率、内容质量、互动、同行与日趋势，已知运动类型在 `content.types` 中附带 `theme_color` |
| GET | `/admin/api/dashboard/tables` | 工作台与对应模块读取权限 | 指定 `table=cities、cohorts、versions、companions、backlog`，城市与同行接受 `period=day、week、month`；城市接受正整数 `page`（默认 1，每页 10 条）及 `sort=supply、navigations、collectors`（默认 navigations），响应含 `pagination`、`sort` 和全局峰值 `peak`。版本分布按可用性附带 `active_devices` 和 `latest_version` |
| GET | `/admin/api/users/statistics` | 用户查看 | 用户总数、性别/星座/年龄分布、`track_output` 云端轨迹产出分层；`user_cities` 返回规范化 `region_id/name/country_code/province_id/province_name/province_map_code/count`，按目录合并新旧城市编码，每人只计入一个城市，未知编码归入未知；见 [地域统计](api/admin-regions.md#用户地域统计) |
| GET | `/admin/api/companions/statistics` | 鉴权 | 同行会话当前活跃数、所选周期创建/结束/自动结束数、平均参与人数 |
| GET | `/admin/api/companions/usage-statistics` | 鉴权 | days=1/7/30，创建与结束趋势、按本周期创建房间统计的实际参与人数分布 |
| GET | `/admin/api/route-groups/statistics` | 鉴权 | 至少有一条已完成公开轨迹的 active 路线组中心点、覆盖城市和公开成员数分布，不受列表类型/城市筛选及 100 条上限影响 |
| POST | `/admin/api/releases` | 鉴权 | 发布/覆盖一个版本（按 `(platform, version_code)` 幂等） |
| PUT | `/admin/api/releases/:version_code/policy` | 发布管理写权限 | 更新当前下发的 Android 升级策略，冲突返回 409。见[后台升级策略](api/upgrade.md#后台修改当前升级策略) |
| DELETE | `/admin/api/releases/:id` | 鉴权 | 删除一条发布记录，并尽力删除落在本机 `<LogDir>/static/release/` 的安装包文件；独立留存的 changelog 不受影响 |
| GET | `/admin/api/releases/changelogs` | 鉴权 | 版本更新日志（`platform` 过滤，默认 android），来自 `app_release_changelogs`，发布记录删除后仍留存 |
| POST | `/admin/api/releases/upload-package` | 鉴权 | multipart 上传安装包到 `<LogDir>/static/release/<platform>/` |
| GET | `/admin/api/releases/upload-token` | 鉴权 | 旧 OSS 直传 STS 凭证接口，前端不再使用 |
| GET | `/admin/api/releases/client-statistics` | 鉴权 | 客户端活跃统计：`days=7|30`，版本/机型/系统版本分布、按日版本活跃趋势与最新发布版本渗透概况（含低于强升线设备数） |
| GET | `/admin/api/static/*filepath` | 鉴权 | 后台静态资源代理，从 `<LogDir>/static/` 读取头像等资源；后台页面不要直接访问需业务 JWT 的 `/api/v1/static/*` |
| GET | `/admin/api/users` | 用户查看 | 用户列表，支持 `title` 昵称模糊搜索、`is_internal` / `province_code` / `city_code` / `gender` / `level` / `restricted` 组合筛选及 cursor 翻页；旧 `zodiac_sign` 参数兼容。等级按现有 XP 规则计算后在 total/分页前筛选，返回权威 `level_options`；当前页批量补 `last_active_at`、`active_days_7d`、`level`、`follower_count`，行不返回星座/限制详情。见 [列表协议](api/admin-users.md#列表) |
| GET | `/admin/api/users/:user_id` | 用户查看 | 用户资料、最近活跃/近7天活跃天数、生日派生星座、只读手机号/所在地及受保护背景图入口；见 [资料协议](api/admin-users.md) |
| PUT | `/admin/api/users/:user_id` | 用户操作 | 仅更新已提交的昵称、签名、性别、生日与 `is_internal`；显式提交手机号返回400 |
| GET | `/admin/api/users/:user_id/overview` | 用户查看 | 独立读取关注数、粉丝数、获赞数与完整级别，使用原有规则，不结算奖励 |
| GET | `/admin/api/users/:user_id/avatar` | 用户查看 | 独立解析该用户的头像缓存，重定向到受保护的头像资源 |
| GET | `/admin/api/users/:user_id/background` | 用户查看 | 代理读取该用户已设置的背景图，不下发原始 OSS URL，不允许指定任意图片源 |
| PUT | `/admin/api/users/:user_id/internal` | 鉴权 | 仅更新 `is_internal` 内部人员标识；普通资料更新保留该字段 |
| GET | `/admin/api/users/:user_id/restrictions/current` | 鉴权 | 查询当前账号限制；无生效限制返回 404 |
| POST | `/admin/api/users/:user_id/restrictions` | 鉴权 | 创建账号限制；`expires_at` 为空表示永久，操作人取 admin session 用户名 |
| DELETE | `/admin/api/users/:user_id/restrictions/current` | 用户操作 | 必传 `restriction_id`，只解除对应仍生效的记录；状态变更时返回409 |
| GET | `/admin/api/place-candidates` | 轨迹查看 | 保留兼容的候选队列 API，页面改为详情单条处理 |
| GET | `/admin/api/tracks/:track_id/place-candidates` | 轨迹查看 | 单条轨迹当前有效候选，404 无候选，409 源变化 |
| POST | `/admin/api/place-candidates/:track_id/confirm` | 轨迹操作 | 确认指定候选为轨迹主景点并同步内部景点关联 |
| POST | `/admin/api/place-candidates/:track_id/dismiss` | 轨迹操作 | 忽略当前轨迹的景点候选 |
| GET | `/admin/api/companions` | 鉴权 | 同行会话列表，按标题、发起人、运动类型、`status=active\|ended` 或发起人省市筛选并使用游标翻页 |
| GET | `/admin/api/companions/:session_id` | companions 读取权限 | 房间、成员、位置与弹幕；用户ID和弹幕ID为十进制字符串，额外具备tracks读取权限时返回各成员track摘要及member_tracks_warning；见[成员轨迹](admin-workflows.md#同行成员轨迹) |
| GET | `/admin/api/tracks` | 鉴权 | 轨迹列表，支持 `q`（标题或部分编号）、`title` / `user_name` 模糊搜索、`province_code`（展开为省内城市集合，`city_code` 优先）/ `city_code` / `status`（1 公开、2 私密、0 已删除，默认排除已删除）/ `track_type` / `is_featured`（1 精品、0 非精品）/ `missing` 筛选及 cursor 翻页，按页返回 `labels` |
| POST | `/admin/api/tracks/import` | 轨迹操作 | 批量导入轨迹文件归属内部人员，multipart `files`（≤50）+ `owner_user_id` + `track_type` + `coordinate_system`，逐文件返回结果 |
| GET | `/admin/api/tracks/statistics` | 轨迹查看 | period=day/week/month，默认 month；已完成云端轨迹类型分布和贡献用户前十，按北京时间入库时间统计 |
| GET | `/admin/api/cities` | 鉴权 | 返回内置城市/省份 Code、名称与省市层级，供轨迹和景点选择器使用 |
| POST | `/admin/api/regions/:node_id/photos` | 地区操作 | 上传已保存省份/城市的图片文件，返回图片元数据；前端自动PUT保存关联，限制见 [地区目录](api/regions.md) |
| PUT | `/admin/api/regions/:node_id/photos` | 地区操作 | `{base_photos,photos}` 独立保存图片数组，照片基线冲突返回409，不保存文字；返回 `{node,version}` |
| POST | `/admin/api/regions/photos/pixabay/search` | 地区操作 | 人工查询3张Pixabay候选，24小时缓存，不自动导入；需服务端配置 `PIXABAY_API_KEY` |
| POST | `/admin/api/regions/:node_id/photos/pixabay/import` | 地区操作 | 按缓存候选ID下载API原始地址，等比缩至960×720以内保存到本站，返回Photo；前端自动PUT保存关联 |
| POST | `/admin/api/scenic-spots/:spot_id/photos` | 景点操作 | 图片上传；可选 `draft=1` 仅暂存并返回图片，不更新景点版本；省略时保持追加图片并保存 |
| PUT | `/admin/api/scenic-spots/:spot_id/photos` | 景点操作 | `{expected_version,photos,gallery_prefix?}` 按版本独立保存目录图片及混排顺序，返回景点；仅接受当前目录图片和已收录实拍的排序键；高德外链先下载压缩为本站WebP，不重新查询POI或保存未提交文字 |
| GET | `/admin/api/tracks/:track_id` | 鉴权 | 返回 `{track, user_name, avatar_url, user_id_text, geo?}`：轨迹详情、只读上传者昵称和头像、主景点与 GCJ02 简化线；`user_id_text` 保留字符串兼容，表单不展示用户 ID，不提交归属信息，服务端拒绝变更归属人 |
| GET | `/admin/api/tracks/:track_id/assets/:asset` | 轨迹查看 | 只读图片与原始文件资源，raw 按附件下载；asset 白名单与错误码见 [资源协议](api/admin-tracks.md#详情资源展示与下载) |
| GET | `/admin/api/tracks/:track_id/photos` | 轨迹查看 | 该轨迹的用户随拍、审核状态及地图坐标 |
| GET | `/admin/api/tracks/:track_id/photos/:id/image` | 轨迹查看 | 读取属于该轨迹的随拍 JPEG |
| DELETE | `/admin/api/tracks/:track_id/previews` | 轨迹操作 | 即时清空单条轨迹的四图引用，使符合条件的记录重新进入客户端补图队列 |
| POST | `/admin/api/tracks/:track_id/description/generate` | 轨迹操作 | 单条 AI 联网生成候选说明、来源及 source_version，不写轨迹，见 [协议](api/admin-tracks.md#路线说明与-ai-联网填写) |
| PUT | `/admin/api/tracks/:track_id/description` | 轨迹操作 | 保存已代入的候选说明，版本核对与CAS，仅写说明及人工来源，不提交其他草稿；见 [协议](api/admin-tracks.md#路线说明与-ai-联网填写) |
| POST | `/admin/api/tracks/:track_id/place-refresh` | 轨迹操作 | 同步触发单条轨迹重新景点识别；任务忙 409，无索引 404 |
| POST | `/admin/api/tracks/:track_id/scenic-spot` | 轨迹及景点操作 | 地图 POI 设置主景点，复用/创建目录并比较旧关联 ID；仅更新景点关系 |
| GET | `/admin/api/tracks/map-config` | 轨迹查看 | 轨迹详情地图的高德 Web Key 配置（service_host 指向 `/admin/api/tracks/amap-service`） |
| GET | `/admin/api/tracks/amap-service/*filepath` | 轨迹查看 | 高德 JS API 服务代理，捕获并转发 POI 查询等子路径（与景点地图同一实现） |
| PUT | `/admin/api/tracks/:track_id` | 鉴权 | 更新轨迹业务字段（不改 ID、轨迹点与创建/更新时间）；城市/类型更新已有地图索引，状态/进行状态/原始文件变化时清理并按可索引条件重新排队 |
| DELETE | `/admin/api/tracks/:track_id` | 鉴权 | 删除轨迹（页面文案为下架）：标记 `status=0`，并清理收藏、地图索引任务、geo index、路线组成员 |
| POST | `/admin/api/tracks/:track_id/restore` | 鉴权 | 恢复已下架轨迹：还原为公开、清空 `deleted_at` 并重新排队地图索引；收藏与路线组成员关系不可恢复。详情弹窗对已下架轨迹把删除按钮换成恢复 |
| POST | `/admin/api/tracks/:track_id/purge` | 鉴权 | 彻底删除已下架轨迹（仅限 `status=0`，不可恢复）：事务物理删除主表与全部关联数据（轨迹点/收藏/导航/索引/路线组成员/景点关联与识别记录/点赞/评论全套/投稿全套），成功后尽力删 OSS 原始文件与预览图（`OSSTokenService.DeleteUserObjects`，仅限用户内容前缀、按精确 key 授权，失败返回 `oss_warning` 不阻断）。详情弹窗对已下架轨迹主按钮为「彻底删除」，前端双重确认 |
| GET | `/admin/api/feedbacks` | 鉴权 | 意见反馈列表，补充用户名称，支持 `status` / `app_version` / `phone` / `cursor` / `limit` |
| GET/PUT | `/admin/api/feedback-correction-config` | 鉴权 | 读取含停用项的完整配置，按 version 条件保存；冲突返回 409 |
| GET | `/admin/api/feedbacks/:feedback_id` | 鉴权 | 意见反馈详情 |
| PUT | `/admin/api/feedbacks/:feedback_id/status` | 鉴权 | 更新反馈处理状态与用户可见 `reply`；`resolved` 时 `reply` 必填 |
| GET | `/admin/api/feedbacks/:feedback_id/images/:image_id` | 鉴权 | 读取反馈图片 |
| GET | `/admin/api/analytics/sync-summaries` | 鉴权 | 埋点 OSS 同步摘要列表，支持 `status` / `limit` / `offset` |
| GET | `/admin/api/analytics/health` | analytics 读取权限 | 工作台只读归档健康状态，独立异步加载；不触发同步或 OSS 请求 |
| GET | `/admin/api/route-groups` | 鉴权 | 路线组列表，支持 `track_type` / `province_code`（服务端展开为省内城市集合）/ `city_code` 筛选与 `limit` / `offset` 分页；仅返回有已完成公开成员的路线组，`member_count` 为这些成员的数量。返回 `total`、`next_offset`、`has_more`、`area_id`、目录区域摘要和 `grouping`。见[聚合规则](admin-workflows.md#运营聚合路线)。 |
| GET | `/admin/api/route-groups?view=directory` | 地图模式查看 | 按同样的运动类型及覆盖省市筛选返回完整轻量目录。`data.total` 是匹配的原始路线组数，`items` 每项包含 `group_id`、`name`、`track_type`、`member_count`、`grouping` 及可选的 GCJ02 `map_point`。归到主景点目录时，`grouping.scenic_spot_id` 可打开对应景点详情。`limit` 和 `offset` 只适用于默认列表模式。 |
| GET | `/admin/api/route-groups/scenic-members` | 地图模式查看 | 按 `scenic_id`、归属 `grouping_city_code`、`district_id` 和与目录相同的运动类型及覆盖省市筛选定位景点。按 `limit` / `offset` 分页返回该节点的公开成员，包含 `items`、`total`、`member_offset`。成员的 `group_id` 用于从单条轨迹进入已有路线组维护。 |
| GET | `/admin/api/route-groups/:group_id` | 鉴权 | 路线组详情、与列表同口径的 `grouping`、可识别的 `coverage_city_names`、`area_id` 对应区域信息及成员轨迹。只统计并分页返回已完成公开的成员，无此类成员时返回 404。返回实际 `member_offset`，越界时定位到最后一页。归属读取失败时可省略 `grouping` |
| PUT | `/admin/api/route-groups/:group_id/name` | 鉴权 | 人工改名 |
| DELETE | `/admin/api/route-groups/:group_id/members/:track_id` | 鉴权 | 从路线组移除成员轨迹 |
| PUT | `/admin/api/route-groups/:group_id/representative` | 鉴权 | 指定代表轨迹 |
| GET/PUT | `/admin/api/route-groups/:group_id/introduction` | 地图模式查看 / 操作 | 查询或直接保存后台简介和补充字段。PUT 必填 `zh.summary`，中文标题使用路线组名称。尚未保存内容时，GET 返回按规则生成的简介。 |
| POST | `/admin/api/route-groups/:group_id/introduction/generate` | 地图模式操作 | 手动生成中文简介候选，返回 `summary` 供编辑后保存 |
| GET | `/admin/api/track-photos` | 内容审核查看 | 按状态分页，每页五条轨迹 |
| GET | `/admin/api/track-photos/:id/image` | 内容审核查看 | 受保护 JPEG |
| POST | `/admin/api/track-photos/:id/review` | 内容审核操作 | 按照片版本通过、驳回或撤销通过 |
| GET | `/admin/api/scenic-spots/:spot_id/user-photos` | 景点查看 | 默认返回已通过实拍及收录状态。selection=included 只取已收录，selection=candidates 只取待选，均按筛选结果分页。首屏返回 candidate_count，已收录实拍需要分页时首屏另含 included_count。照片提供 size_bytes，非空筛选页的 sources 按 track_id 提供昵称、头像与运动开始时刻。原 included=1 继续用于已公开景点的收录列表 |
| GET | `/admin/api/scenic-spots/:spot_id/user-photos/:id/image` | 景点查看 | 验证景点关联与公开状态后读取图片 |
| POST | `/admin/api/scenic-spots/:spot_id/user-photos/:id` | 景点操作 | 按照片版本收录或下架。抽屉批量上架时逐张提交 revision 和 scenic_choice。用户实拍说明只读，传入 gallery_caption 文本将被拒绝 |
| GET | `/admin/api/track-submissions` | 鉴权 | 按状态、难度、风险、运动类型、用户和待审时长筛选，支持最早优先及时间/编号游标翻页 |
| GET | `/admin/api/track-submissions/:submission_id` | 鉴权 | 投稿、轨迹、审核流水及展示元数据；所有状态由当前页详情弹窗展示，见 [投稿接口](api/track-submission.md#7-管理后台审核) |
| POST | `/admin/api/track-submissions/:submission_id/review` | 鉴权 | 按 expected_revision 通过或驳回投稿 |

### 图片文件信息

省市/景点本站图片资源可传 `?photo_info=1`，返回 `{code:0,data:{width,height,size_bytes}}`。沿用原静态资源会话和模块查看权限、路径校验及no-store，仅允许`regions`/`scenic_spots`下的JPG/PNG/WebP；只读本地文件头和实际文件长度，不访问第三方URL。缺文件404，信息不可用不会阻止图片区其他操作。普通资源请求仍返回图片字节。

高德景点图片在写入及存量同步时下载成本站WebP，横图宽1024、竖图高720，质量75；文件完成后才保存关联，图片信息读取压缩后的实际文件。`POST /admin/api/scenic-spots/provider-content/backfill` 增加 `photos_cached`、`photos_failed` 图片计数，已同步文字的记录仍检查外链图片，不在GET请求中迁移。详情见[高德景点图片本地存储](track-place-discovery.md#高德景点图片本地存储)。

### 城市地铁线网

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/admin/api/regions/subway-network` | 城市查看 | 按地区节点旧键读取已发布线网，地图使用 GCJ02 投影 |
| POST | `/admin/api/regions/subway-network/:region_key/refresh` | 城市操作 | 读取指定城市公开 OSM 数据并更新线网，走同源和审计校验 |
| GET | `/admin/api/regions/map-config` | 城市查看 | 提供既有高德 Web 地图配置，安全码保留在服务端 |
| GET | `/admin/api/regions/amap-service/*filepath` | 城市查看 | 使用既有同源高德地图服务代理 |

### 国家删除

`DELETE /admin/api/regions/:node_id` 使用城市管理操作权限、同源校验与先审计后写，JSON为`{expected_version}`。仅非中国国家根节点可删除，实际将整棵国家子树归档并返回完整目录，保持历史编码与资源；中国和单个省市拒绝。目录版本不符409，详情见[地区后台管理](api/regions.md#后台管理)。

### 后台账号新增路由

| 方法 | 路径 | 权限 | 说明 |
| --- | --- | --- | --- |
| GET | `/admin/accounts.html` | 管理员 | 账号与最近操作日志 |
| GET | `/admin/password.html` | 登录 | 本人账号安全，临时密码账号仅可先改密 |
| GET | `/admin/forgot-password.html` | 公开 | 邮箱找回密码页面 |
| GET | `/admin/access.html` | 登录 | 授权页面入口；无权限时联系管理员 |
| GET | `/admin/api/accounts` | 管理员 | 账号列表与模块目录，含可选 `last_login_ip`、`last_login_location`，不下发密码哈希 |
| POST | `/admin/api/accounts` | 管理员 | 新建账号，临时密码必须修改 |
| PUT | `/admin/api/accounts/:username` | 管理员 | 按 revision 修改名称、身份、状态和权限 |
| POST | `/admin/api/accounts/:username/reset-password` | 管理员且迁移期 | 仅未绑定邮箱、旧入口未永久关闭时可应急重置 |
| POST | `/admin/api/password` | 登录 | 验证原密码、修改本人密码并使全部登录失效 |
| GET | `/admin/api/security` | 本人 session | 本人邮箱验证状态和邮件能力，不下发挑战摘要 |
| POST | `/admin/api/security/email/current-code` | 本人 session | password；发送原邮箱换绑证明码 |
| POST | `/admin/api/security/email/send-code` | 本人 session | password/email/current_code；新邮箱验证，换绑必须有原邮箱证明 |
| POST | `/admin/api/security/email/verify` | 本人 session | code；验证保存并退出全部登录 |
| GET | `/admin/api/password-recovery/status` | 公开 | 是否已配置邮件能力，不含账号信息 |
| POST | `/admin/api/password-recovery/request` | 公开 | username/email，通用 202，异步有界发送 |
| POST | `/admin/api/password-recovery/complete` | 公开 | username/email/code/password/confirmation；验证后设置密码，不自动登录 |
| GET | `/admin/api/audit-logs` | 管理员 | 可选 username 精确筛选操作人、operation 筛选操作类型，返回筛选后最近 100 条发起/结果日志 |

AI 使用完整协议见 [admin-ai](api/admin-ai.md)，运行与计费边界见 [AI 使用运行说明](ai-usage.md)。

### 景点列表摘要

`GET /admin/api/scenic-spots?view=summary`沿用景点查看权限，返回目录所需的编号、名称、等级、省市展示名、图片数、人工/自动类型及关联轨迹数，不返回分类、简介、照片URL或来源明细。完整列表与摘要均先按景区等级5A→1A→未知、同级关联轨迹数降序、同数ID升序全局排序后分页，计数与按钮口径一致，末页不误报更多。不传view仍返回原完整条目；查看详情继续用既有单条接口。分页和筛选规则及字段见[省市筛选协议](api/admin-regions.md#景点目录轻量摘要)。

共享轨迹编辑弹窗统一分区与只读文件指标见[轨迹详情协议](api/admin-tracks.md#编辑字段与坐标预览)。PUT拒绝start_time/end_time/distance/duration/calories_burned/elevation_gain/avg_speed_kmh及旧版track_screenshot_url，地图浮窗附近结果归入景点识别区。

## 埋点归档健康

`GET /admin/api/analytics/health`使用后台独立session及analytics读取权限，返回`{code:0,data:{state,label,message,checked_at,last_finished_at?,next_due_at?}}`。时间为带时区的时刻，由AdminTime按北京时间展示。`state`为normal/warning/error/pending/disabled/unknown；首次等待或主动停用不冒充成功，日志读取失败返回unknown而非绿色。接口只查询最新一条摘要并检查非敏感运行配置，无文件路径、事件内容或凭证；3秒读取超时，不发起OSS探测、同步、补传或写操作。具体逾期和首次等待规则见[同步日志流程](admin-workflows.md#查看埋点同步摘要)。

## 背景音乐

`/admin/music.html`新增独立music模块。GET/POST `/admin/api/music`、PUT `/admin/api/music/:music_id`以及GET版本化audio/cover资源，权限与上传协议见[乐库](api/music.md)。共享导航、模块清单和中文审计同时接入，操作员需明确授予新模块权限。

`PUT /admin/api/music/layout`用于卡片排序和分区上下架，归属既有music写权限、同源与审计；不接收文件或覆盖隐藏资料，批量CAS与失败重读见[布局协议](api/music.md#卡片排序与上架分区)。

`DELETE /admin/api/music/:music_id`归属music写权限、同源与审计，JSON revision条件删除目录，原媒体保留；见[乐库删除](api/music.md#卡片操作与删除)。
