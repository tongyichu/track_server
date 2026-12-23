package service

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/tongyichu/track_server/internal/models"
	"github.com/tongyichu/track_server/internal/repository"
)

const defaultAvatarURLPrefix = "/api/v1/static/default_avatars/"

var defaultAvatarFiles = [...]string{"girl_01.png", "girl_2.png", "boy_01.png", "boy_02.png"}

var (
	ErrNoFieldsToUpdate      = errors.New("no fields to update")
	ErrAvatarURLRequired     = errors.New("avatar_url is required")
	ErrNameRequired          = errors.New("name is required")
	ErrInvalidGender         = errors.New("gender must be empty, male or female")
	ErrInvalidBirthday       = errors.New("birthday must be empty or a valid YYYY-MM-DD date between 1900-01-01 and today")
	ErrInvalidBackgroundURL  = errors.New("background_url must be an HTTP(S) URL of at most 2048 bytes or empty")
	ErrBackgroundUnavailable = errors.New("background image could not be cached")
	ErrCannotFollowSelf      = errors.New("cannot follow yourself")
)

// UserService provides business logic related to user profile and settings.
type UserService struct {
	activity        userActivityWindow
	messages        *MessageService
	likes           repository.TrackLikeRepository
	users           repository.UserRepository
	tracks          repository.TrackRepository
	navigations     repository.NavigationRepository
	follows         repository.FollowRepository
	achievements    *AchievementService
	restrictions    *AccountRestrictionService
	avatarCache     *AssetCacheService
	backgroundCache *AssetCacheService
}

// UserProfilePatch describes optional user profile fields that can be updated.
//
// Note:
// - AvatarURL/Name requires non-empty when provided.
// - Signature can be empty string to clear when provided.
type UserProfilePatch struct {
	AvatarURL     *string
	Name          *string
	Signature     *string
	BackgroundURL *string
	Gender        *string
	Birthday      *string
}

// NewUserService constructs a new UserService.
func NewUserService(users repository.UserRepository) *UserService {
	return &UserService{users: users}
}

func (s *UserService) FindByPhone(ctx context.Context, phone string) (*models.User, error) {
	if s == nil || s.users == nil {
		return nil, errors.New("user service not configured")
	}
	if phone == "" {
		return nil, errors.New("phone is required")
	}
	return s.users.FindByPhone(ctx, phone)
}

// SetTrackRepository 设置轨迹仓储，用于用户统计信息（里程/轨迹数等）。
func (s *UserService) SetTrackRepository(repo repository.TrackRepository) {
	s.tracks = repo
}

// SetNavigationRepository 设置导航记录仓储，用于用户统计信息（轨迹被使用次数等）。
func (s *UserService) SetNavigationRepository(repo repository.NavigationRepository) {
	s.navigations = repo
}

// SetFollowRepository 设置用户关注关系仓储。
func (s *UserService) SetFollowRepository(repo repository.FollowRepository) {
	s.follows = repo
}

type userTrackStatsProvider interface {
	StatsByUserID(ctx context.Context, userID int64) (trackCount int64, totalDistance float64, err error)
}

type userTrackUsedCounter interface {
	CountByTrackOwnerUserID(ctx context.Context, ownerUserID int64) (int64, error)
}

// UserStats 是 GetUserDetail 额外返回的统计信息。
type UserStats struct {
	TotalDistance  float64 `json:"total_distance"`
	TrackCount     int64   `json:"track_count"`
	TrackUsedCount int64   `json:"track_used_count"`
}

