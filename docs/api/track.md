# 轨迹接口

所有 `city_code` 业务字段统一使用[地区目录](regions.md)的 `region_id`（如杭州 `CN000118`）。服务端在写入轨迹、景点及地图索引时把已知旧 adcode/目录键归一化；筛选时同时匹配尚未回写的旧记录，响应中的轨迹城市编号按新编号输出。未知旧编码保留原值，不自动猜测所属城市。

## 旧版截图停用

普通轨迹仅使用`preview_images`四图；旧版`track_screenshot_url`和其`screenshot_url`别名不再接收、上传、缓存、回退或下发。创建/更新请求中的旧字段按未知字段忽略，不写入；其他合法字段照常处理，仅传旧字段不能构成有效更新。已有数据库字段和对象仅作为历史存量保留，本次不执行破坏性迁移/清理。详情、列表、地图代表、投稿封面、私信分享及内容质量判断都使用新版预览；缺图使用占位或既有四图补齐，不自动恢复旧图。`track_no_map_bg_screenshot_url`是独立轨迹线SVG用途，仍保留业务接口，不在后台预览栏展示。同行房间合成图属于独立Companion会话资源，不是普通轨迹旧版截图。

## 发现页与年度活动图表

以下接口均需业务 JWT，使用标准 `{ "code": 0, "data": ... }` 响应。

- `GET /api/v1/track/discover/scenic-spots?city_code=CN000118&limit=30&cursor=<next_cursor>`：返回当前城市状态为 `active` 的景点，包含轨迹关联到该城市的景点；不传城市时返回全部。先按景区等级从 5A 到 1A 排列，等级未知的排在后面；同级按关联的公开、已完成且有原始文件的轨迹数降序，同数时按景点 ID 升序。排序在截取首页/分页前完成。`items` 每项含 `id`、`name`、`cover_url`、`track_count`（非负整数，包含 0，与景点相关轨迹首页的 `total_count` 同口径，不受城市或当前页数量限制），可选 `description`、`source_url`；景点详情页用这些字段展示封面和介绍。`cover_url` 优先采用第一张本站图片，缺失时兼容未人工清空的本站封面；尚未同步的供应商外链不作为封面。`limit` 默认 20、最大 50；`has_more` 与不透明的 `next_cursor` 供横向列表继续加载，游标包含等级、计数和 ID 排序锚点；兼容旧的计数/ID 游标时从当前可见目录恢复锚点等级，锚点已不存在则返回 400，客户端需从首页重新加载。旧服务端缺少 `track_count` 时客户端隐藏角标，不伪造 0。
- 景点列表新增可选 `photos` 数组，按目录原顺序返回已同步到本站的图片：`[{"url":"/api/v1/static/scenic_spots/<id>/photo.jpg","title":"照片说明","author":"作者","author_url":"https://example.com/author","source_url":"https://example.com/source"}]`；无图返回 `[]`。字段投影与 `primary_scenic_spot.photos` 一致，图片携带业务 JWT；source_url仅保留来源说明。景点列表、景点详情和轨迹详情统一只读目录的本站图片，不临时请求供应商或下载图片，未同步时返回空相册/占位，不返回外链兜底；后台任务独立补齐，刷新后取得新图。分页规则不变。Android 详情取前 3 张每 3 秒叠化，相册每行 3 张展示全部；旧服务端未提供 photos 或空数组时回退 cover_url。
- 景点列表每项及轨迹详情/摘要的 `primary_scenic_spot` 可选返回 `scenic_grade`，值为 `"1A"`、`"2A"`、`"3A"`、`"4A"`、`"5A"`。未知或人工清空时省略，客户端应隐藏等级，不能将其解释为“未评级”。等级读取已保存目录，不增加供应商请求；旧客户端可忽略，旧数据无需迁移。
- `discover/scenic-spots` 的条目可带 `center`（`latitude`、`longitude`，与首页地图景点图钉相同的 GCJ02 展示坐标）。仅使用目录保存的有效景点坐标，不以关联轨迹或城市中心代填，也不调用地图供应商。它是景点定位参考，不是运动起点。
- `GET /api/v1/track/discover/scenic-spots/:spot_id/tracks?limit=20&cursor=<next_cursor>`：返回状态为 `active` 的景点真实关联的公开、已完成且有原始文件的轨迹摘要；归档、合并或不存在返回 404。按关联轨迹 ID 排序，`next_cursor` 是已消费的关联轨迹 ID。首页（无 `cursor`）返回 `total_count`，为该景点公开可见轨迹总数，供详情页“相关轨迹(N)”标题展示；翻页响应不再重复返回。
- `GET /api/v1/track/discover/routes?city_code=CN000118&label_type=featured&limit=20&cursor=<next_cursor>`：当前城市的精品/景区/图形路线。`city_code`必填（兼容稳定region_id与既有城市编码），`label_type`必填且仅支持 `featured`、`scenic_spot`、`shape`；`track_type`可选，省略表示全部。缺城市或标签非法400，limit默认20、最大50。只返回公开、已完成且有原始轨迹文件的摘要，按 `(start_time DESC,id DESC)` 游标分页，响应 `items/has_more/next_cursor`，不返回未筛选的总数。
  精品取当前审核通过的投稿，图形取非空形状，景区与统一labels相同：读取已完成的本地识别/目录关联，目录有效性和名称沿用主景区逻辑，不以“附近有景区”推断、不要求景区必须有A级。多标签路线可在多个分类出现。筛选发生在对外分页前，内部每批至多100条，候选批内统一读取标签来源，直到组成limit+1条或读完；内部扫描游标不作为用户游标，下一页以最后实际返回的匹配轨迹为锚。精品在MySQL/Mongo/内存关联审核状态后分页，不为筛选加载投稿图片；图形复用ListShaped，景区批量复用现有主景区资料，只有最终页执行完整摘要装饰。请求取消停止后续批次，不调用供应商或AI，不持久化labels。旧shapes接口保留兼容。
  Android默认精品路线，三类Tab和运动类型在同一行吸顶；城市宣传区随整页滚走。景点横向列表只在景区路线首项显示，其他两类不展示。
- `GET /api/v1/track/discover/shapes?city_code=CN000118&limit=20&cursor=<next_cursor>`：按开始时间倒序返回公开、已结束、有原始轨迹文件且 `shape_label` 非空的轨迹摘要；`city_code` 可选。沿用推荐轨迹的摘要字段和游标分页，响应 `items`、`has_more`、`next_cursor`。
- `GET /api/v1/track/discover/shape-labels?city_code=CN000118&track_type=hiking`：返回该城市全部公开、已完成、有原始文件且图形标签非空的轨迹按图形分组的完整计数。城市必填，运动类型可选且与发现路线查询一致；兼容旧城市编码，不接受分页或某个图形条件，不因当前路线列表只加载了一页而截断。响应为 `{items:[{shape_label:"玫瑰花",track_count:12}],total_count:12,filter_version:1}`，计数为int64，空结果为items=[]、total_count=0；按数量降序、同数按标签升序。图形名去除首尾空白后合并，严格区分名称和大小写，不合并不同标签，不从轨迹标题猜测。MySQL/Mongo/内存按相同范围聚合，只读已有字段，不下载GPS或逐条装饰详情，不新增表或调用AI/供应商；读取失败返回错误，不冒充成功空结果。
  `/track/discover/routes` 增加可选 `shape_label`，仅 `label_type=shape` 时允许非空值；首尾去空白、最多32个Unicode字符、不含控制字符，精确匹配权威shape_label，在公开分页之前筛选。未传或空串表示全部图形，其他分类携带非空值400。翻页保持同一城市/类型/图形条件，切条件清空旧游标；图形路线响应额外含 `shape_filter_version:1`，其他分类省略此字段，旧客户端不受影响。
  Android仅在图形路线的列表首项显示横向图形标签栏：第一项“全部”及总数，随后为图形名称及数量；数量来自完整计数接口，点击后由服务端筛选路线，标签栏保留全部类别。切城市、账号或运动类型重置为全部，切其他Tab再回来保留同上下文图形；刷新失败保留已有标签和计数并提供重试，初次失败不显示伪造0。查询包含图形条件前先确认filter_version=1，响应再核对shape_filter_version=1；旧服务端不提供该能力时不发送筛选参数，仍可浏览全部图形路线，不把未过滤的结果显示为已选图形。
- `GET /api/v1/track/activity/calendar?timezone=Asia%2FShanghai`：返回当前用户最近 375 个当地自然日（含 10 天缓冲）的已完成轨迹数量，供客户端从连续 12 个月的首月第一个周日起展示。只计正常或私有、已结束且有原始轨迹文件的远端轨迹，以轨迹 `start_time` 对应的当地日期归组。`timezone` 为 IANA 时区，省略时默认 `Asia/Shanghai`，非法值返回 400。响应包含 `start_date`、`end_date`、缓冲区内的 `total_count` 和按日期升序的非零 `days: [{"date":"YYYY-MM-DD","count":1}]`；未列出的日期为 0。客户端仅对实际展示日期求和，并叠加本机未上传的已完成轨迹，避免重复计算远端已上传记录。

> 公共请求、认证和错误响应见 [common.md](common.md)；通用对象字段见 [models.md](models.md)。

轨迹投稿、审核状态和优质投稿展示字段见 [track-submission.md](track-submission.md)。审核通过的推荐/搜索摘要会返回 `is_featured`、`featured_description`、`featured_cover_url`，并用投稿标题覆盖响应中的 `title`；`track_records.title` 不会被修改。


## 年度活动指标

`GET /track/activity/calendar?timezone=Asia%2FShanghai&track_type=hiking`需要业务JWT，仅查询当前用户。`track_type`可省略表示全部类型，不传`all`，有值时按稳定code筛选；归一已知别名后统计，保留历史未知类型。时间范围仍为最近375个当地自然日，客户端从连续12个月的首月第一个周日起展示。默认时区、非法时区400、公开/私密/已完成/有原始文件等边界与原日历一致。

响应返回`metrics_version:2`和回显`track_type`（全部为`""`）。`days`每项为：

```json
{"date":"2026-11-04","count":2,"distance_meters":12800.5,"duration_seconds":7200,"elevation_gain_meters":600,"step_count":15000,"step_track_count":1}
```

里程单位米、时长秒、爬升米；非法/负数指标不参与累计。步数为真实记录的非负值之和，未采集为`null`，`step_track_count`是有步数的活动数；自驾和骑行不计步数。仅有部分活动记录步数时，客户端明确只统计有记录的运动。无活动日期不列出，日期升序返回。有 `recording_timeline` 的新录制按实际记录片段和请求时区分日累计距离、记录时长、爬升和步数；`paused`/`interrupted` 不贡献活动日或运动指标，即使主时长选择含暂停。单日 `count` 为当天有记录的去重轨迹数，同一轨迹多段不重复；`total_count` 为整个窗口内的去重轨迹数，因此跨天时不等于各日 `count` 相加。无 timeline 的历史记录保留按开始日归集的旧语义，不推测暂停或重写历史数据。MySQL/Mongo/memory单次读取限定时段的指标投影后聚合，不加载GPS或逐项补详情；数据库错误正常返回错误。

