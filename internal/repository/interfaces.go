package repository

import (
	"context"

	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/tongyichu/track_server/internal/models"
)

const (
	// trackIDPrefix 是轨迹 ID 的固定业务前缀，便于与其他纯数字/纯编码 ID 区分。
	trackIDPrefix = "NO."
	// trackIDLength 是去掉前缀后的编码长度，固定为 8 位。
	trackIDLength = 8
	// trackIDBase 指定序列号转码时使用 36 进制，字符集为 0-9A-Z。
	trackIDBase = 36
	// trackIDSequenceLimit = 36^8，表示 8 位 base36 能容纳的序列总量上限。
	// 当序列值达到该阈值后，将无法再编码为固定 8 位，需要扩容编码长度或调整策略。
	trackIDSequenceLimit = 2821109907456 // 36^8
)

// Common repository errors.
var (
	// ErrNotFound indicates entity is not found in repository.
	ErrNotFound = errors.New("not found")
	// ErrAlreadyExists indicates entity creation conflicts with an existing unique key.
	ErrAlreadyExists = errors.New("already exists")
	// ErrForbidden indicates current user has no permission to operate the resource.
	ErrForbidden = errors.New("forbidden")
	// ErrConflict indicates an optimistic concurrency check failed.
	ErrConflict = errors.New("conflict")
)

// TrackRepository defines persistence operations for Track entities.
type TrackRepository interface {
	// NextTrackID 返回一个新的轨迹 ID。
	// 该接口的职责是“分配”ID，而不是“写入”记录，便于不同存储实现各自选择最可靠的序列来源。
	// 当前 MySQL 通过独立自增序列表保证全局唯一；其他实现则提供等价的本地序列能力以兼容测试环境。
	NextTrackID(ctx context.Context) (string, error)
	Create(ctx context.Context, t *models.Track) error
	Update(ctx context.Context, t *models.Track) error
	UpdateKeepingPreviewImages(ctx context.Context, t *models.Track) error
	FindByID(ctx context.Context, id string) (*models.Track, error)
	// FindByIDs returns existing tracks keyed by ID. Missing IDs are omitted.
	FindByIDs(ctx context.Context, ids []string) (map[string]*models.Track, error)
	FindRunningByUserID(ctx context.Context, userID int64) (*models.Track, error)
	StatsSummaryByUserID(ctx context.Context, userID int64) (*models.TrackUserStats, error)
	// ListByUserID 返回指定用户的轨迹列表（通常用于“我的轨迹”）。
	//
	// 约定：
	// - 仅返回未删除的轨迹；
	// - 列表默认按 start_time 倒序；
	// - 是否包含进行中的轨迹由具体实现决定（推荐只返回已结束轨迹）。
	ListByUserID(ctx context.Context, userID int64, cursor *models.TrackListCursor, limit int) ([]*models.Track, error)
	// Public profile lists exclude private, deleted, running and unuploaded tracks before pagination.
	ListPublicByUserID(ctx context.Context, userID int64, cursor *models.TrackListCursor, limit int) ([]*models.Track, error)
	CountPublicByUserID(ctx context.Context, userID int64) (int64, error)
	// ListRecommend 返回公开、已完成的推荐轨迹；cityCode 非空时仅返回对应城市的轨迹。
	ListRecommend(ctx context.Context, userID int64, cityCode string, cursor *models.TrackListCursor, limit int) ([]*models.Track, error)
	// Search 返回标题匹配的公开轨迹；cityCode、trackType 非空时分别按城市和运动类型精确筛选。
	Search(ctx context.Context, keyword, cityCode, trackType string, cursor *models.TrackListCursor, limit int, distance ...models.TrackDistanceRange) ([]*models.Track, error)
	// CountSearch 统计同一搜索条件下可展示的全部轨迹，不受分页游标影响。
	CountSearch(ctx context.Context, keyword, cityCode, trackType string, distance ...models.TrackDistanceRange) (int64, error)
	// ListShaped 返回带象形标签的公开已上传轨迹，按开始时间倒序游标分页。
	ListShaped(ctx context.Context, cityCode string, cursor *models.TrackListCursor, limit int) ([]*models.Track, error)
	// ListActivityStartTimes 返回用户一年区间内已完成、已上传轨迹的开始时间。
	ListActivityStartTimes(ctx context.Context, userID int64, from, until time.Time) ([]time.Time, error)
	// ListAll 返回全量轨迹列表（按 start_time desc, id desc）。
	//
	// 约定：
	// - 仅返回未删除的轨迹（status != deleted），但不区分 is_running，便于管理后台一窥全貌；
	// - cursor==nil 表示首页；非 nil 时取 (start_time, id) 严格小于游标的记录；
	// - limit<=0 时实现应使用合理默认值（建议 20）；
	// - 仅供管理后台使用。
	ListAll(ctx context.Context, cursor *models.TrackListCursor, limit int) ([]*models.Track, error)
	// CountAll 返回全量未删除轨迹数量。仅供管理后台使用。
	CountAll(ctx context.Context) (int64, error)
	ListPreviewBackfill(ctx context.Context, cursor *models.TrackListCursor, limit int) ([]*models.Track, error)
	PreviewBackfillCounts(ctx context.Context) (pending, withoutRaw int64, err error)
	ListDescriptionBackfill(ctx context.Context, cursor *models.TrackListCursor, limit, targetRuleVersion int) ([]*models.Track, error)
	DescriptionBackfillCounts(ctx context.Context, targetRuleVersion int) (pending, withoutRaw int64, err error)
	FillAutoDescription(ctx context.Context, expected *models.Track, description string, targetRuleVersion int) (bool, error)
	// FillMissingPreviewImages updates only the preview group if the source and previous previews still match.
	FillMissingPreviewImages(ctx context.Context, expected *models.Track, images models.TrackPreviewImages) (bool, error)
	// ClearPreviewImages clears one track, or all non-deleted tracks when id is empty, and invalidates older tasks.
	ClearPreviewImages(ctx context.Context, id, resetVersion string) (int64, error)
}

