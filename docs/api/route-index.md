# API 路由索引

> 只用于快速定位接口文档；完整请求/响应以对应分册为准。轨迹详情及摘要的 `labels` 包含经正式成果清单确认的“与友同行”标签（并返回 is_companion），景区文案包含可选等级，见 [统一轨迹标签](track.md#统一轨迹标签-labels)。

| 接口 | 方法 | 路径 | 需要认证 | 文档 |
| --- | --- | --- | --- | --- |
| 作者查看跟随成果轨迹 | GET | `/track/:track_id/navigation/results` | JWT，仅原轨迹作者；不开放他人私密成果 | [跟随成果列表](collect-navigation.md#作者查看跟随成果轨迹) |
| 运营工作台概览及专题统计 | GET | `/admin/api/dashboard`, `/admin/api/dashboard/tables` | 后台 session、dashboard 及对应模块读取权限 | [工作台统计](../admin-workflows.md#运营工作台统计) |
| 后台实时通信统计、连接与近期异常 | GET | `/admin/api/realtime/summary`, `/admin/api/realtime/clients`, `/admin/api/realtime/events` | 后台session，realtime查看权限 | [admin-realtime](admin-realtime.md) |
| 在线私信关系图 / 同行房间圈选、群聊与成员事件 | GET | `/admin/api/realtime/network`, `/admin/api/realtime/network/room` | 后台session，realtime查看权限；同行网络与房间详情另需companions查看权限 | [admin-realtime](admin-realtime.md#在线关系图) |
| 后台连接详情与账号私信流 | GET | `/admin/api/realtime/clients/detail`, `/admin/api/realtime/clients/conversations`, `/admin/api/realtime/clients/messages` | 后台session，realtime查看权限；房间弹幕另需companions查看权限 | [admin-realtime](admin-realtime.md#连接详情与消息内容) |
| 消息未读汇总 | GET | `/messages/summary` | JWT | [messages](messages.md#摘要与已读) |
| 通知列表 / 已读 | GET / POST | `/messages/notices`, `/messages/notices/read` | JWT | [messages](messages.md#通知与互动) |
| 互动分页 / 已读 | GET / POST | `/messages/interactions`, `/messages/interactions/read` | JWT | [messages](messages.md#通知与互动) |
| 全部已读 | POST | `/messages/read-all` | JWT | [messages](messages.md#摘要与已读) |
| 私信会话 / 黑名单（头像复用本站缓存） | GET | `/messages/conversations`, `/messages/blacklist` | JWT | [messages](messages.md#私信) |
| 会话元信息（含本站头像地址） | GET | `/messages/conversations/:peer_id` | JWT | [messages](messages.md#私信) |
| 单方删除聊天记录 | DELETE | `/messages/conversations/:peer_id` | JWT，允许受限账号清除本人历史 | [messages](messages.md#私信) |
| 私信历史 / 增量 / 发送（轨迹卡片含运动用户、指标与城市） | GET / POST | `/messages/conversations/:peer_id/messages` | JWT，发送检查账号限制 | [messages](messages.md#私信) |
| 按客户端ID恢复发送结果 | GET | `/messages/conversations/:peer_id/messages/by-client/:client_id` | JWT | [messages](messages.md#私信) |
| 会话已读 / 拉黑或解除 | POST / PUT | `/messages/conversations/:peer_id/read`, `/messages/conversations/:peer_id/block` | JWT | [messages](messages.md#私信) |
| 消息模块MQTT凭证 | POST | `/messages/mqtt/credentials` | JWT | [messages](messages.md#实时连接) |
| 后台通知按状态分页 / 新建（按北京时间编辑发布时刻） | GET / POST | `/admin/api/announcements` | announcements 读/写 | [messages](messages.md#活动通知管理) |
| 后台通知详情 / 修改撤回 | GET / PUT | `/admin/api/announcements/:notice_id` | announcements 读/写 | [messages](messages.md#活动通知管理) |
| 后台 AI 实时配额 / 独立调整 | GET / PUT | `/admin/api/ai/quotas`, `/admin/api/ai/policies/:feature/quota` | AI 使用读取 / AI 配置操作及读取 | [admin-ai](admin-ai.md#实时配额与独立调整) |
| 后台 AI 任务列表 / 统计 / 设置读取 | GET | `/admin/api/ai/tasks`, `/admin/api/ai/statistics`, `/admin/api/ai/settings` | AI 使用读取 | [admin-ai](admin-ai.md) |
| 后台 AI 任务详情 | GET | `/admin/api/ai/tasks/:task_id` | AI 使用读取 | [admin-ai](admin-ai.md) |
| 后台 AI 中断 / 重试 | POST | `/admin/api/ai/tasks/:task_id/cancel`, `/admin/api/ai/tasks/:task_id/retry` | AI 任务操作及 AI 读取，重试另需源业务操作 | [admin-ai](admin-ai.md) |
| 后台 AI 策略（请求上限0不限） / 价格 | PUT | `/admin/api/ai/policies/:feature`, `/admin/api/ai/prices` | AI 配置操作及 AI 读取 | [admin-ai](admin-ai.md) |
| 本人全部历史运动类型分布（次数/时长/里程/爬升） | GET | `/track/activity/type-distribution` | 是 | [运动类型分布](track.md#运动类型分布) |
| 本人年度活动指标（类型筛选、跨天记录分日） | GET | `/track/activity/calendar` | 是 | [年度活动指标](track.md#年度活动指标) |
| 本人全部历史个人纪录（含轨迹预览及被跟随计数） | GET | `/track/activity/records` | 是 | [个人纪录](track.md#个人纪录) |
| 本人全部历史探索足迹 | GET | `/track/activity/footprint` | 是 | [探索统计](track-footprint.md#全国探索统计) |
| 本人省份/城市足迹卡片与总数 | GET | `/track/activity/footprint/tracks` | 是 | [对应轨迹](track-footprint.md#对应轨迹列表) |
| 后台景点目录（名称、地区、缺项及资料类型筛选） | GET | `/admin/api/scenic-spots` | 后台景点读权限 | [景点管理](admin-regions.md#景点管理) |
| 后台景点状态调整（详情删除按 archived 归档） | POST | `/admin/api/scenic-spots/:spot_id/status` | 后台景点写权限 | [track-place-discovery.md](../track-place-discovery.md#后台景点删除归档) |
| 后台景点等级编辑与详情 | GET / PUT | `/admin/api/scenic-spots/:spot_id` | 后台景点读/写权限 | [景区等级采集与下发](../track-place-discovery.md#景区等级采集与下发) |
| 后台独立景点详情页 | GET | `/admin/scenic_spot_detail.html?spot_id=<id>` | 后台景点查看权限 | [景点管理](admin-regions.md#景点管理) |
| 存量景点资料、等级补采及高德图片下载压缩 | POST | `/admin/api/scenic-spots/provider-content/backfill` | 后台景点写权限 | [景区等级采集](../track-place-discovery.md#景区等级采集与下发)、[图片本地存储](../track-place-discovery.md#高德景点图片本地存储) |
| 发现景点列表（含本站 photos 相册、scenic_grade、track_count、has_boundary、可选 center；等级优先、同级按轨迹数降序分页；兼容按边界筛选） | GET | `/track/discover/scenic-spots` | 是 | [track.md](track.md#发现页与年度活动图表) |
| 景点园区边界（仅有目录数据时返回多边形） | GET | `/track/discover/scenic-spots/:spot_id/boundary` | 是 | [景点园区边界](track.md#景点园区边界) |
| 后台园区范围 | GET / PUT | `/admin/api/scenic-spots/:spot_id/boundary` | 景点读 / 写 | [园区范围](admin-regions.md#园区范围) |
| 查找园区边界候选 | POST | `/admin/api/scenic-spots/:spot_id/boundary/candidates` | 景点写 | [园区范围](admin-regions.md#园区范围) |
| 当前城市精品/景区/图形路线（城市、标签、运动类型筛选后分页） | GET | `/track/discover/routes` | 是 | [track.md](track.md#发现页与年度活动图表) |
| 当前城市图形标签完整计数（可按运动类型筛选） | GET | `/track/discover/shape-labels` | 是 | [track.md](track.md#发现页与年度活动图表) |
| 上报设备权限快照 | PUT | `/user/permission-snapshot` | 是 | [permission-snapshots.md](permission-snapshots.md) |
| 后台查看用户设备权限 | GET | `/admin/api/users/:user_id/permission-snapshots` | 后台 users 读取权限 | [permission-snapshots.md](permission-snapshots.md) |
| 后台用户画像与规范化城市归属统计 | GET | `/admin/api/users/statistics` | 后台 users 读取权限 | [用户地域统计](admin-regions.md#用户地域统计) |
| 后台用户列表（最近活跃及当时 App 版本、近7天活跃天数、等级筛选、批量级别与粉丝数） | GET | `/admin/api/users` | 后台 users 读取权限 | [admin-users.md](admin-users.md#列表) |
| 后台用户资料读取 / 编辑（手机号只读） | GET / PUT | `/admin/api/users/:user_id` | 后台 users 读 / 写权限 | [admin-users.md](admin-users.md#资料读取与保存) |
| 后台用户互动数据与级别 | GET | `/admin/api/users/:user_id/overview` | 后台 users 读取权限 | [admin-users.md](admin-users.md#互动数据与级别) |
| 后台用户头像 | GET | `/admin/api/users/:user_id/avatar` | 后台 users 读取权限 | [admin-users.md](admin-users.md#资料读取与保存) |
| 后台用户背景图 | GET | `/admin/api/users/:user_id/background` | 后台 users 读取权限 | [admin-users.md](admin-users.md#背景图) |
| 后台解除已确认的账号限制 | DELETE | `/admin/api/users/:user_id/restrictions/current?restriction_id=...` | 后台 users 写权限 | [admin-users.md](admin-users.md#账号限制与弹窗加载) |
| 创建轨迹（含跨天时间线、可选默认路线说明、异步补齐起点位置） | POST | `/track/create` | 是 | [track.md](track.md#1-创建轨迹) |
| 推荐轨迹列表（个性化 Feed Session，支持 `city_code` 筛选） | GET | `/track/recommend/list` | 是 | [track.md](track.md#2-推荐轨迹列表) |
| 轨迹详情（含默认路线说明、收藏状态、被跟随计数及可选主景区） | GET | `/track/:track_id/detail` | 是 | [track.md](track.md#3-轨迹详情)、[主景区标签](track.md#主景区标签) |
| 静态轨迹预览图片 | GET | `/track/:track_id/previews/:variant?v=<source_version>` | 是 | [track.md](track.md#静态轨迹预览图) |
| 历史预览待补列表 | GET | `/track/preview-backfill/list` | 是 | [track.md](track.md#历史轨迹预览补齐devmode) |
| 旧客户端历史路线说明待补列表 / GPS（当前 Android 已移除入口） | GET | `/track/description-backfill/list`, `/track/description-backfill/:track_id/data` | 是 | [track.md](track.md#历史路线说明补齐devmode) |
| 旧客户端历史路线说明补齐（当前 Android 已移除入口） | POST | `/track/description-backfill/:track_id/complete` | 是 | [track.md](track.md#历史路线说明补齐devmode) |
| 历史预览原始 GPS | GET | `/track/preview-backfill/:track_id/data` | 是 | [track.md](track.md#历史轨迹预览补齐devmode) |
| 历史预览四图上传地址 | POST | `/track/preview-backfill/:track_id/prepare` | 是 | [track.md](track.md#历史轨迹预览补齐devmode) |
| 历史预览四图提交 | POST | `/track/preview-backfill/:track_id/complete` | 是 | [track.md](track.md#历史轨迹预览补齐devmode) |
| 清空历史预览图（全站或按轨迹 ID） | POST | `/track/preview-backfill/clear` | 是 | [track.md](track.md#历史轨迹预览补齐devmode) |
| 获取 OSS STS 临时凭证 | GET | `/oss/sts-token` | 是 | [oss.md](oss.md#4-获取-oss-sts-临时凭证直传上传) |
| 轨迹评论列表 / 发表（公开、本人私密或获准同行成员） | GET / POST | `/track/:track_id/comments` | 是 | [track-comments.md](track-comments.md) |
| 单条评论 / 删除 | GET / DELETE | `/track/:track_id/comments/:comment_id` | 是 | [track-comments.md](track-comments.md) |
| 评论回复列表 | GET | `/track/:track_id/comments/:comment_id/replies` | 是 | [track-comments.md](track-comments.md) |
| 评论点赞人列表 | GET | `/track/:track_id/comments/:comment_id/likes` | 是 | [track-comments.md](track-comments.md) |
| 评论赞踩状态 | PUT | `/track/:track_id/comments/:comment_id/reaction` | 是 | [track-comments.md](track-comments.md) |
| 评论图片预约 | POST | `/track/:track_id/comments/images/prepare` | 是 | [track-comments.md](track-comments.md) |
| 评论图片读取 | GET | `/track/:track_id/comments/:comment_id/images/:image_id` | 是 | [track-comments.md](track-comments.md) |
| 点赞轨迹 | POST | `/track/:track_id/like` | 是 | [track-likes.md](track-likes.md) |
| 取消点赞 | DELETE | `/track/:track_id/like` | 是 | [track-likes.md](track-likes.md) |
| 轨迹点赞状态 | GET | `/track/:track_id/like/status` | 是 | [track-likes.md](track-likes.md) |
| 当前用户点赞过的轨迹列表（与收藏列表同构） | GET | `/track/liked/list` | 是 | [track-likes.md](track-likes.md) |
| 收藏轨迹（返回收藏状态及总数） | POST | `/track_collect` | 是 | [collect-navigation.md](collect-navigation.md#5-收藏轨迹) |
| 取消收藏轨迹（返回收藏状态及总数） | DELETE | `/track_collect` | 是 | [collect-navigation.md](collect-navigation.md#6-取消收藏轨迹) |
| 轨迹搜索列表（支持城市 / 运动类型 / 路线里程筛选） | GET | `/track/search/list` | 是 | [track.md](track.md#7-轨迹搜索列表) |
| 搜索筛选能力及按运动类型的里程分段 | GET | `/track/search/options` | 是 | [搜索筛选配置](track.md#搜索筛选配置) |
| 导航使用上报 | POST | `/track/:track_id/navigation/report` | 是 | [collect-navigation.md](collect-navigation.md#8-导航使用上报) |
| 撤销本人本地跟随成果关联（幂等） | DELETE | `/track/navigation/results/:result_session_id` | JWT，允许受限账号取消 | [成果关联与删除](collect-navigation.md#本地未上传成果删除) |
| 我的轨迹列表（含精品标识、当前用户收藏状态及总数） | GET | `/track/my/list` | 是 | [track.md](track.md#9-我的轨迹列表) |
| 用户主页已传轨迹 | GET | `/user/:user_id/tracks` | 是 | [user.md](user.md#个人主页轨迹列表) |
| 用户主页收藏轨迹 | GET | `/user/:user_id/collections` | 是 | [user.md](user.md#个人主页轨迹列表) |
| 他人主页喜欢的公开轨迹 | GET | `/user/:user_id/likes` | 是 | [user.md](user.md#喜欢的轨迹) |
| 获取用户详情 | GET | `/user/:user_id/detail` | 是 | [user.md](user.md#10-获取用户详情) |
| 更新轨迹信息（可补充默认路线说明） | PUT | `/track/:track_id/update` | 是 | [track.md](track.md#11-更新轨迹信息) |
| 删除轨迹 | DELETE | `/track/:track_id` | 是 | [track.md](track.md#12-删除轨迹) |
| 用户已收藏轨迹列表（含精品标识、当前用户收藏状态及总数） | GET | `/track/collected/list` | 是 | [collect-navigation.md](collect-navigation.md#13-用户已收藏轨迹列表) |
| 更新个人信息（含背景图、性别、生日） | PUT | `/user/profile/update` | 是 | [user.md](user.md#14-更新个人信息) |
| 查询自助注销入口是否可用 | GET | `/user/account/deletion` | JWT | [自助注销账号](user.md#自助注销账号) |
| 确认注销本人账号 | POST | `/user/account/deletion` | JWT，允许受限账号 | [自助注销账号](user.md#自助注销账号) |
| 绑定或更换本人手机号（短信验证、唯一占用） | PUT | `/user/profile/phone` | JWT，检查账号限制 | [user.md](user.md#绑定或更换手机号) |
| 更新最近确认所在地 | PUT | `/user/profile/location` | 是 | [user.md](user.md#更新最近确认所在地) |
| 获取地区目录（支持版本检查） | GET | `/regions/catalog` | 是 | [regions.md](regions.md) |
| 获取指定城市地铁线网 | GET | `/regions/subway-network` | 是 | [regions.md](regions.md#地铁线网) |
| 关注用户 | POST | `/user/:user_id/follow` | 是 | [user.md](user.md#42-关注用户) |
| 取消关注用户 | DELETE | `/user/:user_id/follow` | 是 | [user.md](user.md#43-取消关注用户) |
| 查询关注状态 | GET | `/user/:user_id/follow/status` | 是 | [user.md](user.md#44-查询关注状态) |
| 关注列表 | GET | `/user/:user_id/following/list` | 是 | [user.md](user.md#45-关注列表) |
| 粉丝列表 | GET | `/user/:user_id/follower/list` | 是 | [user.md](user.md#46-粉丝列表) |
| 批量上报埋点事件 | POST | `/analytics/events` | 条件（登录用户事件） | [analytics.md](analytics.md#47-批量上报埋点事件) |
| App 升级检查 | GET | `/upgrade/check` | 否 | [upgrade.md](upgrade.md#15-app-升级检查) |
| 运维发布 Android App | POST | `/ops/releases/android` | 运维内部 | [upgrade.md](upgrade.md#16-运维发布-android-app) |
| 隐私政策 H5 | GET | `/legal/privacy-policy.html` | 否 | [legal.md](legal.md) |
| 用户服务协议 H5 | GET | `/legal/terms-of-service.html` | 否 | [legal.md](legal.md) |
| 获取运动类型（含中英文名称及日间/夜间主题色） | GET | `/track/types` | 是 | [track.md](track.md#16-获取运动类型) |
| 获取内置 MingCute 运动图标 | GET / HEAD | `/track/types/icons/:icon_file` | 是 | [track.md](track.md#16-获取运动类型) |
| 提交、列出运动实拍（含可选描述） | POST / GET | `/track/:track_id/photos` | 是 | [运动实拍](track-photos.md) |
| 查看运动实拍 | GET | `/track/:track_id/photos/:id/image` | 是 | [运动实拍](track-photos.md) |
| 撤回运动实拍 | DELETE | `/track/:track_id/photos/:id` | 是 | [运动实拍](track-photos.md) |
| 景点已人工选入的用户实拍（包含本人归属） | GET | `/track/discover/scenic-spots/:spot_id/user-photos` | 是 | [运动实拍](track-photos.md) |
| 景点实拍图片 | GET | `/track/discover/scenic-spots/:spot_id/user-photos/:id/image` | 是 | [运动实拍](track-photos.md) |
| 获取轨迹投稿选项 | GET | `/track/submission/options` | 是 | [track-submission.md](track-submission.md#1-投稿选项) |
| 创建或重新投稿（不校验预览图，到达说明选填） | POST | `/track/:track_id/submission` | 是 | [track-submission.md](track-submission.md#2-创建或重新投稿) |
| 修改待审核投稿（同创建校验） | PUT | `/track/:track_id/submission` | 是 | [track-submission.md](track-submission.md#3-修改待审核投稿) |
| 查询轨迹投稿 | GET | `/track/:track_id/submission` | 是 | [track-submission.md](track-submission.md#4-查询投稿) |
| 撤回轨迹投稿 | POST | `/track/:track_id/submission/withdraw` | 是 | [track-submission.md](track-submission.md#5-撤回投稿) |
| 查询地图视野（支持按出发点下钻市、区县及景点，支持 `track_type=all`） | GET | `/track-map/view` | 是 | [track-map.md](track-map.md#48-查询地图视野数据) |
| 查询地图路线组列表（支持 `track_type=all`） | GET | `/track-map/groups` | 是 | [track-map.md](track-map.md#49-查询地图路线组列表) |
| 查询路线组详情 | GET | `/track-map/groups/:group_id/detail` | 是 | [track-map.md](track-map.md#50-查询路线组详情) |
| 查询路线组下的具体轨迹列表 | GET | `/track-map/groups/:group_id/tracks` | 是 | [track-map.md](track-map.md#51-查询路线组下的具体轨迹列表) |
| 查询景点图钉下的轨迹列表 | GET | `/track-map/scenic-spots/:spot_id/tracks` | 是 | [track-map.md](track-map.md#查询景点图钉下的轨迹列表) |
| 查看地图区域介绍页 | GET | `/track-map/areas/:area_id/introduction.html` | 否 | [track-map.md](track-map.md#52-查看地图区域介绍页) |
| 创建同行会话 | POST | `/companion/session/create` | 是 | [companion.md](companion.md#17-创建同行会话) |
| 加入同行会话 | POST | `/companion/session/join` | 是 | [companion.md](companion.md#18-加入同行会话) |
| 预览同行会话 | GET | `/companion/session/preview` | 是 | [companion.md](companion.md#181-预览同行会话) |
| 获取当前同行会话 | GET | `/companion/session/current` | 是 | [companion.md](companion.md#19-获取当前同行会话) |
| 获取同行快照 | GET | `/companion/session/:session_id/snapshot` | 是 | [companion.md](companion.md#20-获取同行快照) |
| 离开同行会话 | POST | `/companion/session/:session_id/leave` | 是 | [companion.md](companion.md#21-离开同行会话) |
| 结束同行会话 | POST | `/companion/session/:session_id/end` | 是 | [companion.md](companion.md#22-结束同行会话) |
| 同行本人轨迹批次/完成/补图 | POST | `/companion/session/:session_id/track/batch`, `/companion/session/:session_id/track/complete`, `/companion/session/:session_id/track/previews` | 是，参与成员且仅本人写入；账号限制 | [companion.md](companion.md#同行个人轨迹结算与回放) |
| 同行结算状态 | GET | `/companion/session/:session_id/result` | 是，参与过的成员 | [companion.md](companion.md#同行个人轨迹结算与回放) |
| 同行1:1/4:3各日夜四种静态封面 | GET | `/companion/session/:session_id/cover/:variant?v=<source_version>` | JWT，本场参与者 | [companion.md](companion.md#同行静态封面) |
| 同行成员轨迹点/详情 | GET | `/companion/session/:session_id/result/:user_id/points`, `/companion/session/:session_id/result/:user_id/track` | 是，参与过的成员 | [companion.md](companion.md#同行个人轨迹结算与回放) |
| 踢出同行成员 | POST | `/companion/session/:session_id/members/:user_id/kick` | 是 | [companion.md](companion.md#221-踢出同行成员) |
| 转移同行房主 | POST | `/companion/session/:session_id/members/:user_id/transfer-owner` | 是 | [companion.md](companion.md#转移房主) |
| 更新已结束同行摘要 / 单独条件补写日夜封面 | PUT | `/companion/session/:session_id/update` | 是，最终房主；封面执行账号限制 | [companion.md](companion.md#222-更新已结束同行摘要owner) |
| 上报同行关键事件 | POST | `/companion/session/:session_id/events` | 是 | [companion.md](companion.md#223-上报同行关键事件owner) |
| 查询同行关键事件时间线 | GET | `/companion/session/:session_id/events` | 是 | [companion.md](companion.md#224-查询同行关键事件时间线owner) |
| 当前用户参与过的同行记录列表 | GET | `/companion/session/history` | 是 | [companion.md](companion.md#23-当前用户参与过的同行记录列表) |
| 删除同行记录展示（房主全员/成员本人） | DELETE | `/companion/session/:session_id/history?scope=all\|self` | JWT，允许受限账号取消展示 | [companion.md](companion.md#删除同行记录展示) |
| 获取同行 MQTT 凭证 | POST | `/companion/session/:session_id/mqtt/credentials` | 是 | [companion.md](companion.md#24-获取同行-mqtt-凭证) |
| EMQX HTTP AuthN 回调 | POST | `/internal/mqtt/auth` | 内部 | [companion-internal.md](companion-internal.md#25-emqx-http-authn-回调) |
| EMQX HTTP AuthZ 回调 | POST | `/internal/mqtt/acl` | 内部 | [companion-internal.md](companion-internal.md#26-emqx-http-authz-回调) |
| EMQX 数据面写回接口 | POST | `/internal/companion/mqtt/*` | 内部 | [companion-internal.md](companion-internal.md#27-emqx-数据面写回接口) |
| 同行弹幕开关切换 | POST | `/companion/session/:session_id/danmaku/toggle` | 是 | [companion.md](companion.md#274-弹幕开关切换owner) |
| 附近 active 同行房间列表 | GET | `/companion/session/nearby` | 是 | [companion.md](companion.md#29-附近-active-同行房间列表) |
| 成就中心摘要 | GET | `/achievement/summary` | 是 | [achievement.md](achievement.md#30-成就中心摘要) |
| 成就奖励列表 | GET | `/achievement/rewards` | 是 | [achievement.md](achievement.md#31-成就奖励列表) |
| 成长等级规则 H5 | GET | `/achievement/level-rules.html` | 否 | [achievement.md](achievement.md#32-成长等级规则-h5) |
| 运维刷新用户成就 | POST | `/ops/achievement/refresh` | 运维内部 | [achievement.md](achievement.md#33-运维刷新用户成就) |
| 创建账号限制 | POST | `/ops/users/:user_id/restrictions` | 运维内部 | [account-restriction.md](account-restriction.md#52-创建账号限制) |
| 查询当前账号限制 | GET | `/ops/users/:user_id/restrictions/current` | 运维内部 | [account-restriction.md](account-restriction.md#53-查询当前账号限制) |
| 查询账号限制历史 | GET | `/ops/users/:user_id/restrictions/history` | 运维内部 | [account-restriction.md](account-restriction.md#54-查询账号限制历史) |
| 解除当前账号限制 | DELETE | `/ops/users/:user_id/restrictions/current` | 运维内部 | [account-restriction.md](account-restriction.md#55-解除当前账号限制) |
| 提交意见反馈 | POST | `/feedback` | 是 | [feedback.md](feedback.md#34-提交意见反馈) |
| 获取纠错选项 | GET | `/feedback/correction-options` | 是 | [feedback.md](feedback.md#纠错选项) |
| 我的反馈列表 | GET | `/feedback/list` | 是 | [feedback.md](feedback.md#35-我的反馈列表) |
| 我的反馈详情 | GET | `/feedback/:feedback_id` | 是 | [feedback.md](feedback.md#36-我的反馈详情) |
| 读取我的反馈图片 | GET | `/feedback/:feedback_id/images/:image_id` | 是 | [feedback.md](feedback.md#37-读取我的反馈图片) |
| 运维反馈列表 | GET | `/ops/feedback/list` | 运维内部 | [feedback.md](feedback.md#38-运维反馈列表) |
| 运维反馈详情 | GET | `/ops/feedback/:feedback_id` | 运维内部 | [feedback.md](feedback.md#39-运维反馈详情) |
| 运维更新反馈状态 | PUT | `/ops/feedback/:feedback_id/status` | 运维内部 | [feedback.md](feedback.md#40-运维更新反馈状态) |
| 运维读取反馈图片 | GET | `/ops/feedback/:feedback_id/images/:image_id` | 运维内部 | [feedback.md](feedback.md#41-运维读取反馈图片) |

个人信息字段扩展：`GET /user/:user_id/detail` 与 `PUT /user/profile/update` 支持背景图、性别、生日；性别、生日和服务端派生的 `zodiac_sign` 仅本人详情返回。登录 `user` 与资料更新响应也带星座，无新路由或星座存储字段，详见 [用户接口](user.md)。路由和鉴权分组保持不变。


## 管理后台（独立 `/admin` 路径）

以下使用后台 session，不属于 `/api/v1`。

| 接口 | 方法 | 完整路径 | 需要认证 | 文档 |
| --- | --- | --- | --- | --- |
| 后台账号列表、登录来源与页面目录 | GET | `/admin/api/accounts` | 管理员 session | [admin-accounts.md](admin-accounts.md) |
| 投稿审核列表、等待时长筛选、游标分页与展示元数据 | GET | `/admin/api/track-submissions` | 投稿查看 | [track-submission.md](track-submission.md#7-管理后台审核) |
| 投稿、轨迹与审核记录详情（弹窗） | GET | `/admin/api/track-submissions/:submission_id` | 投稿查看 | [track-submission.md](track-submission.md#7-管理后台审核) |
| 审核通过或驳回投稿（版本条件保存） | POST | `/admin/api/track-submissions/:submission_id/review` | 投稿操作 | [track-submission.md](track-submission.md#7-管理后台审核) |
| 后台读取/保存地区目录（完整响应支持 gzip，no-store） | GET / PUT | `/admin/api/regions/catalog` | 地区查看 / 操作 | [regions.md](regions.md) |
| 后台查看城市地铁线网 | GET | `/admin/api/regions/subway-network` | 地区查看 | [regions.md](regions.md#地铁线网) |
| 后台刷新城市地铁线网 | POST | `/admin/api/regions/subway-network/:region_key/refresh` | 地区操作 | [regions.md](regions.md#地铁线网) |
| 城市管理地图配置与高德服务代理 | GET | `/admin/api/regions/map-config` / `/admin/api/regions/amap-service/*filepath` | 地区查看 | [后台路由](../admin-routes.md#城市地铁线网) |
| 后台保存单个地区节点 | PUT | `/admin/api/regions/node` | 地区操作 | [regions.md](regions.md) |
| 上传省份/城市图片文件（前端自动PUT关联） | POST | `/admin/api/regions/:node_id/photos` | 地区操作 | [regions.md](regions.md) |
| 自动保存省份/城市图片关联、说明和顺序 | PUT | `/admin/api/regions/:node_id/photos` | 地区操作 | [regions.md](regions.md#图片自动保存) |
| 删除非中国国家及其下级（归档） | DELETE | `/admin/api/regions/:node_id` | 地区操作 | [regions.md](regions.md#后台管理) |
| 查看省市/景点本站图片尺寸和文件大小 | GET | `/admin/api/static/*filepath?photo_info=1` | 对应模块查看 | [后台资源接口](../admin-routes.md#图片文件信息) |
| 人工查询3张Pixabay图片候选 | POST | `/admin/api/regions/photos/pixabay/search` | 地区操作 | [regions.md](regions.md#pixabay-人工选图) |
| 导入Pixabay图片文件（前端自动PUT关联） | POST | `/admin/api/regions/:node_id/photos/pixabay/import` | 地区操作 | [regions.md](regions.md#pixabay-人工选图) |
| 景点实拍图库与候选分页 | GET | `/admin/api/scenic-spots/:spot_id/user-photos` | 景点查看，selection=included 或 candidates，返回分页计数、本页实拍来源和作者原文，见[后台路由](../admin-routes.md) |
| 上传景点图片文件 | POST | `/admin/api/scenic-spots/:spot_id/photos` | 景点操作 | 可选 `draft=1` 仅暂存；省略时追加并保存，见 [后台路由](../admin-routes.md) |
| 自动保存景点图片关联、说明和顺序 | PUT | `/admin/api/scenic-spots/:spot_id/photos` | 景点操作 | 独立图片数组、expected_version 和可选混排前缀 gallery_prefix，高德外链先压缩为本站WebP，见 [后台路由](../admin-routes.md) |
| 新增后台账号 | POST | `/admin/api/accounts` | 管理员 session | [admin-accounts.md](admin-accounts.md) |
| 调整身份、状态与页面权限 | PUT | `/admin/api/accounts/:username` | 管理员 session | [admin-accounts.md](admin-accounts.md) |
| 迁移期应急重置后台密码 | POST | `/admin/api/accounts/:username/reset-password` | 管理员 session，且目标未验证邮箱/旧入口未关闭 | [admin-accounts.md](admin-accounts.md) |
| 修改本人后台密码 | POST | `/admin/api/password` | 后台 session | [admin-accounts.md](admin-accounts.md) |
| 本人找回邮箱状态 | GET | `/admin/api/security` | 本人后台 session | [admin-accounts.md](admin-accounts.md) |
| 原邮箱验证码 | POST | `/admin/api/security/email/current-code` | 本人后台 session | [admin-accounts.md](admin-accounts.md) |
| 新邮箱验证码 | POST | `/admin/api/security/email/send-code` | 本人后台 session | [admin-accounts.md](admin-accounts.md) |
| 验证并保存本人邮箱 | POST | `/admin/api/security/email/verify` | 本人后台 session | [admin-accounts.md](admin-accounts.md) |
| 邮件找回能力 | GET | `/admin/api/password-recovery/status` | 否 | [admin-accounts.md](admin-accounts.md) |
| 申请邮件找回 | POST | `/admin/api/password-recovery/request` | 否 | [admin-accounts.md](admin-accounts.md) |
| 验证邮件并重新设置密码 | POST | `/admin/api/password-recovery/complete` | 否 | [admin-accounts.md](admin-accounts.md) |
| 最近后台操作日志及对象名称（按操作人和操作类型筛选） | GET | `/admin/api/audit-logs` | 管理员 session | [admin-accounts.md](admin-accounts.md) |
| 后台轨迹列表（标题/编号搜索、运动类型/省市/状态/是否精品/缺项筛选、各缺项计数及标签） | GET | `/admin/api/tracks` | 轨迹查看 | [admin-tracks.md](admin-tracks.md) |
| 后台轨迹类型与贡献用户前十（天/周/月） | GET | `/admin/api/tracks/statistics` | 轨迹查看 | [admin-tracks.md](admin-tracks.md#轨迹类型与用户贡献统计) |
| 后台地图模式路线组列表（城市、区县、景点分组） | GET | `/admin/api/route-groups` | 地图模式查看 | [后台路线组聚合](../admin-workflows.md#运营聚合路线) |
| 后台地图模式完整地区目录（含已完成公开成员的路线组） | GET | `/admin/api/route-groups?view=directory` | 地图模式查看 | [后台路线组聚合](../admin-workflows.md#运营聚合路线) |
| 后台地图模式景点轨迹分页 | GET | `/admin/api/route-groups/scenic-members` | 地图模式查看 | [后台路线组聚合](../admin-workflows.md#运营聚合路线) |
| 后台路线组详情（聚合归属与成员） | GET | `/admin/api/route-groups/:group_id` | 地图模式查看 | [后台路线组聚合](../admin-workflows.md#运营聚合路线) |
| 后台查询与保存路线组简介 | GET / PUT | `/admin/api/route-groups/:group_id/introduction` | 地图模式查看 / 操作 | [后台路线组聚合](../admin-workflows.md#运营聚合路线) |
| 后台手动生成路线组简介候选 | POST | `/admin/api/route-groups/:group_id/introduction/generate` | 地图模式操作 | [后台路线组聚合](../admin-workflows.md#运营聚合路线) |
| 后台轨迹坐标系预览 | GET | `/admin/api/tracks/:track_id/map-preview` | 轨迹查看 | [admin-tracks.md](admin-tracks.md#编辑字段与坐标预览) |
| 后台批量导入轨迹（逐文件结果含轨迹表格摘要） | POST | `/admin/api/tracks/import` | 轨迹操作 | [admin-tracks.md](admin-tracks.md) |
| 后台轨迹详情（含图案/景点AI状态快照；上传者昵称、头像和文件指标只读） | GET | `/admin/api/tracks/:track_id` | 轨迹查看 | [admin-tracks.md](admin-tracks.md) |
| 后台轨迹预览与原始文件下载（raw支持metadata=1元信息；legacy已停用） | GET | `/admin/api/tracks/:track_id/assets/:asset` | 轨迹查看 | [admin-tracks.md](admin-tracks.md#详情资源展示与下载) |
| 后台轨迹随拍列表、审核版本与拍摄位置 | GET | `/admin/api/tracks/:track_id/photos` | 轨迹查看 | [admin-tracks.md](admin-tracks.md#详情资源展示与下载) |
| 后台轨迹随拍图片 | GET | `/admin/api/tracks/:track_id/photos/:id/image` | 轨迹查看 | [admin-tracks.md](admin-tracks.md#详情资源展示与下载) |
| 后台逐张审核轨迹随拍 | POST | `/admin/api/track-photos/:id/review` | 内容审核操作 | [track-photos.md](track-photos.md) |
| 后台清空单条轨迹四张预览图 | DELETE | `/admin/api/tracks/:track_id/previews` | 轨迹操作 | [admin-tracks.md](admin-tracks.md#详情资源展示与下载) |
| 单条轨迹重新识别 | POST | `/admin/api/tracks/:track_id/place-refresh` | 轨迹操作 | [admin-tracks.md](admin-tracks.md) |
| 地图POI / 目录选择 / 人工名称设置轨迹景点标签 | POST | `/admin/api/tracks/:track_id/scenic-spot` | 轨迹及景点操作 | [地图点选](admin-tracks.md#地图点选景点标签)、[手动录入](admin-tracks.md#手动录入景点) |
| 轨迹地图高德配置 / 服务代理 | GET | `/admin/api/tracks/map-config`、`/admin/api/tracks/amap-service/*filepath` | 轨迹查看 | [admin-tracks.md](admin-tracks.md) |
| 单条轨迹景点候选 | GET | `/admin/api/tracks/:track_id/place-candidates` | 轨迹查看 | [admin-tracks.md](admin-tracks.md) |
| 轨迹景点候选队列（兼容） | GET | `/admin/api/place-candidates` | 轨迹查看 | [admin-tracks.md](admin-tracks.md) |
| 确认轨迹景点候选 | POST | `/admin/api/place-candidates/:track_id/confirm` | 轨迹操作 | [admin-tracks.md](admin-tracks.md) |
| 忽略轨迹景点候选 | POST | `/admin/api/place-candidates/:track_id/dismiss` | 轨迹操作 | [admin-tracks.md](admin-tracks.md) |

纠错协议扩展（现有路由）：`GET /feedback/correction-options` 与后台配置接口支持双语问题解释/填写提示；`GET /admin/api/feedbacks` 支持 kind/track_id/correction_option_id 仓储筛选；后台反馈详情支持 handled_by/track_change，状态更新支持 outcome/revision；`PUT /admin/api/tracks/:track_id` 可选 source_feedback_id。详见 [feedback.md](feedback.md#纠错体验与处理结果扩展)，权限仍由既有路由映射及跨模块校验执行。

后台地域筛选：`GET /admin/api/users`（用户查看）支持 `province_code`；`GET /admin/api/scenic-spots`（景点查看）支持 `province_code` / `city_code` 及目录轻量 `view=summary`（省市、等级、图片数等，不传图片和简介）；景点完整列表与摘要均按景区等级降序、同级关联轨迹数降序、同数ID升序在分页前全局排序，见 [admin-regions.md](admin-regions.md)。
- `POST /admin/api/tracks/:track_id/labels/generate`：轨迹写权限，AI 形象建议，不直接保存，见 admin-tracks.md。

- `POST /admin/api/tracks/:track_id/description/generate`：轨迹写权限，手动联网生成候选说明，返回来源与 source_version，不直接写轨迹，见 [后台协议](admin-tracks.md#路线说明与-ai-联网填写)。

- `PUT /admin/api/tracks/:track_id/description`：轨迹写权限，保存已代入的候选说明，校验 source_version 并只保存说明，见 [后台协议](admin-tracks.md#路线说明与-ai-联网填写)。

活动通知已有GET/POST/PUT路由不变，本轮扩展覆盖方式、定时状态与发布轮次；App通知ID按不透明发布轮次原样回传，协议见[messages](messages.md#活动通知管理)。

后台景点名称选择器：GET `/admin/api/scenic-spots?view=picker&q=名称`（景点查看），单页最多20个active名称、按ID游标，不参与目录全局排名，不读取轨迹统计；见[手动录入景点](admin-tracks.md#手动录入景点)。

## 后台 App 升级策略

`PUT /admin/api/releases/:version_code/policy` 需要发布管理写权限，用于更新当前下发的 Android 版本策略。详见[后台升级策略](upgrade.md#后台修改当前升级策略)。

## 后台埋点归档健康

后台独立会话另提供`GET /admin/api/analytics/health`（analytics读取权限），供工作台显示归档健康；与业务埋点采集接口分开，不触发同步或读取原始事件，见[后台路由](../admin-routes.md)及[同步日志流程](../admin-workflows.md#查看埋点同步摘要)。

## 后台同行成员轨迹

`GET /admin/api/companions` 可按房间状态筛选。 `GET /admin/api/companions/:session_id` 需 companions 读取权限，额外具备 tracks 读取权限时在 members 中返回正式个人轨迹摘要，供房间成员列表打开现有轨迹弹窗。成员 user_id 为十进制字符串，见[后台路由](../admin-routes.md)及[成员轨迹协议](companion.md#后台房间详情中的成员轨迹)。

## 背景音乐

| 方法 | 路径 | 协议 |
| --- | --- | --- |
| GET | `/api/v1/music`、`/api/v1/music/:music_id/:kind` | [乐库](music.md)；JWT，仅已上架及当前版本 |
| GET / POST | `/admin/api/music` | [乐库后台](music.md#后台管理)；music读/写 |
| PUT | `/admin/api/music/layout` | music写，完整目录布局及逐条CAS；失败重读 |
| PUT | `/admin/api/music/:music_id` | music写，multipart及revision CAS |
| DELETE | `/admin/api/music/:music_id` | music写，JSON revision条件删除目录，媒体保留 |
| GET | `/admin/api/music/:music_id/:kind` | music读，含未上架试听 |

乐库既有保存接口新增可选audio_link/duration_ms，GET条目新增audio_version；不增加导入或探测接口。见[音乐外链](music.md#外链轻量校验与网页试听)。

乐库既有metadata及条目新增start_offset_ms（默认0），后台秒数输入对应毫秒；起播及循环语义见[起播时间](music.md#起播时间)，无新路由。

乐库保存接口的cover支持PNG/JPEG/WebP，内容解码校验后统一转JPEG，沿用原大小/尺寸限制与资源接口。
