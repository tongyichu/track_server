package admin

import (
	"archive/zip"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/common/utils"
	"github.com/shogo82148/androidbinary/apk"
	"howett.net/plist"

	"github.com/tongyichu/track_server/internal/ai"
	"github.com/tongyichu/track_server/internal/config"
	"github.com/tongyichu/track_server/internal/models"
	"github.com/tongyichu/track_server/internal/musicapi"
	"github.com/tongyichu/track_server/internal/regions"
	"github.com/tongyichu/track_server/internal/repository"
	"github.com/tongyichu/track_server/internal/service"
	"github.com/tongyichu/track_server/internal/subway"
)

// Handler 聚合管理后台需要的业务依赖。
type Handler struct {
	photos                *service.TrackPhotoService
	music                 musicapi.Handler
	realtime              *service.RealtimeMonitor
	realtimeBroker        *service.RealtimeBroker
	messages              *service.MessageService
	ai                    *ai.Manager
	aiModels              []string
	regionSvc             *regions.Service
	subwayStore           *subway.Store
	pixabay               *regions.PixabayClient
	permissionSnapshotSvc *service.PermissionSnapshotService
	releaseSvc            *service.AppReleaseService
	stsSvc                *service.OSSTokenService
	auth                  *Authenticator
	userRepo              repository.UserRepository
	userSvc               *service.UserService
	trackRepo             repository.TrackRepository
	trackSvc              *service.TrackService
	collectRepo           repository.CollectRepository
	trackMapRepo          repository.TrackMapRepository
	trackMapIndexSvc      *service.TrackMapIndexService
	companionRepo         repository.CompanionRepository
	analyticsRepo         repository.AnalyticsRepository
	analyticsHealth       *analyticsHealthMonitor
	feedbackSvc           *service.FeedbackService
	restrictionSvc        *service.AccountRestrictionService
	routeGroupSvc         *service.TrackRouteGroupService
	trackSubmissionSvc    *service.TrackSubmissionService
	scenicSpotSvc         *service.ScenicSpotCatalogService
	trackPlaceSvc         *service.TrackPlaceService
	trackNarrativeSvc     *service.TrackNarrativeService
	trackImportSvc        *service.AdminTrackImportService
	dashboardStatsRepo    repository.AdminDashboardStatisticsRepository
	screenshotCache       *service.AssetCacheService
	rawTrackCache         *service.AssetCacheService
	trackPreviewCache     *service.AssetCacheService
	// staticRoot 是服务端本地静态资源根目录（通常为 <LogDir>/static）。
	// 管理后台上传的安装包会落到 <staticRoot>/release/<platform>/ 下，
	// 并通过 /api/v1/static/release/<platform>/<file> 对外下发。
	staticRoot string
}

type adminTrackDeleter interface {
	AdminSoftDeleteAndCleanupTx(ctx context.Context, trackID string) error
}

// adminTrackHardDeleter 物理删除已下架轨迹及关联数据（见各仓储实现注释）。
type adminTrackHardDeleter interface {
	AdminHardDeleteTrack(ctx context.Context, trackID string) error
}

type trackMapCleanupRepository interface {
	CleanupDeletedTrack(ctx context.Context, trackID string) error
}

type updateTrackBody struct {
	ShapeAITaskID    string  `json:"shape_ai_task_id"`
	SourceFeedbackID string  `json:"source_feedback_id"`
	ShapeLabel       *string `json:"shape_label"`
	// 兼容旧表单回传原归属人，但不允许通过后台修改归属。
	UserID                    *json.Number               `json:"user_id"`
	SessionID                 *string                    `json:"session_id"`
	CityCode                  *string                    `json:"city_code"`
	LocateAddr                *string                    `json:"locate_addr"`
	TrackType                 *string                    `json:"track_type"`
	SourceTag                 *string                    `json:"source_tag"`
	CoordinateSystem          *string                    `json:"coordinate_system"`
	Title                     *string                    `json:"title"`
	Description               *string                    `json:"description"`
	DescriptionSource         *string                    `json:"description_source"`
	DescriptionRuleVersion    *int                       `json:"description_rule_version"`
	StartTime                 *string                    `json:"start_time"`
	EndTime                   *string                    `json:"end_time"`
	Distance                  *float64                   `json:"distance"`
	Duration                  *uint32                    `json:"duration"`
	CaloriesBurned            *float64                   `json:"calories_burned"`
	ElevationGain             *int                       `json:"elevation_gain"`
	RawTrackURL               *string                    `json:"raw_track_url"`
	TrackScreenshotURL        *string                    `json:"track_screenshot_url"`
	TrackNoMapBgScreenshotURL *string                    `json:"track_no_map_bg_screenshot_url"`
	IsRunning                 *bool                      `json:"is_running"`
	Status                    *models.TrackStatus        `json:"status"`
	AvgSpeedKmh               *float64                   `json:"avg_speed_kmh"`
	PreviewImages             *models.TrackPreviewImages `json:"preview_images"`
}

func applyAdminTrackUpdate(track *models.Track, body updateTrackBody) error {
	if body.StartTime != nil || body.EndTime != nil || body.Distance != nil || body.Duration != nil || body.CaloriesBurned != nil || body.ElevationGain != nil || body.AvgSpeedKmh != nil {
		return errors.New("轨迹文件中的开始/结束时间、时长、距离、热量、爬升和平均速度为只读数据")
	}
	if body.TrackScreenshotURL != nil {
		return errors.New("旧版截图已停用，请使用 preview_images")
	}
	previousDescription := track.Description
	if body.ShapeLabel != nil {
		label := strings.TrimSpace(*body.ShapeLabel)
		if utf8.RuneCountInString(label) > 32 || strings.IndexFunc(label, unicode.IsControl) >= 0 {
			return errors.New("形象标签最多 32 个字符且不能包含控制字符")
		}
		track.ShapeLabel = label
	}

	if body.UserID != nil {
		userID, err := body.UserID.Int64()
		if err != nil || userID != track.UserID {
			return errors.New("user_id cannot be changed")
		}
	}
	setString := func(dst *string, src *string, max int, field string) error {
		if src == nil {
			return nil
		}
		value := strings.TrimSpace(*src)
		if max > 0 && utf8.RuneCountInString(value) > max {
			return fmt.Errorf("%s exceeds %d characters", field, max)
		}
		*dst = value
		return nil
	}
	for _, field := range []struct {
		dst  *string
		src  *string
		max  int
		name string
	}{
		{&track.SessionID, body.SessionID, 64, "session_id"}, {&track.CityCode, body.CityCode, 16, "city_code"},
		{&track.LocateAddr, body.LocateAddr, 255, "locate_addr"}, {&track.TrackType, body.TrackType, 32, "track_type"},
		{&track.SourceTag, body.SourceTag, 64, "source_tag"}, {&track.CoordinateSystem, body.CoordinateSystem, 32, "coordinate_system"},
		{&track.Title, body.Title, 128, "title"}, {&track.Description, body.Description, 4000, "description"},
		{&track.DescriptionSource, body.DescriptionSource, 16, "description_source"}, {&track.RawTrackURL, body.RawTrackURL, 255, "raw_track_url"},
		{&track.TrackNoMapBgScreenshotURL, body.TrackNoMapBgScreenshotURL, 255, "track_no_map_bg_screenshot_url"},
	} {
		if err := setString(field.dst, field.src, field.max, field.name); err != nil {
			return err
		}
	}
	if body.CityCode != nil {
		track.CityCode = config.CanonicalCityCode(track.CityCode)
	}
	if body.Description != nil && body.DescriptionSource == nil && track.Description != previousDescription {
		track.DescriptionSource = "manual"
		track.DescriptionRuleVersion = 0
	}
	if body.CityCode != nil && track.CityCode != "" && config.CityNameByCode(track.CityCode) == "" {
		return errors.New("city_code is not in the city list")
	}
	if body.DescriptionRuleVersion != nil {
		if *body.DescriptionRuleVersion < 0 {
			return errors.New("description_rule_version must be non-negative")
		}
		track.DescriptionRuleVersion = *body.DescriptionRuleVersion
	}
	if body.IsRunning != nil {
		track.IsRunning = *body.IsRunning
	}
	if body.Status != nil {
		if *body.Status < models.TrackStatusNormal || *body.Status > models.TrackStatusPrivate {
			return errors.New("status must be 1 or 2; use delete action to remove a track")
		}
		track.Status = *body.Status
	}
	if body.PreviewImages != nil {
		for _, item := range []struct {
			value string
			name  string
		}{
			{body.PreviewImages.SquareDayURL, "square_day_url"}, {body.PreviewImages.SquareNightURL, "square_night_url"},
			{body.PreviewImages.LandscapeDayURL, "landscape_day_url"}, {body.PreviewImages.LandscapeNightURL, "landscape_night_url"},
		} {
			if utf8.RuneCountInString(item.value) > 2048 {
				return fmt.Errorf("preview_images.%s exceeds 2048 characters", item.name)
			}
		}
		track.PreviewImages.SquareDayURL = strings.TrimSpace(body.PreviewImages.SquareDayURL)
		track.PreviewImages.SquareNightURL = strings.TrimSpace(body.PreviewImages.SquareNightURL)
		track.PreviewImages.LandscapeDayURL = strings.TrimSpace(body.PreviewImages.LandscapeDayURL)
		track.PreviewImages.LandscapeNightURL = strings.TrimSpace(body.PreviewImages.LandscapeNightURL)
	}
	return nil
}

func parseAdminTrackTime(raw string, allowEmpty bool) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" && allowEmpty {
		return time.Time{}, nil
	}
	if value, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return value, nil
	}
	for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04"} {
		if value, err := time.ParseInLocation(layout, raw, time.FixedZone("Asia/Shanghai", 8*60*60)); err == nil {
			return value, nil
		}
	}
	return time.Time{}, errors.New("time must use YYYY-MM-DD HH:mm format")
}

// NewHandler 构造管理后台 Handler。
func NewHandler(
	releaseSvc *service.AppReleaseService,
	stsSvc *service.OSSTokenService,
	auth *Authenticator,
	staticRoot string,
	userRepo repository.UserRepository,
	trackRepo repository.TrackRepository,
	collectRepo repository.CollectRepository,
	trackMapRepo repository.TrackMapRepository,
	companionRepo repository.CompanionRepository,
	analyticsRepo repository.AnalyticsRepository,
	userSvc *service.UserService,
	feedbackSvc *service.FeedbackService,
	restrictionSvc *service.AccountRestrictionService,
	routeGroupSvc *service.TrackRouteGroupService,
) *Handler {
	return &Handler{
		releaseSvc:     releaseSvc,
		stsSvc:         stsSvc,
		auth:           auth,
		staticRoot:     staticRoot,
		userRepo:       userRepo,
		userSvc:        userSvc,
		trackRepo:      trackRepo,
		collectRepo:    collectRepo,
		trackMapRepo:   trackMapRepo,
		companionRepo:  companionRepo,
		analyticsRepo:  analyticsRepo,
		feedbackSvc:    feedbackSvc,
		restrictionSvc: restrictionSvc,
		routeGroupSvc:  routeGroupSvc,
	}
}

// SetScreenshotCache injects the shared screenshot cache used to serve track
// screenshots through the admin static proxy.
func (h *Handler) SetScreenshotCache(cache *service.AssetCacheService) {
	if h == nil {
		return
	}
	h.screenshotCache = cache
}

func (h *Handler) SetTrackSubmissionService(svc *service.TrackSubmissionService) {
	if h != nil {
		h.trackSubmissionSvc = svc
	}
}

func (h *Handler) SetScenicSpotCatalogService(svc *service.ScenicSpotCatalogService) {
	if h != nil {
		h.scenicSpotSvc = svc
	}
}

func (h *Handler) SetTrackPlaceService(svc *service.TrackPlaceService) {
	if h != nil {
		h.trackPlaceSvc = svc
	}
}

func (h *Handler) SetTrackImportService(svc *service.AdminTrackImportService) {
	if h != nil {
		h.trackImportSvc = svc
	}
}

// SetDashboardStatisticsRepository injects the cross-domain, read-only
// operational dashboard aggregator. Keeping it additive avoids widening any
// business write repository contract.
func (h *Handler) SetDashboardStatisticsRepository(repo repository.AdminDashboardStatisticsRepository) {
	if h != nil {
		h.dashboardStatsRepo = repo
	}
}

type adminMetricComparison struct {
	Current  int64 `json:"current"`
	Previous int64 `json:"previous"`
}

func dashboardPeriodBounds(now time.Time, period string) (currentStart, previousStart, previousEnd, trendStart time.Time, normalized string) {
	location := now.Location()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, location)
	switch period {
	case "week":
		daysFromMonday := (int(today.Weekday()) + 6) % 7
		currentStart = today.AddDate(0, 0, -daysFromMonday)
		previousStart = currentStart.AddDate(0, 0, -7)
		trendStart = currentStart.AddDate(0, 0, -21)
		normalized = "week"
	case "month":
		currentStart = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, location)
		previousStart = currentStart.AddDate(0, -1, 0)
		trendStart = today.AddDate(0, 0, -29)
		normalized = "month"
	default:
		currentStart = today
		previousStart = today.AddDate(0, 0, -1)
		trendStart = today.AddDate(0, 0, -6)
		normalized = "day"
	}
	previousEnd = previousStart.Add(now.Sub(currentStart))
	if previousEnd.After(currentStart) {
		previousEnd = currentStart
	}
	return
}

func mergeAdminDailyCounts(start, end time.Time, users, uploads []models.AdminDailyCount) []utils.H {
	userCounts := make(map[string]int64, len(users))
	uploadCounts := make(map[string]int64, len(uploads))
	for _, item := range users {
		userCounts[item.Date] = item.Count
	}
	for _, item := range uploads {
		uploadCounts[item.Date] = item.Count
	}
	items := make([]utils.H, 0)
	for day := start; day.Before(end); day = day.AddDate(0, 0, 1) {
		date := day.Format("2006-01-02")
		items = append(items, utils.H{"date": date, "new_users": userCounts[date], "uploaded_tracks": uploadCounts[date]})
	}
	return items
}

