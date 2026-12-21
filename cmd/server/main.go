package main

import (
	"context"
	"crypto/tls"
	"io"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/hlog"

	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/tongyichu/track_server/internal/admin"
	"github.com/tongyichu/track_server/internal/ai"
	"github.com/tongyichu/track_server/internal/config"
	"github.com/tongyichu/track_server/internal/handler"
	"github.com/tongyichu/track_server/internal/middleware"
	"github.com/tongyichu/track_server/internal/regions"
	"github.com/tongyichu/track_server/internal/repository"
	"github.com/tongyichu/track_server/internal/scheduler"
	"github.com/tongyichu/track_server/internal/scheduler/jobs"
	"github.com/tongyichu/track_server/internal/service"
	"github.com/tongyichu/track_server/internal/subway"
)

const maxRequestBodySize = 512 * 1024 * 1024 // 512 MiB，容纳最大 500 MiB 安装包及 multipart 元数据

// main is the entrypoint of the Hertz HTTP server.
func main() {
	cfg := config.Load()

	logFile, err := setupLogging(cfg.LogDir)
	if err != nil {
		log.Printf("failed to initialize file logging in %s, fallback to stdout/stderr only: %v", cfg.LogDir, err)
	} else {
		defer func() {
			_ = logFile.Close()
		}()
		log.Printf("file logging enabled: %s", logFile.Name())
	}

	ctx := context.Background()

	var trackRepo repository.TrackRepository
	var userRepo repository.UserRepository
	var collectRepo repository.CollectRepository
	var likeRepo repository.TrackLikeRepository
	var commentRepo repository.CommentRepository
	var followRepo repository.FollowRepository
	var loginLogRepo repository.LoginLogRepository
	var navigationRepo repository.NavigationRepository
	var appReleaseRepo repository.AppReleaseRepository
	var companionRepo repository.CompanionRepository
	var achievementRepo repository.AchievementRepository
	var accountRestrictionRepo repository.AccountRestrictionRepository
	var feedbackRepo repository.FeedbackRepository
	var analyticsRepo repository.AnalyticsRepository
	var appClientStatsRepo repository.AppClientStatsRepository
	var appReleaseChangelogRepo repository.AppReleaseChangelogRepository
	var trackMapRepo repository.TrackMapRepository
	var trackPlaceRepo repository.TrackPlaceRepository
	var scenicSpotRepo repository.ScenicSpotRepository
	var trackSubmissionRepo repository.TrackSubmissionRepository
	var recommendationRepo repository.RecommendationRepository
	var musicRepo repository.MusicRepository = repository.NewMemoryMusicRepository()
	var messageRepo repository.MessageRepository
	var aiUsageRepo repository.AIUsageRepository
	var aiDurable bool
	var adminAccountStorage admin.AccountStorage
	var regionStore regions.Store

	if cfg.UseInMemory {
		trackRepo, userRepo, collectRepo, loginLogRepo, navigationRepo, appReleaseRepo, companionRepo = repository.NewInMemoryRepositories()
		if memTrackRepo, ok := trackRepo.(*repository.InMemoryTrackRepository); ok {
			trackMapRepo = repository.NewInMemoryTrackMapRepository(memTrackRepo)
		}
		followRepo = repository.NewInMemoryFollowRepository()
		achievementRepo = repository.NewInMemoryAchievementRepository()
		accountRestrictionRepo = repository.NewInMemoryAccountRestrictionRepository()
		feedbackRepo = repository.NewInMemoryFeedbackRepository()
		analyticsRepo = repository.NewInMemoryAnalyticsRepository()
		appClientStatsRepo = repository.NewInMemoryAppClientStatsRepository()
		appReleaseChangelogRepo = repository.NewInMemoryAppReleaseChangelogRepository()
		log.Println("using in-memory repositories")
	} else if cfg.UseMySQL {
		db, err := repository.OpenMySQL(cfg.MySQLDSN)
		if err != nil {
			log.Printf("failed to open mysql, fallback to memory: %v", err)
			trackRepo, userRepo, collectRepo, loginLogRepo, navigationRepo, appReleaseRepo, companionRepo = repository.NewInMemoryRepositories()
			if memTrackRepo, ok := trackRepo.(*repository.InMemoryTrackRepository); ok {
				trackMapRepo = repository.NewInMemoryTrackMapRepository(memTrackRepo)
			}
			followRepo = repository.NewInMemoryFollowRepository()
			achievementRepo = repository.NewInMemoryAchievementRepository()
			accountRestrictionRepo = repository.NewInMemoryAccountRestrictionRepository()
			feedbackRepo = repository.NewInMemoryFeedbackRepository()
			analyticsRepo = repository.NewInMemoryAnalyticsRepository()
			appClientStatsRepo = repository.NewInMemoryAppClientStatsRepository()
		} else if err := db.PingContext(ctx); err != nil {
			log.Printf("failed to ping mysql, fallback to memory: %v", err)
			_ = db.Close()
			trackRepo, userRepo, collectRepo, loginLogRepo, navigationRepo, appReleaseRepo, companionRepo = repository.NewInMemoryRepositories()
			if memTrackRepo, ok := trackRepo.(*repository.InMemoryTrackRepository); ok {
				trackMapRepo = repository.NewInMemoryTrackMapRepository(memTrackRepo)
			}
			followRepo = repository.NewInMemoryFollowRepository()
			achievementRepo = repository.NewInMemoryAchievementRepository()
			accountRestrictionRepo = repository.NewInMemoryAccountRestrictionRepository()
			feedbackRepo = repository.NewInMemoryFeedbackRepository()
			analyticsRepo = repository.NewInMemoryAnalyticsRepository()
			appClientStatsRepo = repository.NewInMemoryAppClientStatsRepository()
		} else {
			tr, ur, cr, lr, nr, ar, cor, err := repository.NewMySQLRepositories(ctx, db)
			if err != nil {
				log.Printf("failed to init mysql schema, fallback to memory: %v", err)
				_ = db.Close()
				trackRepo, userRepo, collectRepo, loginLogRepo, navigationRepo, appReleaseRepo, companionRepo = repository.NewInMemoryRepositories()
				if memTrackRepo, ok := trackRepo.(*repository.InMemoryTrackRepository); ok {
					trackMapRepo = repository.NewInMemoryTrackMapRepository(memTrackRepo)
				}
				followRepo = repository.NewInMemoryFollowRepository()
				achievementRepo = repository.NewInMemoryAchievementRepository()
				accountRestrictionRepo = repository.NewInMemoryAccountRestrictionRepository()
				feedbackRepo = repository.NewInMemoryFeedbackRepository()
				analyticsRepo = repository.NewInMemoryAnalyticsRepository()
				appClientStatsRepo = repository.NewInMemoryAppClientStatsRepository()
			} else {
				defer func() {
					_ = db.Close()
				}()
				trackRepo, userRepo, collectRepo, loginLogRepo, navigationRepo, appReleaseRepo, companionRepo = tr, ur, cr, lr, nr, ar, cor
				adminCtx, adminCancel := context.WithTimeout(ctx, 5*time.Second)
				adminAccountStorage, err = admin.NewMySQLAccountStorage(adminCtx, db)
				adminCancel()
				if err != nil {
					log.Printf("admin account storage unavailable; admin authentication will be disabled")
				}
				musicRepo, err = repository.NewMySQLMusicRepository(ctx, db)
				if err != nil {
					log.Print("background music storage unavailable; music disabled")
				}
				messages, messageErr := repository.NewMySQLMessageRepository(ctx, db)
				if messageErr != nil {
					log.Printf("message storage unavailable; messaging disabled: %v", messageErr)
				} else {
					messageRepo = messages
				}
				aiRepo, aiErr := repository.NewMySQLAIUsageRepository(ctx, db)
				if aiErr != nil {
					log.Printf("AI usage storage unavailable; new AI billing disabled")
				} else {
					aiUsageRepo = aiRepo
					aiDurable = true
				}
				trackMapRepo = repository.NewMySQLTrackMapRepository(db)
				regionStore, err = regions.NewMySQLStore(ctx, db)
				if err != nil {
					log.Fatalf("region catalog storage unavailable: %v", err)
				}
				trackPlaceRepo = repository.NewMySQLTrackPlaceRepository(db)
				scenicSpotRepo = repository.NewMySQLScenicSpotRepository(db)
				followRepo = repository.NewMySQLFollowRepository(db)
				likeRepo = repository.NewMySQLTrackLikeRepository(db)
				commentRepo = repository.NewMySQLCommentRepository(db)
				achievementRepo = repository.NewMySQLAchievementRepository(db)
				accountRestrictionRepo = repository.NewMySQLAccountRestrictionRepository(db)
				feedbackRepo = repository.NewMySQLFeedbackRepository(db)
				analyticsRepo = repository.NewMySQLAnalyticsRepository(db)
				trackSubmissionRepo = repository.NewMySQLTrackSubmissionRepository(db)
				recommendationRepo = repository.NewMySQLRecommendationRepository(db)
				statsCtx, statsCancel := context.WithTimeout(ctx, 5*time.Second)
				appClientStatsRepo, err = repository.NewMySQLAppClientStatsRepository(statsCtx, db)
				statsCancel()
				if err != nil {
					log.Printf("app client stats repository unavailable: %v", err)
				}
				changelogCtx, changelogCancel := context.WithTimeout(ctx, 5*time.Second)
				appReleaseChangelogRepo, err = repository.NewMySQLAppReleaseChangelogRepository(changelogCtx, db)
				changelogCancel()
				if err != nil {
					log.Printf("app release changelog repository unavailable: %v", err)
				}
				log.Println("using mysql repositories")
			}
		}
	} else {
		log.Println("using mongo repositories")
		client, err := mongo.Connect(ctx, options.Client().ApplyURI(cfg.MongoURI))
		if err != nil {
			log.Printf("failed to connect mongo, fallback to memory: %v", err)
			trackRepo, userRepo, collectRepo, loginLogRepo, navigationRepo, appReleaseRepo, companionRepo = repository.NewInMemoryRepositories()
			if memTrackRepo, ok := trackRepo.(*repository.InMemoryTrackRepository); ok {
				trackMapRepo = repository.NewInMemoryTrackMapRepository(memTrackRepo)
			}
			followRepo = repository.NewInMemoryFollowRepository()
			achievementRepo = repository.NewInMemoryAchievementRepository()
			accountRestrictionRepo = repository.NewInMemoryAccountRestrictionRepository()
			feedbackRepo = repository.NewInMemoryFeedbackRepository()
			analyticsRepo = repository.NewInMemoryAnalyticsRepository()
			appClientStatsRepo = repository.NewInMemoryAppClientStatsRepository()
		} else {
			db := client.Database(cfg.MongoDBName)
			musicRepo = repository.NewMongoMusicRepository(db)
			regionStore = regions.NewMongoStore(db)
			adminCtx, adminCancel := context.WithTimeout(ctx, 5*time.Second)
			adminAccountStorage, err = admin.NewMongoAccountStorage(adminCtx, db)
			adminCancel()
			if err != nil {
				adminAccountStorage = nil
				log.Printf("admin account storage unavailable; admin authentication will be disabled")
			}
			scenicSpotRepo = repository.NewMongoScenicSpotRepository(db)
			indexCtx, indexCancel := context.WithTimeout(ctx, 5*time.Second)
			if err := scenicSpotRepo.(*repository.MongoScenicSpotRepository).EnsureIndexes(indexCtx); err != nil {
				log.Printf("scenic spot mongo indexes unavailable: %v", err)
			}
			indexCancel()
			mongoPlaceRepo := repository.NewMongoTrackPlaceRepository(db)
			placeIndexCtx, placeIndexCancel := context.WithTimeout(ctx, 5*time.Second)
			if err := mongoPlaceRepo.EnsureIndexes(placeIndexCtx); err != nil {
				log.Printf("track place mongo indexes unavailable")
			}
			placeIndexCancel()
			trackPlaceRepo = mongoPlaceRepo
			messages, messageErr := repository.NewMongoMessageRepository(ctx, db)
			if messageErr != nil {
				log.Printf("message storage unavailable; messaging disabled: %v", messageErr)
			} else {
				messageRepo = messages
			}
			aiRepo, aiErr := repository.NewMongoAIUsageRepository(ctx, db)
			if aiErr != nil {
				log.Printf("AI usage storage unavailable; new AI billing disabled")
			} else {
				aiUsageRepo = aiRepo
				aiDurable = true
			}
			mongoTracks := repository.NewMongoTrackRepository(db.Collection("tracks"))
			if err := mongoTracks.EnsurePhotoIndexes(ctx); err != nil {
				log.Fatalf("track photo indexes: %v", err)
			}
			trackRepo = mongoTracks
			likeRepo = repository.NewMongoTrackLikeRepository(db.Collection("track_likes"))
			commentRepo = repository.NewMongoCommentRepository(db)
			userRepo = repository.NewMongoUserRepository(db.Collection("users"))
			collectRepo = repository.NewMongoCollectRepository(db.Collection("track_collects"))
			followRepo = repository.NewMongoFollowRepository(db.Collection("user_follows"))
			loginLogRepo = repository.NewMongoLoginLogRepository(db.Collection("login_log"))
			navigationRepo = repository.NewMongoNavigationRepository(db.Collection("track_navigations"))
			appReleaseRepo = repository.NewMongoAppReleaseRepository(db.Collection("app_releases"))
			achievementRepo = repository.NewMongoAchievementRepository(db.Collection("user_achievement_rewards"))
			mongoRestrictions := repository.NewMongoAccountRestrictionRepository(db.Collection("user_account_restrictions"))
			restrictionIndexCtx, restrictionIndexCancel := context.WithTimeout(ctx, 5*time.Second)
			if err := mongoRestrictions.EnsureIndexes(restrictionIndexCtx); err != nil {
				log.Printf("account restriction mongo indexes unavailable: %v", err)
			}
			restrictionIndexCancel()
			accountRestrictionRepo = mongoRestrictions
			feedbackRepo = repository.NewMongoFeedbackRepository(db.Collection("user_feedbacks"))
			analyticsRepo = repository.NewMongoAnalyticsRepository(db.Collection("analytics_sync_summaries"))
			appClientStatsRepo = repository.NewMongoAppClientStatsRepository()
			appReleaseChangelogRepo = repository.NewMongoAppReleaseChangelogRepository()
			trackSubmissionRepo = repository.NewMongoTrackSubmissionRepository(db.Collection("track_submissions"))
			recommendationRepo = repository.NewMongoRecommendationRepository(
				db.Collection("recommend_feed_sessions"),
				db.Collection("recommend_user_profiles"),
				db.Collection("recommend_item_stats_daily"),
			)
			mongoTrackMap := repository.NewMongoTrackMapRepository(
				db.Collection("track_map_index_jobs"),
				db.Collection("track_geo_indexes"),
				db.Collection("tracks"),
				db.Collection("track_route_groups"),
				db.Collection("track_route_group_members"),
			)
			departureIndexCtx, departureIndexCancel := context.WithTimeout(ctx, 5*time.Second)
			if err := mongoTrackMap.EnsureDepartureIndexes(departureIndexCtx); err != nil {
				log.Printf("track map departure mongo indexes unavailable: %v", err)
			}
			departureIndexCancel()
			trackMapRepo = mongoTrackMap
			companionRepo = repository.NewMongoCompanionRepository(
				db.Collection("companion_sessions"),
				db.Collection("companion_session_members"),
				db.Collection("companion_live_positions"),
			)
			log.Println("mongo repositories initialized")
		}
	}
	if regionStore == nil {
		regionStore = regions.NewMemoryStore()
	}
	regionSvc, err := regions.NewService(ctx, regionStore)
	if err != nil {
		log.Fatalf("region catalog unavailable: %v", err)
	}
	if memoryUsers, ok := userRepo.(*repository.InMemoryUserRepository); ok {
		if memoryRestrictions, ok := accountRestrictionRepo.(*repository.InMemoryAccountRestrictionRepository); ok {
			memoryUsers.SetAccountRestrictionRepository(memoryRestrictions)
		}
	}
	if scenicSpotRepo == nil {
		scenicSpotRepo = repository.NewMemoryScenicSpotRepository()
	}
	if trackPlaceRepo == nil {
		trackPlaceRepo = repository.NewMemoryTrackPlaceRepository()
	}
	if commentRepo == nil {
		commentRepo = repository.NewMemoryCommentRepository()
	}
	if likeRepo == nil {
		likeRepo = repository.NewInMemoryTrackLikeRepository(trackRepo)
	}
	if trackSubmissionRepo == nil {
		trackSubmissionRepo = repository.NewInMemoryTrackSubmissionRepository()
	}
	if memoryTracks, ok := trackRepo.(*repository.InMemoryTrackRepository); ok {
		if memorySpots, ok := scenicSpotRepo.(*repository.MemoryScenicSpotRepository); ok {
			memoryTracks.SetAdminScenicSpotRepository(memorySpots)
		}
		if memorySubmissions, ok := trackSubmissionRepo.(*repository.InMemoryTrackSubmissionRepository); ok {
			memoryTracks.SetAdminTrackSubmissionRepository(memorySubmissions)
		}
	}
	if recommendationRepo == nil {
		recommendationRepo = repository.NewInMemoryRecommendationRepository()
	}
	if backfiller, ok := trackRepo.(repository.TrackCaloriesBackfiller); ok {
		updated, err := backfiller.BackfillMissingCalories(ctx)
		if err != nil {
			log.Printf("failed to backfill track calories: %v", err)
		} else if updated > 0 {
			log.Printf("backfilled calories for %d historical tracks", updated)
		}
	}

	trackSvc := service.NewTrackService(trackRepo, collectRepo)
	trackSvc.SetFootprintRegionService(regionSvc)
	if aiUsageRepo == nil {
		aiUsageRepo = repository.NewMemoryAIUsageRepository()
	}
	aiManager := ai.New(aiUsageRepo, aiDurable)
	defer aiManager.Close()
	scenicSpotCatalogSvc := service.NewScenicSpotCatalogService(scenicSpotRepo, trackRepo, trackPlaceRepo)
	if cfg.MoonshotAPIKey != "" {
		if _, memoryFallback := scenicSpotRepo.(*repository.MemoryScenicSpotRepository); !memoryFallback {
			scenicSpotCatalogSvc.SetDescriptionGenerator(service.NewKimiScenicSpotDescriptionGenerator(cfg.MoonshotAPIKey, cfg.KimiScenicDescriptionModel))
			log.Printf("Kimi scenic descriptions enabled: model=%s", cfg.KimiScenicDescriptionModel)
		} else {
			log.Printf("Kimi scenic descriptions disabled while using in-memory scenic spot storage")
		}
	}
	scenicSpotCatalogSvc.SetAIManager(aiManager, cfg.KimiScenicDescriptionModel)
	aiManager.RegisterRetry("scenic_description", scenicSpotCatalogSvc.RetryAI)
	trackSvc.SetScenicSpotCatalogService(scenicSpotCatalogSvc)
	photoSvc := service.NewTrackPhotoService(trackRepo, scenicSpotRepo)
	trackSubmissionSvc := service.NewTrackSubmissionService(trackSubmissionRepo, trackRepo)
	recommendationSvc := service.NewRecommendationService(service.RecommendationConfig{
		Enabled:        cfg.RecommendationEnabled,
		Timeout:        time.Duration(cfg.RecommendationTimeoutMillis) * time.Millisecond,
		FeedTTL:        time.Duration(cfg.RecommendationFeedTTLMinutes) * time.Minute,
		DataMaxAge:     time.Duration(cfg.RecommendationDataMaxAgeHours) * time.Hour,
		CandidateLimit: cfg.RecommendationCandidateLimit,
		FeedSize:       cfg.RecommendationFeedSize,
	}, recommendationRepo, trackRepo, userRepo, collectRepo, navigationRepo, followRepo, trackSvc, trackSubmissionSvc)
	recommendationSvc.SetTrackMapRepository(trackMapRepo)
	trackSvc.SetTrackSubmissionService(trackSubmissionSvc)
	trackSvc.SetTrackTypes(cfg.TrackTypes)
	trackSvc.SetUserRepository(userRepo)
	trackSvc.SetNavigationRepository(navigationRepo)
	trackSvc.SetCompanionRepository(companionRepo)
	achievementSvc := service.NewAchievementService(achievementRepo, trackRepo)
	accountRestrictionSvc := service.NewAccountRestrictionService(accountRestrictionRepo)
	trackSvc.SetAchievementService(achievementSvc)
	userSvc := service.NewUserService(userRepo)
	userSvc.SetTrackRepository(trackRepo)
	userSvc.SetNavigationRepository(navigationRepo)
	userSvc.SetFollowRepository(followRepo)
	userSvc.SetAchievementService(achievementSvc)
	userSvc.SetAccountRestrictionService(accountRestrictionSvc)
	trackSvc.SetTrackLikeRepository(likeRepo)
	trackSvc.SetTrackCommentRepository(commentRepo)
	userSvc.SetTrackLikeRepository(likeRepo)
	likeSvc := service.NewTrackLikeService(likeRepo, trackRepo)
	commentSvc := service.NewCommentService(commentRepo, trackRepo, userSvc)
	commentSvc.SetRestrictions(accountRestrictionSvc)
	messageSvc := service.NewMessageService(messageRepo, userRepo, trackRepo, followRepo, accountRestrictionSvc)
	trackSvc.SetMessageService(messageSvc)
	userSvc.SetMessageService(messageSvc)
	likeSvc.SetMessageService(messageSvc)
	commentSvc.SetMessageService(messageSvc)
	loginSvc := service.NewLoginService(userRepo, loginLogRepo, cfg.WechatAppID, cfg.WechatAppSecret, cfg.JWTSecret)
	accountDeletionStore, accountDeletionErr := repository.NewMySQLAccountDeletionStore(ctx, userRepo)
	loginSvc.SetAccountDeletionStore(accountDeletionStore)
	if accountDeletionErr != nil {
		log.Printf("account deletion store unavailable: %v", accountDeletionErr)
	}
	if appReleaseChangelogRepo == nil {
		appReleaseChangelogRepo = repository.NewInMemoryAppReleaseChangelogRepository()
	}
	appReleaseSvc := service.NewAppReleaseService(appReleaseRepo)
	appReleaseSvc.SetClientStatsRepository(appClientStatsRepo)
	appReleaseSvc.SetChangelogRepository(appReleaseChangelogRepo)
	feedbackSvc := service.NewFeedbackService(feedbackRepo, filepath.Join(cfg.LogDir, "feedback", "images"), trackRepo)
	companionSvc := service.NewCompanionService(companionRepo, userRepo)
	companionSvc.SetRestrictions(accountRestrictionSvc)
	companionSvc.SetTrackRepository(trackRepo)
	companionSvc.SetTrackService(trackSvc)
	clientBrokerURL := cfg.EMQXClientBrokerURL
	if clientBrokerURL == "" {
		clientBrokerURL = cfg.EMQXBrokerURL
	}
	clientWebsocketURL := cfg.EMQXClientWebsocketURL
	if clientWebsocketURL == "" {
		clientWebsocketURL = cfg.EMQXWebsocketURL
	}
	commentSvc.SetPrivateTrackAccess(companionSvc.CanReadTrackFile)

	companionSvc.SetMQTTOptions(service.CompanionMQTTOptions{
		BrokerURL:        clientBrokerURL,
		WebsocketURL:     clientWebsocketURL,
		TopicPrefix:      cfg.CompanionMQTTTopicPrefix,
		CredentialTTL:    time.Duration(cfg.CompanionMQTTCredentialTTLSecond) * time.Second,
		CredentialSecret: cfg.CompanionMQTTCredentialSecret,
	})
	realtimeMonitor := service.NewRealtimeMonitor()
	companionSvc.SetRealtimeMonitor(realtimeMonitor)
	if cfg.EMQXBrokerURL != "" || cfg.EMQXWebsocketURL != "" {
		publisherBrokerURL := cfg.EMQXBrokerURL
		if publisherBrokerURL == "" {
			publisherBrokerURL = cfg.EMQXWebsocketURL
		}
		controlPublisher, err := service.NewMQTTCompanionControlPublisher(service.CompanionMQTTControlPublisherOptions{
			Monitor:        realtimeMonitor,
			BrokerURL:      publisherBrokerURL,
			ClientID:       cfg.CompanionMQTTPublisherClientID,
			Username:       cfg.CompanionMQTTPublisherUsername,
			Password:       cfg.CompanionMQTTPublisherPassword,
			PublishTimeout: time.Duration(cfg.CompanionMQTTPublishTimeoutSec) * time.Second,
		})
		if err != nil {
			log.Printf("companion control publisher disabled: %v", err)
		} else {
			companionSvc.SetControlPublisher(controlPublisher)
			defer func() {
				_ = controlPublisher.Close()
			}()
			log.Printf("companion control publisher enabled: %s", publisherBrokerURL)
		}
	}

	messageSvc.SetRealtime(companionSvc, messageRepo != nil)
	go messageSvc.RunMessageDelivery(ctx)

	// 初始化本地资源缓存服务：把客户端上传到 OSS 的轨迹截图 / 原始轨迹文件，按需同步到服务器本地，
	// 供列表/详情接口返回一个服务端可直接下载的 URL。
	// 缓存目录按类别分子目录放在 <LogDir>/static/<category>，统一通过 /static 静态路由下发。
	staticRoot := filepath.Join(cfg.LogDir, "static")
	if _, memoryFallback := scenicSpotRepo.(*repository.MemoryScenicSpotRepository); !memoryFallback {
		scenicSpotCatalogSvc.SetPhotoStore(service.NewScenicSpotPhotoStore(staticRoot))
	}
	screenshotCacheDir := filepath.Join(staticRoot, "screenshots")
	screenshotCache, err := service.NewAssetCacheService(
		screenshotCacheDir,
		"/api/v1/static/screenshots",
		[]string{".png", ".jpg", ".jpeg", ".webp", ".svg"},
		".png",
	)
	if err != nil {
		log.Printf("screenshot cache disabled: %v", err)
		screenshotCache = nil
	} else {
		trackSvc.SetScreenshotCache(screenshotCache)
		companionSvc.SetScreenshotCache(screenshotCache)
		log.Printf("screenshot cache enabled: %s", screenshotCacheDir)
	}

	// Preview reads check track visibility; keep files outside the generic static mount.
	previewCache, err := service.NewAssetCacheService(
		filepath.Join(cfg.LogDir, "track_previews"), "/api/v1/track-previews",
		[]string{".jpg", ".jpeg", ".png", ".webp"}, ".jpg",
	)
	if err != nil {
		log.Printf("track preview cache disabled: %v", err)
		previewCache = nil
	}
	trackSvc.SetPreviewCache(previewCache)

	avatarCacheDir := filepath.Join(staticRoot, "avatars")
	avatarCache, err := service.NewAssetCacheService(
		avatarCacheDir,
		"/api/v1/static/avatars",
		[]string{".png", ".jpg", ".jpeg", ".webp"},
		".png",
	)
	if err != nil {
		log.Printf("avatar cache disabled: %v", err)
		avatarCache = nil
	} else {
		trackSvc.SetAvatarCache(avatarCache)
		userSvc.SetAvatarCache(avatarCache)
		companionSvc.SetAvatarCache(avatarCache)
		messageSvc.SetAvatarCache(avatarCache)
		log.Printf("avatar cache enabled: %s", avatarCacheDir)
	}

	backgroundCache, err := service.NewAssetCacheService(
		filepath.Join(staticRoot, "profile_backgrounds"), "/api/v1/static/profile_backgrounds",
		[]string{".jpg", ".jpeg", ".png", ".webp"}, ".jpg",
	)
	if err != nil {
		log.Printf("profile background cache disabled: %v", err)
		backgroundCache = nil
	} else {
		userSvc.SetBackgroundCache(backgroundCache)
	}

	rawTrackCacheDir := filepath.Join(staticRoot, "raw_tracks")
	// 原始轨迹文件后缀未作强约束（客户端可能用 .dat/.json/.gpx/.kmz 等），这里允许常见几种，
	// 未识别时按 .dat 落盘；文件名仍以 track_id 为主键保证唯一。
	rawTrackCache, err := service.NewAssetCacheService(
		rawTrackCacheDir,
		"/api/v1/static/raw_tracks",
		[]string{".dat", ".json", ".gpx", ".kmz", ".zip"},
		".dat",
	)
	if err != nil {
		log.Printf("raw track cache disabled: %v", err)
		rawTrackCache = nil
	} else {
		trackSvc.SetRawTrackCache(rawTrackCache)
		log.Printf("raw track cache enabled: %s", rawTrackCacheDir)
	}

	submissionImageCacheDir := filepath.Join(staticRoot, "submission_images")
	submissionImageCache, err := service.NewAssetCacheService(
		submissionImageCacheDir,
		"/api/v1/static/submission_images",
		[]string{".png", ".jpg", ".jpeg", ".webp"},
		".jpg",
	)
	if err != nil {
		log.Printf("submission image cache disabled: %v", err)
		submissionImageCache = nil
	} else {
		trackSubmissionSvc.SetImageCache(submissionImageCache)
		log.Printf("submission image cache enabled: %s", submissionImageCacheDir)
	}

	// Aliyun OSS STS（用于客户端直传）
	// 相关启动参数在 internal/config/config.go 中通过环境变量加载：
	// - ALIYUN_ACCESS_KEY_ID / ALIYUN_ACCESS_KEY_SECRET / ALIYUN_ROLE_ARN / ALIYUN_STS_REGION
	// - ALIYUN_STS_DURATION_SECONDS / ALIYUN_ROLE_SESSION_NAME_PREFIX
	// - OSS_BUCKET / OSS_REGION / OSS_ENDPOINT / OSS_UPLOAD_PREFIX
	// 若缺少关键配置，服务会降级为“禁用 STS”，对应接口会返回 "oss sts not configured"。
	ossTokenSvc, err := service.NewOSSTokenService(
		cfg.AliyunSTSRegion,
		cfg.AliyunAccessKeyID,
		cfg.AliyunAccessKeySecret,
		cfg.AliyunRoleARN,
		cfg.AliyunSTSDurationSec,
		cfg.AliyunRoleSessionPref,
		cfg.OSSBucket,
		cfg.OSSRegion,
		cfg.OSSEndpoint,
		cfg.OSSInternalEndpoint,
		cfg.OSSUploadPrefix,
	)
	if err != nil {
		log.Printf("oss sts disabled: %v", err)
		ossTokenSvc = nil
	}

	analyticsLocalDir := cfg.AnalyticsLocalDir
	if analyticsLocalDir == "" {
		analyticsLocalDir = filepath.Join(cfg.LogDir, "analytics", "events")
	}
	var analyticsUploader service.AnalyticsOSSUploader
	if ossTokenSvc != nil {
		analyticsUploader = ossTokenSvc
	}
	analyticsSvc, err := service.NewAnalyticsService(service.AnalyticsConfig{
		Enabled:      cfg.AnalyticsEnabled,
		LocalDir:     analyticsLocalDir,
		OSSPrefix:    cfg.AnalyticsOSSPrefix,
		MaxBatchSize: cfg.AnalyticsMaxBatchSize,
		MaxBodyBytes: cfg.AnalyticsMaxBodyBytes,
		Uploader:     analyticsUploader,
		Repository:   analyticsRepo,
	})
	if err != nil {
		log.Printf("analytics service disabled: %v", err)
		analyticsSvc = nil
	} else if cfg.AnalyticsEnabled {
		log.Printf("analytics service enabled: local_dir=%s oss_prefix=%s sync_cron=%s", analyticsLocalDir, cfg.AnalyticsOSSPrefix, cfg.AnalyticsSyncCron)
		if analyticsUploader == nil {
			log.Printf("analytics service has no OSS uploader; events will stay on local disk until OSS is configured")
		}
	} else {
		log.Printf("analytics service disabled (ANALYTICS_ENABLED=false)")
	}

	// 把 OSS 下载能力注入资源缓存服务。OSS 对象带权限控制，无法直接 http.Get，
	// 因此必须通过 STS 临时凭证 + OSS SDK 的方式下载。
	if ossTokenSvc != nil {
		trackSvc.SetPreviewBackfillStore(ossTokenSvc)
		if backgroundCache != nil {
			backgroundCache.SetDownloader(ossTokenSvc)
		}
		if avatarCache != nil {
			avatarCache.SetDownloader(ossTokenSvc)
		}
		if previewCache != nil {
			previewCache.SetDownloader(ossTokenSvc)
		}
		if screenshotCache != nil {
			screenshotCache.SetDownloader(ossTokenSvc)
		}
		if rawTrackCache != nil {
			rawTrackCache.SetDownloader(ossTokenSvc)
		}
		if submissionImageCache != nil {
			submissionImageCache.SetDownloader(ossTokenSvc)
		}
	} else {
		if avatarCache != nil || screenshotCache != nil || rawTrackCache != nil || submissionImageCache != nil || previewCache != nil {
			log.Printf("asset cache has no OSS downloader; only serves already-cached files")
		}
	}

	commentImageCache, err := service.NewAssetCacheService(filepath.Join(cfg.LogDir, "comments", "images"), "/api/v1/comment-images", []string{".jpg"}, ".jpg")
	if err != nil {
		log.Printf("comment image cache disabled: %v", err)
	}
	if ossTokenSvc != nil {
		commentSvc.SetImages(ossTokenSvc, commentImageCache)
	}
	var accountDeletionSvc *service.AccountDeletionService
	verifiedWechatEnabled := cfg.JWTSecret != config.DefaultJWTSecret && cfg.WechatAppID != "" && cfg.WechatAppSecret != ""
	if accountDeletionErr == nil {
		accountDeletionSvc = service.NewAccountDeletionService(accountDeletionStore, ossTokenSvc, trackSvc,
			backgroundCache, submissionImageCache, commentImageCache, filepath.Join(cfg.LogDir, "feedback", "images"),
			cfg.AccountDeletionTestMode, verifiedWechatEnabled, time.Duration(cfg.CompanionMQTTCredentialTTLSecond)*time.Second)
	}
	if accountDeletionSvc != nil {
		workerCtx, cancelDeletionWorker := context.WithCancel(ctx)
		defer cancelDeletionWorker()
		go accountDeletionSvc.Run(workerCtx)
	}

	var trackMapIndexSvc *service.TrackMapIndexService
	var trackMapSvc *service.TrackMapService
	var trackRouteGroupSvc *service.TrackRouteGroupService
	var trackPlaceSvc *service.TrackPlaceService
	if trackMapRepo != nil && rawTrackCache != nil {
		trackMapIndexSvc = service.NewTrackMapIndexService(trackMapRepo, trackRepo, rawTrackCache)
		trackRouteGroupSvc = service.NewTrackRouteGroupService(trackMapRepo)
		trackRouteGroupSvc.SetTrackRepository(trackRepo)
		trackRouteGroupSvc.SetTrackSubmissionService(trackSubmissionSvc)
		trackMapSvc = service.NewTrackMapService(trackMapRepo, trackRepo, trackSvc)
		trackRouteGroupSvc.SetTrackMapService(trackMapSvc)
		if trackPlaceRepo == nil {
			trackPlaceRepo = repository.NewMemoryTrackPlaceRepository()
		}
		_, memoryFallback := trackRepo.(*repository.InMemoryTrackRepository)
		if !memoryFallback && cfg.MoonshotAPIKey != "" {
			trackRouteGroupSvc.ConfigureIntroductionAI(aiManager, cfg.MoonshotAPIKey, cfg.TrackNarrativeModel)
		}
		amapKey := cfg.AMapRESTKey
		if amapKey == "" {
			amapKey = cfg.AMapWebKey
		}
		trackPlaceSvc = service.NewTrackPlaceService(service.TrackPlaceConfig{
			Enabled: cfg.TrackPlaceEnabled && !memoryFallback, AMapKey: amapKey, GoogleKey: cfg.GooglePlacesKey,
			AMapWebKey: cfg.AMapWebKey, AMapSecurityJSCode: cfg.AMapSecurityJSCode,
			AMapDailyBudget: cfg.TrackPlaceAMapDailyBudget,
			CacheTTL:        time.Duration(cfg.TrackPlaceCacheHours) * time.Hour, GoogleCacheTTL: time.Duration(cfg.TrackPlaceGoogleCacheHours) * time.Hour,
		}, trackPlaceRepo, trackMapRepo, trackRepo, trackMapIndexSvc)
		scenicSpotCatalogSvc.SetProviderService(trackPlaceSvc)
		trackPlaceSvc.SetScenicSpotCatalogService(scenicSpotCatalogSvc)
		trackPlaceSvc.SetCompanionRepository(companionRepo)
		trackRouteGroupSvc.SetPlaceService(trackPlaceSvc)
		trackMapSvc.SetPlaceService(trackPlaceSvc)
		trackSvc.SetPlaceService(trackPlaceSvc)
		trackSvc.SetTrackMapIndexService(trackMapIndexSvc)
		log.Printf("track map services enabled")
	} else {
		log.Printf("track map services disabled: repo_configured=%t raw_track_cache_configured=%t", trackMapRepo != nil, rawTrackCache != nil)
	}

	var trackNarrativeSvc *service.TrackNarrativeService
	_, narrativeMemoryFallback := trackRepo.(*repository.InMemoryTrackRepository)
	if !narrativeMemoryFallback && cfg.MoonshotAPIKey != "" && trackMapRepo != nil && trackPlaceRepo != nil && previewCache != nil {
		trackNarrativeSvc = service.NewTrackNarrativeService(trackRepo, trackMapRepo, trackPlaceRepo, trackSvc,
			service.NewKimiTrackNarrativeGenerator(cfg.MoonshotAPIKey, cfg.TrackNarrativeModel), cfg.TrackNarrativeModel)
		log.Printf("track narrative configured: model=%s automatic_enabled=%t scheduler_enabled=%t", cfg.TrackNarrativeModel, cfg.TrackNarrativeEnabled, cfg.SchedulerEnabled)
	}

	if trackNarrativeSvc != nil {
		trackNarrativeSvc.SetAIManager(aiManager)
		for _, feature := range []string{"track_auto", "track_description", "track_shape", "shape_learning"} {
			aiManager.RegisterRetry(feature, trackNarrativeSvc.RetryAI)
		}
	}
	var h *server.Hertz
	if cfg.EnableTLS {
		cert, err := tls.LoadX509KeyPair(cfg.TLSCertFile, cfg.TLSKeyFile)
		if err != nil {
			log.Fatalf("failed to load TLS certificate: %v", err)
		}
		tlsCfg := &tls.Config{
			Certificates: []tls.Certificate{cert},
			MinVersion:   tls.VersionTLS12,
		}
		h = server.Default(
			server.WithHostPorts(cfg.ServerAddr),
			server.WithTLS(tlsCfg),
			server.WithMaxRequestBodySize(maxRequestBodySize),
		)
		log.Printf("server listening on %s (HTTPS)", cfg.ServerAddr)
	} else {
		h = server.Default(
			server.WithHostPorts(cfg.ServerAddr),
			server.WithMaxRequestBodySize(maxRequestBodySize),
		)
		log.Printf("server listening on %s (HTTP)", cfg.ServerAddr)
	}

	permissionCtx, permissionCancel := context.WithTimeout(context.Background(), 15*time.Second)
	permissionRepo, permissionErr := repository.NewPermissionSnapshotRepository(permissionCtx, userRepo)
	permissionCancel()
	var permissionSnapshotSvc *service.PermissionSnapshotService
	if permissionErr != nil {
		log.Printf("permission snapshots unavailable: %v", permissionErr)
	} else {
		permissionSnapshotSvc = service.NewPermissionSnapshotService(permissionRepo)
	}
	tokenBlacklist := middleware.NewTokenBlacklist()
	defer tokenBlacklist.Close()

	subwayStore := subway.NewStore(filepath.Join(cfg.LogDir, "subway-networks"))
	musicSvc := service.NewMusicService(musicRepo, filepath.Join(cfg.LogDir, "music"))
	handler.RegisterRoutes(h, handler.Deps{
		MusicService:               musicSvc,
		MessageService:             messageSvc,
		RegionService:              regionSvc,
		SubwayStore:                subwayStore,
		PermissionSnapshotService:  permissionSnapshotSvc,
		TrackService:               trackSvc,
		CommentService:             commentSvc,
		TrackLikeService:           likeSvc,
		TrackMapService:            trackMapSvc,
		TrackSubmissionService:     trackSubmissionSvc,
		TrackPhotoService:          photoSvc,
		RecommendationService:      recommendationSvc,
		UserService:                userSvc,
		LoginService:               loginSvc,
		OSSTokenService:            ossTokenSvc,
		AppReleaseService:          appReleaseSvc,
		CompanionService:           companionSvc,
		AchievementService:         achievementSvc,
		AccountRestrictionService:  accountRestrictionSvc,
		AccountDeletionService:     accountDeletionSvc,
		FeedbackService:            feedbackSvc,
		AnalyticsService:           analyticsSvc,
		JWTSecret:                  cfg.JWTSecret,
		TokenBlacklist:             tokenBlacklist,
		CompanionMQTTInternalToken: cfg.CompanionMQTTInternalToken,
		OpsInternalToken:           cfg.OpsInternalToken,
		StaticRoot:                 staticRoot,
	})

	// 后台账号独立持久化；环境变量仅用于首次初始化，数据库降级不放开后台鉴权。
	adminModule := admin.NewModule(cfg.AdminAccounts, appReleaseSvc, ossTokenSvc, staticRoot, userRepo, trackRepo, collectRepo, trackMapRepo, companionRepo, analyticsRepo, userSvc, feedbackSvc, accountRestrictionSvc, trackRouteGroupSvc, adminAccountStorage)
	if geoDB, err := adminModule.ConfigureLoginLocation(cfg.AdminIPGeoDB); err != nil {
		log.Print("admin login IP location unavailable: check ADMIN_IP_GEO_DB")
	} else if geoDB != nil {
		defer geoDB.Close()
		log.Print("admin login IP location database loaded")
	}
	adminModule.Handler.SetMusicService(musicSvc)
	adminModule.Handler.SetMessageService(messageSvc)
	adminModule.Handler.SetAnalyticsHealth(admin.AnalyticsHealthConfig{
		ServiceReady: analyticsSvc != nil, Enabled: cfg.AnalyticsEnabled,
		UploaderReady: analyticsUploader != nil, SchedulerEnabled: cfg.SchedulerEnabled,
		SyncCron: jobs.NewAnalyticsSync(analyticsSvc, cfg.AnalyticsSyncCron).Spec(),
	})
	adminModule.Handler.SetRealtime(realtimeMonitor, service.NewRealtimeBroker(cfg.EMQXManagementURL, cfg.EMQXManagementAPIKey, cfg.EMQXManagementAPISecret))
	if err := adminModule.ConfigureEmailRecovery(admin.SMTPConfig{Host: cfg.AdminSMTPHost, Port: cfg.AdminSMTPPort, Username: cfg.AdminSMTPUsername, Password: cfg.AdminSMTPPassword, From: cfg.AdminSMTPFrom, TLSMode: cfg.AdminSMTPTLSMode}); err != nil {
		log.Print("admin email recovery unavailable: check account storage and SMTP configuration")
	}
	if adminModule != nil && adminModule.Handler != nil {
		adminModule.Handler.SetRegionService(regionSvc)
		adminModule.Handler.SetSubwayStore(subwayStore)
		adminModule.Handler.SetPixabayClient(regions.NewPixabayClient(cfg.PixabayAPIKey, filepath.Join(cfg.LogDir, "pixabay-cache")))
		adminModule.Handler.SetDashboardStatisticsRepository(repository.NewAdminDashboardStatisticsRepository(
			userRepo, trackRepo, collectRepo, loginLogRepo, navigationRepo, companionRepo,
			feedbackRepo, trackMapRepo, trackSubmissionRepo, likeRepo, commentRepo, appClientStatsRepo,
		))
		adminModule.Handler.SetScreenshotCache(screenshotCache)
		adminModule.Handler.SetTrackAssetCaches(rawTrackCache, previewCache)
		adminModule.Handler.SetTrackService(trackSvc)
		adminModule.Handler.SetTrackPhotoService(photoSvc)
		adminModule.Handler.SetTrackSubmissionService(trackSubmissionSvc)
		adminModule.Handler.SetScenicSpotCatalogService(scenicSpotCatalogSvc)
		adminModule.Handler.SetTrackPlaceService(trackPlaceSvc)
		adminModule.Handler.SetTrackNarrativeService(trackNarrativeSvc)
		adminModule.Handler.SetAIManager(aiManager, cfg.TrackNarrativeModel, cfg.KimiScenicDescriptionModel)
		adminModule.Handler.SetPermissionSnapshotService(permissionSnapshotSvc)
		adminModule.Handler.SetTrackMapIndexService(trackMapIndexSvc)
		if ossTokenSvc != nil {
			adminModule.Handler.SetTrackImportService(service.NewAdminTrackImportService(trackSvc, ossTokenSvc))
		}
	}
	defer adminModule.Close()
	adminModule.RegisterRoutes(h)
	if adminModule != nil && adminModule.Auth != nil {
		log.Printf("admin console enabled at /admin/ (%d account(s))", adminModule.Auth.AccountCount())
	} else {
		log.Println("admin console disabled: no initialized account storage or bootstrap accounts")
	}

	// 定时任务调度器：仅在 SCHEDULER_ENABLED=true 时启动，方便后续把 API 集群与定时任务集群拆分部署。
	if cfg.SchedulerEnabled {
		sch := scheduler.New()
		danmakuJob := jobs.NewDanmakuCleanup(companionRepo, cfg.DanmakuRetentionDays, cfg.DanmakuCleanupCron)
		companionAutoCloseJob := jobs.NewCompanionAutoClose(companionSvc)
		schedulerJobs := []scheduler.Job{danmakuJob, companionAutoCloseJob}
		if trackNarrativeSvc != nil && cfg.TrackNarrativeEnabled {
			schedulerJobs = append(schedulerJobs, jobs.NewTrackNarrative(trackNarrativeSvc, cfg.TrackNarrativeCron))
		}
		if trackMapIndexSvc != nil {
			schedulerJobs = append(schedulerJobs, jobs.NewTrackMapIndex(trackMapIndexSvc, cfg.TrackMapIndexCron))
		}
		if trackRouteGroupSvc != nil {
			schedulerJobs = append(schedulerJobs, jobs.NewTrackRouteGroup(trackRouteGroupSvc, cfg.TrackRouteGroupCron))
		}
		if trackPlaceSvc.Enabled() {
			schedulerJobs = append(schedulerJobs, jobs.NewTrackPlace(trackPlaceSvc, cfg.TrackPlaceCron))
		}
		if scenicSpotCatalogSvc.PhotoSyncEnabled() {
			schedulerJobs = append(schedulerJobs, jobs.NewScenicPhotos(scenicSpotCatalogSvc))
		}
		if analyticsSvc != nil && cfg.AnalyticsEnabled {
			schedulerJobs = append(schedulerJobs, jobs.NewAnalyticsSync(analyticsSvc, cfg.AnalyticsSyncCron))
		}
		schedulerJobs = append(schedulerJobs,
			jobs.NewRecommendationProfile(recommendationSvc, cfg.RecommendationProfileCron),
			jobs.NewRecommendationItemStats(recommendationSvc, cfg.RecommendationItemStatsCron),
			jobs.NewRecommendationSessionCleanup(recommendationSvc, cfg.RecommendationSessionCleanCron),
		)
		if err := sch.Register(schedulerJobs...); err != nil {
			log.Printf("scheduler register failed, scheduler disabled: %v", err)
		} else {
			sch.Start()
			defer func() {
				stopCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				if err := sch.Stop(stopCtx); err != nil {
					log.Printf("scheduler stop error: %v", err)
				}
			}()
			log.Printf("scheduler enabled: %d job(s)", len(sch.Jobs()))
		}
	} else {
		log.Println("scheduler disabled (SCHEDULER_ENABLED != true)")
	}

	h.Spin()
}

func setupLogging(logDir string) (*os.File, error) {
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return nil, err
	}

	logPath := filepath.Join(logDir, "server.log")
	file, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, err
	}

	writer := io.MultiWriter(os.Stdout, file)
	log.SetOutput(writer)
	hlog.SetOutput(writer)

	return file, nil
}