// CompletedTrackSessionRepository supports idempotent retries for completed recordings.
type CompletedTrackSessionRepository interface {
	FindCompletedBySessionID(ctx context.Context, userID int64, sessionID string) (*models.Track, error)
}

// AdminTrackStatisticsRepository is an additive, management-only capability.
// TrackRepository deliberately does not embed it so business repositories and
// call sites keep their existing contract.
type AdminTrackStatisticsRepository interface {
	CountAdminUploadsBetween(ctx context.Context, start, end time.Time) (int64, error)
	CountAdminUploadUsersBetween(ctx context.Context, start, end time.Time) (int64, error)
	ListAdminDailyUploadCounts(ctx context.Context, start, end time.Time) ([]models.AdminDailyCount, error)
}

// AdminTrackTitleSearchRepository provides paginated fuzzy title search for the admin list.
type AdminTrackTitleSearchRepository interface {
	ListAdminTracksByTitle(ctx context.Context, title string, cursor *models.TrackListCursor, limit int) ([]*models.Track, int64, error)
}

// AdminTrackListFilterRepository provides the combined server-side filters used by the admin track list.
type AdminTrackListFilterRepository interface {
	ListAdminTracks(ctx context.Context, filter AdminTrackListFilter, cursor *models.TrackListCursor, limit int) ([]*models.Track, int64, error)
	CountAdminTrackMissing(ctx context.Context, filter AdminTrackListFilter) (map[string]int64, error)
}

type AdminTrackListFilter struct {
	Title     string
	Keyword   string
	TrackType string
	// CityCode 单城市精确筛选；CityCodes 为省份展开的城市集合，两者同时存在时取交集语义中的 CityCode 优先。
	CityCode               string
	CityCodes              []string
	Status                 *models.TrackStatus
	IsFeatured             *bool
	UserIDs                []int64
	Missing                string
	PlaceCandidateTrackIDs []string
}

// AdminUserListFilterRepository provides combined server-side filters for the admin user list.
type AdminUserListFilterRepository interface {
	ListAdminUsers(ctx context.Context, filter AdminUserListFilter, cursor *models.UserListCursor, limit int) ([]*models.User, int64, error)
}

type AdminUserListFilter struct {
	// UserIDs 为 nil 时不限制；非 nil 空集匹配空列表。ExcludeUserIDs 反转为排除集合。
	UserIDs        []int64
	ExcludeUserIDs bool
	Title          string
	IsInternal     *bool
	CityCode       string
	Gender         string
	ZodiacSign     string
	Restricted     *bool
	// ProvinceCode 按用户资料所在省份精确筛选；与 CityCode 同时设置时取交集。
	ProvinceCode string
}

