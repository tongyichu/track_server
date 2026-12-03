CREATE TABLE `users` (
                          `id` BIGINT NOT NULL,
                          `nickname` varchar(255) NOT NULL DEFAULT '' COMMENT '用户昵称',
                          `avatar_url` varchar(255) COMMENT '用户头像URI',
                          `signature` text,
 `background_url` varchar(2048) DEFAULT NULL COMMENT '个人主页背景图OSS地址',
 `gender` varchar(16) NOT NULL DEFAULT '' COMMENT '空值未设置，male/female',
 `birthday` varchar(10) NOT NULL DEFAULT '' COMMENT '生日YYYY-MM-DD，空值未设置，仅本人可读',
 `province_code` varchar(16) NOT NULL DEFAULT '' COMMENT '最近确认所在地内部省级地区 ID，仅本人可读',
 `province_name` varchar(64) NOT NULL DEFAULT '' COMMENT '最近确认所在地省份名称，仅本人可读',
 `city_code` varchar(16) NOT NULL DEFAULT '' COMMENT '最近确认所在地内部城市 ID，仅本人可读',
 `city_name` varchar(64) NOT NULL DEFAULT '' COMMENT '最近确认所在地城市名称，仅本人可读',
 `is_internal` tinyint(1) NOT NULL DEFAULT 0 COMMENT '是否内部人员，仅后台管理可见和编辑',
                          `phone` varchar(32) NOT NULL DEFAULT '' COMMENT '用户手机号',
                          `phone_key` varchar(32) GENERATED ALWAYS AS (NULLIF(TRIM(`phone`), '')) STORED,
                          UNIQUE KEY `uk_users_phone_key` (`phone_key`),
                          `client_language` varchar(64) NOT NULL DEFAULT '' COMMENT '客户端语言',
                          `token_version` bigint NOT NULL DEFAULT '1' COMMENT '登录令牌版本号',
                          `last_active_at` datetime(6) DEFAULT NULL COMMENT '最近认证App业务请求时间',
                          `last_active_app_version` varchar(32) NOT NULL DEFAULT '' COMMENT '最近活跃请求的App版本名',
                          `created_at` datetime(6) NOT NULL,
                          `updated_at` datetime(6) NOT NULL,
                          PRIMARY KEY (`id`),
                          KEY `idx_users_updated_at` (`updated_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='用户基础资料表';


CREATE TABLE IF NOT EXISTS user_account_deletions (
 user_id BIGINT NOT NULL PRIMARY KEY,
 requested_at DATETIME(6) NOT NULL,
 next_attempt_at DATETIME(6) NOT NULL,
 objects_after DATETIME(6) NOT NULL,
 attempt BIGINT NOT NULL DEFAULT 0,
 assets JSON DEFAULT NULL,
 completed_at DATETIME(6) DEFAULT NULL,
 KEY idx_user_account_deletions_due (completed_at, next_attempt_at, user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;


CREATE TABLE `user_activity_days` (
    `user_id` BIGINT NOT NULL,
    `active_date` DATE NOT NULL COMMENT '北京时间自然日',
    PRIMARY KEY (`user_id`, `active_date`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='用户近七天活跃日期';


CREATE TABLE `user_account_restrictions` (
                                             `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
                                             `user_id` BIGINT NOT NULL COMMENT '被限制用户ID',
                                             `status` VARCHAR(32) NOT NULL DEFAULT 'active' COMMENT 'active/revoked',
                                             `reason` VARCHAR(255) NOT NULL DEFAULT '' COMMENT '限制原因',
                                             `operator` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '操作人',
                                             `expires_at` DATETIME(6) DEFAULT NULL COMMENT '过期时间，NULL 表示永久',
                                             `created_at` DATETIME(6) NOT NULL,
                                             `updated_at` DATETIME(6) NOT NULL,
                                             `revoked_at` DATETIME(6) DEFAULT NULL COMMENT '解除时间',
                                             PRIMARY KEY (`id`),
                                             KEY `idx_user_account_restrictions_active` (`user_id`, `status`, `expires_at`),
                                             KEY `idx_user_account_restrictions_user_time` (`user_id`, `created_at`, `id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='用户账号限制记录表';


-- Provider content, scene associations and resumable enrichment task state.
CREATE TABLE `track_place_records` (
    `record_key` varchar(191) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    `data_json` longtext NOT NULL,
    `expires_at` datetime DEFAULT NULL,
    `lease_until` datetime DEFAULT NULL,
    `lease_owner` varchar(64) NOT NULL DEFAULT '',
    PRIMARY KEY (`record_key`),
    KEY `idx_track_place_expiry` (`expires_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE `track_place_api_usage` (
    `provider` varchar(16) NOT NULL,
    `usage_day` date NOT NULL,
    `used` int unsigned NOT NULL DEFAULT 0,
    PRIMARY KEY (`provider`, `usage_day`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE `scenic_spots` (
    `spot_id` varchar(64) NOT NULL,
    `name` varchar(255) NOT NULL,
    `status` varchar(16) NOT NULL COMMENT 'active/archived/merged',
    `merged_into` varchar(64) NOT NULL DEFAULT '',
    `version` bigint NOT NULL DEFAULT 1,
    `data_json` json NOT NULL,
    `created_at` datetime(6) NOT NULL,
    `updated_at` datetime(6) NOT NULL,
    PRIMARY KEY (`spot_id`),
    KEY `idx_scenic_spot_status_name` (`status`,`name`),
    KEY `idx_scenic_spot_merged_into` (`merged_into`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='自有主景点及已授权的来源标识';

CREATE TABLE `scenic_spot_boundaries` (
    `spot_id` varchar(64) NOT NULL,
    `version` bigint NOT NULL,
    `data_json` json NOT NULL,
    PRIMARY KEY (`spot_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='景点已确认的园区规划边界';

CREATE TABLE `track_scenic_spot_links` (
    `track_id` varchar(64) NOT NULL,
    `spot_id` varchar(64) NOT NULL,
    `data_json` json NOT NULL,
    `updated_at` datetime(6) NOT NULL,
    PRIMARY KEY (`track_id`),
    KEY `idx_track_scenic_spot_spot_track` (`spot_id`,`track_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='轨迹到内部主景点的关联';

CREATE TABLE `scenic_spot_audit_logs` (
    `audit_id` varchar(64) NOT NULL,
    `spot_id` varchar(64) NOT NULL,
    `action` varchar(32) NOT NULL,
    `operator` varchar(64) NOT NULL,
    `details` text,
    `before_json` json DEFAULT NULL,
    `after_json` json DEFAULT NULL,
    `created_at` datetime(6) NOT NULL,
    PRIMARY KEY (`audit_id`),
    KEY `idx_scenic_spot_audit_spot_id` (`spot_id`,`audit_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='主景点运营审计流水';

CREATE TABLE `scenic_spot_provider_usage` (
    `spot_id` varchar(64) NOT NULL,
    `provider` varchar(16) NOT NULL,
    `usage_day` date NOT NULL,
    `operation` varchar(16) NOT NULL,
    `request_count` bigint unsigned NOT NULL DEFAULT 0,
    `success_count` bigint unsigned NOT NULL DEFAULT 0,
    `failure_count` bigint unsigned NOT NULL DEFAULT 0,
    PRIMARY KEY (`spot_id`,`provider`,`usage_day`,`operation`),
    KEY `idx_scenic_provider_usage_day` (`usage_day`,`provider`,`spot_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='主景点供应商 API 调用统计，仅存请求计数';

CREATE TABLE `track_records` (
                                 `id` VARCHAR(64) NOT NULL,
                                 `user_id` bigint unsigned NOT NULL COMMENT '用户ID',
                                 `session_id` varchar(64) NOT NULL DEFAULT '' COMMENT '关联的同行会话ID',
                                 `city_code` varchar(16) NOT NULL DEFAULT '' COMMENT '城市Code',
                                 `locate_addr` varchar(255) NOT NULL DEFAULT '' COMMENT '轨迹的具体位置信息',
                                `track_type` varchar(32) NOT NULL DEFAULT '' COMMENT '轨迹类型，如徒步/跑步/骑车/自驾',
                                `source_tag` varchar(64) NOT NULL DEFAULT '' COMMENT '轨迹来源/运营标签',
                                `coordinate_system` varchar(32) NOT NULL DEFAULT '' COMMENT '坐标系',
                                 `title` varchar(128) NOT NULL DEFAULT '' COMMENT '轨迹名称',
                                 `route_description` text COMMENT '客户端根据轨迹点生成的默认路线说明',
                                 `description_source` varchar(16) NOT NULL DEFAULT 'auto' COMMENT '路线说明来源 auto/manual/ai/companion',
                                 `description_rule_version` int unsigned NOT NULL DEFAULT 0 COMMENT '自动路线说明规则版本',
                                 `shape_label` varchar(32) NOT NULL DEFAULT '' COMMENT '轨迹具象形象标签，如玫瑰花',
                                 `start_time` datetime NOT NULL COMMENT '开始时间',
                                 `end_time` datetime COMMENT '结束时间',
                                 `distance` decimal(10,2) DEFAULT '0.00' COMMENT '总距离(米)',
                                 `duration` int unsigned DEFAULT '0' COMMENT '运动耗时(秒)',
                                 `calories_burned` decimal(10,2) DEFAULT '0.00' COMMENT '热量消耗(千卡)',
                                 `elevation_gain` int DEFAULT '0' COMMENT '累计爬升(米)',
                                 `step_count` bigint DEFAULT NULL COMMENT '实际记录步数，NULL为未采集',
                                 `recording_timeline` json DEFAULT NULL COMMENT '录制分段、暂停和计时口径，版本化JSON',
                                 `raw_track_url` varchar(255) COMMENT '指向对象存储中原始轨迹点文件(JSON/GeoJSON)的URL',
                                 `track_screenshot_url` varchar(255) COMMENT '轨迹截图文件在对象存储中的地址',
                                 `track_no_map_bg_screenshot_url` varchar(255) COMMENT '没有地图背景的轨迹路线截图URI',
                                 `preview_images` JSON NULL COMMENT '四种尺寸与主题的静态轨迹预览',
                                 `is_running` tinyint NOT NULL DEFAULT '1' COMMENT '表示轨迹是否仍处于进行中: 0-未运行, 1-运行中',
                                 `status` tinyint NOT NULL DEFAULT '1' COMMENT '状态: 0-删除, 1-正常, 2-私密',
                                 `avg_speed_kmh` double NOT NULL DEFAULT '1' COMMENT '平均速度，单位 km/h',
                                 `created_at` timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
							 `updated_at` timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
                                 `deleted_at` datetime DEFAULT NULL COMMENT '删除时间',
                                 PRIMARY KEY (`id`),
                                 KEY `idx_track_session` (`session_id`),
                                 KEY `idx_track_source_tag` (`source_tag`),
                                 KEY `idx_user_time` (`user_id`,`start_time`),
                                 KEY `idx_track_recommend_city` (`city_code`,`status`,`is_running`,`start_time`,`id`),
                                 KEY `idx_track_search_city` (`city_code`,`status`,`start_time`,`id`),
                                 KEY `idx_track_search_type` (`track_type`,`status`,`start_time`,`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='轨迹概要信息表';


CREATE TABLE `track_id_sequences` (
                                     `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
                                     PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='轨迹ID全局序列表';

CREATE TABLE IF NOT EXISTS track_photos (
  id CHAR(36) NOT NULL PRIMARY KEY,
  track_id VARCHAR(64) NOT NULL,
  slot TINYINT UNSIGNED NULL,
  status VARCHAR(12) NOT NULL,
  revision BIGINT NOT NULL,
  metadata JSON NOT NULL,
  jpeg MEDIUMBLOB NULL,
  UNIQUE KEY uq_track_photo_slot(track_id,slot),
  KEY idx_photo_review(status,id),
  KEY idx_photo_review_track(status,track_id),
  CONSTRAINT fk_track_photo_track FOREIGN KEY(track_id) REFERENCES track_records(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE `track_submissions` (
  `submission_id` VARCHAR(64) NOT NULL COMMENT '投稿ID',
  `track_id` VARCHAR(64) NOT NULL COMMENT '轨迹ID',
  `user_id` BIGINT UNSIGNED NOT NULL COMMENT '投稿用户ID',
  `track_type` VARCHAR(32) NOT NULL DEFAULT '' COMMENT '运动类型英文code',
  `title` VARCHAR(128) NOT NULL DEFAULT '' COMMENT '投稿标题',
  `description` TEXT NOT NULL COMMENT '路线简介',
  `difficulty` VARCHAR(16) NOT NULL DEFAULT '' COMMENT 'easy/standard/hard/challenge/extreme',
  `risk_level` VARCHAR(16) NOT NULL DEFAULT '' COMMENT 'none/low/medium/high',
  `suitable_months_json` VARCHAR(128) NOT NULL COMMENT '适宜月份JSON数组',
  `surface_types_json` TEXT NOT NULL COMMENT '路面与地形类型JSON数组',
  `transport_modes_json` TEXT NOT NULL COMMENT '交通方式JSON数组',
  `transport_description` VARCHAR(500) NOT NULL DEFAULT '' COMMENT '交通补充说明',
  `status` VARCHAR(16) NOT NULL DEFAULT 'pending' COMMENT 'pending/approved/rejected/withdrawn/invalidated',
  `revision` BIGINT UNSIGNED NOT NULL DEFAULT 1 COMMENT '重投版本号',
  `submitted_at` DATETIME(6) NOT NULL,
  `approved_at` DATETIME(6) NULL,
  `reviewed_at` DATETIME(6) NULL,
  `reviewed_by` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '管理员账号',
  `review_reason` VARCHAR(500) NOT NULL DEFAULT '',
  `created_at` DATETIME(6) NOT NULL,
  `updated_at` DATETIME(6) NOT NULL,
  PRIMARY KEY (`submission_id`),
  UNIQUE KEY `uk_track_submission_track` (`track_id`),
  KEY `idx_track_submission_status_submitted` (`status`, `submitted_at`),
  KEY `idx_track_submission_status_approved` (`status`, `approved_at`),
  KEY `idx_track_submission_user_updated` (`user_id`, `updated_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='用户轨迹投稿';

CREATE TABLE `track_submission_images` (
  `image_id` VARCHAR(64) NOT NULL COMMENT '投稿图片ID',
  `submission_id` VARCHAR(64) NOT NULL COMMENT '投稿ID',
  `oss_url` VARCHAR(1024) NOT NULL COMMENT '客户端直传后的OSS地址',
  `caption` VARCHAR(200) NOT NULL DEFAULT '',
  `sort_order` INT NOT NULL DEFAULT 0,
  `created_at` DATETIME(6) NOT NULL,
  `updated_at` DATETIME(6) NOT NULL,
  PRIMARY KEY (`image_id`),
  UNIQUE KEY `uk_track_submission_image_order` (`submission_id`, `sort_order`),
  KEY `idx_track_submission_image_submission` (`submission_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='轨迹投稿图片';

CREATE TABLE `track_submission_events` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `submission_id` VARCHAR(64) NOT NULL,
  `revision` BIGINT UNSIGNED NOT NULL,
  `event_type` VARCHAR(32) NOT NULL,
  `from_status` VARCHAR(16) NOT NULL DEFAULT '',
  `to_status` VARCHAR(16) NOT NULL DEFAULT '',
  `operator_type` VARCHAR(16) NOT NULL,
  `operator` VARCHAR(64) NOT NULL DEFAULT '',
  `reason` VARCHAR(500) NOT NULL DEFAULT '',
  `snapshot_json` MEDIUMTEXT NOT NULL,
  `created_at` DATETIME(6) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_track_submission_event_submission` (`submission_id`, `id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='轨迹投稿审核流水';


CREATE TABLE `track_waypoints` (
                                   `id` bigint unsigned NOT NULL AUTO_INCREMENT,
                                   `track_id` varchar(128) NOT NULL COMMENT '关联的轨迹主表ID',
                                   `user_id` bigint unsigned NOT NULL COMMENT '用户ID(冗余字段方便权限控制)',
                                   `lat` decimal(10,7) NOT NULL COMMENT '纬度',
                                   `lng` decimal(10,7) NOT NULL COMMENT '经度',
                                   `elevation` int NOT NULL DEFAULT '0' COMMENT '海拔',
                                   `node_time` datetime NOT NULL COMMENT '该节点的时间戳',
                                   `media_type` tinyint NOT NULL COMMENT '媒体类型: 1-纯文本, 2-图片, 3-语音, 4-图文+语音',
                                   `content` text COMMENT '文字描述',
                                   `media_urls` json COMMENT '媒体文件地址数组(如包含多张图片或语音的CDN URL)',
                                   `created_at` timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
                                   PRIMARY KEY (`id`),
                                   KEY `idx_track_id` (`track_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='轨迹媒体节点/航点表';


CREATE TABLE `track_collects` (
                                  `user_id` BIGINT NOT NULL COMMENT '收藏用户ID',
                                  `track_id` VARCHAR(64) NOT NULL COMMENT '轨迹ID',
                                  `created_at` DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) COMMENT '收藏时间',
                                  PRIMARY KEY (`user_id`, `track_id`),
                                  KEY `idx_collects_track` (`track_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='用户收藏轨迹关系表';


CREATE TABLE `user_follows` (
                                `follower_user_id` BIGINT NOT NULL COMMENT '关注者用户ID',
                                `followee_user_id` BIGINT NOT NULL COMMENT '被关注者用户ID',
                                `created_at` DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) COMMENT '关注时间',
                                PRIMARY KEY (`follower_user_id`, `followee_user_id`),
                                KEY `idx_user_follows_followee` (`followee_user_id`, `created_at`, `follower_user_id`),
                                KEY `idx_user_follows_follower` (`follower_user_id`, `created_at`, `followee_user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='用户关注关系表';


CREATE TABLE `track_navigations` (
                                     `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
                                     `track_id` VARCHAR(64) NOT NULL COMMENT '轨迹ID',
                                     `navigator_user_id` BIGINT NOT NULL COMMENT '导航使用者用户ID',
                                     `result_session_id` VARCHAR(64) NULL DEFAULT NULL,
                                     `result_deleted` BOOLEAN NOT NULL DEFAULT FALSE,
                                     `created_at` DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) COMMENT '使用时间',
                                     PRIMARY KEY (`id`),
                                     KEY `idx_nav_track` (`track_id`),
                                     KEY `idx_nav_user` (`navigator_user_id`),
                                     UNIQUE KEY `uniq_nav_result` (`navigator_user_id`, `result_session_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='轨迹导航使用记录表';

CREATE TABLE `recommend_feed_sessions` (
    `request_id` VARCHAR(64) NOT NULL,
    `user_id` BIGINT NOT NULL,
    `city_code` VARCHAR(16) NOT NULL DEFAULT '',
    `strategy` VARCHAR(32) NOT NULL,
    `items_json` JSON NOT NULL,
    `created_at` DATETIME(6) NOT NULL,
    `expires_at` DATETIME(6) NOT NULL,
    PRIMARY KEY (`request_id`),
    KEY `idx_recommend_feed_user` (`user_id`, `created_at`),
    KEY `idx_recommend_feed_expire` (`expires_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='推荐 Feed Session';

CREATE TABLE `recommend_user_profiles` (
    `user_id` BIGINT NOT NULL,
    `profile_json` JSON NOT NULL,
    `data_through` DATETIME(6) NOT NULL,
    `generated_at` DATETIME(6) NOT NULL,
    PRIMARY KEY (`user_id`),
    KEY `idx_recommend_profile_generated` (`generated_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='推荐用户画像';

CREATE TABLE `recommend_item_stats_daily` (
    `track_id` VARCHAR(64) NOT NULL,
    `stat_date` DATE NOT NULL,
    `collect_count` BIGINT NOT NULL DEFAULT 0,
    `navigate_count` BIGINT NOT NULL DEFAULT 0,
	`impression_count` BIGINT NOT NULL DEFAULT 0,
	`click_count` BIGINT NOT NULL DEFAULT 0,
	`detail_view_count` BIGINT NOT NULL DEFAULT 0,
    `hot_score` DOUBLE NOT NULL DEFAULT 0,
	`data_through` DATETIME(6) NOT NULL,
	`generated_at` DATETIME(6) NOT NULL,
    `updated_at` DATETIME(6) NOT NULL,
    PRIMARY KEY (`track_id`, `stat_date`),
    KEY `idx_recommend_stats_date` (`stat_date`, `hot_score`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='推荐物料日统计';


CREATE TABLE `track_map_index_jobs` (
                                        `track_id` VARCHAR(64) NOT NULL COMMENT '轨迹ID',
                                        `status` VARCHAR(16) NOT NULL DEFAULT 'pending' COMMENT 'pending/processing/succeeded/failed',
                                        `attempts` INT NOT NULL DEFAULT 0 COMMENT '失败重试次数',
                                        `last_error` VARCHAR(512) NOT NULL DEFAULT '' COMMENT '最近一次失败原因',
                                        `next_run_at` DATETIME(6) NOT NULL COMMENT '下次可执行时间',
                                        `locked_at` DATETIME(6) DEFAULT NULL COMMENT 'worker 抢占时间',
                                        `locked_by` VARCHAR(64) NOT NULL DEFAULT '' COMMENT 'worker 标识',
                                        `created_at` DATETIME(6) NOT NULL,
                                        `updated_at` DATETIME(6) NOT NULL,
                                        `succeeded_at` DATETIME(6) DEFAULT NULL COMMENT '成功时间',
                                        `last_failed_at` DATETIME(6) DEFAULT NULL COMMENT '最近失败时间',
                                        PRIMARY KEY (`track_id`),
                                        KEY `idx_track_map_index_pending` (`status`, `next_run_at`, `created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='轨迹地图索引异步任务表';


CREATE TABLE `track_geo_indexes` (
                                     `track_id` VARCHAR(64) NOT NULL COMMENT '轨迹ID',
                                     `user_id` BIGINT NOT NULL COMMENT '轨迹所属用户ID',
                                     `city_code` VARCHAR(16) NOT NULL DEFAULT '' COMMENT '城市Code',
                                     `track_type` VARCHAR(32) NOT NULL DEFAULT '' COMMENT '运动类型',
                                     `coordinate_system` VARCHAR(32) NOT NULL DEFAULT '' COMMENT '坐标系',
                                     `start_lat` DOUBLE NOT NULL,
                                     `start_lng` DOUBLE NOT NULL,
                                     `end_lat` DOUBLE NOT NULL,
                                     `end_lng` DOUBLE NOT NULL,
                                     `center_lat` DOUBLE NOT NULL,
                                     `center_lng` DOUBLE NOT NULL,
                                     `min_lat` DOUBLE NOT NULL,
                                     `min_lng` DOUBLE NOT NULL,
                                     `max_lat` DOUBLE NOT NULL,
                                     `max_lng` DOUBLE NOT NULL,
                                     `distance` DOUBLE NOT NULL DEFAULT 0,
                                     `point_count` INT NOT NULL DEFAULT 0,
                                     `simplified_polyline_json` MEDIUMTEXT,
                                     `created_at` DATETIME(6) NOT NULL,
                                     `updated_at` DATETIME(6) NOT NULL,
                                     PRIMARY KEY (`track_id`),
                                     KEY `idx_track_geo_city_type` (`city_code`, `track_type`),
                                     KEY `idx_track_geo_center` (`center_lat`, `center_lng`),
                                     KEY `idx_track_geo_start` (`start_lat`, `start_lng`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='轨迹地图空间索引表';

CREATE TABLE `track_route_groups` (
                                      `group_id` VARCHAR(64) NOT NULL COMMENT '路线组ID',
                                      `name` VARCHAR(128) NOT NULL DEFAULT '' COMMENT '路线组展示名',
                                      `track_type` VARCHAR(32) NOT NULL DEFAULT '' COMMENT '运动类型',
                                      `status` VARCHAR(16) NOT NULL DEFAULT 'active' COMMENT 'active/archived',
                                      `city_codes_json` TEXT COMMENT '路线覆盖城市 code JSON 数组',
                                      `area_id` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '离线匹配的稳定地图区域ID',
                                      `coordinate_system` VARCHAR(32) NOT NULL DEFAULT '' COMMENT '坐标系',
                                      `center_lat` DOUBLE NOT NULL,
                                      `center_lng` DOUBLE NOT NULL,
                                      `radius_m` DOUBLE NOT NULL DEFAULT 0 COMMENT '聚合区域覆盖半径（米）',
                                      `min_lat` DOUBLE NOT NULL,
                                      `min_lng` DOUBLE NOT NULL,
                                      `max_lat` DOUBLE NOT NULL,
                                      `max_lng` DOUBLE NOT NULL,
                                      `distance` DOUBLE NOT NULL DEFAULT 0,
                                      `representative_track_id` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '代表轨迹ID',
                                      `member_count` BIGINT NOT NULL DEFAULT 0 COMMENT '内部成员轨迹数，不直接下发冷启动人气',
                                      `source` VARCHAR(16) NOT NULL DEFAULT 'auto' COMMENT 'auto/manual/mixed',
                                      `created_at` DATETIME(6) NOT NULL,
                                      `updated_at` DATETIME(6) NOT NULL,
                                      PRIMARY KEY (`group_id`),
                                      KEY `idx_track_route_group_type_status` (`track_type`, `status`),
                                      KEY `idx_track_route_group_area` (`area_id`),
                                      KEY `idx_track_route_group_center` (`center_lat`, `center_lng`),
                                      KEY `idx_track_route_group_rep` (`representative_track_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='路线发现路线组表';

CREATE TABLE `track_route_group_members` (
                                             `group_id` VARCHAR(64) NOT NULL COMMENT '路线组ID',
                                             `track_id` VARCHAR(64) NOT NULL COMMENT '轨迹ID',
                                             `similarity_score` DOUBLE NOT NULL DEFAULT 0 COMMENT '自动聚合相似度',
                                             `match_direction` VARCHAR(16) NOT NULL DEFAULT 'forward' COMMENT 'forward/reverse',
                                             `role` VARCHAR(16) NOT NULL DEFAULT 'member' COMMENT 'representative/member',
                                             `source` VARCHAR(16) NOT NULL DEFAULT 'auto' COMMENT 'auto/manual/submission',
                                             `created_at` DATETIME(6) NOT NULL,
                                             `updated_at` DATETIME(6) NOT NULL,
                                             PRIMARY KEY (`group_id`, `track_id`),
                                             UNIQUE KEY `uk_track_route_member_track` (`track_id`),
                                             KEY `idx_track_route_member_group` (`group_id`, `role`, `created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='路线组成员轨迹表';

CREATE TABLE `track_route_introductions` (
                                             `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
                                             `anchor_track_id` VARCHAR(64) NOT NULL COMMENT '重聚合后重新绑定路线组的锚点轨迹ID',
                                             `current_group_id` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '当前绑定的路线组ID',
                                             `status` VARCHAR(16) NOT NULL DEFAULT 'saved' COMMENT 'saved/archived; compatible with legacy draft/published',
                                             `content_zh_json` MEDIUMTEXT NOT NULL,
                                             `content_en_json` MEDIUMTEXT NOT NULL,
                                             `difficulty` VARCHAR(16) NOT NULL DEFAULT '',
                                             `estimated_duration_min` INT NOT NULL DEFAULT 0,
                                             `estimated_duration_max` INT NOT NULL DEFAULT 0,
                                             `best_seasons_json` TEXT NOT NULL,
                                             `content_version` BIGINT NOT NULL DEFAULT 1,
                                             `created_at` DATETIME(6) NOT NULL,
                                             `updated_at` DATETIME(6) NOT NULL,
                                             `published_at` DATETIME(6) NULL,
                                             PRIMARY KEY (`id`),
                                             UNIQUE KEY `uk_track_route_intro_anchor` (`anchor_track_id`),
                                             KEY `idx_track_route_intro_group_status` (`current_group_id`, `status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='聚合路线运营介绍内容';


CREATE TABLE `user_achievement_rewards` (
                                            `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
                                            `user_id` BIGINT NOT NULL COMMENT '用户ID',
                                            `reward_code` VARCHAR(64) NOT NULL COMMENT '成就奖励编码',
                                            `source_track_id` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '触发轨迹ID',
                                            `source_session_id` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '触发同行会话ID',
                                            `progress_snapshot` TEXT COMMENT '发放时进度快照',
                                            `earned_at` DATETIME(6) NOT NULL COMMENT '获得时间',
                                            PRIMARY KEY (`id`),
                                            UNIQUE KEY `uk_user_reward` (`user_id`, `reward_code`),
                                            KEY `idx_user_achievement_earned` (`user_id`, `earned_at`, `id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='用户成就奖励记录表';


CREATE TABLE `app_releases` (
                                `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
                                `platform` VARCHAR(16) NOT NULL COMMENT 'android / ios',
                                `version_name` VARCHAR(32) NOT NULL COMMENT '版本名，例如 1.2.3',
                                `version_code` INT UNSIGNED NOT NULL COMMENT '版本号，单调递增整数',
                                `min_supported_version_code` INT UNSIGNED NOT NULL DEFAULT '0' COMMENT '低于该版本必须强升',
                                `package_url` VARCHAR(512) NOT NULL DEFAULT '' COMMENT '安装包下载地址（iOS 通常为 AppStore 跳转链接）',
                                `package_size` BIGINT UNSIGNED NOT NULL DEFAULT '0' COMMENT '安装包大小（字节）',
                                `package_md5` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '安装包 md5，可选',
                                `release_notes` TEXT COMMENT '版本说明',
                                `force_update` TINYINT NOT NULL DEFAULT '0' COMMENT '是否强制升级',
                                `status` VARCHAR(16) NOT NULL DEFAULT 'published' COMMENT 'draft / published / archived',
                                `operator_user_id` BIGINT NOT NULL DEFAULT '0' COMMENT '发布操作者',
                                `operator_name` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '发布操作者名称',
                                `created_at` TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
                                `updated_at` TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
                                PRIMARY KEY (`id`),
                                UNIQUE KEY `uk_platform_version_code` (`platform`,`version_code`),
                                KEY `idx_platform_status_code` (`platform`,`status`,`version_code`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='App 发布信息表';

CREATE TABLE `app_release_changelogs` (
                                `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
                                `platform` VARCHAR(16) NOT NULL COMMENT 'android / ios',
                                `version_name` VARCHAR(32) NOT NULL COMMENT '版本名，例如 1.2.3',
                                `version_code` INT UNSIGNED NOT NULL COMMENT '版本号',
                                `release_notes` TEXT COMMENT '版本说明',
                                `operator_name` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '发布操作者名称',
                                `created_at` TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
                                `updated_at` TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
                                PRIMARY KEY (`id`),
                                UNIQUE KEY `uk_platform_version_code` (`platform`,`version_code`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='App 版本更新日志（独立于发布记录留存）';


CREATE TABLE `app_client_devices` (
                                `device_id` VARCHAR(128) NOT NULL COMMENT '设备唯一标识（客户端上报）',
                                `user_id` BIGINT NOT NULL DEFAULT '0' COMMENT '最近登录用户ID，未登录为0',
                                `platform` VARCHAR(16) NOT NULL DEFAULT '' COMMENT 'android / ios',
                                `app_version` VARCHAR(32) NOT NULL DEFAULT '' COMMENT 'App 版本名',
                                `version_code` BIGINT NOT NULL DEFAULT '0' COMMENT 'App 数字版本号',
                                `device_model` VARCHAR(128) NOT NULL DEFAULT '' COMMENT '设备型号',
                                `os_version` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '系统版本',
                                `first_seen_at` DATETIME(6) NOT NULL,
                                `last_seen_at` DATETIME(6) NOT NULL,
                                PRIMARY KEY (`device_id`),
                                KEY `idx_app_client_devices_last_seen` (`last_seen_at`),
                                KEY `idx_app_client_devices_user` (`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='客户端设备活跃信息表';


CREATE TABLE `app_client_active_daily` (
                                `stat_date` DATE NOT NULL COMMENT '统计日期（服务端本地自然日）',
                                `platform` VARCHAR(16) NOT NULL DEFAULT '',
                                `version_code` BIGINT NOT NULL DEFAULT '0',
                                `app_version` VARCHAR(32) NOT NULL DEFAULT '',
                                `active_devices` BIGINT NOT NULL DEFAULT '0' COMMENT '当天出现过的去重设备数',
                                PRIMARY KEY (`stat_date`,`platform`,`version_code`,`app_version`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='客户端按日版本活跃统计表';


CREATE TABLE `login_log` (
                             `id` BIGINT NOT NULL AUTO_INCREMENT,
                             `user_id` BIGINT NOT NULL COMMENT '用户ID',
                             `login_type` varchar(20) NOT NULL COMMENT '登录类型: sms/wechat/apple',
                             `ip` varchar(45) COMMENT '登录IP',
                             `device_id` varchar(128) COMMENT '设备唯一标识',
                             `platform` varchar(10) COMMENT '客户端平台: ios/android',
                             `created_at` datetime DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
                             PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='用户登录日志表';


CREATE TABLE `companion_sessions` (
                                     `session_id` VARCHAR(64) NOT NULL COMMENT '同行会话ID',
                                     `owner_user_id` BIGINT NOT NULL COMMENT '当前房主用户ID',
                                     `status` VARCHAR(16) NOT NULL COMMENT 'active / ended',
                                     `visibility` VARCHAR(16) NOT NULL DEFAULT 'private' COMMENT 'private 私密（需 join_token） / public 公开（凭 session_id 即可加入，并出现在附近列表）',
                                     `join_token` VARCHAR(128) NOT NULL COMMENT '加入凭证',
                                     `title` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '会话标题',
                                     `track_type` VARCHAR(32) NOT NULL DEFAULT '' COMMENT '运动类型',
                                     `locate_addr` VARCHAR(255) NOT NULL DEFAULT '' COMMENT '位置信息',
                                     `max_members` INT NOT NULL DEFAULT '8' COMMENT '最大成员数',
	                                     `danmaku_enabled` TINYINT(1) NOT NULL DEFAULT 1 COMMENT '弹幕开关：1=开启 0=关闭',
	                                     `total_distance` DOUBLE NOT NULL DEFAULT 0 COMMENT '同行总里程，单位米',
	                                     `total_duration` BIGINT NOT NULL DEFAULT 0 COMMENT '同行总耗时，单位秒',
	                                     `track_screenshot_url` VARCHAR(255) NOT NULL DEFAULT '' COMMENT '同行轨迹截图文件在对象存储中的地址',
	                                     `cover_preview` JSON DEFAULT NULL COMMENT '同行静态预览四图及源版本',
	                                     `actual_participant_count` BIGINT NOT NULL DEFAULT 0 COMMENT '实际参与同行人数',
	                                     `started_at` DATETIME(6) NOT NULL COMMENT '开始时间',
	                                     `ended_at` DATETIME(6) DEFAULT NULL COMMENT '结束时间',
	                                     `end_reason` VARCHAR(32) NOT NULL DEFAULT '' COMMENT '结束原因：owner_ended / all_members_left / inactive_timeout / max_duration_exceeded',
	                                     `end_source` VARCHAR(32) NOT NULL DEFAULT '' COMMENT '结束来源：owner / member_flow / auto_close',
	                                     `end_operator_user_id` BIGINT NOT NULL DEFAULT 0 COMMENT '结束操作用户ID；自动收尾为0',
	                                     `created_at` DATETIME(6) NOT NULL,
	                                     `updated_at` DATETIME(6) NOT NULL,
                                     PRIMARY KEY (`session_id`),
                                     UNIQUE KEY `uk_companion_join_token` (`join_token`),
                                     KEY `idx_companion_owner_status` (`owner_user_id`, `status`),
                                     KEY `idx_companion_session_status_ended` (`status`, `ended_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='同行会话表';


CREATE TABLE `companion_session_members` (
                                            `session_id` VARCHAR(64) NOT NULL COMMENT '同行会话ID',
                                            `user_id` BIGINT NOT NULL COMMENT '成员用户ID',
                                            `role` VARCHAR(16) NOT NULL COMMENT 'owner / member',
                                            `member_status` VARCHAR(16) NOT NULL COMMENT 'joined / left / kicked / ended',
                                            `presence_status` VARCHAR(16) NOT NULL COMMENT 'online / offline',
                                            `joined_at` DATETIME(6) NOT NULL COMMENT '加入时间',
                                            `left_at` DATETIME(6) DEFAULT NULL COMMENT '离开时间',
                                            `last_seen_at` DATETIME(6) DEFAULT NULL COMMENT '最近活跃时间',
                                            `mqtt_client_id` VARCHAR(128) NOT NULL DEFAULT '' COMMENT '后续 MQTT client_id 预留',
                                            `mqtt_principal` VARCHAR(128) NOT NULL DEFAULT '' COMMENT '后续 MQTT principal 预留',
                                            PRIMARY KEY (`session_id`, `user_id`),
                                            KEY `idx_companion_member_status` (`session_id`, `member_status`),
                                            KEY `idx_companion_presence` (`session_id`, `presence_status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='同行会话成员表';


CREATE TABLE `companion_live_positions` (
                                           `session_id` VARCHAR(64) NOT NULL COMMENT '同行会话ID',
                                           `user_id` BIGINT NOT NULL COMMENT '成员用户ID',
                                           `track_id` VARCHAR(64) DEFAULT NULL COMMENT '关联轨迹ID（可空）',
                                           `latitude` DOUBLE NOT NULL COMMENT '纬度',
                                           `longitude` DOUBLE NOT NULL COMMENT '经度',
                                           `coordinate_system` VARCHAR(16) NOT NULL COMMENT '坐标系',
                                           `speed_kmh` DOUBLE NOT NULL DEFAULT '0' COMMENT '速度km/h',
                                           `heading` DOUBLE NOT NULL DEFAULT '0' COMMENT '朝向',
                                           `accuracy_m` DOUBLE NOT NULL DEFAULT '0' COMMENT '精度(米)',
                                           `altitude` DOUBLE NOT NULL DEFAULT '0' COMMENT '海拔',
                                           `recorded_at` DATETIME(6) NOT NULL COMMENT '采样时间',
                                           `seq` BIGINT NOT NULL DEFAULT '0' COMMENT '客户端单调序号',
                                           `source` VARCHAR(16) NOT NULL DEFAULT 'http' COMMENT '快照来源：http / mqtt',
                                           `created_at` DATETIME(6) NOT NULL,
                                           `updated_at` DATETIME(6) NOT NULL,
                                           PRIMARY KEY (`session_id`, `user_id`),
                                           KEY `idx_companion_positions_recorded` (`session_id`, `recorded_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='同行会话最新位置快照表';


CREATE TABLE `companion_danmakus` (
                                     `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
                                     `session_id` VARCHAR(64) NOT NULL COMMENT '同行会话ID',
                                     `user_id` BIGINT NOT NULL COMMENT '发送者用户ID',
                                     `content` VARCHAR(200) NOT NULL COMMENT '弹幕文本内容',
                                     `created_at` DATETIME(6) NOT NULL COMMENT '入库时间',
                                     PRIMARY KEY (`id`),
                                     KEY `idx_companion_danmaku_session_time` (`session_id`, `created_at`),
                                     KEY `idx_companion_danmaku_session_user_time` (`session_id`, `user_id`, `created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='同行文字弹幕表';

CREATE TABLE `companion_events` (
                                    `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
                                    `session_id` VARCHAR(64) NOT NULL COMMENT '同行会话ID',
                                    `owner_user_id` BIGINT NOT NULL COMMENT '房主用户ID',
                                    `event_type` VARCHAR(32) NOT NULL COMMENT '事件类型',
                                    `target_user_id` BIGINT NOT NULL DEFAULT 0 COMMENT '事件关联成员用户ID；无关联成员为0',
                                    `title` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '事件标题',
                                    `content` VARCHAR(500) NOT NULL DEFAULT '' COMMENT '事件内容',
                                    `event_time` DATETIME(6) NOT NULL COMMENT '事件发生时间',
                                    `client_event_id` VARCHAR(128) NOT NULL COMMENT '客户端幂等事件ID',
                                    `metadata_json` TEXT COMMENT '客户端扩展JSON对象',
                                    `created_at` DATETIME(6) NOT NULL COMMENT '入库时间',
                                    PRIMARY KEY (`id`),
                                    UNIQUE KEY `uk_companion_event_client` (`session_id`, `client_event_id`),
                                    KEY `idx_companion_events_session_time` (`session_id`, `event_time`, `id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='同行关键事件表';

CREATE TABLE `user_feedbacks` (
                                  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
                                  `feedback_id` VARCHAR(32) NOT NULL COMMENT '反馈业务ID',
                                  `user_id` BIGINT NOT NULL COMMENT '提交用户ID',
                                  `content` TEXT NOT NULL COMMENT '反馈文字内容',
                                  `correction_json` JSON DEFAULT NULL COMMENT '轨迹纠错提交时的选项与轨迹信息快照',
                                  `images_json` JSON DEFAULT NULL COMMENT '反馈图片元信息，最多3张',
                                  `contact` VARCHAR(128) NOT NULL DEFAULT '' COMMENT '用户补充联系方式',
                                  `app_version` VARCHAR(32) NOT NULL DEFAULT '' COMMENT '客户端版本',
                                  `platform` VARCHAR(32) NOT NULL DEFAULT '' COMMENT '客户端平台',
                                  `device_model` VARCHAR(128) NOT NULL DEFAULT '' COMMENT '设备型号',
                                  `system_version` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '系统版本',
                                  `status` VARCHAR(32) NOT NULL DEFAULT 'pending' COMMENT 'pending / processing / resolved / ignored',
                                  `reply` TEXT COMMENT '运营处理备注',
                                  `created_at` DATETIME(6) NOT NULL,
                                  `updated_at` DATETIME(6) NOT NULL,
                                  PRIMARY KEY (`id`),
                                  UNIQUE KEY `uk_feedback_id` (`feedback_id`),
                                  KEY `idx_feedback_user_created` (`user_id`, `created_at`, `feedback_id`),
                                  KEY `idx_feedback_status_created` (`status`, `created_at`, `feedback_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='用户意见反馈表';

CREATE TABLE `feedback_correction_config` (
    `id` TINYINT NOT NULL PRIMARY KEY,
    `version` BIGINT NOT NULL,
    `options_json` JSON NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='后台配置的轨迹纠错选项';

CREATE TABLE `analytics_sync_summaries` (
                                            `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
                                            `job_name` VARCHAR(64) NOT NULL DEFAULT 'analytics_sync' COMMENT '同步任务名',
                                            `status` VARCHAR(16) NOT NULL COMMENT 'success / partial / failed',
                                            `started_at` DATETIME(6) NOT NULL COMMENT '任务开始时间',
                                            `ended_at` DATETIME(6) NOT NULL COMMENT '任务结束时间',
                                            `duration_ms` BIGINT NOT NULL DEFAULT 0 COMMENT '任务耗时毫秒',
                                            `scanned_files` INT NOT NULL DEFAULT 0 COMMENT '扫描到的本地文件数',
                                            `uploaded_files` INT NOT NULL DEFAULT 0 COMMENT '成功上传文件数',
                                            `failed_files` INT NOT NULL DEFAULT 0 COMMENT '失败文件数',
                                            `total_bytes` BIGINT NOT NULL DEFAULT 0 COMMENT '成功上传的数据量字节数',
                                            `oss_prefix` VARCHAR(255) NOT NULL DEFAULT '' COMMENT 'OSS ODS 归档前缀',
                                            `files_json` JSON DEFAULT NULL COMMENT '文件级同步摘要',
                                            `error_message` TEXT COMMENT '任务级错误摘要',
                                            `created_at` DATETIME(6) NOT NULL,
                                            PRIMARY KEY (`id`),
                                            KEY `idx_analytics_sync_started` (`started_at`),
                                            KEY `idx_analytics_sync_status_started` (`status`, `started_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='埋点文件同步摘要表';


CREATE TABLE IF NOT EXISTS track_likes (
    user_id BIGINT NOT NULL,
    track_id VARCHAR(64) NOT NULL,
    created_at DATETIME(6) NOT NULL,
    PRIMARY KEY (user_id, track_id),
    KEY idx_track_likes_track (track_id),
    KEY idx_track_likes_track_time (track_id, created_at, user_id),
    KEY idx_track_likes_time (created_at, track_id, user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='轨迹点赞关系';


CREATE TABLE IF NOT EXISTS track_comments (
 id VARCHAR(64) NOT NULL PRIMARY KEY, track_id VARCHAR(64) NOT NULL, root_id VARCHAR(64) NOT NULL DEFAULT '', reply_to_id VARCHAR(64) NOT NULL DEFAULT '', user_id BIGINT NOT NULL,
 client_id VARCHAR(64) NOT NULL, request_hash VARCHAR(64) NOT NULL, content TEXT NOT NULL, media_json TEXT NOT NULL,
 deleted TINYINT NOT NULL DEFAULT 0, reply_count BIGINT NOT NULL DEFAULT 0, like_count BIGINT NOT NULL DEFAULT 0, dislike_count BIGINT NOT NULL DEFAULT 0,
 created_at DATETIME(6) NOT NULL, updated_at DATETIME(6) NOT NULL,
 UNIQUE KEY uk_comment_client(user_id,client_id),
 KEY idx_comment_page(track_id,root_id,created_at,id),
 KEY idx_comment_author(root_id,user_id,deleted,created_at,id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS track_comment_stats (track_id VARCHAR(64) NOT NULL PRIMARY KEY,total_count BIGINT NOT NULL DEFAULT 0) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS track_comment_reactions (comment_id VARCHAR(64) NOT NULL,user_id BIGINT NOT NULL,reaction TINYINT NOT NULL,PRIMARY KEY(comment_id,user_id), KEY idx_comment_likers(comment_id,reaction,user_id)) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS track_comment_images (
 id VARCHAR(64) NOT NULL PRIMARY KEY, track_id VARCHAR(64) NOT NULL,user_id BIGINT NOT NULL,comment_id VARCHAR(64) NOT NULL DEFAULT '',object_key VARCHAR(1024) NOT NULL,oss_url VARCHAR(2048) NOT NULL,
 width INT NOT NULL,height INT NOT NULL,byte_size BIGINT NOT NULL,created_at DATETIME(6) NOT NULL,
 KEY idx_comment_image_owner(user_id,created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;


-- 独立后台账号状态；首次迁移后环境变量不再覆盖。整体版本 CAS 保护并发权限调整及最后管理员。
CREATE TABLE IF NOT EXISTS admin_account_state (
    id TINYINT UNSIGNED NOT NULL PRIMARY KEY,
    version BIGINT NOT NULL,
    payload JSON NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

-- 地区目录唯一持久化源；服务启动时仅在无记录时导入内置初始目录，后续由后台编辑并递增版本。
CREATE TABLE IF NOT EXISTS region_catalog_state (
    id TINYINT UNSIGNED NOT NULL PRIMARY KEY,
    version BIGINT NOT NULL,
    payload JSON NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

-- 后台写操作只记录操作人、方法、对象与结果，不记录请求正文、密码或密码哈希。
CREATE TABLE IF NOT EXISTS admin_audit_logs (
    id VARCHAR(64) NOT NULL PRIMARY KEY,
    actor_id VARCHAR(64) NOT NULL,
    username VARCHAR(64) NOT NULL,
    method VARCHAR(16) NOT NULL,
    path VARCHAR(1024) NOT NULL,
    status INT NOT NULL,
    created_at DATETIME(6) NOT NULL,
    KEY idx_admin_audit_created (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE IF NOT EXISTS user_permission_snapshots (
 user_id BIGINT NOT NULL,
 installation_id VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 sequence BIGINT NOT NULL,
 received_at DATETIME(6) NOT NULL,
 data_json JSON NOT NULL,
 PRIMARY KEY(user_id,installation_id), KEY idx_permission_user_received(user_id,received_at)
);


-- AI 使用管理：任务账本与跨进程策略/预算/租约。
CREATE TABLE IF NOT EXISTS ai_usage_tasks (
 id VARCHAR(80) NOT NULL PRIMARY KEY, revision BIGINT NOT NULL,
 feature VARCHAR(48) NOT NULL, provider VARCHAR(40) NOT NULL, model VARCHAR(100) NOT NULL,
 object_id VARCHAR(100) NOT NULL, object_name VARCHAR(200) NOT NULL, actor VARCHAR(100) NOT NULL,
 mode VARCHAR(16) NOT NULL, status VARCHAR(24) NOT NULL, adoption VARCHAR(24) NOT NULL,
 created_at DATETIME(6) NOT NULL, payload JSON NOT NULL, summary JSON NOT NULL,
 INDEX idx_ai_created(created_at,id), INDEX idx_ai_status(status,id), INDEX idx_ai_feature(feature,created_at),
 INDEX idx_ai_model(provider,model,created_at), INDEX idx_ai_object(object_id,id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ai_usage_state (
 state_key VARCHAR(160) NOT NULL PRIMARY KEY, revision BIGINT NOT NULL, payload JSON NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- Durable inbox, private messages, announcement receipts and MQTT delivery journal.
CREATE TABLE IF NOT EXISTS message_records (
 id VARCHAR(160) NOT NULL PRIMARY KEY, kind VARCHAR(24) NOT NULL,
 user_id BIGINT NOT NULL DEFAULT 0, peer_id BIGINT NOT NULL DEFAULT 0,
 thread_id VARCHAR(100) NOT NULL DEFAULT '', seq BIGINT NOT NULL DEFAULT 0,
 created_at DATETIME(6) NOT NULL, active BOOLEAN NOT NULL DEFAULT TRUE,
 pending BOOLEAN NOT NULL DEFAULT FALSE, flag_a BOOLEAN NOT NULL DEFAULT FALSE,
 flag_b BOOLEAN NOT NULL DEFAULT FALSE,
 clear_a BIGINT NOT NULL DEFAULT 0, clear_b BIGINT NOT NULL DEFAULT 0, targets JSON NOT NULL,
 notice_mode VARCHAR(16) NOT NULL DEFAULT '', notice_round BIGINT NOT NULL DEFAULT 0,
 notice_until BIGINT NOT NULL DEFAULT 0,
 revision BIGINT NOT NULL, payload JSON NOT NULL,
 INDEX idx_messages_kind(kind,created_at,id),
 INDEX idx_messages_user(kind,user_id,created_at,id),
 INDEX idx_messages_peer(kind,peer_id,created_at,id),
 INDEX idx_messages_thread(kind,thread_id,seq),
 INDEX idx_messages_delivery(pending,created_at,id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS companion_track_chunks (
 session_id VARCHAR(64) NOT NULL, user_id BIGINT UNSIGNED NOT NULL,
 chunk_index INT UNSIGNED NOT NULL, point_count INT UNSIGNED NOT NULL DEFAULT 0,
 digest CHAR(64) NOT NULL, data MEDIUMTEXT NOT NULL,
 PRIMARY KEY(session_id,user_id,chunk_index)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS companion_history_removals (
 session_id VARCHAR(64) NOT NULL,
 user_id BIGINT NOT NULL COMMENT '0为全员移除，其他值为仅本人移除',
 actor_user_id BIGINT NOT NULL,
 removed_at DATETIME(6) NOT NULL,
 PRIMARY KEY(session_id,user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='同行记录展示移除状态';

-- Background music catalog; content-addressed media live under LogDir/music.
CREATE TABLE IF NOT EXISTS background_music (id VARCHAR(32) NOT NULL PRIMARY KEY, revision BIGINT NOT NULL, payload LONGTEXT NOT NULL) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