// GetDashboard returns real-time business-database aggregates. It is read-only
// and intentionally independent from the T+1 analytics synchronization flow.
func (h *Handler) GetDashboard(ctx context.Context, c *app.RequestContext) {
	if h == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "dashboard statistics not configured"})
		return
	}
	now := time.Now().In(time.FixedZone("Asia/Shanghai", 8*60*60))
	start, previousStart, previousEnd, trendStart, period := dashboardPeriodBounds(now, strings.TrimSpace(string(c.Query("period"))))
	trendEnd := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, 1)
	if h.dashboardStatsRepo != nil {
		statistics, err := h.dashboardStatsRepo.GetAdminDashboardStatistics(ctx, models.AdminDashboardQuery{
			Start: start, End: now, PreviousStart: previousStart, PreviousEnd: previousEnd,
			TrendStart: trendStart, TrendEnd: trendEnd, Now: now,
		})
		if err != nil {
			c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
			return
		}
		decorateDashboardStatistics(statistics)
		writeDashboardResponse(h.auth, c, utils.H{
			"period":  period,
			"range":   utils.H{"start": start, "end": now, "previous_start": previousStart, "previous_end": previousEnd},
			"metrics": statistics.Metrics, "funnel": statistics.Funnel, "review": statistics.Review,
			"feedback": statistics.Feedback, "content": statistics.Content,
			"engagement": statistics.Engagement, "companion": statistics.Companion,
			"trend": statistics.Trend, "updated_at": now,
		})
		return
	}

	userStats, usersOK := h.userRepo.(repository.AdminUserStatisticsRepository)
	trackStats, tracksOK := h.trackRepo.(repository.AdminTrackStatisticsRepository)
	if !usersOK || !tracksOK || h.trackSubmissionSvc == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "dashboard statistics not configured"})
		return
	}
	newUsers, err := userStats.CountAdminUsersBetween(ctx, start, now)
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	previousUsers, err := userStats.CountAdminUsersBetween(ctx, previousStart, previousEnd)
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	uploadedTracks, err := trackStats.CountAdminUploadsBetween(ctx, start, now)
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	previousTracks, err := trackStats.CountAdminUploadsBetween(ctx, previousStart, previousEnd)
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	uploadUsers, err := trackStats.CountAdminUploadUsersBetween(ctx, start, now)
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	previousUploadUsers, err := trackStats.CountAdminUploadUsersBetween(ctx, previousStart, previousEnd)
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	submissions, err := h.trackSubmissionSvc.CountAdminSubmissionsBetween(ctx, start, now)
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	previousSubmissions, err := h.trackSubmissionSvc.CountAdminSubmissionsBetween(ctx, previousStart, previousEnd)
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	pendingSubmissions, err := h.trackSubmissionSvc.CountAdminSubmissionsByStatus(ctx, models.TrackSubmissionStatusPending)
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	dailyUsers, err := userStats.ListAdminDailyUserCounts(ctx, trendStart, now)
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	dailyTracks, err := trackStats.ListAdminDailyUploadCounts(ctx, trendStart, now)
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	writeDashboardResponse(h.auth, c, utils.H{
		"period": period,
		"range":  utils.H{"start": start, "end": now, "previous_start": previousStart, "previous_end": previousEnd},
		"metrics": utils.H{
			"new_users":           adminMetricComparison{Current: newUsers, Previous: previousUsers},
			"uploaded_tracks":     adminMetricComparison{Current: uploadedTracks, Previous: previousTracks},
			"upload_users":        adminMetricComparison{Current: uploadUsers, Previous: previousUploadUsers},
			"submissions":         adminMetricComparison{Current: submissions, Previous: previousSubmissions},
			"pending_submissions": pendingSubmissions,
		},
		"trend":      mergeAdminDailyCounts(trendStart, trendEnd, dailyUsers, dailyTracks),
		"updated_at": now,
	})
}

func decorateDashboardStatistics(statistics *models.AdminDashboardStatistics) {
	if statistics == nil {
		return
	}
	statusLabels := map[string]string{"0": "已删除", "1": "公开", "2": "私密", "deleted": "已删除", "normal": "公开", "private": "私密", "unknown": "未知"}
	typeLabels := map[string]string{"hiking": "徒步", "running": "跑步", "climbing": "爬山", "riding": "骑行", "driving": "自驾", "unknown": "未知"}
	platformLabels := map[string]string{"android": "Android", "ios": "iOS", "unknown": "未知"}
	for index := range statistics.Content.Statuses {
		item := &statistics.Content.Statuses[index]
		item.Label = statusLabels[item.Key]
	}
	for index := range statistics.Content.Types {
		item := &statistics.Content.Types[index]
		item.Label = typeLabels[item.Key]
		for _, sport := range config.DefaultTrackTypeConfigs {
			if sport.Type == item.Key {
				item.ThemeColor = sport.ThemeColor
				break
			}
		}
		if item.Label == "" {
			item.Label = item.Key
		}
	}
	for index := range statistics.Content.Cities {
		item := &statistics.Content.Cities[index]
		if item.Key == "unknown" {
			item.Label = "未知城市"
		} else {
			item.Label = config.CityNameByCode(item.Key)
			if item.Label == "" {
				item.Label = "未知城市"
			}
		}
	}
	for index := range statistics.Feedback.Platforms {
		item := &statistics.Feedback.Platforms[index]
		item.Label = platformLabels[strings.ToLower(item.Key)]
		if item.Label == "" {
			item.Label = item.Key
		}
	}
	for index := range statistics.Feedback.Versions {
		item := &statistics.Feedback.Versions[index]
		item.Label = item.Key
	}
}

// ----- 轨迹投稿审核 -----

func (h *Handler) ListTrackSubmissions(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.trackSubmissionSvc == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "track submission service not configured"})
		return
	}
	userID, _ := strconv.ParseInt(strings.TrimSpace(string(c.Query("user_id"))), 10, 64)
	limit := parseAdminListLimit(string(c.Query("limit")))
	filter := models.TrackSubmissionListFilter{
		Status:     models.TrackSubmissionStatus(strings.TrimSpace(string(c.Query("status")))),
		Difficulty: strings.TrimSpace(string(c.Query("difficulty"))), RiskLevel: strings.TrimSpace(string(c.Query("risk_level"))),
		TrackType: strings.TrimSpace(string(c.Query("track_type"))), UserID: userID, Limit: limit + 1,
	}
	filter.OldestFirst = string(c.Query("sort")) == "oldest"
	if age := string(c.Query("age")); age != "" {
		now := time.Now().UTC()
		if filter.Status != models.TrackSubmissionStatusPending || age != "24_72h" && age != "over_72h" {
			c.JSON(http.StatusBadRequest, utils.H{"error": "待审核时长筛选无效"})
			return
		}
		filter.SubmittedBefore = now.Add(-72 * time.Hour)
		if age == "24_72h" {
			filter.SubmittedFrom = filter.SubmittedBefore
			filter.SubmittedBefore = now.Add(-24 * time.Hour)
		}
	}
	cursorAt, cursorID := string(c.Query("cursor_submitted_at")), string(c.Query("cursor_submission_id"))
	if cursorAt != "" || cursorID != "" {
		at, err := time.Parse(time.RFC3339Nano, cursorAt)
		if err != nil || at.IsZero() || cursorID == "" || len(cursorID) > 128 {
			c.JSON(http.StatusBadRequest, utils.H{"error": "投稿分页游标无效"})
			return
		}
		filter.CursorSubmittedAt, filter.CursorID = at, cursorID
	}
	items, err := h.trackSubmissionSvc.ListAdmin(ctx, filter)
	if err != nil {
		writeAdminTrackSubmissionError(c, err)
		return
	}
	data := utils.H{"has_more": len(items) > limit}
	if len(items) > limit {
		items = items[:limit]
		last := items[len(items)-1]
		data["next_cursor"] = utils.H{"submitted_at": last.SubmittedAt, "submission_id": last.SubmissionID}
	}
	for _, sub := range items {
		rewriteAdminSubmissionImages(sub)
	}
	data["items"], data["total"] = items, len(items)
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": h.adminSubmissionData(data)})
}

// Keep admin labels/icons aligned with the submission options and built-in sports.
func (h *Handler) adminSubmissionData(data utils.H) utils.H {
	data["options"] = h.trackSubmissionSvc.Options()
	types := make([]utils.H, 0, len(config.DefaultTrackTypeConfigs))
	for _, item := range config.DefaultTrackTypeConfigs {
		types = append(types, utils.H{"code": item.Type, "name": item.Name, "color": item.ThemeColor, "icon": item.IconFile})
	}
	data["track_types"] = types
	return data
}

func (h *Handler) GetTrackSubmission(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.trackSubmissionSvc == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "track submission service not configured"})
		return
	}
	selected, err := h.trackSubmissionSvc.GetAdmin(ctx, c.Param("submission_id"))
	if err != nil {
		writeAdminTrackSubmissionError(c, err)
		return
	}
	rewriteAdminSubmissionImages(selected)
	events, err := h.trackSubmissionSvc.Events(ctx, selected.SubmissionID)
	if err != nil {
		writeAdminTrackSubmissionError(c, err)
		return
	}
	var track *models.Track
	if h.trackRepo != nil {
		track, _ = h.trackRepo.FindByID(ctx, selected.TrackID)
		if track != nil {
			h.decorateAdminTrackAssetURLs(ctx, []*models.Track{track})
		}
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": h.adminSubmissionData(utils.H{"submission": selected, "track": track, "events": events})})
}

func (h *Handler) ReviewTrackSubmission(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.trackSubmissionSvc == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "track submission service not configured"})
		return
	}
	var body struct {
		Decision         string `json:"decision"`
		Reason           string `json:"reason"`
		ExpectedRevision int64  `json:"expected_revision"`
	}
	data, err := c.Body()
	if err != nil || json.Unmarshal(data, &body) != nil || body.ExpectedRevision <= 0 {
		c.JSON(http.StatusBadRequest, utils.H{"error": "invalid payload"})
		return
	}
	reviewer := "admin"
	if h.auth != nil {
		if session := h.auth.SessionFromRequest(c); session != nil && strings.TrimSpace(session.Username) != "" {
			reviewer = session.Username
		}
	}
	sub, err := h.trackSubmissionSvc.Review(ctx, c.Param("submission_id"), body.ExpectedRevision, strings.TrimSpace(body.Decision), reviewer, body.Reason)
	if err != nil {
		writeAdminTrackSubmissionError(c, err)
		return
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": sub})
}

func rewriteAdminSubmissionImages(sub *models.TrackSubmission) {
	if sub == nil {
		return
	}
	for _, image := range sub.Images {
		if image != nil {
			image.URL = rewriteAdminStaticURL(image.URL)
		}
	}
}

func writeAdminTrackSubmissionError(c *app.RequestContext, err error) {
	var invalid *service.InvalidArgumentError
	switch {
	case errors.As(err, &invalid):
		c.JSON(http.StatusBadRequest, utils.H{"error": err.Error()})
	case errors.Is(err, repository.ErrNotFound):
		c.JSON(http.StatusNotFound, utils.H{"error": "not found"})
	case errors.Is(err, repository.ErrAlreadyExists):
		c.JSON(http.StatusConflict, utils.H{"error": "submission revision conflict"})
	default:
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
	}
}

// ----- 发布列表 -----

// ListReleases 处理 GET /admin/api/releases
func (h *Handler) ListReleases(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.releaseSvc == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "release service not configured"})
		return
	}
	filter := models.AppReleaseListFilter{
		Platform: models.AppReleasePlatform(string(c.Query("platform"))),
		Status:   models.AppReleaseStatus(string(c.Query("status"))),
	}
	list, err := h.releaseSvc.List(ctx, filter)
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": utils.H{"items": list}})
}

// GetReleaseClientStatistics 处理 GET /admin/api/releases/client-statistics?days=7|30。
// 返回客户端活跃设备统计：版本/机型/系统版本分布与按日版本活跃趋势，
// 并结合最新发布版本给出渗透概况；平台固定为 Android（发布页只运营 Android）。
func (h *Handler) GetReleaseClientStatistics(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.releaseSvc == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "release service not configured"})
		return
	}
	days, _ := strconv.Atoi(string(c.Query("days")))
	result, err := h.releaseSvc.GetClientStatistics(ctx, models.AppReleasePlatformAndroid, days)
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": result})
}

// ----- 发布版本 -----

type publishReleaseBody struct {
	Platform                string `json:"platform"`
	VersionName             string `json:"version_name"`
	VersionCode             int64  `json:"version_code"`
	MinSupportedVersionCode int64  `json:"min_supported_version_code"`
	PackageURL              string `json:"package_url"`
	PackageSize             int64  `json:"package_size"`
	PackageMD5              string `json:"package_md5"`
	ReleaseNotes            string `json:"release_notes"`
	ForceUpdate             bool   `json:"force_update"`
	Status                  string `json:"status"`
}

// PublishRelease 处理 POST /admin/api/releases
func (h *Handler) PublishRelease(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.releaseSvc == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "release service not configured"})
		return
	}
	var body publishReleaseBody
	data, err := c.Body()
	if err != nil || json.Unmarshal(data, &body) != nil {
		c.JSON(http.StatusBadRequest, utils.H{"error": "invalid payload"})
		return
	}

	sess := h.auth.SessionFromRequest(c)
	operatorName := ""
	if sess != nil {
		operatorName = sess.Username
	}

	in := service.PublishReleaseInput{
		Platform:                models.AppReleasePlatform(body.Platform),
		VersionName:             body.VersionName,
		VersionCode:             body.VersionCode,
		MinSupportedVersionCode: body.MinSupportedVersionCode,
		PackageURL:              body.PackageURL,
		PackageSize:             body.PackageSize,
		PackageMD5:              body.PackageMD5,
		ReleaseNotes:            body.ReleaseNotes,
		ForceUpdate:             body.ForceUpdate,
		Status:                  models.AppReleaseStatus(body.Status),
		OperatorName:            operatorName,
	}
	rel, err := h.releaseSvc.Publish(ctx, in)
	if err != nil {
		var iae *service.InvalidArgumentError
		if errors.As(err, &iae) {
			c.JSON(http.StatusBadRequest, utils.H{"error": iae.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": rel})
}

type upgradePolicyFields struct {
	MinSupportedVersionCode *int64 `json:"min_supported_version_code"`
	ForceUpdate             *bool  `json:"force_update"`
}

func (h *Handler) UpdateCurrentReleasePolicy(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.releaseSvc == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "release service not configured"})
		return
	}
	versionCode, err := strconv.ParseInt(c.Param("version_code"), 10, 64)
	if err != nil || versionCode <= 0 {
		c.JSON(http.StatusBadRequest, utils.H{"error": "当前下发的构建号无效"})
		return
	}
	var body struct {
		Expected upgradePolicyFields `json:"expected"`
		Policy   upgradePolicyFields `json:"policy"`
	}
	data, err := c.Body()
	if err != nil || json.Unmarshal(data, &body) != nil ||
		body.Expected.MinSupportedVersionCode == nil || body.Expected.ForceUpdate == nil ||
		body.Policy.MinSupportedVersionCode == nil || body.Policy.ForceUpdate == nil {
		c.JSON(http.StatusBadRequest, utils.H{"error": "请提交原升级策略和新的最低支持构建号、强制更新开关"})
		return
	}
	release, err := h.releaseSvc.UpdateCurrentAndroidPolicy(ctx, models.AppReleasePolicyUpdate{
		VersionCode: versionCode,
		Expected: models.AppReleaseUpgradePolicy{
			MinSupportedVersionCode: *body.Expected.MinSupportedVersionCode,
			ForceUpdate:             *body.Expected.ForceUpdate,
		},
		Policy: models.AppReleaseUpgradePolicy{
			MinSupportedVersionCode: *body.Policy.MinSupportedVersionCode,
			ForceUpdate:             *body.Policy.ForceUpdate,
		},
	})
	var invalid *service.InvalidArgumentError
	switch {
	case err == nil:
		c.JSON(http.StatusOK, utils.H{"code": 0, "data": release})
	case errors.As(err, &invalid):
		c.JSON(http.StatusBadRequest, utils.H{"error": invalid.Error()})
	case errors.Is(err, repository.ErrConflict):
		c.JSON(http.StatusConflict, utils.H{"error": "当前下发版本或升级策略已变化，请按最新记录重新核对"})
	default:
		log.Printf("update current release policy failed: version_code=%d err=%v", versionCode, err)
		c.JSON(http.StatusInternalServerError, utils.H{"error": "升级策略保存失败，请重试"})
	}
}