创建轨迹及所有者补全更新新增可选`step_count`非负64位整数，省略或null表示未知，不覆盖已保存的步数；更新仅填原值缺失。详情可返回该字段，旧客户端可忽略。MySQL新增可空BIGINT列并通过启动schema检查补建，`mysql.sql`同步；Mongo保存同名可选字段，memory保持同一语义。Android上传本机已记录的正步数，0且无法确认采集状态的历史记录保留未知；不从距离估算，也不伪造历史步数。

Android左上指标菜单提供次数/里程/时长/累计爬升/步数，右上页面级类型筛选同时作用于格子图和全部历史类型分布。三种模式均保持近12个月；每天按所选值分级着色（次数沿用原阈值，其他指标相对最大日值分4档），每周按所选指标最大周值归一7格，累计按所选指标总值归一7格。旧服务端无`metrics_version`时，仅全部类型的次数继续使用云端数据，其他组合明确提示仅本机未上传记录，不把全部类型结果冒充筛选结果。

## 主景区标签

轨迹详情及推荐、搜索、我的轨迹、本人收藏、客态主页的轨迹摘要可选返回 `primary_scenic_spot`：

```json
{
  "primary_scenic_spot": {
    "id": "SCP-<内部主景点ID>",
    "name": "奥林匹克森林公园",
    "category": "公园",
    "description": "由运营维护的景点简介",
    "photos": [{"url": "/api/v1/static/scenic_spots/<内部ID>/<图片>.jpg", "caption": "景区照片"}],
    "sources": [{"provider": "amap", "provider_id": "<高德 POI ID>", "status": "active"}]
  }
}
```

- 只下发已完成识别的主景区；未识别、识别完成但无主景区、旧结果源摘要/规则失效、地点资料缺失时省略。附近候选不作为替代字段。
- `id` 是我们的内部景点 ID。轨迹与景点的关联存在 `track_scenic_spot_links`，同一景点可关联多家地图来源及多条轨迹。目录内未归档、未合并的景点资料都会覆盖旧的自动识别摘要，无需额外发布；自动/人工只表示资料维护方式，不控制客户端可见性。归档或合并记录不下发。
- 轨迹摘要按当前页批量读取内部景点关联，不逐条查询，也不调用地图供应商。详情请求可按已验证的来源 ID 实时补充地址、简介和最多 3 张来源照片；运营维护的简介与自有图片优先。供应商资料失败时仍返回轨迹和自有景点资料。供应商返回的正文、照片引用和图片地址不持久化，详情响应为 `Cache-Control: no-store`；Google 图片附带作者/地图来源，供应商图片在 Android 关闭图片缓存。后台上传的自有图片经业务 JWT 访问 `/api/v1/static/scenic_spots/`。
- `sources` 只包含来源、POI/Place ID、核验时间及 ID 刷新时间；Google Place ID 超过 12 个月后在详情路径触发 ID-only 核验。运营自有名称、简介和图片没有供应商数据过期时间，不会被外部刷新覆盖。
- Android 详情顶部标签行在“精品 / 运动类型”后追加景区名称，普通和精品轨迹一致；直接显示名称，不加“主景区：”前缀。缺失或空名称时隐藏，长名称可换行；本次不增加点击跳转。
- 列表字段用于详情首屏透传，已有详情请求可更新/清除标签；未上传的本地轨迹不自行推测景区，也不新增独立景区状态请求。

## 运动类型分布

`GET /api/v1/track/activity/type-distribution`，需要业务JWT，只统计当前用户，无user_id或日期参数。返回全部历史的正常/私密、已完成且有原始轨迹文件的记录；排除已删除、进行中及只有云端占位记录的未上传轨迹。

```json
{"code":0,"data":{"items":[
  {"track_type":"running","track_count":12,"duration_seconds":36000,"distance_meters":80000,"elevation_gain_meters":1200},
  {"track_type":"hiking","track_count":4,"duration_seconds":18000,"distance_meters":24000,"elevation_gain_meters":2400}
]}}
```

`track_count`、`duration_seconds`、`elevation_gain_meters`为64位整数，距离与累计爬升均以米计。爬升只汇总轨迹已保存的 `elevation_gain`，不读取GPS、不按起终海拔差推算；归一后的driving不参与运动爬升，固定返回0。无数据时items=[]；合法正常数据非负，历史负值/空指标按0累计；类型归一已知别名后合并，未知code保留，空code为other。按时长降序、同值按code升序。接口只返回聚合，不返回用户私有明细、轨迹点或供应商数据，不允许指定其他用户；存储异常返回标准错误，不返回伪造的空统计。新增爬升字段不改变原字段，旧客户端可忽略，无表结构或数据迁移。

Android数据页将结果与当前账号isUploaded=0且已完成的本地记录按相同类型合并，再计算时长/里程/次数/爬升占比；已上传本地副本不叠加。全部运动展示运动构成，具体类型展示首张“xx数据”，选中维度优先高亮，爬升以全部非自驾类型的爬升为分母，自驾卡隐藏该选项；无总量显示—占比。旧接口缺失爬升字段时客户端保留未知，不与本地爬升相加伪造完整统计，隐藏爬升切换及辅助值；恢复的爬升选项在确认不支持后回退时长。云端失败保留上次完整数据或明确仅显示本机未上传记录并可重试。名称/图标/日夜颜色沿用track/types元数据，类型统计不重复保存元数据或比例。

## 静态轨迹预览图

客户端在实际上传轨迹前，使用真实 GPS 数据和现有地图预览组件依次生成四张静态图片，直传 OSS 后随创建或更新请求传入 `preview_images`。Android 正常详情/批量上传将窗口基准长宽各缩至 1/4（宽度按 4px 对齐），直接编码 WebP 85 并使用 `.webp`、`image/webp`；旧 JPEG 地址继续兼容。历史补图接口仍沿用下文的固定尺寸 JPEG 校验。录制结束时仅创建远程空记录的流程无需提供图片。DevMode 开关仅控制是否显示上传确认预览，不控制正式上传所需的四图生成。

```json
{
  "preview_images": {
    "square_day_url": "https://<bucket>.oss-<region>.aliyuncs.com/.../square_day.jpg",
    "square_night_url": "https://<bucket>.oss-<region>.aliyuncs.com/.../square_night.jpg",
    "landscape_day_url": "https://<bucket>.oss-<region>.aliyuncs.com/.../landscape_day.jpg",
    "landscape_night_url": "https://<bucket>.oss-<region>.aliyuncs.com/.../landscape_night.jpg"
  }
}
```

- `square_*` 为 1:1，`landscape_*` 为 4:3；`day` / `night` 对应日间 / 夜间。
- 字段整体可选，旧客户端继续正常工作；提供时四个 HTTP(S) URL 均必填，每个最多 2048 字符。更新时整组替换，不受其他资源字段的补写限制；省略或 null 保持原值，不支持传空对象删除。
- Track、TrackSummary、MyTrackSummary、CollectedTrackSummary 均返回 `preview_images`，包含已上传、收藏、搜索和客态主页列表。存量无图轨迹返回空对象，不做请求时补图。首页及地图关联卡片按当前主题使用对应的 `landscape_*`，Me 页和搜索结果的方形卡片使用 `square_*`；客户端直接使用现有地址，不为远端列表逐条请求详情或生成图片。未上传的本地轨迹由 Android 自行按需生成、缓存 1:1 日夜图，不自动上传。
- 响应中的地址形如 `/api/v1/track/NO.00000001/previews/landscape_day?v=<source_version>`，客户端必须保留版本参数并携带业务 JWT。列表和详情仅构造地址，不同步拉取四张 OSS 图片。
- 图片来源与文字随上传时的地图 provider / 语言固定；查看者切换语言不会重新生成底图。

### 景点园区边界

发现景点列表的每个 `items` 条目返回布尔字段 `has_boundary`，表示是否有已确认园区轮廓（包括颐和园试点），不附带多边形。普通列表按页批量读取边界状态，不影响排序和游标。仍兼容旧客户端用 `has_boundary=1` 做筛选，该模式支持 `q` 按名称做不区分大小写的部分匹配，筛选在排序和分页前完成，响应包含 `boundary_only: true`。

`GET /api/v1/track/discover/scenic-spots/:spot_id/boundary`（业务 JWT）

`spot_id` 是景点目录 ID，归档、合并或不存在的景点返回 404。成功返回标准封套，`data` 包含 `spot_id` 和 `boundary`。目录未录入可靠轮廓时 `boundary` 为 `null`，不得当成景区经纬度包围盒。