// UserProfileDetail is the safe profile payload returned by user detail APIs.
type UserProfileDetail struct {
	ReceivedLikeCount int64     `json:"received_like_count"`
	ID                int64     `json:"id"`
	Nickname          string    `json:"nickname"`
	AvatarURL         string    `json:"avatar_url"`
	Signature         string    `json:"signature"`
	BackgroundURL     string    `json:"background_url"`
	Gender            *string   `json:"gender,omitempty"`
	Birthday          *string   `json:"birthday,omitempty"`
	ZodiacSign        *string   `json:"zodiac_sign,omitempty"`
	ProvinceCode      *string   `json:"province_code,omitempty"`
	ProvinceName      *string   `json:"province_name,omitempty"`
	CityCode          *string   `json:"city_code,omitempty"`
	CityName          *string   `json:"city_name,omitempty"`
	Phone             string    `json:"phone,omitempty"`
	ClientLanguage    string    `json:"client_language,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`

	TotalDistance  float64 `json:"total_distance"`
	TrackCount     int64   `json:"track_count"`
	TrackUsedCount int64   `json:"track_used_count"`
	FollowingCount int64   `json:"following_count"`
	FollowerCount  int64   `json:"follower_count"`
	IsFollowing    bool    `json:"is_following"`
	IsSelf         bool    `json:"is_self"`

	Achievement *models.UserProfileAchievement `json:"achievement,omitempty"`

	AccountRestriction *models.AccountRestriction `json:"account_restriction,omitempty"`
}

type UserFollowListInput struct {
	Cursor string
	Limit  int
}

type UserFollowListItem struct {
	ID             int64     `json:"id"`
	Nickname       string    `json:"nickname"`
	AvatarURL      string    `json:"avatar_url"`
	Signature      string    `json:"signature"`
	FollowingCount int64     `json:"following_count"`
	FollowerCount  int64     `json:"follower_count"`
	IsFollowing    bool      `json:"is_following"`
	CreatedAt      time.Time `json:"created_at"`
}

type UserFollowListPage struct {
	Items      []*UserFollowListItem `json:"items"`
	NextCursor string                `json:"next_cursor,omitempty"`
	HasMore    bool                  `json:"has_more"`
	TotalCount int64                 `json:"total_count"`
}

// GetUserStats 返回用户维度的统计信息。
// - 总里程：来自 track_records（按“我的轨迹”口径：排除删除与进行中）。
// - 轨迹总数：在上面基础上进一步过滤 raw_track_url 为空的记录。
// - 轨迹被使用总次数：来自 track_navigations（统计该用户轨迹被导航使用的记录数）。
func (s *UserService) GetUserStats(ctx context.Context, userID int64) (*UserStats, error) {
	stats := &UserStats{}
	if userID <= 0 {
		return stats, errors.New("userID is required")
	}

	// track_records 聚合
	if s.tracks != nil {
		if p, ok := s.tracks.(userTrackStatsProvider); ok {
			cnt, dist, err := p.StatsByUserID(ctx, userID)
			if err != nil {
				return nil, err
			}
			stats.TrackCount = cnt
			stats.TotalDistance = dist
		} else {
			// fallback：逐页扫描（用于非 SQL/测试实现）。
			var (
				cursor *models.TrackListCursor
				limit  = 200
			)
			for page := 0; page < 1000; page++ { // guard: 避免异常实现导致死循环
				items, err := s.tracks.ListByUserID(ctx, userID, cursor, limit)
				if err != nil {
					return nil, err
				}
				if len(items) == 0 {
					break
				}
				for _, t := range items {
					if t == nil {
						continue
					}
					if t.RawTrackURL != "" {
						stats.TrackCount++
					}
					stats.TotalDistance += t.Distance
				}
				last := items[len(items)-1]
				cursor = &models.TrackListCursor{StartTime: last.StartTime, ID: last.ID}
				if len(items) < limit {
					break
				}
			}
		}
	}

	// track_navigations 统计：优先走仓储侧聚合（MySQL join），否则 fallback 为基于 trackIDs 的累加。
	if s.navigations != nil {
		if c, ok := s.navigations.(userTrackUsedCounter); ok {
			used, err := c.CountByTrackOwnerUserID(ctx, userID)
			if err != nil {
				return nil, err
			}
			stats.TrackUsedCount = used
		} else if s.tracks != nil {
			// fallback：先拿到该用户所有轨迹 ID，再按 track_id 统计并求和。
			trackIDs := make([]string, 0, 64)
			var cursor *models.TrackListCursor
			limit := 200
			for page := 0; page < 1000; page++ {
				items, err := s.tracks.ListByUserID(ctx, userID, cursor, limit)
				if err != nil {
					return nil, err
				}
				if len(items) == 0 {
					break
				}
				for _, t := range items {
					if t != nil && t.ID != "" {
						trackIDs = append(trackIDs, t.ID)
					}
				}
				last := items[len(items)-1]
				cursor = &models.TrackListCursor{StartTime: last.StartTime, ID: last.ID}
				if len(items) < limit {
					break
				}
			}
			m, err := s.navigations.CountByTrackIDs(ctx, trackIDs)
			if err != nil {
				return nil, err
			}
			var total int64
			for _, v := range m {
				total += v
			}
			stats.TrackUsedCount = total
		}
	}

	return stats, nil
}