// DeleteRelease 处理 DELETE /admin/api/releases/:id
//
// 删除发布记录的同时尽力删除本机静态目录中的安装包文件；
// 独立留存的 changelog（app_release_changelogs）不受删除影响。
func (h *Handler) DeleteRelease(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.releaseSvc == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "release service not configured"})
		return
	}
	idStr := c.Param("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, utils.H{"error": "invalid id"})
		return
	}
	release, err := h.releaseSvc.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			c.JSON(http.StatusNotFound, utils.H{"error": "not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	if err := h.releaseSvc.Delete(ctx, id); err != nil {
		var iae *service.InvalidArgumentError
		if errors.As(err, &iae) {
			c.JSON(http.StatusBadRequest, utils.H{"error": iae.Error()})
			return
		}
		if errors.Is(err, repository.ErrNotFound) {
			c.JSON(http.StatusNotFound, utils.H{"error": "not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	h.removeLocalReleasePackage(release.PackageURL)
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": utils.H{"status": "ok"}})
}

// removeLocalReleasePackage 尽力删除落在本机静态目录的发布包；远端 URL 或删除失败仅记日志。
func (h *Handler) removeLocalReleasePackage(packageURL string) {
	const prefix = "/api/v1/static/release/"
	if h == nil || h.staticRoot == "" || !strings.HasPrefix(packageURL, prefix) {
		return
	}
	fileName := strings.TrimPrefix(packageURL, prefix)
	if fileName == "" || strings.Contains(fileName, "..") {
		return
	}
	path := filepath.Join(h.staticRoot, "release", fileName)
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		log.Printf("remove release package failed: %s err=%v", path, err)
	}
}

// ListReleaseChangelogs 处理 GET /admin/api/releases/changelogs?platform=android
//
// 返回独立留存的版本更新日志，发布记录删除后仍可查询。
func (h *Handler) ListReleaseChangelogs(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.releaseSvc == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "release service not configured"})
		return
	}
	platform := models.AppReleasePlatform(string(c.Query("platform")))
	if platform == "" {
		platform = models.AppReleasePlatformAndroid
	}
	items, err := h.releaseSvc.ListChangelogs(ctx, platform)
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": utils.H{"items": items}})
}

// GetAdminUserStatistics returns profile distributions and each user's current city.
func (h *Handler) GetAdminUserStatistics(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.dashboardStatsRepo == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "user statistics not configured"})
		return
	}
	statistics, err := h.dashboardStatsRepo.GetAdminUserDistributionStatistics(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	if err := h.resolveUserCityStatistics(ctx, statistics); err != nil {
		c.JSON(http.StatusServiceUnavailable, utils.H{"error": "用户城市归属暂不可用，请重试"})
		return
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": statistics})
}

// GetAdminCompanionStatistics returns period-based session operations metrics.
func (h *Handler) GetAdminCompanionStatistics(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.dashboardStatsRepo == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "companion statistics not configured"})
		return
	}
	now := time.Now().In(time.FixedZone("Asia/Shanghai", 8*60*60))
	start, previousStart, previousEnd, _, period := dashboardPeriodBounds(now, strings.TrimSpace(string(c.Query("period"))))
	statistics, err := h.dashboardStatsRepo.GetAdminCompanionStatistics(ctx, models.AdminDashboardQuery{
		Start: start, End: now, PreviousStart: previousStart, PreviousEnd: previousEnd, Now: now,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": utils.H{"period": period, "stats": statistics, "updated_at": now}})
}

// ----- 上传凭证 -----

// maxUploadPackageSize 管理后台上传安装包的大小上限：500 MiB。
// APK/IPA 不常超过此值；上限用于防止误操作把大文件打满磁盘。
const maxUploadPackageSize int64 = 500 * 1024 * 1024

// UploadPackage 处理 POST /admin/api/releases/upload-package
//
// 接收 multipart/form-data：
//   - file:     安装包文件（必填）
//   - platform: android / ios（必填）
//
// 成功后把文件写入 <staticRoot>/release/<platform>/<ts>-<safe_name>，
// 返回 { url, size, filename }，其中 url 形如
// "/api/v1/static/release/<platform>/<filename>"，前端填入 package_url 字段即可。
func (h *Handler) UploadPackage(ctx context.Context, c *app.RequestContext) {
	if h == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "admin not configured"})
		return
	}
	if strings.TrimSpace(h.staticRoot) == "" {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "static root not configured"})
		return
	}

	platform := strings.ToLower(strings.TrimSpace(string(c.FormValue("platform"))))
	if platform != string(models.AppReleasePlatformAndroid) && platform != string(models.AppReleasePlatformIOS) {
		c.JSON(http.StatusBadRequest, utils.H{"error": "platform must be android or ios"})
		return
	}

	fileHeader, err := c.FormFile("file")
	if err != nil || fileHeader == nil {
		c.JSON(http.StatusBadRequest, utils.H{"error": "file is required"})
		return
	}
	if fileHeader.Size <= 0 {
		c.JSON(http.StatusBadRequest, utils.H{"error": "empty file"})
		return
	}
	if fileHeader.Size > maxUploadPackageSize {
		c.JSON(http.StatusRequestEntityTooLarge, utils.H{
			"error": fmt.Sprintf("file too large: %d bytes, max %d", fileHeader.Size, maxUploadPackageSize),
		})
		return
	}
	extension := strings.ToLower(filepath.Ext(fileHeader.Filename))
	if (platform == string(models.AppReleasePlatformAndroid) && extension != ".apk") ||
		(platform == string(models.AppReleasePlatformIOS) && extension != ".ipa") {
		c.JSON(http.StatusBadRequest, utils.H{"error": "file extension does not match platform"})
		return
	}

	safeName := sanitizeFileName(fileHeader.Filename)
	if safeName == "" {
		safeName = "app"
	}
	finalName := fmt.Sprintf("%d-%s", time.Now().UnixMilli(), safeName)

	dstDir := filepath.Join(h.staticRoot, "release", platform)
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "mkdir failed: " + err.Error()})
		return
	}
	dstPath := filepath.Join(dstDir, finalName)

	src, err := fileHeader.Open()
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "open upload failed: " + err.Error()})
		return
	}
	defer func() { _ = src.Close() }()

	dst, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "create file failed: " + err.Error()})
		return
	}
	md5Hash := md5.New()
	written, copyErr := io.Copy(io.MultiWriter(dst, md5Hash), src)
	closeErr := dst.Close()
	if copyErr != nil {
		_ = os.Remove(dstPath)
		c.JSON(http.StatusInternalServerError, utils.H{"error": "write file failed: " + copyErr.Error()})
		return
	}
	if closeErr != nil {
		_ = os.Remove(dstPath)
		c.JSON(http.StatusInternalServerError, utils.H{"error": "close file failed: " + closeErr.Error()})
		return
	}

	publicURL := "/api/v1/static/release/" + platform + "/" + finalName
	metadata, metadataErr := readPackageMetadata(dstPath, platform)
	if metadataErr != nil {
		_ = os.Remove(dstPath)
		c.JSON(http.StatusBadRequest, utils.H{"error": "cannot read app metadata: " + metadataErr.Error()})
		return
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": utils.H{
		"url": publicURL, "size": written, "filename": finalName,
		"md5": hex.EncodeToString(md5Hash.Sum(nil)), "version_name": metadata.VersionName,
		"version_code": metadata.VersionCode, "package_name": metadata.PackageName,
	}})
}

type packageMetadata struct {
	VersionName string
	VersionCode int64
	PackageName string
}

func readPackageMetadata(filename, platform string) (packageMetadata, error) {
	if platform == string(models.AppReleasePlatformAndroid) {
		bundle, err := apk.OpenFile(filename)
		if err != nil {
			return packageMetadata{}, err
		}
		defer bundle.Close()
		manifest := bundle.Manifest()
		versionName, err := manifest.VersionName.String()
		if err != nil {
			return packageMetadata{}, err
		}
		packageName, err := manifest.Package.String()
		if err != nil {
			return packageMetadata{}, err
		}
		versionCode, err := manifest.VersionCode.Int32()
		if err != nil {
			return packageMetadata{}, err
		}
		return packageMetadata{VersionName: versionName, VersionCode: int64(versionCode), PackageName: packageName}, nil
	}
	archive, err := zip.OpenReader(filename)
	if err != nil {
		return packageMetadata{}, err
	}
	defer archive.Close()
	for _, file := range archive.File {
		if !strings.HasPrefix(file.Name, "Payload/") || strings.Count(file.Name, "/") != 3 || !strings.HasSuffix(file.Name, ".app/Info.plist") {
			continue
		}
		reader, err := file.Open()
		if err != nil {
			return packageMetadata{}, err
		}
		data, readErr := io.ReadAll(io.LimitReader(reader, 8<<20))
		_ = reader.Close()
		if readErr != nil {
			return packageMetadata{}, readErr
		}
		var info map[string]interface{}
		if _, err := plist.Unmarshal(data, &info); err != nil {
			return packageMetadata{}, err
		}
		result := packageMetadata{VersionName: packageString(info["CFBundleShortVersionString"]), PackageName: packageString(info["CFBundleIdentifier"])}
		result.VersionCode, _ = strconv.ParseInt(packageString(info["CFBundleVersion"]), 10, 64)
		return result, nil
	}
	return packageMetadata{}, errors.New("Payload/*.app/Info.plist not found")
}

func packageString(value interface{}) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}

// sanitizeFileName 把上传文件名里可能导致路径穿越/乱码的字符替换成下划线，
// 仅保留 [A-Za-z0-9._-]，其他一律替换。
func sanitizeFileName(name string) string {
	name = filepath.Base(name)
	// 去掉前导 '.'，防止被当作隐藏文件
	name = strings.TrimLeft(name, ".")
	var b strings.Builder
	b.Grow(len(name))
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z',
			r >= 'A' && r <= 'Z',
			r >= '0' && r <= '9',
			r == '.' || r == '_' || r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	return b.String()
}

// ----- 用户管理 -----

// adminListLimit 是管理后台列表接口的默认/最大每页条数。
const (
	adminListDefaultLimit = 20
	adminListMaxLimit     = 100
)

