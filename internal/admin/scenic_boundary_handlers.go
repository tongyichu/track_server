package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/common/utils"
	"github.com/tongyichu/track_server/internal/service"
)

func (h *Handler) GetScenicBoundary(ctx context.Context, c *app.RequestContext) {
	if !h.scenicSpotServiceReady(c) {
		return
	}
	result, err := h.scenicSpotSvc.ScenicBoundary(ctx, c.Param("spot_id"))
	if err != nil {
		h.scenicSpotServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": result})
}

func (h *Handler) FindScenicBoundaryCandidates(ctx context.Context, c *app.RequestContext) {
	if !h.scenicSpotServiceReady(c) {
		return
	}
	items, err := h.scenicSpotSvc.FindScenicBoundaryCandidates(ctx, c.Param("spot_id"))
	switch {
	case errors.Is(err, service.ErrScenicBoundaryLookupBusy):
		c.JSON(http.StatusTooManyRequests, utils.H{"error": err.Error()})
	case errors.Is(err, service.ErrScenicBoundaryProvider):
		c.JSON(http.StatusBadGateway, utils.H{"error": err.Error()})
	case err != nil:
		h.scenicSpotServiceError(c, err)
	default:
		c.JSON(http.StatusOK, utils.H{"code": 0, "data": utils.H{"items": items}})
	}
}

func (h *Handler) SaveScenicBoundary(ctx context.Context, c *app.RequestContext) {
	if !h.scenicSpotServiceReady(c) {
		return
	}
	var input service.SaveScenicBoundaryInput
	dto := c.Request.Body()
	if len(dto) > service.MaxScenicBoundaryBytes+2048 {
		c.JSON(http.StatusRequestEntityTooLarge, utils.H{"error": "边界文件过大，请先简化轮廓"})
		return
	}
	if json.Unmarshal(dto, &input) != nil {
		c.JSON(http.StatusBadRequest, utils.H{"error": "边界请求不是有效的 GeoJSON 数据"})
		return
	}
	state, err := h.scenicSpotSvc.SaveScenicBoundary(ctx, h.adminOperator(c), c.Param("spot_id"), input)
	if err != nil {
		h.scenicSpotServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, utils.H{"code": 0, "data": state})
}