// AdminCompanionListRepository provides the combined server-side filters used by the admin companion list.
type AdminCompanionListRepository interface {
	// ListAdminCompanions 按筛选条件返回同行会话（按 started_at desc, session_id desc），
	// 所有条件在仓储层参与总数统计与游标分页。
	ListAdminCompanions(ctx context.Context, filter AdminCompanionListFilter, cursor *models.CompanionSessionListCursor, limit int) ([]*models.CompanionSession, int64, error)
	// CountMembersBySessionIDs 批量统计每个会话的成员记录数（含曾加入后离开/移出的成员）。仅供管理后台使用。
	CountMembersBySessionIDs(ctx context.Context, sessionIDs []string) (map[string]int, error)
}

type AdminCompanionListFilter struct {
	SessionIDs []string
	Title      string
	TrackType  string
	Status     models.CompanionSessionStatus
	// OwnerIDs 限制发起人范围（昵称/省市筛选解析结果）；nil 表示不限制，非 nil 空切片表示无匹配。
	OwnerIDs []int64
}

// TrackCaloriesBackfiller is implemented by repositories that can repair
// historical tracks whose calories were not persisted by older clients.
type TrackCaloriesBackfiller interface {
	BackfillMissingCalories(ctx context.Context) (int64, error)
}

// TrackSubmissionRepository defines the audited lifecycle of user track submissions.
// Implementations must keep the current submission, its images and the appended event
// consistent within one storage transaction/atomic operation.
type TrackSubmissionRepository interface {
	SavePending(ctx context.Context, submission *models.TrackSubmission, event *models.TrackSubmissionEvent) error
	FindByTrackID(ctx context.Context, trackID string) (*models.TrackSubmission, error)
	FindBySubmissionID(ctx context.Context, submissionID string) (*models.TrackSubmission, error)
	ListByTrackIDs(ctx context.Context, trackIDs []string) (map[string]*models.TrackSubmission, error)
	FindApprovedTrackIDs(ctx context.Context, trackIDs []string) (map[string]bool, error)
	ListApprovedTrackIDs(ctx context.Context, limit int) ([]string, error)
	List(ctx context.Context, filter models.TrackSubmissionListFilter) ([]*models.TrackSubmission, error)
	Review(ctx context.Context, submissionID string, expectedRevision int64, status models.TrackSubmissionStatus, reviewer, reason string, now time.Time, event *models.TrackSubmissionEvent) error
	Withdraw(ctx context.Context, trackID string, userID int64, now time.Time, event *models.TrackSubmissionEvent) error
	Invalidate(ctx context.Context, trackID, reason string, now time.Time, event *models.TrackSubmissionEvent) error
	ListEvents(ctx context.Context, submissionID string) ([]*models.TrackSubmissionEvent, error)
}

// AdminTrackSubmissionStatisticsRepository exposes read-only submission counts
// without changing the submission lifecycle contract.
type AdminTrackSubmissionStatisticsRepository interface {
	CountAdminSubmissionsBetween(ctx context.Context, start, end time.Time) (int64, error)
	CountAdminSubmissionsByStatus(ctx context.Context, status models.TrackSubmissionStatus) (int64, error)
}

// encodeTrackID 将全局递增序列编码成业务侧使用的轨迹 ID。
// 编码规则：
//  1. 输入必须是大于 0 的正整数序列；
//  2. 使用 base36 编码得到仅由 0-9A-Z 组成的字符串；
//  3. 不足 8 位时左侧补 0；
//  4. 最终统一加上固定前缀 "NO."。
//
// 例如：
//   - 1    -> NO.00000001
//   - 35   -> NO.0000000Z
//   - 36   -> NO.00000010
func encodeTrackID(sequence uint64) (string, error) {
	if sequence == 0 {
		return "", errors.New("track id sequence must be greater than 0")
	}
	if sequence >= trackIDSequenceLimit {
		return "", fmt.Errorf("track id sequence %d exceeds max encodable value", sequence)
	}

	encoded := strings.ToUpper(strconv.FormatUint(sequence, trackIDBase))
	if len(encoded) > trackIDLength {
		return "", fmt.Errorf("track id %q exceeds %d characters", encoded, trackIDLength)
	}
	if len(encoded) == trackIDLength {
		return trackIDPrefix + encoded, nil
	}
	return trackIDPrefix + strings.Repeat("0", trackIDLength-len(encoded)) + encoded, nil
}

// TrackWaypointRepository defines persistence operations for track multimedia waypoints.
type TrackWaypointRepository interface {
	Create(ctx context.Context, waypoint *models.TrackWaypoint) error
	ListByTrackID(ctx context.Context, trackID string) ([]*models.TrackWaypoint, error)
}