// parseAdminListLimit 解析管理后台 list 接口的 limit query。
func parseAdminListLimit(raw string) int {
	if strings.TrimSpace(raw) == "" {
		return adminListDefaultLimit
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v <= 0 {
		return adminListDefaultLimit
	}
	if v > adminListMaxLimit {
		return adminListMaxLimit
	}
	return v
}

func parseAdminOptionalBool(raw string) (*bool, bool) {
	switch strings.TrimSpace(raw) {
	case "":
		return nil, true
	case "true":
		value := true
		return &value, true
	case "false":
		value := false
		return &value, true
	default:
		return nil, false
	}
}

// ListUsers 处理 GET /admin/api/users，所有筛选均参与仓储分页与总数统计。
func (h *Handler) ListUsers(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.userRepo == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "user repository not configured"})
		return
	}
	limit := parseAdminListLimit(string(c.Query("limit")))
	filter := repository.AdminUserListFilter{
		Title:        strings.TrimSpace(string(c.Query("title"))),
		ProvinceCode: strings.TrimSpace(string(c.Query("province_code"))),
		CityCode:     strings.TrimSpace(string(c.Query("city_code"))),
		Gender:       strings.TrimSpace(string(c.Query("gender"))),
		ZodiacSign:   strings.TrimSpace(string(c.Query("zodiac_sign"))),
	}
	if utf8.RuneCountInString(filter.Title) > 128 {
		c.JSON(http.StatusBadRequest, utils.H{"error": "title exceeds 128 characters"})
		return
	}
	if len(filter.CityCode) > 32 || len(filter.ProvinceCode) > 32 {
		c.JSON(http.StatusBadRequest, utils.H{"error": "invalid city_code"})
		return
	}
	if filter.Gender != "" && filter.Gender != "male" && filter.Gender != "female" && filter.Gender != "unknown" {
		c.JSON(http.StatusBadRequest, utils.H{"error": "invalid gender"})
		return
	}
	validZodiacs := map[string]bool{
		"": true, "capricorn": true, "aquarius": true, "pisces": true, "aries": true,
		"taurus": true, "gemini": true, "cancer": true, "leo": true, "virgo": true,
		"libra": true, "scorpio": true, "sagittarius": true,
	}
	if !validZodiacs[filter.ZodiacSign] {
		c.JSON(http.StatusBadRequest, utils.H{"error": "invalid zodiac_sign"})
		return
	}
	levelOptions := service.UserLevelOptions()
	selectedLevel := 0
	if raw := strings.TrimSpace(string(c.Query("level"))); raw != "" {
		value, err := strconv.Atoi(raw)
		valid := false
		for _, option := range levelOptions {
			valid = valid || option.Level == value
		}
		if err != nil || !valid {
			c.JSON(http.StatusBadRequest, utils.H{"error": "invalid level"})
			return
		}
		selectedLevel = value
	}
	var ok bool
	filter.IsInternal, ok = parseAdminOptionalBool(string(c.Query("is_internal")))
	if !ok {
		c.JSON(http.StatusBadRequest, utils.H{"error": "invalid is_internal"})
		return
	}
	filter.Restricted, ok = parseAdminOptionalBool(string(c.Query("restricted")))
	if !ok {
		c.JSON(http.StatusBadRequest, utils.H{"error": "invalid restricted"})
		return
	}
	var cursor *models.UserListCursor
	if rawAt := strings.TrimSpace(string(c.Query("cursor_created_at"))); rawAt != "" {
		t, err := time.Parse(time.RFC3339Nano, rawAt)
		if err != nil {
			c.JSON(http.StatusBadRequest, utils.H{"error": "invalid cursor_created_at"})
			return
		}
		idStr := strings.TrimSpace(string(c.Query("cursor_id")))
		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil || id <= 0 {
			c.JSON(http.StatusBadRequest, utils.H{"error": "invalid cursor_id"})
			return
		}
		cursor = &models.UserListCursor{CreatedAt: t, ID: id}
	}
	search, ok := h.userRepo.(repository.AdminUserListFilterRepository)
	if !ok {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "user list filters not configured"})
		return
	}
	levels := map[int64]models.AchievementLevel{}
	if selectedLevel > 0 {
		var levelErr error
		levels, levelErr = h.userSvc.GetAllUserLevels(ctx)
		if levelErr != nil {
			c.JSON(http.StatusServiceUnavailable, utils.H{"error": "用户等级暂不可用，请稍后重试"})
			return
		}
		// Base-level users may have no tracks, so exclude only users above base.
		filter.UserIDs = make([]int64, 0)
		filter.ExcludeUserIDs = selectedLevel == levelOptions[0].Level
		for id, level := range levels {
			if filter.ExcludeUserIDs && level.Level != selectedLevel || !filter.ExcludeUserIDs && level.Level == selectedLevel {
				filter.UserIDs = append(filter.UserIDs, id)
			}
		}
	}
	items, total, err := search.ListAdminUsers(ctx, filter, cursor, limit+1)
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	userIDs := make([]int64, 0, len(items))
	for _, u := range items {
		userIDs = append(userIDs, u.ID)
	}
	activityStats := h.adminUserActivityStats(ctx, userIDs)
	if selectedLevel == levelOptions[0].Level {
		for _, id := range userIDs {
			if _, found := levels[id]; !found {
				levels[id] = levelOptions[0]
			}
		}
	}
	if selectedLevel == 0 && h.userSvc != nil && len(userIDs) > 0 {
		if values, levelErr := h.userSvc.GetUserLevels(ctx, userIDs); levelErr == nil {
			levels = values
		} else {
			log.Printf("admin user list levels unavailable")
		}
	}
	var followers map[int64]int64
	if h.userSvc != nil && len(userIDs) > 0 {
		followers, err = h.userSvc.GetUserFollowerCounts(ctx, userIDs)
		if err != nil {
			log.Printf("admin user list follower counts unavailable")
			followers = nil
		}
	}
	// 与业务接口口径保持一致：把 OSS 上的 avatar_url 改写为服务器本地缓存地址
	// （/api/v1/static/avatars/...），未配置头像的用户回退到默认头像。
	h.decorateAdminUserAvatars(ctx, items)
	rows := make([]utils.H, 0, len(items))
	for _, u := range items {
		var lastActiveAt interface{}
		var lastActiveAppVersion *string
		var activeDays7D interface{}
		if stats, ok := activityStats[u.ID]; ok {
			lastActiveAt = stats.LastActiveAt
			lastActiveAppVersion = adminUserActivityVersion(stats)
			activeDays7D = stats.ActiveDays7D
		}
		row := utils.H{
			"id":                      strconv.FormatInt(u.ID, 10),
			"nickname":                u.Nickname,
			"avatar_url":              u.AvatarURL,
			"gender":                  u.Gender,
			"province_name":           u.ProvinceName,
			"city_name":               u.CityName,
			"is_internal":             u.IsInternal,
			"phone":                   u.Phone,
			"created_at":              u.CreatedAt,
			"last_active_at":          lastActiveAt,
			"last_active_app_version": lastActiveAppVersion,
			"active_days_7d":          activeDays7D,
		}
		row["level"] = nil
		if level, ok := levels[u.ID]; ok {
			row["level"] = level.Level
		}
		row["follower_count"] = nil
		if followers != nil {
			row["follower_count"] = followers[u.ID]
		}
		rows = append(rows, row)
	}
	resp := utils.H{
		"items":         rows,
		"total":         total,
		"has_more":      hasMore,
		"level_options": levelOptions,
	}
	if hasMore {
		last := items[len(items)-1]
		resp["next_cursor"] = utils.H{
			"created_at": last.CreatedAt.Format(time.RFC3339Nano),
			"id":         strconv.FormatInt(last.ID, 10),
		}
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": resp})
}

type adminAccountRestrictionBody struct {
	Reason    string `json:"reason"`
	ExpiresAt string `json:"expires_at"`
}

func adminAccountRestriction(item *models.AccountRestriction) any {
	return struct {
		*models.AccountRestriction
		ID     string `json:"id"`
		UserID string `json:"user_id"`
	}{item, strconv.FormatInt(item.ID, 10), strconv.FormatInt(item.UserID, 10)}
}

func (h *Handler) CreateAccountRestriction(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.restrictionSvc == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "account restriction service not configured"})
		return
	}
	userID, ok := parseAdminUserID(c)
	if !ok {
		return
	}
	var body adminAccountRestrictionBody
	data, err := c.Body()
	if err != nil || json.Unmarshal(data, &body) != nil {
		c.JSON(http.StatusBadRequest, utils.H{"error": "invalid payload"})
		return
	}
	var expiresAt *time.Time
	if strings.TrimSpace(body.ExpiresAt) != "" {
		parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(body.ExpiresAt))
		if err != nil {
			c.JSON(http.StatusBadRequest, utils.H{"error": "expires_at must be RFC3339"})
			return
		}
		expiresAt = &parsed
	}
	item, err := h.restrictionSvc.Create(ctx, service.CreateAccountRestrictionInput{
		UserID:    userID,
		Reason:    body.Reason,
		Operator:  h.adminOperator(c),
		ExpiresAt: expiresAt,
	})
	if err != nil {
		var iae *service.InvalidArgumentError
		if errors.As(err, &iae) {
			c.JSON(http.StatusBadRequest, utils.H{"error": iae.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": adminAccountRestriction(item)})
}

func (h *Handler) GetCurrentAccountRestriction(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.restrictionSvc == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "account restriction service not configured"})
		return
	}
	userID, ok := parseAdminUserID(c)
	if !ok {
		return
	}
	item, err := h.restrictionSvc.FindActive(ctx, userID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			c.JSON(http.StatusNotFound, utils.H{"error": "account restriction not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": adminAccountRestriction(item)})
}

func (h *Handler) RevokeCurrentAccountRestriction(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.restrictionSvc == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "account restriction service not configured"})
		return
	}
	userID, ok := parseAdminUserID(c)
	if !ok {
		return
	}
	restrictionID, err := strconv.ParseInt(string(c.Query("restriction_id")), 10, 64)
	if err != nil || restrictionID <= 0 {
		c.JSON(http.StatusBadRequest, utils.H{"error": "请先读取要解除的限制"})
		return
	}
	count, err := h.restrictionSvc.RevokeByID(ctx, userID, restrictionID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	if count == 0 {
		c.JSON(http.StatusConflict, utils.H{"error": "限制状态已变更，请核对后重新操作"})
		return
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": utils.H{"revoked_count": count}})
}

func parseAdminUserID(c *app.RequestContext) (int64, bool) {
	userID, err := strconv.ParseInt(strings.TrimSpace(c.Param("user_id")), 10, 64)
	if err != nil || userID <= 0 {
		c.JSON(http.StatusBadRequest, utils.H{"error": "invalid user_id"})
		return 0, false
	}
	return userID, true
}

func (h *Handler) adminOperator(c *app.RequestContext) string {
	if h != nil && h.auth != nil {
		if sess := h.auth.SessionFromRequest(c); sess != nil && strings.TrimSpace(sess.Username) != "" {
			return sess.Username
		}
	}
	return "admin"
}

// ----- 轨迹管理 -----

// ListTracks 处理 GET /admin/api/tracks
//
// query：
//   - q:                 轨迹标题或编号的关键词；
//   - cursor_start_time: RFC3339 时间，上一页最后一条的 start_time；
//   - cursor_id:         上一页最后一条轨迹 ID；
//   - limit:             每页条数（默认 20，最大 100）。
func (h *Handler) ListTracks(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.trackRepo == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "track repository not configured"})
		return
	}
	limit := parseAdminListLimit(string(c.Query("limit")))
	title := strings.TrimSpace(string(c.Query("title")))
	keyword := strings.TrimSpace(string(c.Query("q")))
	trackType := strings.TrimSpace(string(c.Query("track_type")))
	trackTypes := make([]utils.H, 0, len(config.DefaultTrackTypeConfigs))
	validType := trackType == ""
	for _, item := range config.DefaultTrackTypeConfigs {
		trackTypes = append(trackTypes, utils.H{"code": item.Type, "name": item.Name})
		if item.Type == trackType {
			validType = true
		}
	}
	if !validType {
		c.JSON(http.StatusBadRequest, utils.H{"error": "invalid track_type"})
		return
	}
	userName := strings.TrimSpace(string(c.Query("user_name")))
	cityCode := strings.TrimSpace(string(c.Query("city_code")))
	statusRaw := strings.TrimSpace(string(c.Query("status")))
	var isFeatured *bool
	if raw := strings.TrimSpace(string(c.Query("is_featured"))); raw != "" {
		if raw != "1" && raw != "0" {
			c.JSON(http.StatusBadRequest, utils.H{"error": "invalid is_featured"})
			return
		}
		value := raw == "1"
		isFeatured = &value
	}
	missing := strings.TrimSpace(string(c.Query("missing")))
	if !repository.ValidAdminTrackMissingFilter(missing) {
		c.JSON(http.StatusBadRequest, utils.H{"error": "invalid missing field filter"})
		return
	}
	if utf8.RuneCountInString(title) > 128 {
		c.JSON(http.StatusBadRequest, utils.H{"error": "title exceeds 128 characters"})
		return
	}
	if utf8.RuneCountInString(keyword) > 128 {
		c.JSON(http.StatusBadRequest, utils.H{"error": "q exceeds 128 characters"})
		return
	}
	if utf8.RuneCountInString(userName) > 128 {
		c.JSON(http.StatusBadRequest, utils.H{"error": "user_name exceeds 128 characters"})
		return
	}
	var status *models.TrackStatus
	if statusRaw != "" {
		parsed, parseErr := strconv.Atoi(statusRaw)
		if parseErr != nil || (models.TrackStatus(parsed) != models.TrackStatusNormal && models.TrackStatus(parsed) != models.TrackStatusPrivate && models.TrackStatus(parsed) != models.TrackStatusDeleted) {
			c.JSON(http.StatusBadRequest, utils.H{"error": "invalid status"})
			return
		}
		value := models.TrackStatus(parsed)
		status = &value
	}
	provinceCode := strings.TrimSpace(string(c.Query("province_code")))
	var cursor *models.TrackListCursor
	if rawAt := strings.TrimSpace(string(c.Query("cursor_start_time"))); rawAt != "" {
		t, err := time.Parse(time.RFC3339Nano, rawAt)
		if err != nil {
			c.JSON(http.StatusBadRequest, utils.H{"error": "invalid cursor_start_time"})
			return
		}
		id := strings.TrimSpace(string(c.Query("cursor_id")))
		if id == "" {
			c.JSON(http.StatusBadRequest, utils.H{"error": "invalid cursor_id"})
			return
		}
		cursor = &models.TrackListCursor{StartTime: t, ID: id}
	}
	var matchedUserIDs []int64
	if userName != "" {
		search, ok := h.userRepo.(repository.AdminUserListFilterRepository)
		if !ok {
			c.JSON(http.StatusInternalServerError, utils.H{"error": "user name search not configured"})
			return
		}
		matchedUserIDs = make([]int64, 0)
		var userCursor *models.UserListCursor
		for {
			matchedUsers, _, searchErr := search.ListAdminUsers(ctx, repository.AdminUserListFilter{Title: userName}, userCursor, 100)
			if searchErr != nil {
				c.JSON(http.StatusInternalServerError, utils.H{"error": searchErr.Error()})
				return
			}
			for _, user := range matchedUsers {
				if user != nil {
					matchedUserIDs = append(matchedUserIDs, user.ID)
				}
			}
			if len(matchedUsers) < 100 {
				break
			}
			last := matchedUsers[len(matchedUsers)-1]
			userCursor = &models.UserListCursor{CreatedAt: last.CreatedAt, ID: last.ID}
		}
	}
	trackSearch, ok := h.trackRepo.(repository.AdminTrackListFilterRepository)
	if !ok {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "track list filters not configured"})
		return
	}
	filter := repository.AdminTrackListFilter{Title: title, Keyword: keyword, TrackType: trackType, CityCode: cityCode, Status: status, IsFeatured: isFeatured, UserIDs: matchedUserIDs, Missing: missing}
	if cityCode == "" && provinceCode != "" {
		filter.CityCodes = adminCityCodesOfProvince(provinceCode)
	}
	candidateCountsUnavailable := false
	if h.trackPlaceSvc != nil {
		candidateIDs, err := h.trackPlaceSvc.PendingPlaceCandidateTrackIDs(ctx)
		if err != nil {
			if missing == "any" || missing == "place_candidate" {
				h.trackPlaceServiceError(c, err)
				return
			}
			candidateCountsUnavailable = true
		} else {
			filter.PlaceCandidateTrackIDs = candidateIDs
		}
	}
	if userName == "" {
		filter.UserIDs = nil
	}
	items, total, err := trackSearch.ListAdminTracks(ctx, filter, cursor, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	missingCounts, missingCountsErr := trackSearch.CountAdminTrackMissing(ctx, filter)
	if missingCountsErr != nil {
		log.Printf("admin track missing counts unavailable: %v", missingCountsErr)
	}
	if candidateCountsUnavailable {
		delete(missingCounts, "place_candidate")
	}
	if h.trackSvc != nil {
		if err := h.trackSvc.FillAdminTrackLabels(ctx, items); err != nil {
			c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
			return
		}
	}
	h.decorateAdminTrackAssetURLs(ctx, items)
	userIDs := make([]int64, 0, len(items))
	seenUsers := make(map[int64]struct{}, len(items))
	for _, item := range items {
		if item == nil || item.UserID <= 0 {
			continue
		}
		if _, ok := seenUsers[item.UserID]; ok {
			continue
		}
		seenUsers[item.UserID] = struct{}{}
		userIDs = append(userIDs, item.UserID)
	}
	users := map[int64]*models.User{}
	if h.userRepo != nil && len(userIDs) > 0 {
		if found, findErr := h.userRepo.FindByIDs(ctx, userIDs); findErr == nil && found != nil {
			users = found
		}
	}
	type adminTrackListItem struct {
		*models.Track
		UserName  string `json:"user_name"`
		AvatarURL string `json:"avatar_url"`
		CityName  string `json:"city_name"`
	}
	authors := make([]*models.User, 0, len(users))
	for _, userID := range userIDs {
		authors = append(authors, users[userID])
	}
	h.decorateAdminUserAvatars(ctx, authors)
	listItems := make([]adminTrackListItem, 0, len(items))
	for _, item := range items {
		if item == nil {
			continue
		}
		userName := "未知用户"
		avatarURL := ""
		if user := users[item.UserID]; user != nil {
			if strings.TrimSpace(user.Nickname) != "" {
				userName = user.Nickname
			}
			avatarURL = rewriteAdminStaticURL(user.AvatarURL)
		}
		listItems = append(listItems, adminTrackListItem{Track: item, UserName: userName, AvatarURL: avatarURL,
			CityName: config.CityNameByCode(config.CanonicalCityCode(item.CityCode))})
	}
	resp := utils.H{
		"items":                      listItems,
		"total":                      total,
		"has_more":                   len(items) == limit,
		"track_types":                trackTypes,
		"missing_counts":             missingCounts,
		"missing_counts_unavailable": missingCountsErr != nil || candidateCountsUnavailable,
	}
	if len(items) == limit {
		last := items[len(items)-1]
		resp["next_cursor"] = utils.H{
			"start_time": last.StartTime.Format(time.RFC3339Nano),
			"id":         last.ID,
		}
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": resp})
}

// ListAdminCities returns city names from the persisted region catalog.
func (h *Handler) ListAdminCities(ctx context.Context, c *app.RequestContext) {
	if h.regionSvc == nil {
		c.JSON(http.StatusServiceUnavailable, utils.H{"error": "region catalog unavailable"})
		return
	}
	if _, err := h.regionSvc.Read(ctx); err != nil {
		c.JSON(http.StatusServiceUnavailable, utils.H{"error": "region catalog unavailable"})
		return
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": config.CityOptions()})
}

// GetTrack returns the persisted track fields without rewriting asset URLs.
// 响应额外附带 primary_scenic_spot（已确认/自动归属的主景点）与 geo（地图索引简化轨迹线，GCJ02）。
func (h *Handler) GetTrack(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.trackRepo == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "track repository not configured"})
		return
	}
	trackID := strings.TrimSpace(c.Param("track_id"))
	if trackID == "" {
		c.JSON(http.StatusBadRequest, utils.H{"error": "track_id is required"})
		return
	}
	track, err := h.trackRepo.FindByID(ctx, trackID)
	if err != nil {
		handleAdminRepoError(c, err)
		return
	}
	// 固定五组独立只读查询并行，不在 goroutine 中访问 RequestContext 或共享响应 map。
	trackCopy := *track
	track = &trackCopy
	userName := "未知用户"
	var avatarURL string
	primarySpot := track.PrimaryScenicSpot
	submission := track.Submission
	var spotID string
	var spotIDReady bool
	var labelGeneration interface{}
	var labelGenerationReady bool
	var geoIndex *models.TrackGeoIndex
	var placeRecognitionStatus string
	var reads sync.WaitGroup
	read := func(fn func()) {
		reads.Add(1)
		go func() { defer reads.Done(); fn() }()
	}
	read(func() {
		if h.scenicSpotSvc != nil {
			spot, link, err := h.scenicSpotSvc.PrimarySpotAssignment(ctx, track.ID)
			if err == nil {
				spotIDReady = true
				if link != nil {
					spotID, primarySpot = link.SpotID, spot
					return
				}
			}
		}
		// 目录尚无关联时保留旧识别记录回退。
		if h.trackPlaceSvc != nil {
			if spots, err := h.trackPlaceSvc.PrimaryScenicSpots(ctx, []string{track.ID}); err == nil {
				primarySpot = spots[track.ID]
			}
		}
	})
	read(func() {
		if h.userRepo != nil {
			if owner, err := h.userRepo.FindByID(ctx, track.UserID); err == nil && owner != nil {
				if strings.TrimSpace(owner.Nickname) != "" {
					userName = owner.Nickname
				}
				avatarURL = rewriteAdminStaticURL(h.userSvc.LocalAvatarURL(owner))
			}
		}
	})
	read(func() {
		if h.trackSubmissionSvc != nil {
			if sub, err := h.trackSubmissionSvc.PublicForTrack(ctx, track.ID); err == nil {
				submission = sub
			}
		}
	})
	read(func() {
		if status, err := h.trackNarrativeSvc.AdminStatus(ctx, track.ID); err == nil {
			labelGeneration, labelGenerationReady = status, true
		}
	})
	read(func() {
		if h.trackMapRepo != nil {
			index, err := h.trackMapRepo.FindTrackGeoIndex(ctx, track.ID)
			if err == nil {
				geoIndex = index
			} else if !errors.Is(err, repository.ErrNotFound) {
				// A failed read is unknown, rather than a queued/no-result state.
				return
			}
		}
		if status, err := h.trackPlaceSvc.AdminRecognitionStatus(ctx, track.ID, geoIndex); err == nil {
			placeRecognitionStatus = status
		}
	})
	reads.Wait()
	track.PrimaryScenicSpot, track.Submission = primarySpot, submission
	track.Labels = service.TrackDisplayLabels(track)
	data := utils.H{"track": track, "user_id_text": strconv.FormatInt(track.UserID, 10), "user_name": userName, "avatar_url": avatarURL}
	data["city_name"] = config.CityNameByCode(config.CanonicalCityCode(track.CityCode))
	if spotIDReady {
		data["scenic_spot_id"] = spotID
	}
	if labelGenerationReady {
		data["label_generation"] = labelGeneration
	}
	if placeRecognitionStatus != "" {
		data["place_recognition_status"] = placeRecognitionStatus
	}
	if geoIndex != nil && geoIndex.SimplifiedPolylineJSON != "" {
		data["geo"] = utils.H{
			"simplified_polyline": json.RawMessage(geoIndex.SimplifiedPolylineJSON),
			"coordinate_system":   geoIndex.CoordinateSystem,
			"start_lat":           geoIndex.StartLat,
			"start_lng":           geoIndex.StartLng,
			"end_lat":             geoIndex.EndLat,
			"end_lng":             geoIndex.EndLng,
		}
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": data})
}

