package handler

import (
	"path/filepath"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/tongyichu/track_server/internal/maparea"
	"github.com/tongyichu/track_server/internal/middleware"
	"github.com/tongyichu/track_server/internal/musicapi"
	"github.com/tongyichu/track_server/internal/regions"
	"github.com/tongyichu/track_server/internal/service"
	"github.com/tongyichu/track_server/internal/subway"

	"github.com/cloudwego/hertz/pkg/app/server"
)

// Deps groups all handler dependencies.
type Deps struct {
	MusicService               *service.MusicService
	MessageService             *service.MessageService
	RegionService              *regions.Service
	SubwayStore                *subway.Store
	PermissionSnapshotService  *service.PermissionSnapshotService
	CommentService             *service.CommentService
	TrackLikeService           *service.TrackLikeService
	TrackService               *service.TrackService
	TrackMapService            *service.TrackMapService
	TrackPhotoService          *service.TrackPhotoService
	TrackSubmissionService     *service.TrackSubmissionService
	RecommendationService      *service.RecommendationService
	UserService                *service.UserService
	LoginService               *service.LoginService
	OSSTokenService            *service.OSSTokenService
	AppReleaseService          *service.AppReleaseService
	CompanionService           *service.CompanionService
	AchievementService         *service.AchievementService
	AccountRestrictionService  *service.AccountRestrictionService
	AccountDeletionService     *service.AccountDeletionService
	FeedbackService            *service.FeedbackService
	AnalyticsService           *service.AnalyticsService
	JWTSecret                  string
	TokenBlacklist             *middleware.TokenBlacklist
	CompanionMQTTInternalToken string
	OpsInternalToken           string

	// StaticRoot 是服务端本地资源缓存根目录；若非空，会挂载到 /static
	// 路由下统一提供下载（下层按 screenshots/raw_tracks 等子目录组织）。
	StaticRoot string
}