// TrackMapRepository defines persistence operations for async map index building.
type TrackMapRepository interface {
	EnqueueIndexJob(ctx context.Context, trackID string, runAt time.Time) error
	ClaimPendingIndexJobs(ctx context.Context, workerID string, now time.Time, limit int) ([]*models.TrackMapIndexJob, error)
	MarkIndexJobSucceeded(ctx context.Context, trackID string, now time.Time) error
	MarkIndexJobFailed(ctx context.Context, trackID, errMsg string, nextRunAt time.Time, now time.Time) error
	UpsertTrackGeoIndex(ctx context.Context, index *models.TrackGeoIndex) error
	CleanupDeletedTrack(ctx context.Context, trackID string) error
	HasTrackGeoIndex(ctx context.Context, trackID string) (bool, error)
	ListCompletedTracksMissingGeoIndex(ctx context.Context, limit int) ([]*models.Track, error)
	FindTrackGeoIndex(ctx context.Context, trackID string) (*models.TrackGeoIndex, error)
	ListAllTrackGeoIndexes(ctx context.Context) ([]*models.TrackGeoIndex, error)
	ListTrackGeoIndexes(ctx context.Context, filter models.TrackMapQueryFilter) ([]*models.TrackGeoIndex, error)
	CountTrackGeoIndexesByCity(ctx context.Context, filter models.TrackMapQueryFilter) ([]*models.TrackMapClusterItem, error)
	CountTrackGeoIndexesByArea(ctx context.Context, filter models.TrackMapQueryFilter) ([]*models.TrackMapClusterItem, error)
	FindRouteGroup(ctx context.Context, groupID string) (*models.TrackRouteGroup, error)
	ListRouteGroups(ctx context.Context, filter models.TrackMapQueryFilter) ([]*models.TrackRouteGroup, error)
	ListAllRouteGroups(ctx context.Context) ([]*models.TrackRouteGroup, error)
	ListAllRouteGroupMembers(ctx context.Context) ([]*models.TrackRouteGroupMember, error)
	ListRouteGroupSummaries(ctx context.Context, filter models.TrackMapQueryFilter) ([]*models.TrackRouteGroup, error)
	ListRouteGroupDirectory(ctx context.Context, filter models.TrackMapQueryFilter) ([]*models.TrackRouteGroup, error)
	CountRouteGroupSummaries(ctx context.Context, filter models.TrackMapQueryFilter) (int64, error)
	ListRouteGroupCandidates(ctx context.Context, index *models.TrackGeoIndex, limit int) ([]*models.TrackRouteGroupCandidate, error)
	ListGeoIndexesWithoutRouteGroup(ctx context.Context, limit int) ([]*models.TrackGeoIndex, error)
	UpsertRouteGroup(ctx context.Context, group *models.TrackRouteGroup) error
	UpsertRouteGroupMember(ctx context.Context, member *models.TrackRouteGroupMember) error
	ReplaceRouteGroups(ctx context.Context, groups []*models.TrackRouteGroup, members []*models.TrackRouteGroupMember) error
	FindRouteIntroductionByGroupID(ctx context.Context, groupID string) (*models.TrackRouteIntroduction, error)
	UpsertRouteIntroduction(ctx context.Context, introduction *models.TrackRouteIntroduction) error
	DeleteRouteGroupMember(ctx context.Context, groupID, trackID string) error
	ArchiveRouteGroup(ctx context.Context, groupID string, now time.Time) error
	ListRouteGroupMembers(ctx context.Context, groupID string, limit int) ([]*models.TrackRouteGroupMember, error)
	ListVisibleRouteGroupMembersPage(ctx context.Context, groupIDs []string, limit, offset int) ([]*models.TrackRouteGroupMember, error)
	CountVisibleRouteGroupMembers(ctx context.Context, groupIDs []string) (int64, error)
	FindRouteGroupByTrackID(ctx context.Context, trackID string) (*models.TrackRouteGroup, error)
	CountRouteGroupsByCity(ctx context.Context, filter models.TrackMapQueryFilter) ([]*models.TrackMapClusterItem, error)
	CountRouteGroupsByArea(ctx context.Context, filter models.TrackMapQueryFilter) ([]*models.TrackMapClusterItem, error)
	VisitRouteDepartures(ctx context.Context, filter models.TrackMapQueryFilter, visit func(models.TrackMapDeparture)) error
}

