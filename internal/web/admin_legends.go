package web

import (
	"net/http"
	"strconv"
	"strings"

	"roadoccupy.local/server/internal/svc"
)

/* ------------------------------- 图例管理 ------------------------------- */

func (a *App) adminListLegends(w http.ResponseWriter, r *http.Request) {
	page, size, ok := adminPaging(r)
	if !ok {
		badRequest(w, r)
		return
	}
	query := r.URL.Query()
	var enabled *bool
	if raw := strings.TrimSpace(query.Get("enabled")); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			badRequest(w, r)
			return
		}
		enabled = &parsed
	}
	handle(w, r, func() (any, error) {
		return a.Admin.ListMapLegends(r.Context(), query.Get("keyword"), query.Get("vehicleType"),
			query.Get("legendType"), enabled, page, size)
	})
}

func (a *App) adminLegendOptions(w http.ResponseWriter, r *http.Request) {
	handle(w, r, func() (any, error) {
		return a.Admin.MapLegendOptions(r.Context())
	})
}

func (a *App) adminCreateLegend(w http.ResponseWriter, r *http.Request) {
	var req svc.MapLegendSaveRequest
	if err := decodeBody(r, &req, false); err != nil {
		badRequest(w, r)
		return
	}
	if fieldErrors := svc.ValidateMapLegendSave(&req); len(fieldErrors) > 0 {
		validationFailed(w, r, fieldErrors)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Admin.CreateMapLegend(r.Context(), &req)
	})
}

func (a *App) adminUpdateLegend(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req svc.MapLegendSaveRequest
	if err := decodeBody(r, &req, false); err != nil {
		badRequest(w, r)
		return
	}
	if fieldErrors := svc.ValidateMapLegendSave(&req); len(fieldErrors) > 0 {
		validationFailed(w, r, fieldErrors)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Admin.UpdateMapLegend(r.Context(), id, &req)
	})
}

func (a *App) adminSetLegendStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req svc.MapLegendStatusRequest
	if err := decodeBody(r, &req, false); err != nil {
		badRequest(w, r)
		return
	}
	if fieldErrors := svc.ValidateMapLegendStatus(&req); len(fieldErrors) > 0 {
		validationFailed(w, r, fieldErrors)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Admin.SetMapLegendEnabled(r.Context(), id, *req.Enabled)
	})
}

func (a *App) adminDeleteLegend(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	handle(w, r, func() (any, error) {
		return nil, a.Admin.DeleteMapLegend(r.Context(), id)
	})
}
