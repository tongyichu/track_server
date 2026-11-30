package admin

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/common/utils"
	"github.com/tongyichu/track_server/internal/repository"
	"github.com/tongyichu/track_server/internal/service"
)

func (h *Handler) SetTrackPhotoService(s *service.TrackPhotoService) { h.photos = s }
func adminPhotoResponse(c *app.RequestContext, data any, err error) {
	c.Header("Cache-Control", "private, no-store")
	if errors.Is(err, repository.ErrConflict) {
		c.JSON(409, utils.H{"error": "照片已变化，请刷新"})
		return
	}
	if err != nil {
		writeAdminTrackSubmissionError(c, err)
		return
	}
	c.JSON(200, utils.H{"code": 0, "data": data})
}
func (h *Handler) photoQueue(ctx context.Context, c *app.RequestContext) {
	if string(c.Query("counts")) == "1" {
		n, err := h.photos.PendingCount(ctx)
		adminPhotoResponse(c, utils.H{"pending": n}, err)
		return
	}
	items, next, err := h.photos.Queue(ctx, string(c.Query("status")), string(c.Query("cursor")))
	if err != nil {
		adminPhotoResponse(c, nil, err)
		return
	}
	pending, err := h.photos.PendingCount(ctx)
	adminPhotoResponse(c, utils.H{"items": items, "next_cursor": next, "pending": pending}, err)
}
func (h *Handler) trackDetailPhotos(ctx context.Context, c *app.RequestContext) {
	items, err := h.photos.AdminTrackPhotos(ctx, c.Param("track_id"))
	adminPhotoResponse(c, items, err)
}

func (h *Handler) trackDetailPhotoImage(ctx context.Context, c *app.RequestContext) {
	h.serveTrackPhoto(ctx, c, c.Param("track_id"))
}

func (h *Handler) photoImage(ctx context.Context, c *app.RequestContext) {
	h.serveTrackPhoto(ctx, c, "")
}

func (h *Handler) serveTrackPhoto(ctx context.Context, c *app.RequestContext, trackID string) {
	data, err := h.photos.Media(ctx, trackID, c.Param("id"), 0, true)
	if err != nil {
		adminPhotoResponse(c, nil, err)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.Data(200, "image/jpeg", data)
}
func (h *Handler) photoReview(ctx context.Context, c *app.RequestContext) {
	var in service.PhotoDecision
	raw, err := c.Body()
	if err != nil || json.Unmarshal(raw, &in) != nil || in.Scenic != nil || in.GalleryCaption != nil {
		c.JSON(400, utils.H{"error": "审核参数无效"})
		return
	}
	adminPhotoResponse(c, true, h.photos.Review(ctx, c.Param("id"), in))
}

type scenicPhotoSource struct {
	UserName  string     `json:"user_name,omitempty"`
	AvatarURL string     `json:"avatar_url,omitempty"`
	StartTime *time.Time `json:"start_time,omitempty"`
}

func (h *Handler) scenicUserPhotos(ctx context.Context, c *app.RequestContext) {
	id, after := c.Param("spot_id"), string(c.Query("cursor"))
	var v service.ScenicPhotoPage
	var err error
	switch selection := string(c.Query("selection")); selection {
	case "included", "candidates":
		v, err = h.photos.AdminScenicSelection(ctx, id, after, selection == "included")
		if err == nil && len(v.Items) > 0 {
			sources, err := h.scenicPhotoSources(ctx, v.Items)
			adminPhotoResponse(c, struct {
				service.ScenicPhotoPage
				Sources map[string]scenicPhotoSource `json:"sources"`
			}{v, sources}, err)
			return
		}
	case "":
		v, err = h.photos.Scenic(ctx, id, after, string(c.Query("included")) != "1", 0)
	default:
		c.JSON(400, utils.H{"error": "无效的照片筛选"})
		return
	}
	adminPhotoResponse(c, v, err)
}

func (h *Handler) scenicPhotoSources(ctx context.Context, items []service.ScenicPhotoItem) (map[string]scenicPhotoSource, error) {
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.TrackID)
	}
	slices.Sort(ids)
	tracks, err := h.trackRepo.FindByIDs(ctx, slices.Compact(ids))
	if err != nil {
		return nil, err
	}
	authors := h.scenicTrackAuthors(ctx, tracks)
	sources := make(map[string]scenicPhotoSource, len(tracks))
	for id, track := range tracks {
		if track == nil {
			continue
		}
		var source scenicPhotoSource
		if !track.StartTime.IsZero() {
			source.StartTime = &track.StartTime
		}
		if author := authors[track.UserID]; author != nil {
			source.UserName = author.Nickname
			source.AvatarURL = rewriteAdminStaticURL(author.AvatarURL)
		}
		sources[id] = source
	}
	return sources, nil
}

func (h *Handler) scenicPhotoDecision(ctx context.Context, c *app.RequestContext) {
	var in service.PhotoDecision
	raw, err := c.Body()
	spot := c.Param("spot_id")
	if err != nil || json.Unmarshal(raw, &in) != nil || in.Scenic == nil || (*in.Scenic != "-" && *in.Scenic != spot) {
		c.JSON(400, utils.H{"error": "无效景点"})
		return
	}
	if *in.Scenic == "-" {
		hidden := "-" + spot
		in.Scenic = &hidden
	}
	err = h.photos.CheckScenicPhoto(ctx, spot, c.Param("id"))
	if err == nil {
		err = h.photos.Review(ctx, c.Param("id"), in)
	}
	adminPhotoResponse(c, true, err)
}
func (h *Handler) scenicUserPhotoImage(ctx context.Context, c *app.RequestContext) {
	data, err := h.photos.ScenicMedia(ctx, c.Param("spot_id"), c.Param("id"), true)
	if err != nil {
		adminPhotoResponse(c, nil, err)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.Data(200, "image/jpeg", data)
}