// UserRepository defines persistence operations for User entities.
type UserRepository interface {
	CreateIfNotExists(ctx context.Context, u *models.User) (*models.User, error)
	FindByID(ctx context.Context, id int64) (*models.User, error)
	FindByIDs(ctx context.Context, ids []int64) (map[int64]*models.User, error)
	FindByPhone(ctx context.Context, phone string) (*models.User, error)
	FindByNickname(ctx context.Context, nickname string) (*models.User, error)
	Update(ctx context.Context, u *models.User) error
	// BindPhone atomically claims a verified phone; another owner returns ErrAlreadyExists.
	BindPhone(ctx context.Context, userID int64, phone string) error
	UpdateLocation(ctx context.Context, userID int64, location models.UserLocation) error
	UpdateInternal(ctx context.Context, userID int64, isInternal bool) error
	// ListAll 返回全量用户列表（按 created_at desc, id desc）。
	//
	// 约定：
	// - cursor==nil 表示首页；非 nil 时取 (created_at, id) 严格小于游标的记录；
	// - limit<=0 时实现应使用一个合理默认值（建议 20）；
	// - 仅供管理后台使用，不应被业务接口调用。
	ListAll(ctx context.Context, cursor *models.UserListCursor, limit int) ([]*models.User, error)
	// CountAll 返回全量用户数量。仅供管理后台使用。
	CountAll(ctx context.Context) (int64, error)
}

// AdminUserStatisticsRepository exposes read-only user aggregates for the
// management dashboard without widening UserRepository.
type AdminUserStatisticsRepository interface {
	CountAdminUsersBetween(ctx context.Context, start, end time.Time) (int64, error)
	ListAdminDailyUserCounts(ctx context.Context, start, end time.Time) ([]models.AdminDailyCount, error)
}

// AdminDashboardStatisticsRepository aggregates read-only operational metrics
// across business repositories. It is intentionally separate from the write
// contracts so dashboard evolution cannot affect client business flows.
type AdminDashboardStatisticsRepository interface {
	GetAdminTrackStatistics(ctx context.Context, start, end time.Time) (*models.AdminTrackStatistics, error)
	GetAdminDashboardStatistics(ctx context.Context, query models.AdminDashboardQuery) (*models.AdminDashboardStatistics, error)
	GetAdminUserDistributionStatistics(ctx context.Context) (*models.AdminUserDistributionStats, error)
	GetAdminUserLastLoginTimes(ctx context.Context, userIDs []int64) (map[int64]time.Time, error)
	GetAdminCompanionStatistics(ctx context.Context, query models.AdminDashboardQuery) (*models.AdminDashboardCompanionStats, error)
	GetAdminMapModeStatistics(ctx context.Context) (*models.AdminMapModeStatistics, error)
	GetAdminCompanionUsageStatistics(ctx context.Context, days int, now time.Time) (*models.AdminCompanionUsageStatistics, error)
}

// AccountRestrictionRepository defines persistence operations for management-center account restrictions.
type AccountRestrictionRepository interface {
	CreateAccountRestriction(ctx context.Context, restriction *models.AccountRestriction) error
	FindActiveAccountRestriction(ctx context.Context, userID int64, now time.Time) (*models.AccountRestriction, error)
	ListAccountRestrictionsByUserID(ctx context.Context, userID int64, limit int) ([]*models.AccountRestriction, error)
	RevokeActiveAccountRestrictions(ctx context.Context, userID int64, operator string, now time.Time) (int64, error)
	RevokeAccountRestriction(ctx context.Context, userID, restrictionID int64, now time.Time) (int64, error)
}

// CollectRepository defines persistence operations for track collections.
type CollectRepository interface {
	IsCollected(ctx context.Context, userID int64, trackID string) (bool, error)
	ListCollectedByTrackIDs(ctx context.Context, userID int64, trackIDs []string) (map[string]bool, error)
	// ListByUserID lists collect records of a user in reverse chronological order.
	//
	// Order: created_at desc, track_id desc.
	// Cursor condition: (created_at, track_id) strictly less than cursor.
	ListByUserID(ctx context.Context, userID int64, cursor *models.TrackCollectCursor, limit int) ([]*models.TrackCollect, error)
	// RemoveByTrackID removes all collect records of the given track.
	// It is used to keep track_collects consistent when a track is deleted.
	RemoveByTrackID(ctx context.Context, trackID string) error
	// CountByTrackIDs 批量返回轨迹的收藏总数（track_id -> count）。
	//
	// 约定：
	// - 入参 trackIDs 允许重复/包含空串，实现应自行去重并忽略空串；
	// - 返回 map 中“未出现的 track_id”视为 0（调用方可直接用 map[key] 的零值）；
	// - 该统计与当前鉴权用户无关，仅表示全量收藏总数。
	CountByTrackIDs(ctx context.Context, trackIDs []string) (map[string]int64, error)
	AddCollect(ctx context.Context, userID int64, trackID string) error
	RemoveCollect(ctx context.Context, userID int64, trackID string) error
}