// RefreshTrackPlaceCandidate 处理 POST /admin/api/tracks/:track_id/place-refresh
//
// 同步对单条轨迹重新执行景点识别（复用后台识别任务同一锁与配额），
// 返回识别后的 match 状态；任务忙返回 409。
func (h *Handler) RefreshTrackPlaceCandidate(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.trackPlaceSvc == nil {
		c.JSON(http.StatusServiceUnavailable, utils.H{"error": "track place service not configured"})
		return
	}
	trackID := strings.TrimSpace(c.Param("track_id"))
	if trackID == "" {
		c.JSON(http.StatusBadRequest, utils.H{"error": "track_id is required"})
		return
	}
	result, err := h.trackPlaceSvc.ResolveTracksForBackfill(ctx, []string{trackID})
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	if result == nil {
		c.JSON(http.StatusServiceUnavailable, utils.H{"error": "track place service unavailable"})
		return
	}
	if result.BusyDeferred > 0 || result.Deferred > 0 {
		c.JSON(http.StatusConflict, utils.H{"error": "识别任务正在处理其他轨迹，请稍后重试"})
		return
	}
	if result.Unconfigured > 0 {
		c.JSON(http.StatusServiceUnavailable, utils.H{"error": "景点识别未启用"})
		return
	}
	if result.MissingIndex > 0 {
		c.JSON(http.StatusNotFound, utils.H{"error": "该轨迹暂无可用的地图索引，无法识别"})
		return
	}
	status := ""
	if candidate, candErr := h.trackPlaceSvc.GetPlaceCandidate(ctx, trackID); candErr == nil && candidate != nil {
		status = "candidate"
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": utils.H{
		"scanned":    result.Scanned,
		"has_result": status == "candidate",
	}})
}

// GetTrackMapConfig 处理 GET /admin/api/tracks/map-config
//
// 与景点地图同一高德 Web(JS API) 配置，供轨迹详情地图在轨迹模块权限下读取。
func (h *Handler) GetTrackMapConfig(_ context.Context, c *app.RequestContext) {
	h.serveAdminMapConfig(c, "/admin/api/tracks/amap-service")
}

func (h *Handler) serveAdminMapConfig(c *app.RequestContext, serviceHost string) {
	if h == nil || h.scenicSpotSvc == nil {
		c.Response.Header.Set("Cache-Control", "no-store")
		c.JSON(http.StatusOK, utils.H{"code": 0, "data": utils.H{"configured": false}})
		return
	}
	key := h.scenicSpotSvc.MapJSKey()
	if key == "" {
		c.Response.Header.Set("Cache-Control", "no-store")
		c.JSON(http.StatusOK, utils.H{"code": 0, "data": utils.H{"configured": false}})
		return
	}
	c.Response.Header.Set("Cache-Control", "no-store")
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": utils.H{"configured": true, "key": key, "service_host": serviceHost}})
}

// UpdateTrack 处理 PUT /admin/api/tracks/:track_id
//
// 管理后台允许修正轨迹业务字段与预览图；ID、轨迹点和创建/更新时间保持系统管理。
// ImportTracks 处理 POST /admin/api/tracks/import
//
// multipart/form-data：
//   - files:             轨迹文件（JSON/GeoJSON/KML/KMZ），可多选，单次最多 50 个；
//   - owner_user_id:     归属人用户 ID，必须是内部人员；
//   - track_type:        运动类型 code（默认 hiking）；
//   - coordinate_system: 原始文件坐标系 WGS84/GCJ02/BD09（默认 WGS84）。
//
// 返回 results: [{file_name, track_id?, title?, track?, error?}]，单条失败不影响其他文件。
func (h *Handler) ImportTracks(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.trackImportSvc == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "track import service not configured"})
		return
	}
	ownerID, err := strconv.ParseInt(strings.TrimSpace(c.PostForm("owner_user_id")), 10, 64)
	if err != nil || ownerID <= 0 {
		c.JSON(http.StatusBadRequest, utils.H{"error": "invalid owner_user_id"})
		return
	}
	if h.userRepo == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "user repository not configured"})
		return
	}
	owner, err := h.userRepo.FindByID(ctx, ownerID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			c.JSON(http.StatusBadRequest, utils.H{"error": "owner user not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	if owner == nil || !owner.IsInternal {
		c.JSON(http.StatusBadRequest, utils.H{"error": "owner must be an internal user"})
		return
	}
	trackType := strings.TrimSpace(c.PostForm("track_type"))
	if trackType == "" {
		trackType = "hiking"
	}
	validType := false
	for _, item := range config.DefaultTrackTypeConfigs {
		if item.Type == trackType {
			validType = true
			break
		}
	}
	if !validType {
		c.JSON(http.StatusBadRequest, utils.H{"error": "invalid track_type"})
		return
	}
	coordinateSystem := strings.ToUpper(strings.TrimSpace(c.PostForm("coordinate_system")))
	if coordinateSystem == "" {
		coordinateSystem = "WGS84"
	}
	switch coordinateSystem {
	case "WGS84", "GCJ02", "BD09":
	default:
		c.JSON(http.StatusBadRequest, utils.H{"error": "invalid coordinate_system"})
		return
	}
	form, err := c.MultipartForm()
	if err != nil {
		c.JSON(http.StatusBadRequest, utils.H{"error": "invalid multipart form"})
		return
	}
	fileHeaders := form.File["files"]
	if len(fileHeaders) == 0 {
		c.JSON(http.StatusBadRequest, utils.H{"error": "files is required"})
		return
	}
	if len(fileHeaders) > 50 {
		c.JSON(http.StatusBadRequest, utils.H{"error": "too many files: max 50 per import"})
		return
	}
	tempDir, err := os.MkdirTemp("", "track-import-*")
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	defer os.RemoveAll(tempDir)
	files := make([]service.ImportTrackFile, 0, len(fileHeaders))
	for _, header := range fileHeaders {
		if header == nil || header.Size <= 0 {
			continue
		}
		localPath := filepath.Join(tempDir, service.SanitizeImportFileName(header.Filename))
		src, openErr := header.Open()
		if openErr != nil {
			c.JSON(http.StatusBadRequest, utils.H{"error": "failed to read uploaded file: " + header.Filename})
			return
		}
		dst, createErr := os.Create(localPath)
		if createErr != nil {
			src.Close()
			c.JSON(http.StatusInternalServerError, utils.H{"error": createErr.Error()})
			return
		}
		_, copyErr := io.Copy(dst, src)
		dst.Close()
		src.Close()
		if copyErr != nil {
			c.JSON(http.StatusInternalServerError, utils.H{"error": copyErr.Error()})
			return
		}
		files = append(files, service.ImportTrackFile{FileName: header.Filename, LocalPath: localPath})
	}
	if len(files) == 0 {
		c.JSON(http.StatusBadRequest, utils.H{"error": "no valid files to import"})
		return
	}
	results := h.trackImportSvc.ImportTracks(ctx, ownerID, trackType, coordinateSystem, files)
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": utils.H{"results": results}})
}

func (h *Handler) UpdateTrack(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.trackRepo == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "track repository not configured"})
		return
	}
	trackID := strings.TrimSpace(c.Param("track_id"))
	if trackID == "" {
		c.JSON(http.StatusBadRequest, utils.H{"error": "track_id is required"})
		return
	}
	var body updateTrackBody
	data, err := c.Body()
	if err != nil || json.Unmarshal(data, &body) != nil {
		c.JSON(http.StatusBadRequest, utils.H{"error": "invalid payload"})
		return
	}
	if body == (updateTrackBody{}) {
		c.JSON(http.StatusBadRequest, utils.H{"error": "at least one track field is required"})
		return
	}
	track, err := h.trackRepo.FindByID(ctx, trackID)
	if err != nil {
		handleAdminRepoError(c, err)
		return
	}
	if body.SourceFeedbackID != "" {
		if !h.canHandleCorrection(c) {
			c.JSON(403, utils.H{"error": "关联纠错需反馈与纠错操作权限"})
			return
		}
		if h.feedbackSvc == nil {
			c.JSON(503, utils.H{"error": "feedback service not configured"})
			return
		}
		feedback, err := h.feedbackSvc.GetOps(ctx, body.SourceFeedbackID)
		if err != nil {
			writeAdminFeedbackError(c, err)
			return
		}
		if feedback.Correction == nil || feedback.Correction.TrackID != trackID {
			c.JSON(400, utils.H{"error": "纠错记录与轨迹不匹配"})
			return
		}
	}
	if body.ShapeAITaskID != "" {
		if body.ShapeLabel == nil || h.trackNarrativeSvc == nil {
			c.JSON(400, utils.H{"error": "AI 图案确认参数无效"})
			return
		}
		if err := h.trackNarrativeSvc.ValidateShapeTask(ctx, trackID, body.ShapeAITaskID); err != nil {
			c.JSON(409, utils.H{"error": "AI 图案与当前轨迹资料不匹配，请重新生成"})
			return
		}
	}
	beforeCorrectionEdit := *track
	oldCityCode, oldType := track.CityCode, track.TrackType
	oldStatus, oldRunning, oldRawURL, oldCoordinate := track.Status, track.IsRunning, track.RawTrackURL, track.CoordinateSystem
	if err := applyAdminTrackUpdate(track, body); err != nil {
		c.JSON(http.StatusBadRequest, utils.H{"error": err.Error()})
		return
	}
	update := h.trackRepo.UpdateKeepingPreviewImages
	if body.PreviewImages != nil {
		update = h.trackRepo.Update
	}
	if err := update(ctx, track); err != nil {
		handleAdminRepoError(c, err)
		return
	}
	if body.ShapeAITaskID != "" {
		if err := h.trackNarrativeSvc.MarkShapeAdopted(ctx, trackID, body.ShapeAITaskID); err != nil {
			log.Printf("track saved but AI adoption record unavailable: task=%s", body.ShapeAITaskID)
		}
	}
	learningWarning := ""
	if body.ShapeLabel != nil && beforeCorrectionEdit.ShapeLabel != track.ShapeLabel {
		if h.trackNarrativeSvc == nil {
			learningWarning = "轨迹已保存，AI 学习服务未配置，未记录学习反馈"
		} else if err := h.trackNarrativeSvc.RecordShapeCorrection(ctx, &beforeCorrectionEdit, track, h.adminOperator(c)); err != nil {
			learningWarning = "轨迹已保存，但学习反馈记录失败，请重新打开核实"
		}
	}
	mapEligibilityChanged := oldStatus != track.Status || oldRunning != track.IsRunning || oldRawURL != track.RawTrackURL || oldCoordinate != track.CoordinateSystem
	if h.trackMapRepo != nil && mapEligibilityChanged {
		if cleaner, ok := h.trackMapRepo.(trackMapCleanupRepository); ok {
			if err := cleaner.CleanupDeletedTrack(ctx, track.ID); err != nil {
				c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
				return
			}
		}
		if track.Status == models.TrackStatusNormal && !track.IsRunning && strings.TrimSpace(track.RawTrackURL) != "" {
			if err := h.trackMapRepo.EnqueueIndexJob(ctx, track.ID, time.Now()); err != nil {
				c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
				return
			}
		}
	}
	if h.trackMapRepo != nil && (oldCityCode != track.CityCode || oldType != track.TrackType) {
		if index, err := h.trackMapRepo.FindTrackGeoIndex(ctx, track.ID); err == nil && index != nil {
			index.CityCode = track.CityCode
			index.TrackType = track.TrackType
			if err := h.trackMapRepo.UpsertTrackGeoIndex(ctx, index); err != nil {
				c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
				return
			}
		} else if err != nil && !errors.Is(err, repository.ErrNotFound) {
			c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
			return
		}
	}
	if body.SourceFeedbackID != "" {
		fields := correctionChangedFields(&beforeCorrectionEdit, track)
		if err := h.feedbackSvc.RecordCorrectionTrackChange(ctx, body.SourceFeedbackID, trackID, h.adminOperator(c), fields); err != nil {
			c.JSON(http.StatusOK, utils.H{"code": 0, "data": track, "learning_warning": learningWarning, "correction_warning": "轨迹已保存，但关联纠错记录失败，请重新打开核实后处理反馈"})
			return
		}
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": track, "learning_warning": learningWarning})
}