// SetAvatarCache 设置用户头像本地缓存服务。
// 未设置时，GetUserProfile 将直接返回仓储中的原始 AvatarURL。
func (s *UserService) SetAvatarCache(cache *AssetCacheService) {
	s.avatarCache = cache
}

func (s *UserService) SetBackgroundCache(cache *AssetCacheService) {
	s.backgroundCache = cache
}

func (s *UserService) SetAchievementService(achievementSvc *AchievementService) {
	s.achievements = achievementSvc
}

func (s *UserService) SetAccountRestrictionService(restrictionSvc *AccountRestrictionService) {
	s.restrictions = restrictionSvc
}

// EnsureUser makes sure the user exists in persistence layer.
func (s *UserService) EnsureUser(ctx context.Context, userID int64, language string) (*models.User, error) {
	if userID <= 0 {
		return nil, errors.New("userID is required")
	}
	user := &models.User{ID: userID, ClientLanguage: language}
	return s.users.CreateIfNotExists(ctx, user)
}

// GetUserProfile returns the detail of a user.
func (s *UserService) GetUserProfile(ctx context.Context, userID int64) (*models.User, error) {
	if userID <= 0 {
		return nil, errors.New("userID is required")
	}
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	clone := *user
	user = &clone
	s.decorateUserAvatar(ctx, user)
	s.decorateUserBackground(ctx, user)
	return user, nil
}

func (s *UserService) GetUserProfileDetail(ctx context.Context, viewerUserID int64, targetUserID int64) (*UserProfileDetail, error) {
	if viewerUserID <= 0 || targetUserID <= 0 {
		return nil, errors.New("userID is required")
	}
	user, err := s.GetUserProfile(ctx, targetUserID)
	if err != nil {
		return nil, err
	}
	stats, err := s.GetUserStats(ctx, targetUserID)
	if err != nil {
		return nil, err
	}
	isSelf := viewerUserID == targetUserID
	detail := &UserProfileDetail{
		ID:             user.ID,
		Nickname:       user.Nickname,
		AvatarURL:      user.AvatarURL,
		Signature:      user.Signature,
		BackgroundURL:  user.BackgroundURL,
		CreatedAt:      user.CreatedAt,
		UpdatedAt:      user.UpdatedAt,
		TotalDistance:  stats.TotalDistance,
		TrackCount:     stats.TrackCount,
		TrackUsedCount: stats.TrackUsedCount,
		IsSelf:         isSelf,
	}
	if isSelf {
		detail.Gender = &user.Gender
		detail.Birthday = &user.Birthday
		zodiacSign := zodiacSignFromBirthday(user.Birthday)
		detail.ZodiacSign = &zodiacSign
		detail.ProvinceCode = &user.ProvinceCode
		detail.ProvinceName = &user.ProvinceName
		detail.CityCode = &user.CityCode
		detail.CityName = &user.CityName
		detail.Phone = user.Phone
		detail.ClientLanguage = user.ClientLanguage
		if s.restrictions != nil {
			restriction, err := s.restrictions.FindActive(ctx, targetUserID)
			if err != nil {
				if !errors.Is(err, repository.ErrNotFound) {
					return nil, err
				}
			} else {
				detail.AccountRestriction = restriction
			}
		}
	}
	if s.follows != nil {
		following, err := s.follows.CountFollowing(ctx, targetUserID)
		if err != nil {
			return nil, err
		}
		followers, err := s.follows.CountFollowers(ctx, targetUserID)
		if err != nil {
			return nil, err
		}
		detail.FollowingCount = following
		detail.FollowerCount = followers
		if !isSelf {
			detail.IsFollowing, err = s.follows.IsFollowing(ctx, viewerUserID, targetUserID)
			if err != nil {
				return nil, err
			}
		}
	}
	if s.likes != nil {
		count, err := s.likes.CountReceived(ctx, targetUserID)
		if err != nil {
			return nil, err
		}
		detail.ReceivedLikeCount = count
	}

	if s.achievements != nil {
		achievement, err := s.achievements.GetUserProfileAchievement(ctx, targetUserID)
		if err != nil {
			return nil, err
		}
		detail.Achievement = achievement
	}
	return detail, nil
}