// FollowRepository defines persistence operations for one-way user follow relationships.
type FollowRepository interface {
	IsFollowing(ctx context.Context, followerUserID int64, followeeUserID int64) (bool, error)
	AddFollow(ctx context.Context, followerUserID int64, followeeUserID int64) error
	RemoveFollow(ctx context.Context, followerUserID int64, followeeUserID int64) error
	// ListFollowing lists users followed by userID in reverse chronological order.
	//
	// Order: created_at desc, followee_user_id desc.
	// Cursor condition: (created_at, followee_user_id) strictly less than cursor.
	ListFollowing(ctx context.Context, userID int64, cursor *models.UserFollowCursor, limit int) ([]*models.UserFollow, error)
	// ListFollowers lists users following userID in reverse chronological order.
	//
	// Order: created_at desc, follower_user_id desc.
	// Cursor condition: (created_at, follower_user_id) strictly less than cursor.
	ListFollowers(ctx context.Context, userID int64, cursor *models.UserFollowCursor, limit int) ([]*models.UserFollow, error)
	CountFollowing(ctx context.Context, userID int64) (int64, error)
	CountFollowers(ctx context.Context, userID int64) (int64, error)
	// CountFollowersByUserIDs 批量统计当前页粉丝数；缺失 ID 视为 0。
	CountFollowersByUserIDs(ctx context.Context, userIDs []int64) (map[int64]int64, error)
}

// NavigationRepository defines persistence operations for track navigation usage records.
//
// 设计说明：
// - “导航使用次数”按记录数统计（一次使用写一条记录），用于在列表接口展示轨迹被其他用户使用的次数。
// - 该统计与当前鉴权用户无关，只表示全量使用次数；服务层会在写入时避免记录“自己导航自己的轨迹”。
type NavigationRepository interface {
	// AddNavigation records one navigation usage for a track.
	AddNavigation(ctx context.Context, navigatorUserID int64, trackID string) error
	// CountByTrackIDs returns navigation usage count of each track.
	//
	// 约定与 CollectRepository.CountByTrackIDs 保持一致：
	// - 入参允许重复/包含空串，实现应自行去重并忽略空串；
	// - 返回 map 中未出现的 track_id 视为 0。
	CountByTrackIDs(ctx context.Context, trackIDs []string) (map[string]int64, error)
	// ListByUserID returns confirmed navigation rows in reverse chronological order.
	ListByUserID(ctx context.Context, userID int64, limit int) ([]*models.TrackNavigation, error)
}

// NavigationResultRepository links a usage to its author's stable recording session.
type NavigationResultRepository interface {
	AddNavigationWithResult(ctx context.Context, navigatorUserID int64, trackID, resultSessionID string) error
	DeleteNavigationResult(ctx context.Context, navigatorUserID int64, resultSessionID string) error
}

type NavigationResultTrackRepository interface {
	ListResultTracks(ctx context.Context, trackID string, viewerID int64, cursor *models.TrackListCursor, limit int) ([]*models.Track, error)
}

// RecommendationRepository stores immutable feed sessions and offline aggregates.
type RecommendationRepository interface {
	SaveFeedSession(ctx context.Context, session *models.RecommendationFeedSession) error
	GetFeedSession(ctx context.Context, requestID string) (*models.RecommendationFeedSession, error)
	DeleteExpiredFeedSessions(ctx context.Context, now time.Time, limit int) (int64, error)
	GetUserProfile(ctx context.Context, userID int64) (*models.RecommendationUserProfile, error)
	UpsertUserProfiles(ctx context.Context, profiles []*models.RecommendationUserProfile) error
	ListItemStats(ctx context.Context, trackIDs []string) (map[string]*models.RecommendationItemStats, error)
	UpsertItemStats(ctx context.Context, stats []*models.RecommendationItemStats) error
}

// AchievementRepository defines persistence operations for earned achievement rewards.
type AchievementRepository interface {
	// UpsertUserReward stores an earned reward if the user has not earned it yet.
	// It returns true when a new record is created and false when the reward already exists.
	UpsertUserReward(ctx context.Context, reward *models.UserAchievementReward) (bool, error)
	ListUserRewards(ctx context.Context, userID int64) ([]*models.UserAchievementReward, error)
	ListRecentUserRewards(ctx context.Context, userID int64, limit int) ([]*models.UserAchievementReward, error)
}

