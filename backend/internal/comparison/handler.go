// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package comparison

import (
	"errors"
	"net/http"

	"github.com/tfior/doc-tracker/platform"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/cases/{caseId}/comparison", h.get)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	line, application := r.URL.Query().Get("claim_line_id"), r.URL.Query().Get("application_id")
	var v platform.Validator
	if (line == "") == (application == "") {
		v.Add("claim_line_id", "invalid_value", "Choose either a claim line or an application to compare.")
	}
	v.ID("claim_line_id", line)
	v.ID("application_id", application)

	var c *Comparison
	err := v.Err()
	switch {
	case err != nil:
	case line != "":
		c, err = h.svc.ForClaimLine(r.Context(), r.PathValue("caseId"), line)
	default:
		c, err = h.svc.ForApplication(r.Context(), r.PathValue("caseId"), application)
	}
	switch {
	case err == nil:
		platform.JSON(w, http.StatusOK, c)
	case platform.WriteError(w, err):
	case errors.Is(err, platform.ErrNotFound):
		platform.Error(w, http.StatusNotFound, "not_found", "Case, claim line or application not found")
	default:
		platform.ServerError(w, r, err)
	}
}