func (s *UserService) FollowUser(ctx context.Context, followerUserID int64, followeeUserID int64) error {
	if followerUserID <= 0 || followeeUserID <= 0 {
		return errors.New("userID is required")
	}
	if followerUserID == followeeUserID {
		return ErrCannotFollowSelf
	}
	if s.follows == nil {
		return errors.New("follow repository not configured")
	}
	if _, err := s.users.FindByID(ctx, followeeUserID); err != nil {
		return err
	}
	if err := s.follows.AddFollow(ctx, followerUserID, followeeUserID); err != nil {
		return err
	}
	s.notifyFollow(ctx, followerUserID, followeeUserID, true)
	return nil
}

func (s *UserService) UnfollowUser(ctx context.Context, followerUserID int64, followeeUserID int64) error {
	if followerUserID <= 0 || followeeUserID <= 0 {
		return errors.New("userID is required")
	}
	if s.follows == nil {
		return errors.New("follow repository not configured")
	}
	if err := s.follows.RemoveFollow(ctx, followerUserID, followeeUserID); err != nil {
		return err
	}
	s.notifyFollow(ctx, followerUserID, followeeUserID, false)
	return nil
}

func (s *UserService) IsFollowing(ctx context.Context, followerUserID int64, followeeUserID int64) (bool, error) {
	if followerUserID <= 0 || followeeUserID <= 0 {
		return false, errors.New("userID is required")
	}
	if followerUserID == followeeUserID {
		return false, nil
	}
	if s.follows == nil {
		return false, errors.New("follow repository not configured")
	}
	return s.follows.IsFollowing(ctx, followerUserID, followeeUserID)
}

func (s *UserService) ListFollowing(ctx context.Context, viewerUserID int64, targetUserID int64, input UserFollowListInput) (*UserFollowListPage, error) {
	if s.follows == nil {
		return nil, errors.New("follow repository not configured")
	}
	cur, err := decodeUserFollowCursor(input.Cursor)
	if err != nil {
		return nil, err
	}
	limit := normalizeUserFollowLimit(input.Limit)
	total, err := s.follows.CountFollowing(ctx, targetUserID)
	if err != nil {
		return nil, err
	}
	recs, err := s.follows.ListFollowing(ctx, targetUserID, cur, limit+1)
	if err != nil {
		return nil, err
	}
	hasMore := len(recs) > limit
	if hasMore {
		recs = recs[:limit]
	}
	page, err := s.buildUserFollowListPage(ctx, viewerUserID, recs, total, hasMore, func(f *models.UserFollow) int64 {
		return f.FolloweeUserID
	})
	if err != nil {
		return nil, err
	}
	return page, nil
}