非空 `boundary` 包含 `coordinate_system`（当前为 `wgs84`）、`source`、`source_id`、`source_url`、`revision` 以及 GeoJSON `geometry`（`Polygon` 或 `MultiPolygon`，坐标经度在前，保留内洞）。为按需读取提供，不增大景点列表，也不调用第三方服务。优先读后台已确认的园区范围。颐和园未另行保存时仍使用试点数据，来源为 [OpenStreetMap way 29228773](https://www.openstreetmap.org/way/29228773)。边界仅用于限制园内候选，不改变景点识别、轨迹归属或路线组索引。

### 获取预览图片

`GET /api/v1/track/:track_id/previews/:variant?v=<source_version>`，需要认证。`variant` 为上述四种 key（不带 `_url`）。作者可访问未删除的本人轨迹；其他用户仅可访问正常、已结束且已上传原始轨迹的记录。

命中缓存直接读取；未命中时使用轨迹归属用户的 OSS 下载凭证拉取所需的单张图片，同一资源并发请求合并。缓存 key 包含轨迹 ID、variant 和源 URL 摘要，避免日夜图或更新前后的图串用；返回 `Cache-Control: private, max-age=86400`。失效版本、未知 variant、缺图、删除或不可见返回 404，资源暂不可用返回 503。成功响应为图片二进制。

### 历史轨迹预览补齐（DevMode）

本组接口供 Android DevMode 手动批处理全站历史轨迹使用。沿用业务 JWT，不增加管理员、轨迹作者或二次权限验证；prepare、complete 和 clear 沿用账号限制中的上传规则。不会创建或重新发布轨迹，仅维护 `preview_images`。

1. `GET /api/v1/track/preview-backfill/list?cursor=<cursor>&limit=20`
   - 查询已结束、未删除、有 `raw_track_url` 且四图不完整的轨迹，按 `start_time DESC, id DESC` 游标分页。`limit` 默认 20、最大 50；筛选在仓储分页前完成。
   - `data.items` 每项为 `track_id`、`title`、`track_type`、`coordinate_system`、`source_version`；响应还包含 `next_cursor`、`has_more`、全站当前 `pending_count` 及缺图但无原始轨迹的 `without_raw_count`。列表不下载 GPS 或四图。
   - `source_version` 为原始轨迹源地址、坐标系、运动类型及最近清空版本的 SHA-256，不因点赞或其他无关字段变化而变化；每次清空都会改变版本。
2. `GET /api/v1/track/preview-backfill/:track_id/data`
   - 从原始轨迹缓存读取，复用 JSON / GeoJSON / KML / KMZ 解析器返回完整 GPS，不做路线简化或地图绘制。
   - 响应 `data = {"state":"pending","task":<最新任务元信息>,"points":[{"latitude":39.9,"longitude":116.4}]}`；坐标保留源坐标系，Android 复用现有转换后绘制。可选 `source_version` 查询参数不匹配时返回 409；省略时获取最新源。
   - 已有完整四图时 `state=already_complete`、`points=[]`。已删除、进行中或无原始文件返回 404；不可解析或无 GPS 返回 400，资源下载暂不可用返回 503。
3. `POST /api/v1/track/preview-backfill/:track_id/prepare`
   - JSON 请求体为 `{"source_version":"<data 返回的版本>","upload_id":"<客户端持久化的32位小写十六进制随机ID>"}`。
   - 返回 `data = {"state":"pending","upload_urls":{"square_day":"<签名PUT地址>","square_night":"...","landscape_day":"...","landscape_night":"..."}}`。使用 `Content-Type: image/jpeg` 直接 PUT，不携带业务 JWT；签名一般有效 15 分钟，不超过 STS 剩余有效期。失效后用同一 upload_id 重新请求，已经成功上传的对象可复用。
   - 地址限定在轨迹归属作者的 `previews/<owner>/backfill/<track_id>/<source_version>/<upload_id>/` 四个对象；不下发作者的 OSS STS 凭证。不同批次使用独立 upload_id。
   - 轨迹已齐图时仅返回 `{"state":"already_complete"}`，不签发上传地址。
4. `POST /api/v1/track/preview-backfill/:track_id/complete`
   - 使用与 prepare 相同的请求体；客户端不指定图片 URL。
   - 服务端经 OSS 内网逐张核对文件存在、JPEG、每张不超过 5 MiB，且 `square_*` 必须为 1024×1024、`landscape_*` 为 1024×768，然后条件更新四图及 `updated_at`，不更新其他轨迹字段。
   - 返回 `data = {"state":"completed","preview_images":<带版本的四图读取地址>}`。已完成重试或被其他流程抢先补齐时返回 `state=already_complete`，不覆盖现有完整四图。
   - 源地址、坐标系、运动类型、清空版本或原有四图在校验期间发生变化时不覆盖，返回 409、`error_code=preview_source_changed`。客户端重新读取最新任务后重试。缺图或图片不合规格返回 400。
5. `POST /api/v1/track/preview-backfill/clear`
   - 清空单条：`{"track_id":"NO.00000001"}`；清空全部：`{"all":true}`。两种作用域互斥，空请求、空 ID 或同时指定两者返回 400，绝不隐式清空全部。轨迹 ID 保留原始外部 ID，最长 64 字符。
   - 作用域为所有未删除轨迹（包括暂未上传原始 GPS 或进行中的轨迹），清空四张预览图地址并更新 `updated_at`。单条清空时一并清理对应服务端四图及列表横图磁盘缓存，全站清空保持仅更新四图地址的行为。轨迹、原始 GPS、旧截图和 OSS 对象保留。单条不存在或已删除返回 404；全站没有轨迹时成功并返回 0。
   - 成功响应 `data = {"affected_count":123,"all":true}` 或 `{"affected_count":1,"all":false,"track_id":"NO.00000001"}`。数量表示重置的轨迹数，包含原本无图的记录。随后列表/详情的 `preview_images` 为空对象，旧版本图片新请求返回 404；已有设备本地图片缓存不会被远程擦除。
   - 为每次清空生成持久化内部版本，旧补图任务无法在清空后提交；客户端必须重新读取 GPS 任务并生成四图。内部版本放在既有 `preview_images` JSON/BSON 中，不下发给普通列表/详情，也不接受客户端写入，无新列或新表。
   - Android 清空成功后重置本账号补图游标、队列、计数及失败记录，清理专用补图缓存并重新统计待补数；刷新当前列表中的预览地址。不会自动开始补图。已结束且有原始 GPS 的轨迹重新进入待补列表，缺原始 GPS 的轨迹计入缺源数量。

无新任务表，完成状态以数据库四图为准。客户端按账号保存分页游标、尚未处理的当页队列、成功/跳过计数及失败记录；串行执行、后台/锁屏暂停、回到前台手动恢复。文件及逐图上传进度保存在单独缓存目录，失败项可单独重试。单批次固定语言、地图 provider、样式及尺寸；设置变化时暂停并提示恢复设置或重新扫描。

### 历史路线说明补齐（DevMode）

以下接口保留兼容旧版客户端。当前 Android 已移除本地说明算法及 DevMode 说明补齐任务，普通上传不再提交默认说明，由服务端 AI 后台生成（见 [运行规则](../track-narrative.md)）。旧接口沿用业务 JWT，不增加管理员或轨迹作者校验；提交接口沿用账号上传限制，不触发 AI。

1. `GET /api/v1/track/description-backfill/list?cursor=<cursor>&limit=20&rule_version=1`：查询未删除、已结束且自动说明为空或规则版本落后的轨迹并游标分页，返回任务元信息、当前说明及来源/规则版本、`source_version`、`pending_count` 及缺原始 GPS 数量。旧记录缺少来源字段时默认按 `auto` 处理；`manual` 不进入批处理。没有原始轨迹的符合项计入缺源数量但不进入任务列表。
2. `GET /api/v1/track/description-backfill/:track_id/data?source_version=<version>`：读取完整原始 GPS 点。轨迹已被补齐时返回 `state=already_complete`；记录不可用返回 404，版本变化返回 409。
3. `POST /api/v1/track/description-backfill/:track_id/complete`，请求 `{"source_version":"<version>","description":"<客户端生成的说明>","description_rule_version":1}`。服务端限制 1 至 1000 个字符，仅自动来源且说明为空或规则版本落后时更新，并以说明、来源、规则版本及轨迹源数据做条件比较；人工说明不会被覆盖。已有最新说明返回 `state=already_complete`，版本变化返回 409 `description_source_changed`。

`track_records.description_source` 标记 `auto`/`manual`/`ai`/`companion`（AI及同行共享来源不进入客户端补齐），`description_rule_version` 标记自动生成规则版本。MySQL 存量通过默认值视为 `auto/v0`，Mongo 缺失元数据也按 `auto/v0` 解释；旧客户端规则版本为 1，仅用于兼容 auto 补齐，不代表服务端 AI 规则版本；人工说明始终排除。投稿编辑内容仍独立存于投稿记录。

## 1. 创建轨迹

创建一个新的轨迹记录；支持在请求体中直接传入轨迹摘要字段。未传的字段会使用默认值。

**需要认证**

### 请求

```
POST /api/v1/track/create
Content-Type: application/json
Authorization: Bearer <token>
```

**请求体：**（所有字段均为可选）

```json
{
  "title": "傍晚夜跑",
  "session_id": "sess_xxx",
  "city_code": "CN000118",
  "locate_addr": "杭州市西湖区",
  "track_type": "running",
  "source_tag": "manual_seed",
  "coordinate_system": "GCJ02",
  "start_time": "2026-04-20T12:00:00Z",
  "end_time": "2026-04-20T12:30:00Z",
  "distance": 1200.5,
  "duration": 1800,
  "calories_burned": 96.5,
  "elevation_gain": 80,
  "raw_track_url": "https://<bucket>.oss-<region>.aliyuncs.com/prod/track/.../xxx.dat",
  "track_no_map_bg_screenshot_url": "https://<bucket>.oss-<region>.aliyuncs.com/prod/track/.../xxx_no_map_bg.jpg",
  "is_running": false,
  "avg_speed_kmh": 12.3
}
```

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `title` | string | 否 | 轨迹标题，默认 `新的轨迹` |
| `description` | string | 否 | 兼容旧客户端的默认路线说明，最多 `1000` 字符；当前 Android 普通上传省略，由服务端 AI 异步生成；详情接口返回 |
| `session_id` | string | 否 | 同行传同行会话 ID；个人运动传首次开始时生成并持久保存的 UUID。已完成轨迹按当前用户与该 ID 幂等，恢复和重试不得换 ID |
| `city_code` | string | 否 | 城市 Code（标识轨迹所属城市） |
| `locate_addr` | string | 否 | 轨迹的具体位置信息，最大长度 `255` 字符。已完成的公开轨迹有原始文件时，后台索引任务尝试按起点补齐空地址、定位占位词和纯经纬度，返回城市及区县。未命中边界时保留原值，创建响应可能尚未补齐。 |
| `track_type` | string | 否 | 轨迹类型，使用 `/track/types` 返回的英文 `type`：`hiking` / `running` / `climbing` / `riding` / `driving`；服务端兼容历史中文名输入，但入库会归一为英文 code |
| `source_tag` | string | 否 | 轨迹来源/运营标签；允许值为空字符串或 `manual_seed`（人工录入冷启动轨迹），未传为空字符串 |
| `coordinate_system` | string | 否 | 上传原始文件坐标系，例如 `WGS84` / `GCJ02` / `BD09`；Android 导出的 KML/KMZ 为 WGS84 |
| `start_time` | string | 否 | 开始时间，RFC3339/ISO8601 格式 |
| `end_time` | string | 否 | 结束时间，RFC3339/ISO8601 格式，必须 `>= start_time` |
| `distance` | number | 否 | 距离（米），必须 `>= 0` |
| `duration` | int | 否 | 主时长（秒），必须 `>= 0`；有 `recording_timeline` 时由其计时选择计算 |
| `recording_timeline` | object | 否 | 已完成个人运动的分段、暂停与计时口径，见下文；详情原样返回该结构 |
| `calories_burned` | number | 否 | 热量消耗（千卡），必须 `>= 0`；未传或为 `0` 且 `duration > 0` 时，服务端按运动类型 MET、默认体重 65kg 和时长兜底计算 |
| `elevation_gain` | int | 否 | 累计爬升（米），必须 `>= 0` |
| `raw_track_url` | string | 否 | 原始轨迹文件 OSS 地址（建议传 OSS HTTP URL，可带签名参数；轨迹地图索引支持 JSON/GeoJSON/KML/KMZ） |
| `track_no_map_bg_screenshot_url` | string | 否 | 无地图背景的轨迹路线截图 OSS 地址（建议传 OSS HTTP URL，可带签名参数） |
| `preview_images` | object | 否 | 四张轨迹预览图片 OSS 地址，见上方静态轨迹预览协议 |
| `is_running` | bool | 否 | 是否进行中，默认 `true`；当为 `true` 或未传时，当前用户不能已处于 active 同行中 |
| `avg_speed_kmh` | number | 否 | 平均速度（km/h），必须 `>= 0` |

### 跨天录制时间线

`recording_timeline` 为可选增量字段；省略时保持旧协议。仅 `is_running=false` 且提供起止时间时接受，版本固定为 `1`。所有时间为 Unix 毫秒，区间必须有序、首尾相接，并与 RFC3339 的实际起止时刻一致。最多8192个区间、总跨度最多10×366天；服务端校验非负/有限数值及里程、步数合计，不接受暂停段携带运动指标。

```json
{
  "version": 1,
  "include_pauses": false,
  "intervals": [
    {"segment_id":0,"start_ms":1794355200000,"end_ms":1794376800000,"kind":"recording","distance_m":18000,"elevation_gain_m":600,"steps":24000},
    {"segment_id":1,"start_ms":1794376800000,"end_ms":1794412800000,"kind":"paused","distance_m":0,"elevation_gain_m":0,"steps":0},
    {"segment_id":2,"start_ms":1794412800000,"end_ms":1794427200000,"kind":"recording","distance_m":12000,"elevation_gain_m":300,"steps":16000}
  ]
}
```

- `kind` 为 `recording`、`paused`、`interrupted`。正常记录期间的 GPS 暂缺仍属于 recording；进程停止后的未采集区间属于 interrupted，不能补造轨迹。
- `include_pauses=false` 时 `duration` 是 recording 区间时长之和；为 true 时是整场开始到结束的总历时，含暂停/中断。`end_time` 始终是实际结束时刻，不能用开始时间加扣除暂停后的 duration 反推。
- 服务端基于 timeline 计算主时长、对应平均速度和仅记录期间的热量；暂停过夜不产生热量。普通补全更新不改已带 timeline 的运动指标。
- recording 区间可按录制时区的自然日切片；同一次连续记录的日切片使用相同 segment_id。客户端按定位点时间分配每日距离，跨午夜的一条边按时间比例分配；跨时区查询再按区间重叠比例切分。步数在每个实际记录段内按时长分配到日期，不估算未知历史步数。
- 原始 KMZ 用多个 Placemark/gx:Track，GPX 用多个 trkseg 保存真实分段。时间线可跨天，暂停前后禁止用直线补距离或爬升。地图索引解析保留 segment_id，预览补图点也返回该字段。
- 先部署兼容服务端，再发布新客户端；旧服务端会忽略未知字段，不能据此认定云端已保存时间线。

### 响应

**状态码：** `200 OK`

返回创建后的 `Track` 对象，使用统一响应格式 `StandardResponse`：

```json
{
  "code": 0,
  "data": {
    "id": "No.1713520800123456789",
    "user_id": 1001,
    "session_id": "sess_xxx",
    "city_code": "CN000118",
    "locate_addr": "杭州市西湖区",
    "track_type": "running",
    "coordinate_system": "GCJ02",
    "title": "傍晚夜跑",
    "start_time": "2026-04-20T12:00:00Z",
    "end_time": "2026-04-20T12:00:00Z",
    "distance": 0,
    "duration": 0,
    "avg_speed_kmh": 0,
    "calories_burned": 0,
    "elevation_gain": 0,
    "raw_track_url": "/api/v1/static/raw_tracks/No.1713520800123456789.dat",
    "track_no_map_bg_screenshot_url": "/api/v1/static/screenshots/No.1713520800123456789_no_map_bg.jpg",
    "is_running": false,
    "status": 1,
    "created_at": "2026-04-20T12:00:00Z",
    "updated_at": "2026-04-20T12:00:00Z",
    "earned_rewards": [
      {
        "code": "first_track",
        "type": "badge",
        "category": "新手",
        "name": "第一条轨迹",
        "description": "完成首条有效轨迹",
        "rarity": "common",
        "icon_url": "",
        "target_value": 1,
        "earned": true,
        "earned_at": "2026-04-20T12:00:00Z",
        "current_value": 1,
        "progress": 1
      }
    ]
  }
}
```

补充说明：

- 客户端连接 EMQX 后，应订阅 `topics.control_subscribe`；
- 服务端会在该 topic 发布：
  - `member_left`
  - `member_kicked`
  - `session_ended`
- 具体消息格式见 `track_companion.md` 的 control topic 说明。

说明：`raw_track_url` / `track_no_map_bg_screenshot_url` 在请求时是 OSS 地址，但响应会被服务端替换为可直接从业务服务器下载的本地链接（路径在 `/api/v1/static/...` 下，需要登录态）。

成就奖励：创建已完成轨迹（`is_running=false`）后，服务端会立即幂等结算成就；如果本次结算产生新的奖励，会直接在响应 `data.earned_rewards` 中返回，客户端可用于轨迹完成页即时弹窗。同一用户已获得过的奖励不会重复返回。

约束：同一用户同一时间只能处于一种进行中状态。创建普通进行中轨迹（`is_running=true` 或未传）时，若用户已经加入 active 同行，会返回 `400`；创建已完成轨迹（`is_running=false`）不受该限制，可用于同行结束后上传个人轨迹并携带 `session_id`。

### 错误响应

- `400 Bad Request`
  - `you already joined an active companion session: {title}`
  - `end_time must be >= start_time`
  - `session_id is required` / `session_id is too long`
  - `distance must be >= 0` / `elevation_gain must be >= 0` / `avg_speed_kmh must be >= 0`

### 示例（curl）

```bash
curl -X POST "http://<host>:<port>/api/v1/track/create" \
  -H "Authorization: Bearer <token>" \
  -H "Content-Type: application/json" \
  -H "X-User-ID: 1001" \
  -d '{
    "title": "傍晚夜跑",
    "session_id": "sess_xxx",
    "city_code": "CN000118",
    "locate_addr": "杭州市西湖区",
    "track_type": "running",
    "start_time": "2026-04-20T12:00:00Z",
    "end_time": "2026-04-20T12:30:00Z",
    "distance": 1200.5,
    "duration": 1800,
    "calories_burned": 96.5,
    "elevation_gain": 80,
    "raw_track_url": "https://<bucket>.oss-<region>.aliyuncs.com/prod/track/.../xxx.dat?<签名参数>",
    "track_no_map_bg_screenshot_url": "https://<bucket>.oss-<region>.aliyuncs.com/prod/track/.../xxx_no_map_bg.jpg?<签名参数>",
    "is_running": false,
    "avg_speed_kmh": 12.3
  }'
```

---

## 2. 推荐轨迹列表

获取推荐轨迹列表。

**需要认证**

### 说明

- 该接口 **不会返回** `is_running=true` 的轨迹（进行中的轨迹会被过滤）。
- 返回的是 `TrackSummary` 列表（轻量字段），而不是完整的 `Track`。
- 返回结果中 `collected` 表示当前鉴权用户是否已收藏该轨迹。
- 返回结果中的 `collect_count` 表示该轨迹被收藏的总数。
- 返回结果中的 `navigate_count` 表示该轨迹被其他用户用于导航的次数。
- 返回结果中的 `nickname` / `user_avatar_url` 为轨迹所属用户的昵称/头像 URI。
- 返回结果中的 `city_code` / `city_name` 为轨迹所属城市 Code 及其对应的城市名称。
- 返回结果中的 `locate_addr` 为轨迹的具体位置信息。
- 返回结果中的 `track_type` 为英文轨迹类型 code，例如 `hiking` / `running` / `climbing` / `riding` / `driving`。
- 返回结果中的 `start_time` 为运动开始时间。
- 返回结果中的 `end_time` 为运动结束时间。
- 返回结果中的 `avg_speed_kmh` 为平均速度（km/h）。
- 返回结果中的 `calories_burned` 为热量消耗（千卡）。
- 返回结果中的 `raw_track_url` / `track_no_map_bg_screenshot_url` 为服务端本地可下载链接（不是 OSS 地址）。
- `RECOMMENDATION_ENABLED=false` 时完整沿用 Legacy 推荐和旧游标；开启后首次请求生成固定 Feed Session，并使用不透明的新游标稳定分页。
- `city_code` 非空时仅返回该城市的轨迹；不传、空字符串或仅包含空白字符时保持全城市推荐。
- `city_code` 使用精确匹配；没有匹配轨迹或传入未知 Code 时返回空列表，不返回参数错误。
- 首次请求不传 `cursor`；继续翻页时透传上一次返回的 `next_cursor`。
- `limit` 为可选参数，默认 `20`，最大 `50`；超出最大值时服务端会自动截断到 `50`。
- 响应中的 `has_more` 表示是否还有下一页；仅当 `has_more=true` 时才会返回 `next_cursor`。

### 请求

```
GET /api/v1/track/recommend/list?city_code=CN000118&limit=20&cursor=<next_cursor>
Authorization: Bearer <token>
```

**Query 参数：**

| 参数 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `city_code` | string | 否 | 城市 Code。非空时精确筛选对应城市；为空时返回全城市推荐。 |
| `limit` | int | 否 | 每页返回条数，默认 `20`，最大 `50`。 |
| `cursor` | string | 否 | 分页游标。首屏不传，翻页时透传上一次响应里的 `next_cursor`。 |

### 响应

**状态码：** `200 OK`

返回 `StandardResponse`，`data` 为分页对象：

```json
{
  "code": 0,
  "data": {
    "items": [
      {
        "id": "trk1",
        "user_id": 1001,
        "session_id": "sess_xxx",
        "city_code": "CN000118",
        "locate_addr": "杭州市西湖区",
        "track_type": "hiking",
        "start_time": "2026-04-20T12:00:00Z",
        "end_time": "2026-04-20T12:10:00Z",
        "city_name": "杭州市",
        "nickname": "Alice",
        "user_avatar_url": "https://example.com/avatar.png",
        "title": "西湖徒步",
        "distance": 1200.5,
        "duration": 360,
        "avg_speed_kmh": 12.3,
        "calories_burned": 96.5,
        "elevation_gain": 80,
        "raw_track_url": "/api/v1/static/raw_tracks/trk1.dat",
        "track_no_map_bg_screenshot_url": "/api/v1/static/screenshots/trk1_no_map_bg.jpg",
        "collected": true,
        "collect_count": 12,
        "navigate_count": 3,
        "recommend_rank": 1,
        "candidate_source": "content_affinity",
        "recommend_reason": "你常看的徒步路线"
      }
    ],
    "next_cursor": "eyJwcm90b2NvbCI6ImZlZWQtdjEiLCJyZXF1ZXN0X2lkIjoicmVjX3h4eCIsIm9mZnNldCI6MjB9",
    "has_more": true,
    "recommendation": {
      "request_id": "rec_xxx",
      "strategy": "hybrid"
    }
  }
}
```

**字段说明：**

| 字段 | 类型 | 说明 |
|------|------|------|
| `data.items` | `TrackSummary[]` | 当前页轨迹列表。 |
| `data.next_cursor` | string | 下一页游标；当 `has_more=false` 时为空或不返回。 |
| `data.has_more` | bool | 是否还有下一页数据。 |
| `data.recommendation.request_id` | string | 本次 Feed Session 的归因 ID；新推荐成功响应（含空列表）必返。 |
| `data.recommendation.strategy` | string | `personalized` / `hybrid` / `legacy`。 |
| `data.items[].recommend_rank` | int | Session 中从 1 开始的原始排名；内容失效被跳过时允许跳号。 |
| `data.items[].candidate_source` | string | 主召回来源：`content_affinity` / `city_hot` / `followed_author` / `quality` / `exploration` / `legacy_fill` / `legacy`。 |
| `data.items[].recommend_reason` | string | 服务端生成的展示文案，客户端原样展示。 |

Feed Session 固定 60 分钟、最多 200 条。Session 内轨迹删除或转私密后，服务端会向后扫描补足当前页；不会返回 `items=[]` 且 `has_more=true`。客户端必须原样传递游标，不得解析或自行计算排名。

**游标错误：**

- Session 过期、不存在或与当前用户不匹配：`400`，`error_code=recommend_cursor_expired`；客户端保持筛选条件、去掉游标静默刷新第一页，最多自动重试一次。
- Session 仓储暂时不可用：`503`，`error_code=recommend_session_unavailable`；客户端保留当前页面和游标有限重试，不得刷新 Feed 或切换 Legacy。

开关关闭或新 Feed 首次建立时 Session 仓储不可用，服务端允许返回不含上述推荐字段的兼容 Legacy 响应。已有新 Session 的后续分页绝不切换 Legacy。

### 示例（curl）

```bash
curl -X GET "http://<host>:<port>/api/v1/track/recommend/list?city_code=CN000118&limit=20" \
  -H "Authorization: Bearer <token>" \
  -H "X-User-ID: 1001"
```

翻下一页：

```bash
curl -X GET "http://<host>:<port>/api/v1/track/recommend/list?city_code=CN000118&limit=20&cursor=<next_cursor>" \
  -H "Authorization: Bearer <token>" \
  -H "X-User-ID: 1001"
```

---

## 3. 轨迹详情

获取指定轨迹的详情信息。

**需要认证**

### 请求

```
GET /api/v1/track/:track_id/detail
Authorization: Bearer <token>
```

**Path 参数：**

| 参数 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `track_id` | string | 是 | 轨迹 ID |

### 响应

**状态码：** `200 OK`

返回 `StandardResponse`，`data` 为 `Track`：

`description` 是服务端保存的默认路线说明，新版 Android 不在上传时生成或提交；服务端 AI 异步完成后重新读取详情可获得，未生成时可能为空。投稿编辑后的说明仍单独保存在投稿记录中。

详情直接返回 `collect_count`（当前收藏用户总数）与 `collected`（当前 JWT 用户是否收藏），与列表的收藏总数口径一致，无收藏返回 0。客户端复用轨迹信息展示数量与星星状态，不需要额外请求收藏计数。收藏/取消收藏响应也返回操作后的状态和总数，见 [collect-navigation.md](collect-navigation.md)。

详情同时明确返回 `navigate_count`（被其他用户成功开始并主动正常结束跟随的累计次数），无记录返回数值 `0`，不省略字段。与推荐、搜索、我的轨迹、收藏、喜欢、他人主页、发现/景点、足迹和路线组具体轨迹列表采用相同 `track_navigations` 记录及聚合口径，非按浏览者过滤。创建、更新和当前运动的轨迹响应也携带该只读字段；查询失败返回错误，不伪造为0，不将统计写入轨迹表或原始文件。客户端可先接收/保留数据，列表是否展示由客户端决定。新关联成果删除/恢复会相应减少/恢复该计数，历史无关联记录不推断归属，详见导航上报分册。

```json
{
  "code": 0,
  "data": {
    "id": "trk-detail",
    "user_id": 1001,
    "session_id": "sess_xxx",
    "track_type": "hiking",
    "coordinate_system": "WGS84",
    "title": "详情轨迹",
    "description": "从起点附近出发，沿本次记录路线完成约 1.2 公里。",
    "collected": true,
    "collect_count": 12,
    "navigate_count": 3,
    "start_time": "2026-04-20T12:00:00Z",
    "end_time": "2026-04-20T12:10:00Z",
    "distance": 1200.5,
    "duration": 600,
    "avg_speed_kmh": 7.2,
    "elevation_gain": 80,
    "raw_track_url": "/api/v1/static/raw_tracks/trk-detail.dat",
    "is_running": false,
    "status": 1,
    "created_at": "2026-04-20T12:00:00Z",
    "updated_at": "2026-04-20T12:10:00Z"
  }
}
```

### 示例（curl）

```bash
curl -X GET "http://<host>:<port>/api/v1/track/trk-detail/detail" \
  -H "Authorization: Bearer <token>" \
  -H "X-User-ID: 1001"
```

---

## 7. 轨迹搜索列表

按关键字搜索轨迹列表，并可按城市、运动类型与路线总里程组合筛选。

**需要认证**

### 说明

- 返回的是 `TrackSummary` 分页结果（轻量字段），而不是完整的 `Track`。
- 返回结果中 `collected` 表示当前鉴权用户是否已收藏该轨迹。
- 返回结果中的 `collect_count` 表示该轨迹被收藏的总数。
- 返回结果中的 `navigate_count` 表示该轨迹被其他用户用于导航的次数。
- 返回结果中的 `nickname` / `user_avatar_url` 为轨迹所属用户的昵称/头像 URI。
- 返回结果中的 `city_code` / `city_name` 为轨迹所属城市 Code 及其对应的城市名称。
- 返回结果中的 `locate_addr` 为轨迹的具体位置信息。
- 返回结果中的 `track_type` 为英文轨迹类型 code，例如 `hiking` / `running` / `climbing` / `riding` / `driving`。
- 返回结果中的 `start_time` 为运动开始时间。
- 返回结果中的 `end_time` 为运动结束时间。
- 返回结果中的 `avg_speed_kmh` 为平均速度（km/h）。
- 返回结果中的 `calories_burned` 为热量消耗（千卡）。
- 返回结果中的 `raw_track_url` / `track_no_map_bg_screenshot_url` 为服务端本地可下载链接（不是 OSS 地址）。
- 接口已支持基于 `cursor` 的瀑布流分页，排序规则为 `start_time DESC, id DESC`。
- `city_code` 非空时仅返回该城市的轨迹；不传、空字符串或仅包含空白字符时保持全城市搜索。
- `city_code` 使用精确匹配；没有匹配轨迹或传入未知 Code 时返回空列表，不返回参数错误。
- `track_type` 非空时仅返回该运动类型的轨迹，使用 `/track/types` 返回的 `type`；不传、空字符串或仅包含空白字符时不过滤运动类型。
- `track_type` 使用存储值精确匹配，不对历史中文值做转换；无匹配结果时返回空列表。与 `city_code` 同时传入时，结果必须同时满足两个条件。
- 响应中的 `total_count` 为当前 `keyword`、`city_code`、`track_type`、`min_distance_m`、`max_distance_m` 条件下可展示轨迹的总数，不受 `cursor` 和 `limit` 影响；仅统计正常状态且 `raw_track_url` 非空的轨迹。
- 首次请求不传 `cursor`；继续翻页时透传上一次返回的 `next_cursor`。
- 翻页时应保持相同的关键词、城市、运动类型和里程筛选条件。
- `limit` 为可选参数，默认 `20`，最大 `50`；超出最大值时服务端会自动截断到 `50`。
- 响应中的 `has_more` 表示是否还有下一页；仅当 `has_more=true` 时才会返回 `next_cursor`。

### 请求

```
GET /api/v1/track/search/list?keyword=:keyword&city_code=CN000118&track_type=hiking&limit=20&cursor=<next_cursor>
Authorization: Bearer <token>
```

**Query 参数：**

| 参数 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `keyword` | string | 否 | 搜索关键字；为空时返回最近轨迹列表。 |
| `city_code` | string | 否 | 城市 Code。非空时精确筛选对应城市；为空时返回全城市搜索结果。 |
| `track_type` | string | 否 | 运动类型，使用 `/track/types` 返回的 `type`；非空时精确筛选，空值不过滤。 |
| `min_distance_m` | number | 否 | 路线总里程下限，米，包含下限。 |
| `max_distance_m` | number | 否 | 路线总里程上限，米，不包含上限。 |
| `limit` | int | 否 | 每页返回条数，默认 `20`，最大 `50`。 |
| `cursor` | string | 否 | 分页游标。首屏不传，翻页时透传上一次响应里的 `next_cursor`。 |

### 响应

**状态码：** `200 OK`

返回 `StandardResponse`，`data` 为分页对象：

```json
{
  "code": 0,
  "data": {
    "items": [
      {
        "id": "trk1",
        "user_id": 1001,
        "session_id": "sess_xxx",
        "city_code": "CN000118",
        "locate_addr": "杭州市西湖区",
        "track_type": "hiking",
        "start_time": "2026-04-20T12:00:00Z",
        "end_time": "2026-04-20T12:10:00Z",
        "city_name": "杭州市",
        "nickname": "Alice",
        "user_avatar_url": "https://example.com/avatar.png",
        "title": "西湖徒步",
        "distance": 1200.5,
        "duration": 360,
        "avg_speed_kmh": 12.3,
        "calories_burned": 96.5,
        "elevation_gain": 80,
        "raw_track_url": "/api/v1/static/raw_tracks/trk1.dat",
        "track_no_map_bg_screenshot_url": "/api/v1/static/screenshots/trk1_no_map_bg.jpg",
        "collected": true,
        "collect_count": 12,
        "navigate_count": 3
      }
    ],
    "next_cursor": "eyJzdGFydF90aW1lIjoiMjAyNi0wNC0yMFQxMjowMDowMFoiLCJpZCI6InRyazEifQ",
    "total_count": 42,
    "has_more": true
  }
}
```

**字段说明：**

| 字段 | 类型 | 说明 |
|------|------|------|
| `data.items` | `TrackSummary[]` | 当前页轨迹列表。 |
| `data.total_count` | int64 | 当前搜索条件下的结果总数，不受分页游标影响。 |
| `data.next_cursor` | string | 下一页游标；当 `has_more=false` 时为空或不返回。 |
| `data.has_more` | bool | 是否还有下一页数据。 |

### 示例（curl）

```bash
curl -X GET "http://<host>:<port>/api/v1/track/search/list?keyword=西湖&city_code=CN000118&track_type=hiking&limit=20" \
  -H "Authorization: Bearer <token>" \
  -H "X-User-ID: 1001"
```

翻下一页：

```bash
curl -X GET "http://<host>:<port>/api/v1/track/search/list?keyword=西湖&city_code=CN000118&track_type=hiking&limit=20&cursor=<next_cursor>" \
  -H "Authorization: Bearer <token>" \
  -H "X-User-ID: 1001"
```

---

### 路线里程筛选

`GET /track/search/list` 新增可选 `min_distance_m`（含下限）和 `max_distance_m`（不含上限），单位米。例如 `track_type=climbing&min_distance_m=5000&max_distance_m=10000` 查询满5公里、不足10公里的爬山路线。单侧允许省略或空值；有值时必须为有限非负数，max必须大于0，双侧存在时min必须小于max，否则400。

距离读取原始 `distance`，不使用卡片四舍五入后的公里数，表示整条路线总里程，与用户到起点的距离无关。启用任一距离边界时排除缺失、非正或非有限距离；两个边界均省略时保持旧行为。城市、关键词、类型、距离取交集，MySQL/Mongo/memory均在排序与分页前过滤，CountSearch使用相同距离条件。翻页必须保持全部条件，改条件清空cursor重新取首屏。不自动扩大范围，不新增表或读取GPS文件。

### 搜索筛选配置

`GET /api/v1/track/search/options`，需要业务JWT。标准响应data示例：

```json
{
  "distance_filter_version": 1,
  "default_ranges": [
    {"max_distance_m": 5000},
    {"min_distance_m": 5000, "max_distance_m": 10000},
    {"min_distance_m": 10000, "max_distance_m": 20000},
    {"min_distance_m": 20000, "max_distance_m": 50000},
    {"min_distance_m": 50000}
  ],
  "ranges_by_type": {
    "climbing": [
      {"max_distance_m": 3000},
      {"min_distance_m": 3000, "max_distance_m": 5000},
      {"min_distance_m": 5000, "max_distance_m": 10000},
      {"min_distance_m": 10000, "max_distance_m": 15000},
      {"min_distance_m": 15000}
    ]
  }
}
```

示例仅列出climbing，实际返回当前启用且配置了专属分段的类型。配置项可能为中文展示名，ranges_by_type的键必须复用运动类型元数据投影后的稳定英文type，与/track/types保持一致，不能直接以原始配置名称匹配分段。全部/新类型回退default_ranges，客户端自行提供“不限”与自定义输入，按当前语言和公里单位格式化标签，不硬编码类型分段。预设在internal/config/track_search.go维护，当前断点（公里）：徒步5/10/20、爬山3/5/10/15、跑步3/5/10/21、骑行10/30/60/100、自驾50/100/300。

Android仅确认version=1后显示入口；配置失败、旧服务端404或未知版本时隐藏入口，恢复的距离条件清除并提示，不将距离参数发送给未确认支持的服务端。此轮只在搜索页接入，发现页、象形轨迹及地图不增加里程筛选。


## 9. 我的轨迹列表

获取当前登录用户自己发布的轨迹列表。

**需要认证**

### 说明

- 仅返回当前鉴权用户自己的轨迹，不支持查看其他用户的数据。
- 返回的是 `MyTrackSummary` 分页列表，而不是完整的 `Track`。
- 仅返回已结束的轨迹；进行中的轨迹（`is_running=true`）不会出现在结果中。
- 返回轨迹状态为 `正常` 和 `私密` 的记录，不返回已删除记录。
- 接口已支持基于 `cursor` 的瀑布流分页，排序规则为 `start_time DESC, id DESC`。
- 首次请求不传 `cursor`；继续翻页时透传上一次返回的 `next_cursor`。
- 返回结果**不包含** `nickname`、`user_avatar_url` 字段。
- 返回结果**包含** `collected`（当前 JWT 用户是否收藏）、`collect_count`、`navigate_count`；`collected=false` 也明确返回，轨迹属于自己不代表已收藏。
- 每个 item 明确返回精品标识 `is_featured`，仅当前投稿状态为 `approved` 时为 true；与 `submission` 共用当前页批量状态查询，不新增逐条请求。
- 返回结果中的 `locate_addr` 为轨迹的具体位置信息。
- 返回结果中的 `avg_speed_kmh` 为平均速度（km/h）。
- `raw_track_url` / `track_no_map_bg_screenshot_url` 为服务端本地可下载链接（不是 OSS 地址）。
- 若轨迹记录的 `raw_track_url` 为空，则该轨迹不会出现在本接口返回结果中。
- `limit` 为可选参数，默认 `20`，最大 `50`；超出最大值时服务端会自动截断到 `50`。
- 响应中的 `has_more` 表示是否还有下一页；仅当 `has_more=true` 时才会返回 `next_cursor`。
- 响应中的 `total_count` 表示“我的轨迹”总数（按本接口口径：排除删除与进行中，包含 `正常/私密`，并且仅统计 `raw_track_url` 非空的轨迹）。

### 请求

```
GET /api/v1/track/my/list?limit=20&cursor=<next_cursor>
Authorization: Bearer <token>
```

#### Headers

| Header | 必填 | 说明 |
|--------|------|------|
| `Authorization` | 是 | `Bearer <token>`（从 Token 中解析当前用户身份） |

#### Query 参数

| 参数 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `limit` | int | 否 | 每页返回条数，默认 `20`，最大 `50`。 |
| `cursor` | string | 否 | 分页游标。首屏不传，翻页时透传上一次响应里的 `next_cursor`。 |

#### Body

无

### 响应

**状态码：** `200 OK`

返回 `StandardResponse`，`data` 为分页对象：

```json
{
  "code": 0,
  "data": {
    "items": [
      {
        "id": "trk1",
        "user_id": 1001,
        "session_id": "sess_xxx",
        "city_code": "CN000118",
        "locate_addr": "杭州市西湖区",
        "track_type": "hiking",
        "start_time": "2026-04-20T12:00:00Z",
        "end_time": "2026-04-20T12:10:00Z",
        "city_name": "杭州市",
        "title": "西湖徒步",
        "distance": 1200.5,
        "duration": 360,
        "avg_speed_kmh": 12.3,
        "calories_burned": 96.5,
        "elevation_gain": 80,
        "collected": true,
        "collect_count": 12,
        "navigate_count": 3,
        "track_no_map_bg_screenshot_url": "/api/v1/static/screenshots/trk1_no_map_bg.jpg",
        "raw_track_url": "/api/v1/static/raw_tracks/trk1.dat"
      }
    ],
    "total_count": 2,
    "next_cursor": "eyJzdGFydF90aW1lIjoiMjAyNi0wNC0yMFQxMjowMDowMFoiLCJpZCI6InRyazEifQ",
    "has_more": true
  }
}
```

**字段说明：**

| 字段 | 类型 | 说明 |
|------|------|------|
| `data.items` | `MyTrackSummary[]` | 当前页我的轨迹列表。 |
| `data.items[].is_featured` | bool | 投稿当前是否已审核通过，true/false 均明确返回。 |
| `data.items[].collected` | bool | 当前 JWT 用户是否已收藏该轨迹，始终返回，不由轨迹作者身份推断。 |
| `data.total_count` | int64 | 我的轨迹总数（按本接口口径）。 |
| `data.next_cursor` | string | 下一页游标；当 `has_more=false` 时为空或不返回。 |
| `data.has_more` | bool | 是否还有下一页数据。 |
| `data.items[].id` | string | 轨迹 ID。 |
| `data.items[].user_id` | int64 | 当前轨迹所属用户 ID。 |
| `data.items[].session_id` | string | 录制标识：单人运动可为稳定 UUID，同行为真实会话 ID，旧记录可空；同行来源看 is_companion。 |
| `data.items[].city_code` | string | 城市 Code。 |
| `data.items[].locate_addr` | string | 轨迹的具体位置信息。 |
| `data.items[].track_type` | string | 英文轨迹类型 code，例如 `hiking` / `running` / `climbing` / `riding` / `driving`。 |
| `data.items[].start_time` | string | 运动开始时间。 |
| `data.items[].end_time` | string | 运动结束时间。 |
| `data.items[].city_name` | string | 城市名称，由 `city_code` 映射得到。 |
| `data.items[].title` | string | 轨迹标题。 |
| `data.items[].distance` | number | 距离，单位米。 |
| `data.items[].duration` | int | 时长，单位秒。 |
| `data.items[].avg_speed_kmh` | number | 平均速度（km/h）。 |
| `data.items[].calories_burned` | number | 热量消耗（千卡）。 |
| `data.items[].elevation_gain` | int | 累计爬升，单位米。 |
| `data.items[].collect_count` | int64 | 该轨迹被收藏的总数。 |
| `data.items[].navigate_count` | int64 | 该轨迹被其他用户用于导航的次数。 |
| `data.items[].track_no_map_bg_screenshot_url` | string | 服务端本地缓存的无地图背景轨迹截图可下载 URL。 |
| `data.items[].raw_track_url` | string | 服务端本地缓存的原始轨迹文件可下载 URL。 |

### 错误响应

- `400 Bad Request`
  - `limit` 不是正整数（返回 `{"error":"invalid limit"}`）
  - `cursor` 非法或已损坏（返回 `{"error":"invalid cursor"}`）
- `401 Unauthorized`
  - 缺少/无效/过期的 Token
- `500 Internal Server Error`
  - 服务端查询我的轨迹列表失败

错误响应格式示例：

```json
{
  "error": "..."
}
```

### 示例（curl）

```bash
curl -X GET "http://<host>:<port>/api/v1/track/my/list?limit=20" \
  -H "Authorization: Bearer <token>"
```

翻下一页：

```bash
curl -X GET "http://<host>:<port>/api/v1/track/my/list?limit=20&cursor=<next_cursor>" \
  -H "Authorization: Bearer <token>"
```

---

## 11. 更新轨迹信息

更新指定轨迹的摘要信息（`UpdateTrackInfo`）。

### 说明

- 除 `status` 外，该接口用于“补全”轨迹记录：**只有当数据库中对应字段为空（字符串为空串或数值为 0）时才会更新**；否则该字段会被忽略并保持原值不变。`status` 用于轨迹所有者切换公开/私密，按请求值直接更新。
- 仅允许更新属于当前鉴权用户（Authorization Token 解析出的 `user_id`）的轨迹；若 `track_id` 不属于该用户，返回 `403 Forbidden`。
- `is_running` 不支持更新：请求体中传入会被服务端**静默忽略**，并保持数据库原值不变。
- 资源字段（`raw_track_url` / `track_no_map_bg_screenshot_url`）在请求时通常是 OSS 地址，但响应会被服务端替换为可直接从业务服务器下载的本地链接（路径在 `/api/v1/static/...` 下，需要登录态）。

### 请求

```
PUT /api/v1/track/:track_id/update
Content-Type: application/json
Authorization: Bearer <token>
```

**Path 参数：**

| 参数 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `track_id` | string | 是 | 轨迹 ID |

**请求体：**（至少传 1 个字段）

```json
{
  "status": 2,
  "session_id": "sess_xxx",
  "city_code": "CN000118",
  "locate_addr": "杭州市西湖区",
  "track_type": "running",
  "source_tag": "manual_seed",
  "coordinate_system": "GCJ02",
  "raw_track_url": "https://<bucket>.oss-<region>.aliyuncs.com/prod/track/.../xxx.dat",
  "track_no_map_bg_screenshot_url": "https://<bucket>.oss-<region>.aliyuncs.com/prod/track/.../xxx_no_map_bg.jpg",
  "distance": 1200.5,
  "duration": 1800,
  "calories_burned": 318,
  "elevation_gain": 80,
  "avg_speed_kmh": 12.3
}
```

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `status` | int | 否 | 可见性：`1` 公开（新建默认值）/ `2` 私密（仅本人可见）；只接受 1 或 2，按请求值更新 |
| `session_id` | string | 否 | 关联的同行会话 ID，仅当原值为空时才会写入；用于把同一次同行结束后各成员上传的个人轨迹串联起来 |
| `description` | string | 否 | 兼容旧客户端的默认路线说明，最多 `1000` 字符；仅 auto 来源为空或规则版本升级时写入，manual/ai 不覆盖；当前 Android 普通更新省略，投稿说明独立保存 |
| `city_code` | string | 否 | 城市 Code（仅当原值为空时才会写入） |
| `locate_addr` | string | 否 | 轨迹的具体位置信息，最大长度 `255` 字符（仅当原值为空时才会写入） |
| `track_type` | string | 否 | 轨迹类型，仅当原值为空时才会写入；使用 `/track/types` 返回的英文 `type`，服务端兼容历史中文名输入但会归一为英文 code |
| `source_tag` | string | 否 | 轨迹来源/运营标签；允许值为空字符串或 `manual_seed`（人工录入冷启动轨迹），仅当原值为空时才会写入；普通列表摘要不返回该字段 |
| `coordinate_system` | string | 否 | 上传原始文件坐标系，例如 `WGS84` / `GCJ02` / `BD09`；原值为空或首次附加 raw_track_url 时可写入，此后不能随意覆盖 |
| `raw_track_url` | string | 否 | 原始轨迹文件 OSS 地址（仅当原值为空时才会写入） |
| `track_no_map_bg_screenshot_url` | string | 否 | 无地图背景的轨迹路线截图 OSS 地址（仅当原值为空时才会写入） |
| `preview_images` | object | 否 | 可整体替换的四图对象；省略保持原值，见静态轨迹预览协议 |
| `distance` | number | 否 | 距离（米），必须 `>= 0`（仅当原值为 `0` 时才会写入） |
| `duration` | int | 否 | 时长（秒），必须 `>= 0`（仅当原值为 `0` 时才会写入） |
| `calories_burned` | number | 否 | 热量消耗（千卡），必须 `>= 0`（仅当原值为 `0` 时才会写入）；仍为 `0` 时服务端会按运动类型、65kg 默认体重和时长兜底计算 |
| `elevation_gain` | int | 否 | 累计爬升（米），必须 `>= 0`（仅当原值为 `0` 时才会写入） |
| `avg_speed_kmh` | number | 否 | 平均速度（km/h），必须 `>= 0`（仅当原值为 `0` 时才会写入） |

### 响应

**状态码：** `200 OK`

返回更新后的 `Track` 对象，使用统一响应格式 `StandardResponse`。

### 示例（curl）

```bash
curl -X PUT "http://<host>:<port>/api/v1/track/trk1/update" \
  -H "Authorization: Bearer <token>" \
  -H "Content-Type: application/json" \
  -d '{
    "session_id": "sess_xxx",
    "city_code": "CN000118",
    "locate_addr": "杭州市西湖区",
    "track_no_map_bg_screenshot_url": "https://<bucket>.oss-<region>.aliyuncs.com/prod/track/.../xxx_no_map_bg.jpg"
  }'
```

### 错误响应

- `400 Bad Request`
  - 请求体不是合法 JSON（返回 `{"error":"invalid payload"}`）
  - 请求体未包含任何字段（返回 `{"error":"no fields to update"}`）
  - `session_id` 为空或超过最大长度（返回 `{"error":"session_id is required"}` / `{"error":"session_id is too long"}`）
  - `locate_addr` 超过最大长度（返回 `{"error":"locate_addr is too long"}`）
  - `distance` / `calories_burned` / `elevation_gain` / `avg_speed_kmh` 为负数
- `401 Unauthorized`
  - 缺少/无效/过期的 Token
- `403 Forbidden`
  - 更新他人的轨迹
- `404 Not Found`
  - 轨迹不存在
- `500 Internal Server Error`
  - 服务端更新轨迹失败


---

## 12. 删除轨迹

删除指定轨迹（软删除）：仅标记 `status=0` 并记录 `deleted_at`。

### 说明

- 仅允许删除属于当前鉴权用户（Authorization Token 解析出的 `user_id`）的轨迹；若 `track_id` 不属于该用户，返回 `403 Forbidden`。
- 软删除后：轨迹会从“推荐列表/搜索列表/我的轨迹列表”等列表接口中被过滤（列表均不返回 `status=0` 的轨迹）。

### 请求

```
DELETE /api/v1/track/:track_id
Authorization: Bearer <token>
```

**Path 参数：**

| 参数 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `track_id` | string | 是 | 轨迹 ID |

### 响应

**状态码：** `200 OK`

返回统一响应格式 `StandardResponse`：

```json
{
  "code": 0,
  "data": {
    "status": "ok"
  }
}
```

### 错误响应

- `401 Unauthorized`
  - 缺少/无效/过期的 Token
- `403 Forbidden`
  - 删除他人的轨迹
- `404 Not Found`
  - 轨迹不存在
- `500 Internal Server Error`
  - 服务端删除轨迹失败


---

## 16. 获取运动类型

获取客户端创建/编辑轨迹时可选择的运动类型列表，并返回当前用户按运动类型拆分的最近一个月、最近一年统计数据。

**需要认证**

### 说明

- 默认返回五个内置运动类型，`type` 分别为 `hiking`、`running`、`climbing`、`riding`、`driving`，`name` 分别为 `徒步`、`跑步`、`爬山`、`骑行`、`自驾`。
- 同时返回 `name_en`：上述五种分别为 `Hiking`、`Running`、`Climbing`、`Cycling`、`Driving`。`name` 保留原有中文/配置展示名以兼容旧客户端；接口始终返回双语字段，不随语言请求头改写内容，客户端按当前 App 语言选择。类型 code、存储值和统计口径不受显示语言影响。
- 客户端可继续按账号缓存同一份双语元数据，切换语言时重新选择显示字段，无需清空缓存。旧缓存/旧服务端没有 `name_en` 时，内置类型使用客户端英文资源兜底；未知自定义类型 `name_en` 为空，沿用原配置名称，不猜测翻译。
- 服务端可通过环境变量 `TRACK_TYPES` 配置运动类型展示名，支持使用英文逗号、分号、中文逗号、顿号或竖线分隔，例如：`TRACK_TYPES=徒步,跑步,爬山,骑行,自驾,滑雪`。
- 服务端会自动过滤空项和重复项；若未配置或配置为空，则使用默认列表。
- 内置运动类型的 `icon_url` 返回 MingCute 原版线性 SVG，统一为透明背景、24×24 viewBox；徒步使用 `hiking`、跑步使用 `run`、爬山使用 `mountain_2`、骑行使用 `bike`、自驾使用 `car`。图形随服务端二进制内置，不依赖磁盘文件；文件名带版本，更新图形时更换 URL，避免客户端沿用旧图片缓存。客户端应直接使用下发地址，并按场景使用日夜主题色染色。
- 内置图标资源通过 `GET /api/v1/track/types/icons/:icon_file` 获取，支持 `HEAD`，需要相同的登录 Token。成功响应为 `image/svg+xml`，缓存策略为 `private, max-age=31536000, immutable`，不存在的文件返回 `404`。自定义运动类型仍沿用 `/api/v1/static/track_type_icon/<名称>.svg`。
- 每个运动类型会额外返回：`type`（英文标识）、`theme_color`（日间主题色）、`theme_color_dark`（夜间主题色）、`icon_anim_url`（Lottie 动画文件链接；当前默认空字符串，后续可通过配置补充）。
- 日夜颜色均由服务端配置下发，客户端按当前主题直接取对应字段，不再对有效色值自动调整饱和度或亮度。`theme_color` 继续作为日间色字段；旧服务端或本地缓存缺少 `theme_color_dark`、或该字段为空/非法时，夜间回退到 `theme_color`。未配置元信息的自定义类型两个颜色字段均为空字符串，由客户端使用本地样式兜底。
- 统计数据按 `Authorization` Token 解析出的当前用户统计 `track_records`：排除删除与进行中轨迹，仅统计 `正常/私密` 轨迹。
- 统计维度按运动类型拆分，并返回最近一个月（`month`）与最近一年（`year`）的总里程、轨迹次数、总耗时、总热量。
- 内置颜色在 `internal/config/config.go` 的 `DefaultTrackTypeConfigs` 中统一维护：

| 类型 | 日间 `theme_color` | 夜间 `theme_color_dark` |
|------|-------------------|------------------------|
| 徒步 `hiking` | `#00875A` | `#62D9A2` |
| 跑步 `running` | `#F26A4B` | `#FF947A` |
| 爬山 `climbing` | `#6C4CE1` | `#AA92F5` |
| 骑行 `riding` | `#2F80ED` | `#78B4FF` |
| 自驾 `driving` | `#F5A623` | `#FFD083` |

### 请求

```
GET /api/v1/track/types
Authorization: Bearer <token>
```

### 响应

**状态码：** `200 OK`

返回统一响应格式 `StandardResponse`：

```json
{
  "code": 0,
  "data": [
    {
      "type": "hiking",
      "name": "徒步",
      "name_en": "Hiking",
      "theme_color": "#00875A",
      "theme_color_dark": "#62D9A2",
      "icon_url": "/api/v1/track/types/icons/mingcute-hiking-line-v1.svg",
      "icon_anim_url": "",
      "milestone": {
        "month": {
          "distance": 120.5,
          "track_count": 1,
          "duration": 600,
          "calories": 80.5
        },
        "year": {
          "distance": 200.5,
          "track_count": 2,
          "duration": 1000,
          "calories": 140.5
        }
      }
    },
    {
      "type": "running",
      "name": "跑步",
      "name_en": "Running",
      "theme_color": "#F26A4B",
      "theme_color_dark": "#FF947A",
      "icon_url": "/api/v1/track/types/icons/mingcute-run-line-v1.svg",
      "icon_anim_url": "",
      "milestone": {
        "month": {
          "distance": 300,
          "track_count": 1,
          "duration": 700,
          "calories": 90
        },
        "year": {
          "distance": 800,
          "track_count": 2,
          "duration": 1600,
          "calories": 190
        }
      }
    }
  ]
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `data` | `TrackTypeOption[]` | 可选运动类型列表。 |
| `data[].type` | string | 运动类型英文标识，例如 `hiking` / `running`。 |
| `data[].name` | string | 运动类型中文/配置名称，保留兼容。 |
| `data[].name_en` | string | 运动类型英文名称，英文 UI 优先使用；未知自定义类型为空字符串。 |
| `data[].theme_color` | string | 运动类型日间主题色，`#RRGGBB`；保持字段兼容，未配置时为空字符串。 |
| `data[].theme_color_dark` | string | 运动类型夜间主题色，`#RRGGBB`；缺失、为空或非法时夜间回退到 `theme_color`。 |
| `data[].icon_url` | string | 运动类型 SVG 链接；内置 MingCute 图标位于 `/api/v1/track/types/icons/`，自定义类型沿用原静态资源路径。客户端不得硬编码图标路径。 |
| `data[].icon_anim_url` | string | 运动类型 Lottie 动画文件链接；当前默认空字符串。 |
| `data[].milestone.month.distance` | number | 当前用户该运动类型最近一个月总里程，单位米。 |
| `data[].milestone.month.track_count` | int64 | 当前用户该运动类型最近一个月轨迹次数。 |
| `data[].milestone.month.duration` | int64 | 当前用户该运动类型最近一个月总耗时，单位秒。 |
| `data[].milestone.month.calories` | number | 当前用户该运动类型最近一个月总热量，单位千卡。 |
| `data[].milestone.year.distance` | number | 当前用户该运动类型最近一年总里程，单位米。 |
| `data[].milestone.year.track_count` | int64 | 当前用户该运动类型最近一年轨迹次数。 |
| `data[].milestone.year.duration` | int64 | 当前用户该运动类型最近一年总耗时，单位秒。 |
| `data[].milestone.year.calories` | number | 当前用户该运动类型最近一年总热量，单位千卡。 |

### 错误响应

- `401 Unauthorized`
  - 缺少/无效/过期的 Token
---

## 点赞与收藏

轨迹详情及列表摘要下发 `liked` 与 `like_count`，点赞和收藏互相独立。点赞、取消点赞和获赞统计见 [track-likes.md](track-likes.md)。

轨迹详情、创建/更新响应及列表摘要直接下发 `comment_count` 与 `can_comment`；前者为未删除主评论与回复总数，后者表示轨迹已完成且具备原始文件。公开轨迹正常开放，私密轨迹由评论接口校验作者或同行参与者权限，与点赞范围独立；删除/进行中/未上传时返回 false/0。客户端保留已上传轨迹的评论入口，首屏复用轨迹信息，点击后加载列表，不额外调用评论状态接口。发布/删除响应带回更新后的总数。协议见 [track-comments.md](track-comments.md)。


## 轨迹形象标签

轨迹详情与各轨迹列表摘要共用可选 `shape_label`，例如 `"玫瑰花"`。没有明确形象时为空并省略，客户端缺失时按无标签处理；不从标题自动猜测，不与运动类型、主景点或环线属性混用。

既有创建与更新轨迹接口支持可选 `shape_label`，沿用所有者鉴权。省略或传 null 不修改，传空字符串清空；去除首尾空白后最多32个 Unicode 字符，不允许内部控制字符，非法输入返回400。旧客户端不发送该字段，不影响已有标签。MySQL 启动迁移补齐非空默认空串列，Mongo 与内存仓储保持同样的字段读写语义。

服务端 AI 后台生成流程同时产出 `description` 与 `shape_label`，例如：

```json
{"description":"这条路线把玫瑰的花瓣、花茎和叶子串了起来……","shape_label":"玫瑰花"}
```

形象识别使用**一张实际 1:1 轨迹预览图 + 用户 title**，遵循以下规则：

- 标题提到形象（如“马”“玫瑰花”）时，将其作为候选，核对轨迹线的整体轮廓及关键特征；图像确实相像才赋予该标签，不能只凭标题。
- 标题没有提到形象时，仍独立分析图像；有明确可辨识的形象就赋予标签，不要求名称里出现同一个词。
- 标题与图像不符时，不沿用标题中的形象；若图像明确支持另一形象，可采用另一形象，否则留空。
- 判断对象是轨迹线，不是地图背景、运动图标、起终点标记或文字；不因局部偶然相似而忽略整体轮廓。图片缺失、不清晰、遮挡严重或无法明确判断时留空，不强行凑标签。
- 内容适宜性独立于形状相似度：只接受积极或中性、适合公开展示的标签，不要求每个形象都表达正面寓意。低俗色情、侮辱辱骂、歧视仇恨、恶意挑衅或其他负面冒犯性形象，即使轮廓清晰也输出空标签。结合图像与标题判断含义，无法确认适宜性时留空；不得用正面别名包装不当形象，也不将其在路线说明中作为卖点宣传。中性的普通动物、植物或物品不因缺少积极寓意而被排除。
- 识别用短名称输出，例如“玫瑰花”“兔子”；“闭合环线”属于路线结构，不能代替具象形象。上述规则已用于服务端 Kimi 自动生成器；创建/更新接口直接提交形象标签仍仅校验文本格式，不执行视觉核验。

文本综合运动数据、位置/城市、统一 labels、景区背景和可信投稿，采用口语化路线介绍，突出特色与有依据的体力参考，并剔除 DevMode 测试资料；不把单次运动统计冒充普遍体验，不虚构路况或补给。上传以及标签新增/修改/移除等事实变化由后台巡检发现，AI 自己写回图案不循环触发；人工图案（含清空）约束说明，人工说明不覆盖。服务端已接通后台自动生成说明与形象标签，触发条件、成本限制见 [自动生成说明](../track-narrative.md)；不自动全量回填历史记录，页面标签组件另行实现。标签独立于默认说明及精品投稿说明，修改它不会覆盖这些文案。


## 统一轨迹标签 labels

详情及推荐、搜索、我的轨迹、收藏、喜欢、地图关联列表的轨迹摘要均返回只读 `labels` 数组。固定按 featured → sport → companion → scenic_spot → shape 排列，每类最多一项；缺失数据省略，完全无数据时返回 `[]`。

`value` 为布尔值：true 表示成立，false 或缺失默认不显示。当前服务端只输出成立的标签。具体运动代码、景区 ID、形象名移至 `code`，显示内容仍为 `name`/`name_en`。旧版字符串 value 的客户端缓存由 Android 兼容读取。

| type | code 来源 | name 来源 |
| --- | --- | --- |
| featured | 固定 featured，投稿审核通过时出现；撤回/待审/驳回/失效不出现 | 精品 / Featured |
| sport | 标准化 track_type | 运动配置中文/英文名称 |
| companion | 固定 companion，正式同行完成清单中的 track_id、session_id、user_id 与轨迹完全对应 | 与友同行 / With Friends |
| scenic_spot | primary_scenic_spot.id | 有等级为“主景区名称·5A”，无等级为原名称 |
| shape | shape_label | 具象名称 |

```json
{"labels":[
  {"type":"featured","value":true,"code":"featured","name":"精品","name_en":"Featured","theme_color":"#9C6500","theme_color_dark":"#F3C969"},
  {"type":"sport","value":true,"code":"running","name":"跑步","name_en":"Running","theme_color":"#F26A4B","theme_color_dark":"#FF947A"},
  {"type":"companion","value":true,"code":"companion","name":"与友同行","name_en":"With Friends","theme_color":"#4B63B8","theme_color_dark":"#A8BAFF"},
  {"type":"scenic_spot","value":true,"code":"SCP-example","name":"故宫·5A","theme_color":"#087F8C","theme_color_dark":"#69D2DD"},
  {"type":"shape","value":true,"code":"玫瑰花","name":"玫瑰花","theme_color":"#B43F83","theme_color_dark":"#F39ACB"}
]}
```

详情及轨迹摘要另返回只读布尔 `is_companion`，与 `labels[type=companion]` 一致。它来自同行仓储中索引0的正式完成清单，必须同时对应轨迹ID、作者和会话；按当前页批量查询，MySQL/Mongo/内存口径一致，不新增表或写回标识。单人 `session_id` 也可以是录制UUID，因此不能据非空 `session_id` 或其格式判断同行。旧轨迹仅在有正式完成清单时确认，缺清单不猜测补标；只读来源查询失败返回错误，不将读取失败冒充确认为单人。

景区标签的等级文案由 API 在 `labels[type=scenic_spot].name` 中完整组装，例如 `故宫·5A`，分隔符是居中点 `·`（U+00B7），不是句号。没有等级时仅返回景点名称，客户端不得再次拼接等级；`code` 保持景点 ID，`primary_scenic_spot.name` 仍是原始景点名，`scenic_grade` 独立保留。景区详情页在标题旁展示该等级标记。

示例只说明格式，不代表历史轨迹已赋形象。labels 不重复持久化，不接受独立写入；权威来源为投稿审核状态、运动类型、同行正式成果清单、主景区、shape_label。不增加供应商或 AI 调用。旧字段保留兼容。Android 详情标题上方统一消费 labels，按上述顺序展示，未知类型排在后面；英文环境优先 name_en，否则 name。labels 为 [] 时不按旧字段补标签，缺失时兼容旧服务端和本地轨迹。


标签配色使用与运动类型接口一致的 `theme_color`（日间）及 `theme_color_dark`（夜间），格式为 `#RRGGBB`，语义为标签强调色，不指定背景填充或文字反色。

| 标签类型 | 日间 | 夜间 | 来源 |
| --- | --- | --- | --- |
| featured | #9C6500 | #F3C969 | `internal/config/track_label_colors.go`，金色系 |
| companion | #4B63B8 | #A8BAFF | 同上，蓝紫色系 |
| shape | #B43F83 | #F39ACB | `internal/config/track_label_colors.go`，玫紫色系 |
| scenic_spot | #087F8C | #69D2DD | 同上，青色系 |
| sport | 对应运动类型 ThemeColor | 对应运动类型 ThemeColorDark | 复用 `DefaultTrackTypeConfigs`，例如跑步为 #F26A4B / #FF947A |

没有已配置颜色的未知运动类型省略颜色字段，不冒用其他运动类型颜色。客户端按当前日夜主题选色；夜间字段缺失时回退日间色，字段缺失/非法时使用当前主题通用标签色。Android 本轮只接收可选字段，标签渲染组件后续实现，不新增页面硬编码配色或数据库列。

### 投稿错误提示语言

投稿 handler 错误响应保留 `error`，新增稳定 `error_code`（`submission_*`）。按已有 `X-Client-Language` 请求头选择文案，zh 前缀为中文，其他或缺省为英文；校验、状态冲突和权限等使用用户可理解的信息，未知内部错误不透出原始异常。例：`submission_description_length` 对应中文“路线说明需要填写 20～500 个字符。”和英文“Route description must be between 20 and 500 characters.”。客户端可按 error_code 本地化，旧客户端仍可读取 error。


## 个人纪录

客户端纪录数字按各获纪录轨迹的运动类型日夜色展示，全部运动下逐项取色，单位保留次要文字色；复用已有类型元数据，无接口变化。

GET /track/activity/records?track_type=hiking，业务JWT、仅本人、响应no-store；省略track_type表示全部类型，不允许指定其他用户。统计全部历史正常/私密、非进行中且有原始文件的已上传轨迹，归一旧别名后按稳定类型code分别比较。

响应结构：data.groups=[{track_type,records:[{metric,value,track}]}]。metric为distance（米）、elevation（累计爬升米）、duration（秒）、steps（实际步数），每类型最多四项，按distance/elevation/duration/steps顺序。track复用现有TrackSummary字段，包含id/user_id/title/start_time/track_type/distance/duration/elevation_gain/city_code/city_name/locate_addr/preview_images，预览为现有鉴权路由，例如/api/v1/track/NO.00000001/previews/landscape_day?v=...，不返回GPS。

只选有限正数，缺失/0/非法值不生成纪录。自驾仅距离/时长，骑行不生成步数纪录；步数只读取已保存真实值。并列取开始时间较新、再按轨迹ID较大的一条。同一轨迹可创造多个纪录，groups按code升序，无纪录返回[]。

MySQL/Mongo/memory同步实现PersonalRecordsRepository，每指标在存储侧选各原始类型最大值及最新并列项，再一次FindByIDs批量取少量获纪录轨迹，service归一类型后比较。复用toSummaries和trackPreviewURLs构造鉴权预览路由，不调用BuildTrackSummaries中的旧资源缓存下载，不拉取GPS、不生成地图、不逐项补详情，无新表字段。获纪录轨迹摘要的 `navigate_count` 按本次结果去重轨迹ID后一次批量查询补齐，同一轨迹获得多个纪录时计数相同；无记录明确返回0。

Android将云端纪录与当前账号已完成且未上传本机轨迹按同一类型/指标/并列规则比较，已上传本地副本不重复参与。客户端仅展示distance/elevation/duration，忽略steps纪录；格子图同样移除运动步数，采集、存储、详情及接口兼容字段保持不变。页面类型筛选统一作用于纪录卡，全部类型跨组取各指标最高纪录，不另加筛选。纪录纵向每行一项，左侧指标和大数值/小单位，中间轨迹title（最多两行）及日期，右侧4:3静态轨迹预览；不展示城市或运动类型，不设单项背景框，行间细分隔线、末项无分隔线。空title回退未命名路线，不新增地区目录读取或定位请求。复用日夜预览和本机截图，不读取GPS或生成地图，缺图用占位图。时长按小时/分钟（不足一分钟按秒）显示。适用但缺失指标显示“—”且不可点击，不适用指标隐藏，整张无纪录时显示空态；真实纪录整行进入详情。接口和其余指标统计规则不变。首次失败或旧服务端404明确仅有本机未上传纪录，已有成功结果时保留并提示刷新失败，不使用示例数据伪装完整历史。

## 景点图片后台同步

景点照片由scenic_photos定时任务从既有有效来源取回并保存到本站，列表与轨迹详情均不触发外部详情/图片或来源ID核验。照片仍以原photos结构返回，url为/api/v1/static/scenic_spots/下的受JWT保护地址，保留作者及来源信息；描述只取已保存目录资料。没有本站图时保持缺图，不把供应商URL当作已同步图片。存量高德/Google外链由后台逐批迁移，新景点自动进入同一轮转，不依赖打开后台管理页。

后台管理新增服务端维护的photos_edited标记，独立图片保存及实际改变相册的完整保存会设置，主动删图、清空、调整顺序不被自动补图覆盖；旧记录缺该标记按未标记解释，不追溯猜测历史人工意图。该标记不进入App响应，修改文字且空相册的null/[]差异不会误标记。存储仍为既有景点JSON，MySQL/Mongo/内存共用相同业务CAS，无新表和接口。