// RestoreTrack 处理 POST /admin/api/tracks/:track_id/restore
// 恢复软删除的轨迹：status 还原为公开、清空 deleted_at，并重新排队地图索引
// （删除时已清理 geo index 与索引任务）。删除时清理的收藏与路线组成员关系不可恢复。
func (h *Handler) RestoreTrack(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.trackRepo == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "track repository not configured"})
		return
	}
	trackID := strings.TrimSpace(c.Param("track_id"))
	if trackID == "" {
		c.JSON(http.StatusBadRequest, utils.H{"error": "track_id is required"})
		return
	}
	track, err := h.trackRepo.FindByID(ctx, trackID)
	if err != nil {
		handleAdminRepoError(c, err)
		return
	}
	if track.Status != models.TrackStatusDeleted {
		c.JSON(http.StatusBadRequest, utils.H{"error": "轨迹未处于已删除状态"})
		return
	}
	track.Status = models.TrackStatusNormal
	track.IsRunning = false
	track.DeletedAt = time.Time{}
	track.UpdatedAt = time.Now()
	if err := h.trackRepo.UpdateKeepingPreviewImages(ctx, track); err != nil {
		handleAdminRepoError(c, err)
		return
	}
	if h.trackMapRepo != nil && strings.TrimSpace(track.RawTrackURL) != "" {
		if err := h.trackMapRepo.EnqueueIndexJob(ctx, track.ID, time.Now()); err != nil {
			c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
			return
		}
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": utils.H{"status": "ok"}})
}

// PurgeTrack 处理 POST /admin/api/tracks/:track_id/purge
// 彻底删除已下架轨迹：物理删除数据库记录与全部关联数据（见仓储实现），
// 成功后尽力删除 OSS 原始轨迹文件与预览图。仅允许已下架（status=0）轨迹；
// OSS 删除失败不阻断，响应中返回 oss_warning。
func (h *Handler) PurgeTrack(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.trackRepo == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "track repository not configured"})
		return
	}
	trackID := strings.TrimSpace(c.Param("track_id"))
	if trackID == "" {
		c.JSON(http.StatusBadRequest, utils.H{"error": "track_id is required"})
		return
	}
	track, err := h.trackRepo.FindByID(ctx, trackID)
	if err != nil {
		handleAdminRepoError(c, err)
		return
	}
	if track.Status != models.TrackStatusDeleted {
		c.JSON(http.StatusBadRequest, utils.H{"error": "只有已下架的轨迹才能彻底删除"})
		return
	}
	deleter, ok := h.trackRepo.(adminTrackHardDeleter)
	if !ok {
		c.JSON(http.StatusServiceUnavailable, utils.H{"error": "hard delete not supported by track repository"})
		return
	}
	if err := deleter.AdminHardDeleteTrack(ctx, trackID); err != nil {
		handleAdminRepoError(c, err)
		return
	}
	ossWarning := ""
	if h.stsSvc != nil {
		objects := []string{track.RawTrackURL, track.TrackScreenshotURL, track.TrackNoMapBgScreenshotURL,
			track.PreviewImages.SquareDayURL, track.PreviewImages.SquareNightURL,
			track.PreviewImages.LandscapeDayURL, track.PreviewImages.LandscapeNightURL}
		kept := objects[:0]
		for _, object := range objects {
			if strings.TrimSpace(object) != "" {
				kept = append(kept, object)
			}
		}
		if len(kept) > 0 {
			if err := h.stsSvc.DeleteUserObjects(track.UserID, kept); err != nil {
				ossWarning = "数据库记录已删除，部分 OSS 文件清理失败：" + err.Error()
			}
		}
	}
	data := utils.H{"status": "ok"}
	if ossWarning != "" {
		data["oss_warning"] = ossWarning
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": data})
}

// DeleteTrack 处理 DELETE /admin/api/tracks/:track_id
func (h *Handler) DeleteTrack(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.trackRepo == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "track repository not configured"})
		return
	}
	trackID := strings.TrimSpace(c.Param("track_id"))
	if trackID == "" {
		c.JSON(http.StatusBadRequest, utils.H{"error": "track_id is required"})
		return
	}
	if deleter, ok := h.trackRepo.(adminTrackDeleter); ok {
		if err := deleter.AdminSoftDeleteAndCleanupTx(ctx, trackID); err != nil {
			handleAdminRepoError(c, err)
			return
		}
		if h.trackSubmissionSvc != nil {
			if err := h.trackSubmissionSvc.Invalidate(ctx, trackID, "track deleted by admin"); err != nil {
				c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
				return
			}
		}
		c.JSON(http.StatusOK, utils.H{"code": 0, "data": utils.H{"status": "ok"}})
		return
	}

	track, err := h.trackRepo.FindByID(ctx, trackID)
	if err != nil {
		handleAdminRepoError(c, err)
		return
	}
	now := time.Now()
	if track.DeletedAt.IsZero() {
		track.DeletedAt = now
	}
	track.Status = models.TrackStatusDeleted
	track.IsRunning = false
	track.UpdatedAt = now
	if err := h.trackRepo.UpdateKeepingPreviewImages(ctx, track); err != nil {
		handleAdminRepoError(c, err)
		return
	}
	if h.trackSubmissionSvc != nil {
		if err := h.trackSubmissionSvc.Invalidate(ctx, trackID, "track deleted by admin"); err != nil {
			c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
			return
		}
	}
	if h.collectRepo != nil {
		if err := h.collectRepo.RemoveByTrackID(ctx, trackID); err != nil {
			c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
			return
		}
	}
	if cleaner, ok := h.trackMapRepo.(trackMapCleanupRepository); ok {
		if err := cleaner.CleanupDeletedTrack(ctx, trackID); err != nil {
			c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
			return
		}
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": utils.H{"status": "ok"}})
}

func handleAdminRepoError(c *app.RequestContext, err error) {
	var iae *service.InvalidArgumentError
	switch {
	case errors.As(err, &iae):
		c.JSON(http.StatusBadRequest, utils.H{"error": err.Error()})
	case errors.Is(err, repository.ErrNotFound):
		c.JSON(http.StatusNotFound, utils.H{"error": "not found"})
	case errors.Is(err, repository.ErrForbidden), errors.Is(err, service.ErrForbidden):
		c.JSON(http.StatusForbidden, utils.H{"error": "forbidden"})
	default:
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
	}
}

// ----- 同行管理 -----