// LoginLogRepository defines persistence operations for login logs.
type LoginLogRepository interface {
	Create(ctx context.Context, log *models.LoginLog) error
	ListByUserID(ctx context.Context, userID int64, limit int) ([]*models.LoginLog, error)
}

// AppReleaseRepository defines persistence operations for App release records.
//
// 设计说明：
// - Upsert 以 (platform, version_code) 作为唯一键，便于管理后台对同一版本反复编辑；
// - List 按 (platform, status) 过滤，按 version_code 倒序返回；
// - GetLatestPublished 用于客户端升级检查，返回该平台 status=published 中 version_code 最大的一条。
type AppReleaseRepository interface {
	Upsert(ctx context.Context, release *models.AppRelease) error
	GetByID(ctx context.Context, id int64) (*models.AppRelease, error)
	GetByPlatformVersion(ctx context.Context, platform models.AppReleasePlatform, versionCode int64) (*models.AppRelease, error)
	List(ctx context.Context, filter models.AppReleaseListFilter) ([]*models.AppRelease, error)
	GetLatestPublished(ctx context.Context, platform models.AppReleasePlatform) (*models.AppRelease, error)
	UpdateLatestPublishedPolicy(ctx context.Context, platform models.AppReleasePlatform, update models.AppReleasePolicyUpdate) (*models.AppRelease, error)
	Delete(ctx context.Context, id int64) error
}

// AppReleaseChangelogRepository defines persistence for release changelogs.
//
// 设计说明：
// - changelog 独立于发布记录保存，发布记录（及安装包文件）删除后仍完整留存；
// - Upsert 以 (platform, version_code) 为唯一键，重复发布同版本覆盖说明；
// - List 按 version_code 倒序返回。
type AppReleaseChangelogRepository interface {
	Upsert(ctx context.Context, entry *models.AppReleaseChangelog) error
	List(ctx context.Context, platform models.AppReleasePlatform) ([]*models.AppReleaseChangelog, error)
}

// AppClientStatsRepository defines persistence for client device activity stats.
//
// 设计说明：
//   - TouchClientDevice 以 device_id 幂等 upsert 设备最近活跃信息；同一本地自然日内
//     设备首次出现时对 (日期, 平台, 版本) 活跃计数 +1，重复出现不重复计数；
//   - GetClientStatistics 聚合最近 days 天：活跃设备按 last_seen_at 去重，
//     分布维度空值归为「未知」，趋势按服务端本地自然日分桶。
type AppClientStatsRepository interface {
	TouchClientDevice(ctx context.Context, device *models.AppClientDevice) error
	GetClientStatistics(ctx context.Context, days int) (*models.AppClientStatistics, error)
}

// FeedbackRepository defines persistence operations for user feedback records.
type FeedbackRepository interface {
	GetCorrectionConfig(ctx context.Context) (*models.FeedbackCorrectionConfig, error)
	SaveCorrectionConfig(ctx context.Context, config *models.FeedbackCorrectionConfig, expectedVersion int64) error
	Create(ctx context.Context, feedback *models.Feedback) error
	FindByFeedbackID(ctx context.Context, feedbackID string) (*models.Feedback, error)
	List(ctx context.Context, filter models.FeedbackListFilter) ([]*models.Feedback, error)
	CountByUserAndStatuses(ctx context.Context, userID int64, statuses []models.FeedbackStatus) (int64, error)
	UpdateStatus(ctx context.Context, feedbackID string, status models.FeedbackStatus, reply string) error
	UpdateCorrectionStatus(ctx context.Context, feedbackID string, status models.FeedbackStatus, reply string, correction *models.FeedbackCorrection, expectedRevision int64) error
}

// AnalyticsRepository defines persistence operations for analytics sync audits.
type AnalyticsRepository interface {
	CreateSyncSummary(ctx context.Context, summary *models.AnalyticsSyncSummary) error
	ListSyncSummaries(ctx context.Context, status string, limit, offset int) ([]*models.AnalyticsSyncSummary, error)
	CountSyncSummaries(ctx context.Context, status string) (int64, error)
}