// RegisterRoutes registers all HTTP routes on the given Hertz server.
func RegisterRoutes(h *server.Hertz, deps Deps) {
	// global middleware
	h.Use(middleware.RequestMetaMiddleware())

	// 静态文件服务：对外暴露服务端本地缓存的资源（轨迹截图 / 原始轨迹文件等），供客户端下载。
	// 路径与各 AssetCacheService 的 urlPrefix 保持一致（/api/v1/static/...）。
	// 注意：静态资源下载必须走 auth group，保证鉴权逻辑与其他接口一致。

	trackHandler := NewTrackHandler(deps.TrackService, deps.RecommendationService)
	likeHandler := NewTrackLikeHandler(deps.TrackLikeService)
	commentHandler := NewCommentHandler(deps.CommentService)
	trackSubmissionHandler := NewTrackSubmissionHandler(deps.TrackSubmissionService)
	trackMapHandler := NewTrackMapHandler(deps.TrackMapService)
	mapAreaHandler := NewMapAreaHandler(maparea.DefaultCatalog())
	userHandler := NewUserHandler(deps.UserService)
	userHandler.SetLoginService(deps.LoginService)
	loginHandler := NewLoginHandler(deps.LoginService, deps.TokenBlacklist, deps.AchievementService)
	loginHandler.SetAppReleaseService(deps.AppReleaseService)
	loginHandler.userSvc = deps.UserService
	ossHandler := NewOSSHandler(deps.OSSTokenService)
	appReleaseHandler := NewAppReleaseHandler(deps.AppReleaseService)
	appReleaseOpsHandler := NewAppReleaseOpsHandler(deps.AppReleaseService, deps.StaticRoot, deps.OpsInternalToken)
	companionHandler := NewCompanionHandler(deps.CompanionService, deps.CompanionMQTTInternalToken)
	achievementHandler := NewAchievementHandler(deps.AchievementService)
	opsHandler := NewOpsHandler(deps.UserService, deps.AchievementService, deps.AccountRestrictionService, deps.OpsInternalToken)
	feedbackHandler := NewFeedbackHandler(deps.FeedbackService, deps.OpsInternalToken)
	analyticsHandler := NewAnalyticsHandler(deps.AnalyticsService)

	api := h.Group("/api/v1")

	// ping
	api.GET("/ping", Ping)

	// public: login (no auth required)
	api.GET("/captcha", loginHandler.GetCaptcha)
	api.POST("/sms/send", loginHandler.SendSMSCode)
	api.POST("/login/sms", loginHandler.LoginBySMS)
	api.POST("/login/wechat", loginHandler.LoginByWechat)
	api.POST("/login/apple", loginHandler.LoginByApple)
	api.POST("/analytics/events", middleware.OptionalAnalyticsJWTAuthMiddleware(deps.LoginService, deps.TokenBlacklist), analyticsHandler.Ingest)
	api.POST("/internal/mqtt/auth", companionHandler.MQTTAuth)
	api.POST("/internal/mqtt/acl", companionHandler.MQTTACL)
	api.POST("/internal/companion/mqtt/location-ingest", companionHandler.IngestMQTTLocation)
	api.POST("/internal/companion/mqtt/presence-ingest", companionHandler.IngestMQTTPresence)
	api.POST("/internal/companion/mqtt/danmaku-ingest", companionHandler.IngestMQTTDanmaku)

	ops := api.Group("/ops")
	ops.POST("/achievement/refresh", opsHandler.RefreshAchievementByPhone)
	ops.POST("/users/:user_id/restrictions", opsHandler.CreateAccountRestriction)
	ops.GET("/users/:user_id/restrictions/current", opsHandler.GetCurrentAccountRestriction)
	ops.GET("/users/:user_id/restrictions/history", opsHandler.ListAccountRestrictions)
	ops.DELETE("/users/:user_id/restrictions/current", opsHandler.RevokeCurrentAccountRestriction)
	ops.GET("/feedback/list", feedbackHandler.ListOps)
	ops.GET("/feedback/:feedback_id", feedbackHandler.GetOps)
	ops.PUT("/feedback/:feedback_id/status", feedbackHandler.UpdateOpsStatus)
	ops.GET("/feedback/:feedback_id/images/:image_id", feedbackHandler.GetOpsImage)
	ops.POST("/releases/android", appReleaseOpsHandler.PublishAndroid)

	// public: upgrade check (客户端启动/切前台时调用，无需登录)
	api.GET("/upgrade/check", appReleaseHandler.CheckUpgrade)
	// public: achievement level rule H5 page for app WebView.
	api.GET("/achievement/level-rules.html", achievementHandler.LevelRulesPage)
	api.GET("/legal/privacy-policy.html", PrivacyPolicyPage)
	api.GET("/legal/terms-of-service.html", TermsOfServicePage)
	// public: curated district/scenic-spot introduction page for app WebView.
	api.GET("/track-map/areas/:area_id/introduction.html", mapAreaHandler.IntroductionPage)
	// public: app release package download.
	// 升级检查接口本身无需登录，因此其返回的安装包 URL 也必须能被系统下载器直接访问。
	// 只公开 static/release 子目录；轨迹截图、头像、原始轨迹文件仍在下方 auth.StaticFS 里鉴权访问。
	if deps.StaticRoot != "" {
		releaseFS := &app.FS{
			Root: filepath.Join(deps.StaticRoot, "release"),
			PathRewrite: func(ctx *app.RequestContext) []byte {
				fp := ctx.Param("filepath")
				if fp == "" {
					return []byte("/")
				}
				fp = strings.TrimPrefix(fp, "/")
				return []byte("/" + fp)
			},
		}
		api.StaticFS("/static/release", releaseFS)
	}

	// authenticated routes
	auth := api.Group("", middleware.JWTAuthMiddleware(deps.LoginService, deps.TokenBlacklist), middleware.UserActivityMiddleware(deps.UserService), middleware.AccountRestrictionMiddleware(deps.AccountRestrictionService))
	music := musicapi.Handler{Service: deps.MusicService}
	auth.GET("/music", music.List)
	auth.GET("/music/:music_id/:kind", music.Asset)
	messages := &MessageHandler{svc: deps.MessageService}
	auth.GET("/messages/summary", messages.Summary)
	auth.GET("/messages/notices", messages.Notices)
	auth.POST("/messages/notices/read", messages.ReadNotices)
	auth.GET("/messages/interactions", messages.Interactions)
	auth.POST("/messages/interactions/read", messages.ReadInteractions)
	auth.POST("/messages/read-all", messages.ReadAll)
	auth.GET("/messages/conversations", messages.Conversations)
	auth.GET("/messages/blacklist", messages.Blacklist)
	auth.GET("/messages/conversations/:peer_id", messages.Conversation)
	auth.DELETE("/messages/conversations/:peer_id", messages.ClearConversation)
	auth.GET("/messages/conversations/:peer_id/messages", messages.Messages)
	auth.GET("/messages/conversations/:peer_id/messages/by-client/:client_id", messages.Sent)
	auth.POST("/messages/conversations/:peer_id/messages", messages.Send)
	auth.POST("/messages/conversations/:peer_id/read", messages.ReadConversation)
	auth.PUT("/messages/conversations/:peer_id/block", messages.Block)
	auth.POST("/messages/mqtt/credentials", messages.Credentials)
	auth.GET("/regions/catalog", NewRegionHandler(deps.RegionService).GetCatalog)
	auth.GET("/regions/subway-network", subwayNetwork(deps.SubwayStore))

	// 静态资源下载（需要登录）
	if deps.StaticRoot != "" {
		// 重要：这里不要直接用 auth.Static("/static", deps.StaticRoot)。
		//
		// Hertz 静态文件（app.FS）默认使用 ctx.Path() 作为“相对 Root 的路径”，再拼出本地路径：
		//   local = <Root> + <ctx.Path()>
		//
		// 而本服务的 URL 设计为：
		//   GET /api/v1/static/<category>/<file>
		// Root 设计为：
		//   /var/log/track_server/static
		//
		// 若不做重写，ctx.Path() 会是 "/api/v1/static/screenshots/NO.00000005.png"，
		// 最终去打开的将是：
		//   /var/log/track_server/static/api/v1/static/screenshots/NO.00000005.png
		// 这与实际落盘路径：
		//   /var/log/track_server/static/screenshots/NO.00000005.png
		// 不一致，从而导致“鉴权通过但始终 404”。
		//
		// 因此这里用 StaticFS + PathRewrite，将通配参数 filepath 重写为 "/"+filepath，
		// 使其正确映射到 Root 下。
		fs := &app.FS{
			Root: deps.StaticRoot,
			PathRewrite: func(ctx *app.RequestContext) []byte {
				fp := ctx.Param("filepath")
				if fp == "" {
					return []byte("/")
				}
				// 通配参数一般不带前导 '/'
				if strings.HasPrefix(fp, "/") {
					return []byte(fp)
				}
				return []byte("/" + fp)
			},
		}
		assets := auth.Group("", companionHandler.AuthorizeTrackAssets)
		assets.StaticFS("/static", fs)
	}

	auth.POST("/logout", loginHandler.Logout)
	accountDeletion := accountDeletionHandler{service: deps.AccountDeletionService}
	auth.GET("/user/account/deletion", accountDeletion.availability)
	auth.POST("/user/account/deletion", accountDeletion.request)
	auth.GET("/login/log", loginHandler.GetLoginLog)
	auth.POST("/feedback", feedbackHandler.Submit)
	auth.GET("/feedback/list", feedbackHandler.ListMine)
	auth.GET("/feedback/correction-options", feedbackHandler.CorrectionOptions)
	auth.GET("/feedback/:feedback_id", feedbackHandler.GetMine)
	auth.GET("/feedback/:feedback_id/images/:image_id", feedbackHandler.GetMineImage)
	auth.POST("/companion/session/create", companionHandler.CreateSession)
	auth.POST("/companion/session/join", companionHandler.JoinSession)
	auth.GET("/companion/session/preview", companionHandler.PreviewSession)
	auth.GET("/companion/session/current", companionHandler.GetCurrentSession)
	auth.GET("/companion/session/history", companionHandler.ListHistory)
	auth.DELETE("/companion/session/:session_id/history", companionHandler.RemoveHistory)
	auth.GET("/companion/session/nearby", companionHandler.ListNearby)
	auth.GET("/companion/session/:session_id/snapshot", companionHandler.GetSnapshot)
	auth.POST("/companion/session/:session_id/leave", companionHandler.LeaveSession)
	auth.POST("/companion/session/:session_id/end", companionHandler.EndSession)
	auth.POST("/companion/session/:session_id/track/batch", companionHandler.UploadTrackBatch)
	auth.POST("/companion/session/:session_id/track/complete", companionHandler.CompleteMemberTrack)
	auth.POST("/companion/session/:session_id/track/previews", companionHandler.UpdateTrackPreviews)
	auth.GET("/companion/session/:session_id/result", companionHandler.Result)
	auth.GET("/companion/session/:session_id/cover/:variant", companionHandler.CoverPreview)
	auth.GET("/companion/session/:session_id/result/:user_id/points", companionHandler.ResultPoints)
	auth.GET("/companion/session/:session_id/result/:user_id/track", companionHandler.ResultTrack)
	auth.PUT("/companion/session/:session_id/update", companionHandler.UpdateSessionStats)
	auth.POST("/companion/session/:session_id/events", companionHandler.CreateEvent)
	auth.GET("/companion/session/:session_id/events", companionHandler.ListEvents)
	auth.POST("/companion/session/:session_id/members/:user_id/kick", companionHandler.KickSessionMember)
	auth.POST("/companion/session/:session_id/members/:user_id/transfer-owner", companionHandler.TransferSessionOwner)
	auth.POST("/companion/session/:session_id/danmaku/toggle", companionHandler.ToggleSessionDanmaku)
	auth.POST("/companion/session/:session_id/mqtt/credentials", companionHandler.IssueMQTTCredentials)

	// oss upload
	auth.GET("/oss/sts-token", ossHandler.GetSTSToken)
	auth.GET("/oss/sts-token/read", ossHandler.GetSTSReadToken)

	// track related
	auth.GET("/track/preview-backfill/list", trackHandler.ListPreviewBackfill)
	auth.GET("/track/description-backfill/list", trackHandler.ListDescriptionBackfill)
	auth.GET("/track/description-backfill/:track_id/data", trackHandler.DescriptionBackfillData)
	auth.POST("/track/description-backfill/:track_id/complete", trackHandler.CompleteDescriptionBackfill)
	auth.POST("/track/preview-backfill/clear", trackHandler.ClearPreviewBackfill)
	auth.GET("/track/preview-backfill/:track_id/data", trackHandler.PreviewBackfillData)
	auth.POST("/track/preview-backfill/:track_id/prepare", trackHandler.PreparePreviewBackfill)
	auth.POST("/track/preview-backfill/:track_id/complete", trackHandler.CompletePreviewBackfill)
	auth.GET("/track/types", trackHandler.ListTrackTypes)
	auth.GET("/track/types/icons/:icon_file", TrackTypeIcon)
	auth.HEAD("/track/types/icons/:icon_file", TrackTypeIcon)
	if deps.TrackPhotoService != nil {
		photos := photoHandler{deps.TrackPhotoService}
		auth.GET("/track/:track_id/photos", photos.list)
		auth.POST("/track/:track_id/photos", photos.upload)
		auth.GET("/track/:track_id/photos/:id/image", photos.media)
		auth.DELETE("/track/:track_id/photos/:id", photos.remove)
		auth.GET("/track/discover/scenic-spots/:spot_id/user-photos", photos.scenic)
		auth.GET("/track/discover/scenic-spots/:spot_id/user-photos/:id/image", photos.scenicMedia)
	}
	if deps.TrackSubmissionService != nil {
		auth.GET("/track/submission/options", trackSubmissionHandler.Options)
		auth.POST("/track/:track_id/submission", trackSubmissionHandler.Submit)
		auth.PUT("/track/:track_id/submission", trackSubmissionHandler.Update)
		auth.GET("/track/:track_id/submission", trackSubmissionHandler.Get)
		auth.POST("/track/:track_id/submission/withdraw", trackSubmissionHandler.Withdraw)
	}
	auth.POST("/track/create", trackHandler.CreateTrack)
	auth.PUT("/track/:track_id/update", trackHandler.UpdateTrackInfo)
	auth.DELETE("/track/:track_id", trackHandler.DeleteTrack)
	auth.GET("/track/recommend/list", trackHandler.ListRecommend)
	auth.GET("/track/my/list", trackHandler.ListMyTracks)
	auth.GET("/track/collected/list", trackHandler.ListCollectedTracks)
	auth.GET("/track/liked/list", trackHandler.ListLikedTracks)
	auth.GET("/track/search/list", trackHandler.SearchTracks)
	auth.GET("/track/search/options", trackHandler.SearchOptions)
	auth.GET("/track/discover/scenic-spots", trackHandler.DiscoverSpots)
	auth.GET("/track/discover/scenic-spots/:spot_id/boundary", trackHandler.DiscoverSpotBoundary)
	auth.GET("/track/discover/scenic-spots/:spot_id/tracks", trackHandler.DiscoverSpotTracks)
	auth.GET("/track/discover/shapes", trackHandler.DiscoverShapes)
	auth.GET("/track/discover/routes", trackHandler.DiscoverRoutes)
	auth.GET("/track/discover/shape-labels", trackHandler.DiscoveryShapeLabels)
	auth.GET("/track/activity/calendar", trackHandler.ActivityCalendar)
	auth.GET("/track/activity/type-distribution", trackHandler.ActivityTypeDistribution)
	auth.GET("/track/activity/records", trackHandler.PersonalRecords)
	auth.GET("/track/activity/footprint", trackHandler.ActivityFootprint)
	auth.GET("/track/activity/footprint/tracks", trackHandler.FootprintTracks)
	auth.POST("/track/:track_id/upload_cloud", trackHandler.UploadTrackCloud)
	auth.GET("/track/running", trackHandler.GetRunningTrack)
	auth.GET("/track/:track_id/map", trackHandler.GetTrackMap)
	auth.POST("/track/:track_id/navigation/report", trackHandler.ReportTrackNavigation)
	auth.GET("/track/:track_id/navigation/results", trackHandler.ListNavigationResultTracks)
	auth.DELETE("/track/navigation/results/:result_session_id", trackHandler.DeleteNavigationResult)
	auth.GET("/track/:track_id/previews/:variant", trackHandler.TrackPreview)
	auth.GET("/track/:track_id/detail", trackHandler.GetTrackDetail)
	auth.GET("/track/:track_id/summary", trackHandler.GetTrackDetail)
	if deps.TrackMapService != nil {
		auth.GET("/track-map/view", trackMapHandler.View)
		auth.GET("/track-map/groups", trackMapHandler.ListGroups)
		auth.GET("/track-map/groups/:group_id/detail", trackMapHandler.GetGroupDetail)
		auth.GET("/track-map/groups/:group_id/tracks", trackMapHandler.ListGroupTracks)
		auth.GET("/track-map/scenic-spots/:spot_id/tracks", trackMapHandler.ListScenicTracks)
	}

	// achievement center
	auth.GET("/achievement/summary", achievementHandler.Summary)
	auth.GET("/achievement/rewards", achievementHandler.Rewards)

	// collection
	auth.GET("/user/:user_id/collect", trackHandler.GetCollectStatus)
	auth.POST("/track_collect", trackHandler.CollectTrack)
	auth.DELETE("/track_collect", trackHandler.UncollectTrack)

	// user profile
	auth.GET("/user/:user_id/detail", userHandler.GetUserDetail)
	auth.POST("/track/:track_id/like", likeHandler.Like)
	auth.DELETE("/track/:track_id/like", likeHandler.Unlike)
	auth.GET("/track/:track_id/like/status", likeHandler.Status)
	auth.GET("/track/:track_id/comments", commentHandler.List)
	auth.POST("/track/:track_id/comments", commentHandler.Create)
	auth.GET("/track/:track_id/comments/:comment_id/replies", commentHandler.List)
	auth.GET("/track/:track_id/comments/:comment_id/likes", commentHandler.Likers)
	auth.GET("/track/:track_id/comments/:comment_id", commentHandler.Detail)
	auth.DELETE("/track/:track_id/comments/:comment_id", commentHandler.Delete)
	auth.PUT("/track/:track_id/comments/:comment_id/reaction", commentHandler.React)
	auth.POST("/track/:track_id/comments/images/prepare", commentHandler.PrepareImage)
	auth.GET("/track/:track_id/comments/:comment_id/images/:image_id", commentHandler.Image)

	auth.GET("/user/:user_id/tracks", trackHandler.ListProfileTracks)
	auth.GET("/user/:user_id/collections", trackHandler.ListProfileCollections)
	auth.GET("/user/:user_id/likes", trackHandler.ListProfileLikes)
	auth.POST("/user/:user_id/follow", userHandler.FollowUser)
	auth.DELETE("/user/:user_id/follow", userHandler.UnfollowUser)
	auth.GET("/user/:user_id/follow/status", userHandler.GetFollowStatus)
	auth.GET("/user/:user_id/following/list", userHandler.ListFollowing)
	auth.GET("/user/:user_id/follower/list", userHandler.ListFollowers)
	auth.PUT("/user/profile/update", userHandler.UpdateProfile)
	auth.PUT("/user/profile/location", userHandler.UpdateLocation)
	auth.PUT("/user/permission-snapshot", permissionSnapshotHandler(deps.PermissionSnapshotService))
	auth.PUT("/user/profile/phone", userHandler.UpdatePhone)
	auth.PUT("/user/profile/client_language", userHandler.UpdateClientLanguage)
}