// ListCompanions 处理 GET /admin/api/companions
//
// query：
//   - title:        房间标题模糊搜索；
//   - owner_name:   发起人昵称模糊搜索；
//   - track_type:   运动类型精确筛选；
//   - status: active / ended 房间状态；
//   - province_code / city_code: 按发起人资料所在省市精确筛选；
//   - cursor_started_at: RFC3339 时间，上一页最后一条的 started_at；
//   - cursor_session_id: 上一页最后一条会话的 session_id；
//   - limit:             每页条数（默认 20，最大 100）。
func (h *Handler) ListCompanions(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.companionRepo == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "companion repository not configured"})
		return
	}
	limit := parseAdminListLimit(string(c.Query("limit")))
	title := strings.TrimSpace(string(c.Query("title")))
	ownerName := strings.TrimSpace(string(c.Query("owner_name")))
	trackType := strings.TrimSpace(string(c.Query("track_type")))
	status := models.CompanionSessionStatus(strings.TrimSpace(string(c.Query("status"))))
	provinceCode := strings.TrimSpace(string(c.Query("province_code")))
	cityCode := strings.TrimSpace(string(c.Query("city_code")))
	if utf8.RuneCountInString(title) > 128 {
		c.JSON(http.StatusBadRequest, utils.H{"error": "title exceeds 128 characters"})
		return
	}
	if utf8.RuneCountInString(ownerName) > 128 {
		c.JSON(http.StatusBadRequest, utils.H{"error": "owner_name exceeds 128 characters"})
		return
	}
	if utf8.RuneCountInString(trackType) > 32 {
		c.JSON(http.StatusBadRequest, utils.H{"error": "invalid track_type"})
		return
	}
	if status != "" && status != models.CompanionSessionStatusActive && status != models.CompanionSessionStatusEnded {
		c.JSON(http.StatusBadRequest, utils.H{"error": "invalid companion status"})
		return
	}
	var cursor *models.CompanionSessionListCursor
	if rawAt := strings.TrimSpace(string(c.Query("cursor_started_at"))); rawAt != "" {
		t, err := time.Parse(time.RFC3339Nano, rawAt)
		if err != nil {
			c.JSON(http.StatusBadRequest, utils.H{"error": "invalid cursor_started_at"})
			return
		}
		sid := strings.TrimSpace(string(c.Query("cursor_session_id")))
		if sid == "" {
			c.JSON(http.StatusBadRequest, utils.H{"error": "invalid cursor_session_id"})
			return
		}
		cursor = &models.CompanionSessionListCursor{StartedAt: t, SessionID: sid}
	}
	// 发起人昵称 / 省 / 市先解析为发起人 ID 集合，再下沉到同行仓储参与总数与分页。
	var ownerIDs []int64
	ownerFilterActive := ownerName != "" || provinceCode != "" || cityCode != ""
	if ownerFilterActive {
		search, ok := h.userRepo.(repository.AdminUserListFilterRepository)
		if !ok {
			c.JSON(http.StatusInternalServerError, utils.H{"error": "user search not configured"})
			return
		}
		ownerIDs = make([]int64, 0)
		resolved := map[int64]bool{}
		first := true
		addFilter := func(filter repository.AdminUserListFilter) bool {
			matched := make(map[int64]bool)
			var userCursor *models.UserListCursor
			for {
				users, _, err := search.ListAdminUsers(ctx, filter, userCursor, 100)
				if err != nil {
					c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
					return false
				}
				for _, user := range users {
					if user != nil {
						matched[user.ID] = true
					}
				}
				if len(users) < 100 {
					break
				}
				last := users[len(users)-1]
				userCursor = &models.UserListCursor{CreatedAt: last.CreatedAt, ID: last.ID}
			}
			if first {
				resolved = matched
				first = false
			} else {
				for id := range resolved {
					if !matched[id] {
						delete(resolved, id)
					}
				}
			}
			return true
		}
		if ownerName != "" && !addFilter(repository.AdminUserListFilter{Title: ownerName}) {
			return
		}
		if cityCode != "" && !addFilter(repository.AdminUserListFilter{CityCode: cityCode}) {
			return
		}
		if provinceCode != "" && !addFilter(repository.AdminUserListFilter{ProvinceCode: provinceCode}) {
			return
		}
		for id := range resolved {
			ownerIDs = append(ownerIDs, id)
		}
	}
	listRepo, ok := h.companionRepo.(repository.AdminCompanionListRepository)
	if !ok {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "companion list filters not configured"})
		return
	}
	items, total, err := listRepo.ListAdminCompanions(ctx, repository.AdminCompanionListFilter{
		Title: title, TrackType: trackType, Status: status, OwnerIDs: ownerIDs,
	}, cursor, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	// 按当前页批量补充发起人昵称/头像与成员记录数，去重且不逐行查询。
	ownerIDSet := make(map[int64]struct{}, len(items))
	sessionIDs := make([]string, 0, len(items))
	for _, item := range items {
		if item == nil {
			continue
		}
		sessionIDs = append(sessionIDs, item.SessionID)
		if item.OwnerUserID > 0 {
			ownerIDSet[item.OwnerUserID] = struct{}{}
		}
	}
	ownerIDList := make([]int64, 0, len(ownerIDSet))
	for id := range ownerIDSet {
		ownerIDList = append(ownerIDList, id)
	}
	owners := map[int64]*models.User{}
	if h.userRepo != nil && len(ownerIDList) > 0 {
		if found, findErr := h.userRepo.FindByIDs(ctx, ownerIDList); findErr == nil && found != nil {
			owners = found
		}
	}
	authors := make([]*models.User, 0, len(owners))
	for _, id := range ownerIDList {
		authors = append(authors, owners[id])
	}
	h.decorateAdminUserAvatars(ctx, authors)
	memberCounts := map[string]int{}
	if counts, countErr := listRepo.CountMembersBySessionIDs(ctx, sessionIDs); countErr == nil && counts != nil {
		memberCounts = counts
	}
	type adminCompanionListItem struct {
		*models.CompanionSession
		OwnerName   string `json:"owner_name"`
		OwnerAvatar string `json:"owner_avatar_url"`
		MemberCount int    `json:"member_count"`
	}
	listItems := make([]adminCompanionListItem, 0, len(items))
	for _, item := range items {
		if item == nil {
			continue
		}
		ownerName := "未知用户"
		ownerAvatar := ""
		if owner := owners[item.OwnerUserID]; owner != nil {
			if strings.TrimSpace(owner.Nickname) != "" {
				ownerName = owner.Nickname
			}
			ownerAvatar = rewriteAdminStaticURL(owner.AvatarURL)
		}
		listItems = append(listItems, adminCompanionListItem{
			CompanionSession: item,
			OwnerName:        ownerName,
			OwnerAvatar:      ownerAvatar,
			MemberCount:      memberCounts[item.SessionID],
		})
	}
	resp := utils.H{
		"items":    listItems,
		"total":    total,
		"has_more": len(items) == limit,
	}
	if len(items) == limit {
		last := items[len(items)-1]
		resp["next_cursor"] = utils.H{
			"started_at": last.StartedAt.Format(time.RFC3339Nano),
			"session_id": last.SessionID,
		}
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": resp})
}

// companionMemberDetail 是同行详情中的成员展示信息（包含头像、昵称等）。
type companionMemberDetail struct {
	UserID         string                         `json:"user_id"`
	Nickname       string                         `json:"nickname"`
	AvatarURL      string                         `json:"avatar_url"`
	Role           models.CompanionMemberRole     `json:"role"`
	MemberStatus   models.CompanionMemberStatus   `json:"member_status"`
	PresenceStatus models.CompanionPresenceStatus `json:"presence_status"`
	JoinedAt       time.Time                      `json:"joined_at"`
	LeftAt         time.Time                      `json:"left_at,omitempty"`
	LastSeenAt     time.Time                      `json:"last_seen_at,omitempty"`
	Track          *companionMemberTrack          `json:"track,omitempty"`
}

// GetCompanionDetail 处理 GET /admin/api/companions/:session_id
//
// 返回：
//
//	{
//	  session:        CompanionSession,
//	  members:        []companionMemberDetail,    // 含昵称/头像（已改写为本地缓存地址）
//	  live_positions: []*CompanionLivePosition,
//	  danmakus:       []*CompanionDanmaku,         // 最近 200 条
//	}
func (h *Handler) GetCompanionDetail(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.companionRepo == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "companion repository not configured"})
		return
	}
	sessionID := strings.TrimSpace(c.Param("session_id"))
	if sessionID == "" {
		c.JSON(http.StatusBadRequest, utils.H{"error": "session_id is required"})
		return
	}
	session, err := h.companionRepo.FindSessionByID(ctx, sessionID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			c.JSON(http.StatusNotFound, utils.H{"error": "session not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	rawMembers, err := h.companionRepo.ListMembers(ctx, sessionID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	members := make([]companionMemberDetail, 0, len(rawMembers))
	userIDs := make([]int64, 0, len(rawMembers))
	for _, member := range rawMembers {
		if member != nil {
			userIDs = append(userIDs, member.UserID)
		}
	}
	users := map[int64]*models.User{}
	if h.userRepo != nil && len(userIDs) > 0 {
		if found, userErr := h.userRepo.FindByIDs(ctx, userIDs); userErr == nil {
			users = found
		}
	}
	authors := make([]*models.User, 0, len(users))
	for _, user := range users {
		authors = append(authors, user)
	}
	avatarCtx, cancelAvatars := context.WithTimeout(ctx, 3*time.Second)
	h.decorateAdminUserAvatars(avatarCtx, authors)
	cancelAvatars()
	var memberTracks map[int64]*companionMemberTrack
	tracksWarning := ""
	if h.auth != nil {
		if sess := h.auth.SessionFromRequest(c); sess != nil && sess.Account != nil && sess.Account.allows("tracks", false) {
			trackCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			memberTracks, err = h.loadCompanionMemberTracks(trackCtx, sessionID, rawMembers)
			cancel()
			if err != nil {
				log.Printf("[admin] companion member tracks unavailable session=%s: %v", sessionID, err)
				tracksWarning = "部分成员轨迹暂时无法读取，请刷新重试"
			}
		}
	}
	for _, m := range rawMembers {
		if m == nil {
			continue
		}
		detail := companionMemberDetail{
			UserID:         strconv.FormatInt(m.UserID, 10),
			Role:           m.Role,
			MemberStatus:   m.MemberStatus,
			PresenceStatus: m.PresenceStatus,
			JoinedAt:       m.JoinedAt,
			LeftAt:         m.LeftAt,
			LastSeenAt:     m.LastSeenAt,
			Track:          memberTracks[m.UserID],
		}
		if u := users[m.UserID]; u != nil {
			detail.Nickname = u.Nickname
			detail.AvatarURL = rewriteAdminStaticURL(u.AvatarURL)
		}
		members = append(members, detail)
	}
	positions, err := h.companionRepo.ListPositions(ctx, sessionID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	danmakus, err := h.companionRepo.ListDanmakusBySessionID(ctx, sessionID, 200)
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	positionDetails := make([]companionDetailPosition, 0, len(positions))
	for _, position := range positions {
		if position != nil {
			positionDetails = append(positionDetails, companionDetailPosition{CompanionLivePosition: position, UserID: companionDetailID(position.UserID)})
		}
	}
	danmakuDetails := make([]companionDetailDanmaku, 0, len(danmakus))
	for _, danmaku := range danmakus {
		if danmaku != nil {
			danmakuDetails = append(danmakuDetails, companionDetailDanmaku{CompanionDanmaku: danmaku, ID: companionDetailID(danmaku.ID), UserID: companionDetailID(danmaku.UserID)})
		}
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": utils.H{
		"session":               companionDetailSession{CompanionSession: session, OwnerUserID: companionDetailID(session.OwnerUserID), EndOperatorUserID: companionDetailID(session.EndOperatorUserID)},
		"members":               members,
		"live_positions":        positionDetails,
		"danmakus":              danmakuDetails,
		"member_tracks_warning": tracksWarning,
	}})
}

// GetStaticAsset 处理 GET /admin/api/static/*filepath
//
// 业务静态资源 /api/v1/static/* 需要业务 JWT；管理后台只持有 admin_session，
// 因此后台页面通过这个已鉴权代理读取同一个 staticRoot 下的头像等资源。
func (h *Handler) GetStaticAsset(ctx context.Context, c *app.RequestContext) {
	if h == nil || strings.TrimSpace(h.staticRoot) == "" {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "static root not configured"})
		return
	}
	rel, ok := cleanAdminStaticPath(c.Param("filepath"))
	if !ok {
		c.JSON(http.StatusBadRequest, utils.H{"error": "invalid path"})
		return
	}
	fullPath := filepath.Join(h.staticRoot, filepath.FromSlash(rel))
	root, err := filepath.Abs(h.staticRoot)
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	absPath, err := filepath.Abs(fullPath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	if r, err := filepath.Rel(root, absPath); err != nil || r == "." || strings.HasPrefix(r, ".."+string(filepath.Separator)) || r == ".." {
		c.JSON(http.StatusBadRequest, utils.H{"error": "invalid path"})
		return
	}
	if string(c.Query("photo_info")) == "1" {
		servePhotoImageInfo(c, absPath, rel)
		return
	}
	data, err := os.ReadFile(absPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) && isAdminDefaultAvatarPath(rel) {
			c.Data(http.StatusOK, "image/svg+xml", []byte(defaultAdminAvatarSVG(path.Base(rel))))
			return
		}
		if errors.Is(err, os.ErrNotExist) {
			c.JSON(http.StatusNotFound, utils.H{"error": "not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	c.Data(http.StatusOK, contentTypeFor(rel), data)
}

func rewriteAdminStaticURL(raw string) string {
	const apiStaticPrefix = "/api/v1/static/"
	if strings.HasPrefix(raw, apiStaticPrefix) {
		return "/admin/api/static/" + strings.TrimPrefix(raw, apiStaticPrefix)
	}
	return raw
}

func (h *Handler) decorateAdminTrackAssetURLs(ctx context.Context, items []*models.Track) {
	unique := make([]*models.Track, 0, len(items))
	seen := make(map[*models.Track]bool, len(items))
	for _, item := range items {
		if item != nil && !seen[item] {
			seen[item] = true
			unique = append(unique, item)
		}
	}
	parallelAdminAssets(len(unique), func(index int) {
		item := unique[index]
		if h != nil && h.screenshotCache != nil {
			item.TrackScreenshotURL = h.ensureAdminScreenshotCached(ctx, item.UserID, item.ID, item.TrackScreenshotURL)
			item.TrackNoMapBgScreenshotURL = h.ensureAdminScreenshotCached(ctx, item.UserID, item.ID+"_no_map_bg", item.TrackNoMapBgScreenshotURL)
			if source := strings.TrimSpace(item.PreviewImages.LandscapeDayURL); source != "" {
				key := service.TrackPreviewCacheKey(item.ID, "landscape_day", source)
				item.PreviewImages.LandscapeDayURL = h.ensureAdminScreenshotCached(ctx, item.UserID, key, source)
			}
		}
		item.TrackScreenshotURL = rewriteAdminStaticURL(item.TrackScreenshotURL)
		item.TrackNoMapBgScreenshotURL = rewriteAdminStaticURL(item.TrackNoMapBgScreenshotURL)
		item.RawTrackURL = rewriteAdminStaticURL(item.RawTrackURL)
		item.PreviewImages.LandscapeDayURL = rewriteAdminStaticURL(item.PreviewImages.LandscapeDayURL)
	})
}

func (h *Handler) ensureAdminScreenshotCached(ctx context.Context, userID int64, key, src string) string {
	src = strings.TrimSpace(src)
	if src == "" || h == nil || h.screenshotCache == nil || strings.HasPrefix(src, "/api/v1/static/") || strings.HasPrefix(src, "/admin/api/static/") {
		return src
	}
	cacheCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if local := h.screenshotCache.EnsureCached(cacheCtx, userID, key, src); local != "" {
		return local
	}
	return src
}

func cleanAdminStaticPath(raw string) (string, bool) {
	raw = strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	raw = strings.TrimPrefix(raw, "/")
	if raw == "" {
		return "", false
	}
	for _, part := range strings.Split(raw, "/") {
		if part == ".." {
			return "", false
		}
	}
	cleaned := strings.TrimPrefix(path.Clean("/"+raw), "/")
	if cleaned == "." || cleaned == "" || strings.HasPrefix(cleaned, "../") || strings.Contains(cleaned, "/../") {
		return "", false
	}
	return cleaned, true
}

func isAdminDefaultAvatarPath(rel string) bool {
	switch rel {
	case "default_avatars/girl_01.png",
		"default_avatars/girl_2.png",
		"default_avatars/boy_01.png",
		"default_avatars/boy_02.png":
		return true
	default:
		return false
	}
}

func defaultAdminAvatarSVG(name string) string {
	fill := "#64748b"
	switch name {
	case "girl_01.png":
		fill = "#db2777"
	case "girl_2.png":
		fill = "#7c3aed"
	case "boy_01.png":
		fill = "#2563eb"
	case "boy_02.png":
		fill = "#059669"
	}
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="96" height="96" viewBox="0 0 96 96"><rect width="96" height="96" rx="48" fill="%s"/><circle cx="48" cy="36" r="18" fill="#fff" fill-opacity=".9"/><path d="M19 84c5-18 16-28 29-28s24 10 29 28" fill="#fff" fill-opacity=".9"/></svg>`, fill)
}

// ----- 意见反馈管理 -----

func (h *Handler) decorateAdminFeedbackUsers(ctx context.Context, items []*models.Feedback) error {
	if h == nil || h.userRepo == nil || len(items) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(items))
	seen := make(map[int64]struct{}, len(items))
	for _, item := range items {
		if item != nil && item.UserID > 0 {
			if _, ok := seen[item.UserID]; !ok {
				seen[item.UserID] = struct{}{}
				ids = append(ids, item.UserID)
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	users, err := h.userRepo.FindByIDs(ctx, ids)
	if err != nil {
		return err
	}
	for _, item := range items {
		if item != nil {
			if user := users[item.UserID]; user != nil {
				item.UserName = user.Nickname
			}
		}
	}
	return nil
}

// ListFeedbacks 处理 GET /admin/api/feedbacks
//
// query：
//   - status: pending / processing / resolved / ignored，可空；
//   - app_version/version: 客户端版本，可空，精确匹配；
//   - phone: 用户手机号，可空，精确匹配；
//   - cursor: 上一页返回的 next_cursor；
//   - limit:  每页条数（默认 20，最大 100）。
func (h *Handler) ListFeedbacks(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.feedbackSvc == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "feedback service not configured"})
		return
	}
	cursor, err := service.ParseFeedbackCursor(string(c.Query("cursor")))
	if err != nil {
		c.JSON(http.StatusBadRequest, utils.H{"error": err.Error()})
		return
	}
	filter := models.FeedbackListFilter{
		Kind:       strings.TrimSpace(string(c.Query("kind"))),
		TrackID:    strings.TrimSpace(string(c.Query("track_id"))),
		OptionID:   strings.TrimSpace(string(c.Query("correction_option_id"))),
		Status:     models.FeedbackStatus(strings.TrimSpace(string(c.Query("status")))),
		AppVersion: strings.TrimSpace(string(c.Query("app_version"))),
		Cursor:     cursor,
	}
	if filter.AppVersion == "" {
		filter.AppVersion = strings.TrimSpace(string(c.Query("version")))
	}
	phone := strings.TrimSpace(string(c.Query("phone")))
	if phone != "" {
		if h.userRepo == nil {
			c.JSON(http.StatusInternalServerError, utils.H{"error": "user repository not configured"})
			return
		}
		user, err := h.userRepo.FindByPhone(ctx, phone)
		if err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				c.JSON(http.StatusOK, utils.H{"code": 0, "data": &models.FeedbackPage{Items: []*models.Feedback{}}})
				return
			}
			c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
			return
		}
		filter.UserID = user.ID
	}
	page, err := h.feedbackSvc.ListOpsFiltered(ctx, filter, parseAdminListLimit(string(c.Query("limit"))))
	if err != nil {
		writeAdminFeedbackError(c, err)
		return
	}
	if err := h.decorateAdminFeedbackUsers(ctx, page.Items); err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	h.rewriteFeedbackImageURLs(page.Items)
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": page})
}

// GetFeedback 处理 GET /admin/api/feedbacks/:feedback_id
func (h *Handler) GetFeedback(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.feedbackSvc == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "feedback service not configured"})
		return
	}
	item, err := h.feedbackSvc.GetOps(ctx, c.Param("feedback_id"))
	if err != nil {
		writeAdminFeedbackError(c, err)
		return
	}
	if err := h.decorateAdminFeedbackUsers(ctx, []*models.Feedback{item}); err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	h.rewriteFeedbackImageURLs([]*models.Feedback{item})
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": adminFeedbackDetail(item)})
}

type updateFeedbackStatusBody struct {
	Outcome  string                `json:"outcome"`
	Revision *int64                `json:"revision"`
	Status   models.FeedbackStatus `json:"status"`
	Reply    string                `json:"reply"`
}

// UpdateFeedbackStatus 处理 PUT /admin/api/feedbacks/:feedback_id/status
func (h *Handler) UpdateFeedbackStatus(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.feedbackSvc == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "feedback service not configured"})
		return
	}
	var body updateFeedbackStatusBody
	data, err := c.Body()
	if err != nil || json.Unmarshal(data, &body) != nil {
		c.JSON(http.StatusBadRequest, utils.H{"error": "invalid payload"})
		return
	}
	if err := h.feedbackSvc.UpdateStatus(ctx, service.UpdateFeedbackStatusInput{
		Outcome:    body.Outcome,
		Revision:   body.Revision,
		Operator:   h.adminOperator(c),
		FeedbackID: c.Param("feedback_id"),
		Status:     body.Status,
		Reply:      body.Reply,
	}); err != nil {
		writeAdminFeedbackError(c, err)
		return
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": utils.H{"status": "ok"}})
}

// GetFeedbackImage 处理 GET /admin/api/feedbacks/:feedback_id/images/:image_id
func (h *Handler) GetFeedbackImage(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.feedbackSvc == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "feedback service not configured"})
		return
	}
	file, err := h.feedbackSvc.GetImageFile(ctx, 0, c.Param("feedback_id"), c.Param("image_id"), true)
	if err != nil {
		writeAdminFeedbackError(c, err)
		return
	}
	data, err := os.ReadFile(file.Path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			c.JSON(http.StatusNotFound, utils.H{"error": "not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	c.Response.SetStatusCode(http.StatusOK)
	c.Response.Header.SetContentType(file.MimeType)
	c.Response.SetBody(data)
}

func (h *Handler) rewriteFeedbackImageURLs(items []*models.Feedback) {
	for _, item := range items {
		if item == nil {
			continue
		}
		for i := range item.Images {
			item.Images[i].URL = "/admin/api/feedbacks/" + item.FeedbackID + "/images/" + item.Images[i].ImageID
		}
	}
}

func writeAdminFeedbackError(c *app.RequestContext, err error) {
	var iae *service.InvalidArgumentError
	switch {
	case errors.Is(err, repository.ErrAlreadyExists):
		c.JSON(http.StatusConflict, utils.H{"error": "记录已更新，请重新打开详情后再处理"})
	case errors.As(err, &iae),
		errors.Is(err, service.ErrFeedbackReplyRequired):
		c.JSON(http.StatusBadRequest, utils.H{"error": err.Error()})
	case errors.Is(err, repository.ErrNotFound):
		c.JSON(http.StatusNotFound, utils.H{"error": "not found"})
	case errors.Is(err, repository.ErrForbidden):
		c.JSON(http.StatusForbidden, utils.H{"error": "forbidden"})
	default:
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
	}
}

// ----- 路线组运营 -----

// ListRouteGroups 处理 GET /admin/api/route-groups
func (h *Handler) ListRouteGroups(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.routeGroupSvc == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "route group service not configured"})
		return
	}
	filter := adminRouteGroupFilter(c)
	if string(c.Query("view")) == "directory" {
		items, err := h.routeGroupSvc.ListRouteGroupDirectory(ctx, filter)
		if err != nil {
			writeAdminRouteGroupError(c, err)
			return
		}
		c.JSON(http.StatusOK, utils.H{"code": 0, "data": utils.H{"items": items, "total": len(items)}})
		return
	}
	items, total, err := h.routeGroupSvc.ListRouteGroupSummaries(ctx, filter)
	if err != nil {
		writeAdminRouteGroupError(c, err)
		return
	}
	nextOffset := filter.Offset + len(items)
	hasMore := int64(nextOffset) < total
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": utils.H{"items": items, "total": total, "next_offset": nextOffset, "has_more": hasMore}})
}

func adminRouteGroupFilter(c *app.RequestContext) models.TrackMapQueryFilter {
	filter := models.TrackMapQueryFilter{
		TrackType: strings.TrimSpace(c.Query("track_type")),
		CityCode:  strings.TrimSpace(c.Query("city_code")),
		Limit:     parseAdminListLimit(c.Query("limit")),
		Offset:    parseAdminListOffset(c.Query("offset")),
	}
	if province := strings.TrimSpace(c.Query("province_code")); province != "" {
		filter.CityCodes = adminCityCodesOfProvince(province)
	}
	return filter
}

func (h *Handler) ListScenicRouteGroupMembers(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.routeGroupSvc == nil {
		c.JSON(http.StatusServiceUnavailable, utils.H{"error": "route group service not configured"})
		return
	}
	scope := service.AdminScenicMembersScope{
		ScenicID: strings.TrimSpace(c.Query("scenic_id")), CityCode: strings.TrimSpace(c.Query("grouping_city_code")),
		DistrictID: strings.TrimSpace(c.Query("district_id")),
	}
	members, total, offset, err := h.routeGroupSvc.ListAdminScenicMembers(ctx, adminRouteGroupFilter(c), scope)
	if err != nil {
		writeAdminRouteGroupError(c, err)
		return
	}
	ids := make([]string, 0, len(members))
	for _, member := range members {
		ids = append(ids, member.TrackID)
	}
	var tracks map[string]*models.Track
	if h.trackRepo != nil && len(ids) != 0 {
		tracks, err = h.trackRepo.FindByIDs(ctx, ids)
		if err != nil {
			writeAdminRouteGroupError(c, err)
			return
		}
	}
	items := make([]utils.H, 0, len(members))
	for _, member := range members {
		item := utils.H{"track_id": member.TrackID, "group_id": member.GroupID}
		if track := tracks[member.TrackID]; track != nil {
			item["title"], item["distance"], item["track_type"] = track.Title, track.Distance, track.TrackType
			for _, variant := range []string{"landscape_day", "square_day", "landscape_night", "square_night"} {
				if track.PreviewImages.Variant(variant) != "" {
					item["preview_variant"] = variant
					break
				}
			}
		}
		items = append(items, item)
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": utils.H{"items": items, "total": total, "member_offset": offset}})
}

// adminCityCodesOfProvince 展开省份 Code 为该省全部城市 Code（含省级 Code 本身），用于路线组省份筛选。
func adminCityCodesOfProvince(provinceCode string) []string {
	codes := []string{provinceCode}
	for _, option := range config.CityOptions() {
		if option.Level == "city" && option.ProvinceCode == provinceCode {
			codes = append(codes, option.Code)
		}
	}
	return codes
}

func parseAdminListOffset(raw string) int {
	offset, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || offset < 0 {
		return 0
	}
	return offset
}

// GetRouteGroup 处理 GET /admin/api/route-groups/:group_id
func (h *Handler) GetRouteGroup(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.routeGroupSvc == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "route group service not configured"})
		return
	}
	limit := parseAdminListLimit(string(c.Query("limit")))
	offset := parseAdminListOffset(string(c.Query("offset")))
	detail, err := h.routeGroupSvc.GetRouteGroupDetail(ctx, c.Param("group_id"), limit, offset)
	if err != nil {
		writeAdminRouteGroupError(c, err)
		return
	}
	if h.trackRepo != nil && len(detail.Members) > 0 {
		ids := make([]string, 0, len(detail.Members))
		for _, member := range detail.Members {
			ids = append(ids, member.Member.TrackID)
		}
		if tracks, err := h.trackRepo.FindByIDs(ctx, ids); err == nil {
			for _, member := range detail.Members {
				member.Track = tracks[member.Member.TrackID]
			}
		}
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": detail})
}

type renameRouteGroupBody struct {
	Name string `json:"name"`
}

func (h *Handler) RenameRouteGroup(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.routeGroupSvc == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "route group service not configured"})
		return
	}
	var body renameRouteGroupBody
	data, err := c.Body()
	if err != nil || json.Unmarshal(data, &body) != nil {
		c.JSON(http.StatusBadRequest, utils.H{"error": "invalid payload"})
		return
	}
	group, err := h.routeGroupSvc.RenameRouteGroup(ctx, c.Param("group_id"), body.Name)
	if err != nil {
		writeAdminRouteGroupError(c, err)
		return
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": group})
}

func (h *Handler) GetRouteGroupIntroduction(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.routeGroupSvc == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "route group service not configured"})
		return
	}
	introduction, err := h.routeGroupSvc.GetRouteIntroductionForEditing(ctx, c.Param("group_id"))
	if errors.Is(err, repository.ErrNotFound) {
		c.JSON(http.StatusOK, utils.H{"code": 0, "data": utils.H{"status": models.TrackRouteIntroductionStatusAutomatic}})
		return
	}
	if err != nil {
		writeAdminRouteGroupError(c, err)
		return
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": introduction})
}

func (h *Handler) SaveRouteGroupIntroduction(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.routeGroupSvc == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "route group service not configured"})
		return
	}
	var body models.TrackRouteIntroduction
	data, err := c.Body()
	if err != nil || json.Unmarshal(data, &body) != nil {
		c.JSON(http.StatusBadRequest, utils.H{"error": "invalid payload"})
		return
	}
	introduction, err := h.routeGroupSvc.SaveRouteIntroduction(ctx, c.Param("group_id"), &body)
	if err != nil {
		writeAdminRouteGroupError(c, err)
		return
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": introduction})
}

func (h *Handler) RemoveRouteGroupMember(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.routeGroupSvc == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "route group service not configured"})
		return
	}
	group, err := h.routeGroupSvc.RemoveRouteGroupMember(ctx, c.Param("group_id"), c.Param("track_id"))
	if err != nil {
		writeAdminRouteGroupError(c, err)
		return
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": group})
}

type setRepresentativeBody struct {
	TrackID string `json:"track_id"`
}

func (h *Handler) SetRouteGroupRepresentative(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.routeGroupSvc == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "route group service not configured"})
		return
	}
	var body setRepresentativeBody
	data, err := c.Body()
	if err != nil || json.Unmarshal(data, &body) != nil {
		c.JSON(http.StatusBadRequest, utils.H{"error": "invalid payload"})
		return
	}
	group, err := h.routeGroupSvc.SetRepresentativeTrack(ctx, c.Param("group_id"), body.TrackID)
	if err != nil {
		writeAdminRouteGroupError(c, err)
		return
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": group})
}

func writeAdminRouteGroupError(c *app.RequestContext, err error) {
	var iae *service.InvalidArgumentError
	switch {
	case errors.As(err, &iae):
		c.JSON(http.StatusBadRequest, utils.H{"error": err.Error()})
	case errors.Is(err, repository.ErrNotFound):
		c.JSON(http.StatusNotFound, utils.H{"error": "not found"})
	case errors.Is(err, repository.ErrForbidden):
		c.JSON(http.StatusForbidden, utils.H{"error": "forbidden"})
	default:
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
	}
}

// ----- 埋点同步摘要 -----

// ListAnalyticsSyncSummaries 处理 GET /admin/api/analytics/sync-summaries
//
// query：
//   - status: success / partial / failed，可空；
//   - limit:  每页条数（默认 20，最大 100）；
//   - offset: 起始偏移量（默认 0）。
func (h *Handler) ListAnalyticsSyncSummaries(ctx context.Context, c *app.RequestContext) {
	if h == nil || h.analyticsRepo == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "analytics repository not configured"})
		return
	}
	limit := parseAdminListLimit(string(c.Query("limit")))
	offset := parseNonNegativeInt(string(c.Query("offset")))
	status := strings.TrimSpace(string(c.Query("status")))
	items, err := h.analyticsRepo.ListSyncSummaries(ctx, status, limit, offset)
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	total, err := h.analyticsRepo.CountSyncSummaries(ctx, status)
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": utils.H{
		"items":       items,
		"total":       total,
		"limit":       limit,
		"offset":      offset,
		"has_more":    int64(offset+len(items)) < total,
		"next_offset": offset + len(items),
	}})
}

func parseNonNegativeInt(raw string) int {
	if strings.TrimSpace(raw) == "" {
		return 0
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < 0 {
		return 0
	}
	return v
}

// GetReleaseUploadCredential 处理 GET /admin/api/releases/upload-token
//
// 用于浏览器直传 APK 到 OSS：返回的是仅允许写入 release/ 目录的临时凭证。
// 可选 query：sub_dir，会在 release/ 下再加一层子目录，例如 sub_dir=android => release/android/。
func (h *Handler) GetReleaseUploadCredential(ctx context.Context, c *app.RequestContext) {
	if h == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "admin not configured"})
		return
	}
	if h.stsSvc == nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "oss sts not configured"})
		return
	}
	subDir := string(c.Query("sub_dir"))
	cred, err := h.stsSvc.GetReleaseUploadCredential(subDir)
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": cred})
}