func (s *UserService) ListFollowers(ctx context.Context, viewerUserID int64, targetUserID int64, input UserFollowListInput) (*UserFollowListPage, error) {
	if s.follows == nil {
		return nil, errors.New("follow repository not configured")
	}
	cur, err := decodeUserFollowCursor(input.Cursor)
	if err != nil {
		return nil, err
	}
	limit := normalizeUserFollowLimit(input.Limit)
	total, err := s.follows.CountFollowers(ctx, targetUserID)
	if err != nil {
		return nil, err
	}
	recs, err := s.follows.ListFollowers(ctx, targetUserID, cur, limit+1)
	if err != nil {
		return nil, err
	}
	hasMore := len(recs) > limit
	if hasMore {
		recs = recs[:limit]
	}
	return s.buildUserFollowListPage(ctx, viewerUserID, recs, total, hasMore, func(f *models.UserFollow) int64 {
		return f.FollowerUserID
	})
}

func (s *UserService) buildUserFollowListPage(ctx context.Context, viewerUserID int64, recs []*models.UserFollow, total int64, hasMore bool, userIDOf func(*models.UserFollow) int64) (*UserFollowListPage, error) {
	page := &UserFollowListPage{Items: make([]*UserFollowListItem, 0, len(recs)), TotalCount: total, HasMore: hasMore}
	for _, rec := range recs {
		userID := userIDOf(rec)
		user, err := s.users.FindByID(ctx, userID)
		if err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				continue
			}
			return nil, err
		}
		s.decorateUserAvatar(ctx, user)
		item := &UserFollowListItem{
			ID:        user.ID,
			Nickname:  user.Nickname,
			AvatarURL: user.AvatarURL,
			Signature: user.Signature,
			CreatedAt: rec.CreatedAt,
		}
		if s.follows != nil {
			followingCount, err := s.follows.CountFollowing(ctx, user.ID)
			if err != nil {
				return nil, err
			}
			followerCount, err := s.follows.CountFollowers(ctx, user.ID)
			if err != nil {
				return nil, err
			}
			item.FollowingCount = followingCount
			item.FollowerCount = followerCount
			if viewerUserID > 0 && viewerUserID != user.ID {
				item.IsFollowing, err = s.follows.IsFollowing(ctx, viewerUserID, user.ID)
				if err != nil {
					return nil, err
				}
			}
		}
		page.Items = append(page.Items, item)
	}
	if hasMore && len(recs) > 0 {
		last := recs[len(recs)-1]
		nextCursor, err := encodeUserFollowCursor(last.CreatedAt, userIDOf(last))
		if err != nil {
			return nil, err
		}
		page.NextCursor = nextCursor
	}
	return page, nil
}

func normalizeUserFollowLimit(limit int) int {
	if limit <= 0 {
		return 20
	}
	if limit > 100 {
		return 100
	}
	return limit
}

func decodeUserFollowCursor(raw string) (*models.UserFollowCursor, error) {
	if raw == "" {
		return nil, nil
	}
	data, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return nil, errors.New("invalid cursor")
	}
	var cursor models.UserFollowCursor
	if err := json.Unmarshal(data, &cursor); err != nil {
		return nil, errors.New("invalid cursor")
	}
	if cursor.CreatedAt.IsZero() || cursor.UserID <= 0 {
		return nil, errors.New("invalid cursor")
	}
	return &cursor, nil
}

