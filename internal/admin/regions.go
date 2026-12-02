package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/common/utils"
	"github.com/tongyichu/track_server/internal/regions"
	"github.com/tongyichu/track_server/internal/service"
	"github.com/tongyichu/track_server/internal/subway"
)

func (h *Handler) SetRegionService(svc *regions.Service) { h.regionSvc = svc }

func (h *Handler) GetRegionCatalog(ctx context.Context, c *app.RequestContext) {
	if h.regionSvc == nil {
		c.JSON(http.StatusServiceUnavailable, utils.H{"error": "地区目录暂不可用"})
		return
	}
	catalog, err := h.regionSvc.Read(ctx)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, utils.H{"error": "地区目录读取失败"})
		return
	}
	serveRegionCatalog(c, catalog)
}

// Catalogs include descriptions and photo metadata; compress each private
// response without retaining it in the shared static-resource cache.
func serveRegionCatalog(c *app.RequestContext, catalog *regions.Catalog) {
	c.Header("Cache-Control", "no-store")
	c.Header("Vary", "Accept-Encoding")
	payload, err := json.Marshal(utils.H{"code": 0, "data": struct {
		*regions.Catalog
		SubwayRegionIDs []string `json:"subway_region_ids"`
	}{catalog, subway.AvailableRegions()}})
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.H{"error": "地区目录编码失败"})
		return
	}
	if len(payload) >= 1024 && acceptsGzip(c.Request.Header.Peek("Accept-Encoding")) {
		if compressed, err := gzipBytes(payload); err == nil && len(compressed) < len(payload) {
			c.Header("Content-Encoding", "gzip")
			c.Data(http.StatusOK, "application/json; charset=utf-8", compressed)
			return
		}
	}
	c.Data(http.StatusOK, "application/json; charset=utf-8", payload)
}

func (h *Handler) SaveRegionCatalog(ctx context.Context, c *app.RequestContext) {
	if h.regionSvc == nil {
		c.JSON(http.StatusServiceUnavailable, utils.H{"error": "地区目录暂不可用"})
		return
	}
	var input regions.Catalog
	body, err := c.Body()
	if err != nil || len(body) > 4<<20 || json.Unmarshal(body, &input) != nil {
		c.JSON(http.StatusBadRequest, utils.H{"error": "地区目录格式无效"})
		return
	}
	catalog, err := h.regionSvc.Save(ctx, input.Version, input.Nodes)
	if errors.Is(err, regions.ErrVersionConflict) {
		c.JSON(http.StatusConflict, utils.H{"error": "地区目录已被其他管理员更新，请重新加载"})
		return
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, utils.H{"error": err.Error()})
		return
	}
	serveRegionCatalog(c, catalog)
}

func (h *Handler) SaveRegionNode(ctx context.Context, c *app.RequestContext) {
	if h.regionSvc == nil {
		c.JSON(http.StatusServiceUnavailable, utils.H{"error": "地区目录暂不可用"})
		return
	}
	var input struct {
		BaseNode *regions.Node `json:"base_node"`
		Node     regions.Node  `json:"node"`
	}
	body, err := c.Body()
	if err != nil || len(body) > 128<<10 || json.Unmarshal(body, &input) != nil || input.Node.ID == "" {
		c.JSON(http.StatusBadRequest, utils.H{"error": "地区节点格式无效"})
		return
	}
	catalog, err := h.regionSvc.SaveNode(ctx, input.BaseNode, input.Node)
	if errors.Is(err, regions.ErrNodeConflict) {
		c.JSON(http.StatusConflict, utils.H{"error": "该地区已被其他管理员修改，请刷新页面后核对"})
		return
	}
	if errors.Is(err, regions.ErrVersionConflict) {
		c.JSON(http.StatusConflict, utils.H{"error": "地区目录正在更新，请重试保存"})
		return
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, utils.H{"error": err.Error()})
		return
	}
	serveRegionCatalog(c, catalog)
}

