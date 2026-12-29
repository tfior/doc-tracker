// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package cases

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/tfior/doc-tracker/platform"
)

var validStatuses = map[string]bool{"in_progress": true, "on_hold": true, "complete": true}

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/cases", h.listCases)
	mux.HandleFunc("POST /api/v1/cases", h.createCase)
	mux.HandleFunc("GET /api/v1/cases/{caseId}", h.getCase)
	mux.HandleFunc("PATCH /api/v1/cases/{caseId}", h.updateCase)
	mux.HandleFunc("DELETE /api/v1/cases/{caseId}", h.deleteCase)
	mux.HandleFunc("POST /api/v1/cases/{caseId}/archive", h.setArchived(h.svc.ArchiveCase))
	mux.HandleFunc("POST /api/v1/cases/{caseId}/unarchive", h.setArchived(h.svc.UnarchiveCase))
}

// respondError writes the response for an error from the service.
func respondError(w http.ResponseWriter, r *http.Request, err error) {
	if platform.WriteError(w, err) {
		return
	}
	if errors.Is(err, ErrNotFound) {
		platform.Error(w, http.StatusNotFound, "not_found", "Case not found")
		return
	}
	platform.ServerError(w, r, err)
}

func (h *Handler) listCases(w http.ResponseWriter, r *http.Request) {
	page, perPage, ok := platform.ParsePagination(w, r)
	if !ok {
		return
	}
	filter, err := listFilter(r.URL.Query())
	if err != nil {
		respondError(w, r, err)
		return
	}
	items, total, err := h.svc.ListCases(r.Context(), filter, page, perPage)
	if err != nil {
		platform.ServerError(w, r, err)
		return
	}
	platform.JSON(w, http.StatusOK, platform.ListResponse{Items: items, Total: total, Page: page, PerPage: perPage})
}

// listFilter reads the case list's filters from its query parameters.
func listFilter(q url.Values) (ListFilter, error) {
	f := ListFilter{Status: q.Get("status"), Title: strings.TrimSpace(q.Get("q"))}
	var v platform.Validator
	v.OneOf("status", f.Status, validStatuses)
	switch archived := q.Get("archived"); archived {
	case "", "false":
	case "true":
		f.Archived = true
	default:
		v.Add("archived", "invalid_value", "This must be true or false.")
	}
	return f, v.Err()
}

func (h *Handler) getCase(w http.ResponseWriter, r *http.Request) {
	detail, err := h.svc.GetCase(r.Context(), r.PathValue("caseId"))
	if err != nil {
		respondError(w, r, err)
		return
	}
	platform.JSON(w, http.StatusOK, detail)
}

func (h *Handler) createCase(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Title string              `json:"title"`
		Notes platform.NullString `json:"notes"`
	}
	if err := platform.Decode(r, &body); err != nil {
		respondError(w, r, err)
		return
	}
	platform.Trim(&body.Title)
	var v platform.Validator
	v.Required("title", body.Title)
	if err := v.Err(); err != nil {
		respondError(w, r, err)
		return
	}
	c, err := h.svc.CreateCase(r.Context(), body.Title, body.Notes)
	if err != nil {
		respondError(w, r, err)
		return
	}
	platform.JSON(w, http.StatusCreated, c)
}

func (h *Handler) updateCase(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Version             *int                `json:"version"`
		Title               *string             `json:"title"`
		Status              *string             `json:"status"`
		Notes               platform.NullString `json:"notes"`
		PursuedRootPersonID platform.NullString `json:"pursued_root_person_id"`
	}
	if err := platform.Decode(r, &body); err != nil {
		respondError(w, r, err)
		return
	}
	platform.Trim(body.Title)
	var v platform.Validator
	v.Version(body.Version)
	v.NotBlank("title", body.Title)
	v.NotBlank("status", body.Status)
	if body.Status != nil {
		v.OneOf("status", *body.Status, validStatuses)
	}
	if root := body.PursuedRootPersonID; root.Valid && !platform.IsID(root.Value) {
		v.Add("pursued_root_person_id", "invalid_id", "This is not a valid ID.")
	}
	if err := v.Err(); err != nil {
		respondError(w, r, err)
		return
	}
	c, err := h.svc.UpdateCase(r.Context(), r.PathValue("caseId"), UpdateCaseInput{
		Version: *body.Version, Title: body.Title, Status: body.Status, Notes: body.Notes,
		PursuedRootPersonID: body.PursuedRootPersonID,
	})
	if err != nil {
		respondError(w, r, err)
		return
	}
	platform.JSON(w, http.StatusOK, c)
}

func (h *Handler) deleteCase(w http.ResponseWriter, r *http.Request) {
	version, err := platform.QueryVersion(r)
	if err != nil {
		respondError(w, r, err)
		return
	}
	if err := h.svc.DeleteCase(r.Context(), r.PathValue("caseId"), version); err != nil {
		respondError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// setArchived handles archive and unarchive, which differ only in the service
// method they call.
func (h *Handler) setArchived(change func(ctx context.Context, caseID string) (*Case, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := change(r.Context(), r.PathValue("caseId"))
		if err != nil {
			respondError(w, r, err)
			return
		}
		platform.JSON(w, http.StatusOK, c)
	}
}
