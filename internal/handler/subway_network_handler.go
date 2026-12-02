package handler

import (
	"context"
	"net/http"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/tongyichu/track_server/internal/subway"
)

func subwayNetwork(store *subway.Store) app.HandlerFunc {
	return func(_ context.Context, c *app.RequestContext) {
		region := c.Query("region_key")
		if !subway.ValidRegionID(region) {
			c.SetStatusCode(http.StatusBadRequest)
			return
		}
		data, err := store.Load(region)
		if err != nil {
			c.SetStatusCode(http.StatusNotFound)
			return
		}
		c.Data(http.StatusOK, "application/json; charset=utf-8", data)
	}
}