// CompanionRepository defines persistence operations for companion session control plane.
type CompanionRepository interface {
	TransferOwner(ctx context.Context, sessionID string, ownerID, targetID int64) (*models.CompanionSession, error)
	CreateSession(ctx context.Context, session *models.CompanionSession) error
	UpdateSession(ctx context.Context, session *models.CompanionSession) error
	FindSessionByID(ctx context.Context, sessionID string) (*models.CompanionSession, error)
	FindSessionByJoinToken(ctx context.Context, joinToken string) (*models.CompanionSession, error)
	FindActiveSessionByUserID(ctx context.Context, userID int64) (*models.CompanionSession, error)
	ListSessionsByUserID(ctx context.Context, userID int64, cursor *models.CompanionSessionListCursor, limit int) ([]*models.CompanionSession, error)
	CountSessionsByUserID(ctx context.Context, userID int64) (int64, error)
	// ListActiveSessions returns all sessions whose status is active, capped by limit.
	// Used by the nearby companion listing.
	ListActiveSessions(ctx context.Context, limit int) ([]*models.CompanionSession, error)
	// ListAllSessions 返回全量同行会话（按 started_at desc, session_id desc），不区分 status。
	//
	// 约定：
	// - cursor==nil 表示首页；非 nil 时取 (started_at, session_id) 严格小于游标的记录；
	// - limit<=0 时实现应使用合理默认值（建议 20）；
	// - 仅供管理后台使用。
	ListAllSessions(ctx context.Context, cursor *models.CompanionSessionListCursor, limit int) ([]*models.CompanionSession, error)
	// CountAllSessions 返回全量会话数量。仅供管理后台使用。
	CountAllSessions(ctx context.Context) (int64, error)

	UpsertMember(ctx context.Context, member *models.CompanionSessionMember) error
	FindMember(ctx context.Context, sessionID string, userID int64) (*models.CompanionSessionMember, error)
	ListMembers(ctx context.Context, sessionID string) ([]*models.CompanionSessionMember, error)
	CountMembersByStatus(ctx context.Context, sessionID string, status models.CompanionMemberStatus) (int64, error)

	UpsertPosition(ctx context.Context, position *models.CompanionLivePosition) error
	ListPositions(ctx context.Context, sessionID string) ([]*models.CompanionLivePosition, error)
	DeletePositions(ctx context.Context, sessionID string) error

	// InsertDanmaku inserts one danmaku record and assigns its auto-incremented ID into d.ID.
	InsertDanmaku(ctx context.Context, d *models.CompanionDanmaku) error
	// CountDanmakuByMemberSince returns how many danmakus the given member has sent in [since, now].
	// Used for per-member rate limiting (e.g., max N msgs / window seconds).
	CountDanmakuByMemberSince(ctx context.Context, sessionID string, userID int64, since time.Time) (int64, error)
	// CountDanmakuBySessionSince returns how many danmakus were sent in the session in [since, now].
	// Used for session-level aggregate rate limiting.
	CountDanmakuBySessionSince(ctx context.Context, sessionID string, since time.Time) (int64, error)
	// ListDanmakusBySessionID 按 created_at desc, id desc 返回某场会话最近的弹幕，
	// limit<=0 时实现应使用合理默认值（建议 200）。仅供管理后台使用。
	ListDanmakusBySessionID(ctx context.Context, sessionID string, limit int) ([]*models.CompanionDanmaku, error)
	// DeleteDanmakusBySessionEndedBefore 删除「status=ended 且 ended_at < deadline」对应 session 的所有弹幕，返回删除行数。
	//
	// 约定：
	// - active session 的弹幕不会被清理；
	// - 找不到符合条件的 session 视为正常情况，返回 (0, nil)；
	// - MySQL 实现按 LIMIT 分批删除，避免长事务；
	// - Mongo 暂未实现，返回 not implemented。
	DeleteDanmakusBySessionEndedBefore(ctx context.Context, deadline time.Time) (int64, error)

	// InsertEvent inserts one companion event and assigns its auto-incremented ID into event.ID.
	InsertEvent(ctx context.Context, event *models.CompanionEvent) error
	// FindEventByClientEventID returns the event written with the same idempotency key.
	FindEventByClientEventID(ctx context.Context, sessionID, clientEventID string) (*models.CompanionEvent, error)
	// CountEventsBySessionID returns how many key events have been recorded for the session.
	CountEventsBySessionID(ctx context.Context, sessionID string) (int64, error)
	// ListEventsBySessionID lists key events by event_time/id, either ascending or descending.
	ListEventsBySessionID(ctx context.Context, sessionID string, cursor *models.CompanionEventCursor, limit int, ascending bool) ([]*models.CompanionEvent, error)
}