func (h *Handler) DeleteRegionCountry(ctx context.Context, c *app.RequestContext) {
	if h.regionSvc == nil {
		c.JSON(http.StatusServiceUnavailable, utils.H{"error": "地区目录暂不可用"})
		return
	}
	var input struct {
		ExpectedVersion int64 `json:"expected_version"`
	}
	body, err := c.Body()
	if err != nil || len(body) > 1024 || json.Unmarshal(body, &input) != nil || input.ExpectedVersion <= 0 {
		c.JSON(http.StatusBadRequest, utils.H{"error": "删除请求格式无效"})
		return
	}
	catalog, err := h.regionSvc.DeleteCountry(ctx, c.Param("node_id"), input.ExpectedVersion)
	if errors.Is(err, regions.ErrVersionConflict) || errors.Is(err, regions.ErrNodeConflict) {
		c.JSON(http.StatusConflict, utils.H{"error": "地区目录已更新，请刷新页面后核对再删除"})
		return
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, utils.H{"error": err.Error()})
		return
	}
	serveRegionCatalog(c, catalog)
}

func (h *Handler) SetSubwayStore(store *subway.Store) { h.subwayStore = store }

func (h *Handler) GetSubwayNetwork(_ context.Context, c *app.RequestContext) {
	c.Header("Cache-Control", "no-store")
	region := c.Query("region_key")
	if !subway.ValidRegionID(region) {
		c.JSON(http.StatusBadRequest, utils.H{"error": "地区编号无效"})
		return
	}
	payload, err := h.subwayStore.Load(region)
	if err != nil {
		c.JSON(http.StatusNotFound, utils.H{"error": "该城市暂无线网数据"})
		return
	}
	if c.Query("coordinate_system") == "GCJ02" {
		var network subway.Network
		if json.Unmarshal(payload, &network) != nil {
			c.JSON(http.StatusInternalServerError, utils.H{"error": "线网格式无效"})
			return
		}
		project := func(p subway.Point) subway.Point {
			lng, lat := service.MapWGS84ToGCJ02(p[0], p[1])
			return subway.Point{lng, lat}
		}
		for i := range network.Paths {
			route := &network.Paths[i]
			for j, point := range route.Shape {
				route.Shape[j] = project(point)
			}
			for j := range route.Stops {
				route.Stops[j].Point = project(route.Stops[j].Point)
			}
		}
		payload, err = json.Marshal(network)
		if err != nil {
			c.JSON(http.StatusInternalServerError, utils.H{"error": "线网转换失败"})
			return
		}
	}
	c.Header("Vary", "Accept-Encoding")
	if acceptsGzip(c.Request.Header.Peek("Accept-Encoding")) {
		if compressed, err := gzipBytes(payload); err == nil {
			c.Header("Content-Encoding", "gzip")
			c.Data(http.StatusOK, "application/json; charset=utf-8", compressed)
			return
		}
	}
	c.Data(http.StatusOK, "application/json; charset=utf-8", payload)
}

func (h *Handler) GetRegionMapConfig(_ context.Context, c *app.RequestContext) {
	h.serveAdminMapConfig(c, "/admin/api/regions/amap-service")
}

func (h *Handler) RefreshSubwayNetwork(ctx context.Context, c *app.RequestContext) {
	c.Header("Cache-Control", "no-store")
	region := c.Param("region_key")
	result, err := h.subwayStore.Refresh(ctx, region)
	switch {
	case errors.Is(err, subway.ErrUnsupported):
		c.JSON(http.StatusNotFound, utils.H{"error": "该城市暂未配置更新来源"})
	case errors.Is(err, subway.ErrBusy):
		c.JSON(http.StatusConflict, utils.H{"error": "已有线网在更新，请稍后重试"})
	case errors.Is(err, subway.ErrIncomplete):
		c.JSON(http.StatusBadGateway, utils.H{"error": "来源数据较旧或线路不完整，已保留当前版本"})
	case err != nil:
		c.JSON(http.StatusBadGateway, utils.H{"error": "暂时无法完成线网更新，已保留当前版本"})
	default:
		c.JSON(http.StatusOK, utils.H{"code": 0, "data": result})
	}
}