func encodeUserFollowCursor(createdAt time.Time, userID int64) (string, error) {
	buf, err := json.Marshal(models.UserFollowCursor{CreatedAt: createdAt, UserID: userID})
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// UpdateAvatar updates user's avatar URL.
func (s *UserService) UpdateAvatar(ctx context.Context, userID int64, avatarURL string) (*models.User, error) {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	cacheKey := strconv.FormatInt(userID, 10)
	user.AvatarURL = avatarURL
	if err := s.users.Update(ctx, user); err != nil {
		return nil, err
	}
	if s.avatarCache != nil {
		if err := s.avatarCache.RemoveCached(cacheKey); err != nil {
			return nil, err
		}
		s.avatarCache.PrefetchAsync(userID, cacheKey, avatarURL)
		user.AvatarURL = s.avatarCache.GuessLocalURL(cacheKey, avatarURL)
	}
	return user, nil
}

// UpdateProfile merges optional profile fields; omitted fields retain their stored values.
// If avatar is updated and avatar cache is enabled, returned AvatarURL will be rewritten to local static URL.
func (s *UserService) UpdateProfile(ctx context.Context, userID int64, patch UserProfilePatch) (*models.User, error) {
	if userID <= 0 {
		return nil, errors.New("userID is required")
	}
	if patch.AvatarURL == nil && patch.Name == nil && patch.Signature == nil && patch.BackgroundURL == nil && patch.Gender == nil && patch.Birthday == nil {
		return nil, ErrNoFieldsToUpdate
	}
	if patch.AvatarURL != nil && *patch.AvatarURL == "" {
		return nil, ErrAvatarURLRequired
	}
	if patch.Name != nil && *patch.Name == "" {
		return nil, ErrNameRequired
	}

	if patch.Gender != nil && *patch.Gender != "" && *patch.Gender != "male" && *patch.Gender != "female" {
		return nil, ErrInvalidGender
	}
	if patch.Birthday != nil && *patch.Birthday != "" {
		birthday, err := time.Parse(time.DateOnly, *patch.Birthday)
		if err != nil || birthday.Format(time.DateOnly) != *patch.Birthday || *patch.Birthday < "1900-01-01" || *patch.Birthday > time.Now().Format(time.DateOnly) {
			return nil, ErrInvalidBirthday
		}
	}
	if patch.BackgroundURL != nil && *patch.BackgroundURL != "" {
		source := *patch.BackgroundURL
		parsed, err := url.Parse(source)
		if err != nil || len(source) > 2048 || strings.TrimSpace(source) != source || parsed.Host == "" || parsed.User != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") {
			return nil, ErrInvalidBackgroundURL
		}
		if s.backgroundCache != nil && s.backgroundCache.EnsureCached(ctx, userID, backgroundCacheKey(userID, source), source) == "" {
			return nil, ErrBackgroundUnavailable
		}
	}
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	clone := *user
	user = &clone
	// Apply patch.
	avatarUpdated := false
	if patch.AvatarURL != nil {
		user.AvatarURL = *patch.AvatarURL
		avatarUpdated = true
	}
	if patch.Name != nil {
		user.Nickname = *patch.Name
	}
	if patch.Signature != nil {
		user.Signature = *patch.Signature
	}

	if patch.BackgroundURL != nil {
		user.BackgroundURL = *patch.BackgroundURL
	}
	if patch.Gender != nil {
		user.Gender = *patch.Gender
	}
	if patch.Birthday != nil {
		user.Birthday = *patch.Birthday
	}
	if err := s.users.Update(ctx, user); err != nil {
		return nil, err
	}

	// In-memory persistence retains this pointer; response decoration must use a copy.
	response := *user
	user = &response
	// If avatar updated, clear cache and prefetch in background.
	if avatarUpdated && s.avatarCache != nil {
		cacheKey := strconv.FormatInt(userID, 10)
		if err := s.avatarCache.RemoveCached(cacheKey); err != nil {
			return nil, err
		}
		s.avatarCache.PrefetchAsync(userID, cacheKey, user.AvatarURL)
		user.AvatarURL = s.avatarCache.GuessLocalURL(cacheKey, user.AvatarURL)
	}
	s.decorateUserBackground(ctx, user)
	return user, nil
}

// DecorateAvatar 把单个用户的头像 URL 改写为服务器本地缓存地址，
// 与 GetUserProfile 中的处理保持一致：未设置 avatarCache 时返回原值，
// 用户头像为空时回退到默认头像。供管理后台等批量场景按列表逐个调用。
func (s *UserService) DecorateAvatar(ctx context.Context, user *models.User) {
	s.decorateUserAvatar(ctx, user)
}

func (s *UserService) decorateUserAvatar(ctx context.Context, user *models.User) {
	if user == nil {
		return
	}
	if user.AvatarURL == "" {
		user.AvatarURL = defaultAvatarURL(user.ID)
		return
	}
	if s.avatarCache == nil {
		return
	}
	cacheCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	user.AvatarURL = fallbackAvatarURL(user.ID, s.avatarCache.EnsureCached(cacheCtx, user.ID, strconv.FormatInt(user.ID, 10), user.AvatarURL))
}

// LocalAvatarURL only reads existing files. A cache miss must not block a detail request on a remote download.
func (s *UserService) LocalAvatarURL(user *models.User) string {
	if user == nil {
		return ""
	}
	source := strings.TrimSpace(user.AvatarURL)
	if strings.HasPrefix(source, "/api/v1/static/avatars/") || strings.HasPrefix(source, defaultAvatarURLPrefix) {
		return source
	}
	if source != "" && s != nil && s.avatarCache != nil {
		key := formatUserAvatarCacheKey(user.ID)
		if ext, ok := s.avatarCache.Exists(key); ok {
			return s.avatarCache.LocalURL(key, ext)
		}
	}
	return defaultAvatarURL(user.ID)
}

func fallbackAvatarURL(userID int64, avatarURL string) string {
	if avatarURL != "" {
		return avatarURL
	}
	return defaultAvatarURL(userID)
}

func defaultAvatarURL(userID int64) string {
	idx := 0
	if userID > 0 {
		idx = int((userID - 1) % int64(len(defaultAvatarFiles)))
	}
	return defaultAvatarURLPrefix + defaultAvatarFiles[idx]
}

// UpdateName updates user's nickname.
func (s *UserService) UpdateName(ctx context.Context, userID int64, name string) (*models.User, error) {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	user.Nickname = name
	return user, s.users.Update(ctx, user)
}

// UpdateSignature updates user's signature.
func (s *UserService) UpdateSignature(ctx context.Context, userID int64, sig string) (*models.User, error) {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	user.Signature = sig
	return user, s.users.Update(ctx, user)
}

// UpdatePhone updates user's phone.
func (s *UserService) UpdatePhone(ctx context.Context, userID int64, phone string) (*models.User, error) {
	phone, err := models.NormalizePhone(phone)
	if err != nil {
		return nil, err
	}
	if err := s.users.BindPhone(ctx, userID, phone); err != nil {
		return nil, err
	}
	return s.users.FindByID(ctx, userID)
}

// UpdateClientLanguage updates user's client language.
func (s *UserService) UpdateClientLanguage(ctx context.Context, userID int64, lang string) (*models.User, error) {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	user.ClientLanguage = lang
	return user, s.users.Update(ctx, user)
}

func backgroundCacheKey(userID int64, source string) string {
	hash := sha256.Sum256([]byte(source))
	return fmt.Sprintf("%d_%x", userID, hash[:8])
}

// DecorateBackground resolves only the user's background, without fetching their avatar.
func (s *UserService) DecorateBackground(ctx context.Context, user *models.User) {
	s.decorateUserBackground(ctx, user)
}

func (s *UserService) decorateUserBackground(ctx context.Context, user *models.User) {
	if user == nil || user.BackgroundURL == "" || s.backgroundCache == nil {
		return
	}
	cacheCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	user.BackgroundURL = s.backgroundCache.EnsureCached(cacheCtx, user.ID, backgroundCacheKey(user.ID, user.BackgroundURL), user.BackgroundURL)
}
