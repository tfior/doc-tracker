// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package applications

import (
	"errors"
	"net/http"
	"strings"

	"github.com/tfior/doc-tracker/platform"
)

var validVenueTypes = map[string]bool{"consulate": true, "comune": true, "court": true, "other": true}

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	const base = "/api/v1/cases/{caseId}/applications"
	mux.HandleFunc("GET "+base, h.list)
	mux.HandleFunc("POST "+base, h.create)
	mux.HandleFunc("PATCH "+base+"/{applicationId}", h.update)
	mux.HandleFunc("DELETE "+base+"/{applicationId}", h.delete)
	mux.HandleFunc("POST "+base+"/{applicationId}/sign-off", h.signOff)
	mux.HandleFunc("POST "+base+"/{applicationId}/withdraw-sign-off", h.withdrawSignOff)
}

// respondError writes the response for an error from the service.
func respondError(w http.ResponseWriter, r *http.Request, err error) {
	if platform.WriteError(w, err) {
		return
	}
	if errors.Is(err, ErrNotFound) {
		platform.Error(w, http.StatusNotFound, "not_found", "Application not found")
		return
	}
	platform.ServerError(w, r, err)
}

// respond writes an application, or the error that prevented it.
func respond(w http.ResponseWriter, r *http.Request, status int, a *Application, err error) {
	if err != nil {
		respondError(w, r, err)
		return
	}
	platform.JSON(w, status, a)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListApplications(r.Context(), r.PathValue("caseId"))
	if errors.Is(err, ErrNotFound) {
		platform.Error(w, http.StatusNotFound, "not_found", "Case not found")
		return
	}
	if err != nil {
		respondError(w, r, err)
		return
	}
	platform.JSON(w, http.StatusOK, platform.Items{Items: items, Total: len(items)})
}

// fields is the body shared by create and update.
type fields struct {
	Name         *string             `json:"name"`
	VenueType    *string             `json:"venue_type"`
	Venue        platform.NullString `json:"venue"`
	Notes        platform.NullString `json:"notes"`
	ApplicantIDs *[]string           `json:"applicant_person_ids"`
}

func (f *fields) validate(v *platform.Validator) Input {
	platform.Trim(f.Name)
	v.NotBlank("name", f.Name)
	v.NotBlank("venue_type", f.VenueType)
	if f.VenueType != nil {
		v.OneOf("venue_type", *f.VenueType, validVenueTypes)
	}
	if f.ApplicantIDs != nil {
		v.IDs("applicant_person_ids", *f.ApplicantIDs)
		seen := map[string]bool{}
		for _, id := range *f.ApplicantIDs {
			if id = strings.ToLower(id); seen[id] {
				v.Add("applicant_person_ids", "invalid_value", "The same person is listed twice.")
				break
			} else {
				seen[id] = true
			}
		}
	}
	return Input{Name: f.Name, VenueType: f.VenueType, Venue: f.Venue, Notes: f.Notes, ApplicantIDs: f.ApplicantIDs}
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var body fields
	if err := platform.Decode(r, &body); err != nil {
		respondError(w, r, err)
		return
	}
	var v platform.Validator
	if body.Name == nil {
		v.Required("name", "")
	}
	if body.VenueType == nil {
		v.Required("venue_type", "")
	}
	input := body.validate(&v)
	if err := v.Err(); err != nil {
		respondError(w, r, err)
		return
	}
	a, err := h.svc.CreateApplication(r.Context(), r.PathValue("caseId"), input)
	if errors.Is(err, ErrNotFound) {
		platform.Error(w, http.StatusNotFound, "not_found", "Case not found")
		return
	}
	respond(w, r, http.StatusCreated, a, err)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Version *int `json:"version"`
		fields
	}
	if err := platform.Decode(r, &body); err != nil {
		respondError(w, r, err)
		return
	}
	var v platform.Validator
	v.Version(body.Version)
	input := body.validate(&v)
	if err := v.Err(); err != nil {
		respondError(w, r, err)
		return
	}
	input.Version = *body.Version
	a, err := h.svc.UpdateApplication(r.Context(), r.PathValue("caseId"), r.PathValue("applicationId"), input)
	respond(w, r, http.StatusOK, a, err)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	version, err := platform.QueryVersion(r)
	if err != nil {
		respondError(w, r, err)
		return
	}
	if err := h.svc.DeleteApplication(r.Context(), r.PathValue("caseId"), r.PathValue("applicationId"), version); err != nil {
		respondError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) signOff(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Version *int                `json:"version"`
		Note    platform.NullString `json:"note"`
	}
	if err := platform.Decode(r, &body); err != nil {
		respondError(w, r, err)
		return
	}
	var v platform.Validator
	v.Version(body.Version)
	if err := v.Err(); err != nil {
		respondError(w, r, err)
		return
	}
	a, err := h.svc.SignOff(r.Context(), r.PathValue("caseId"), r.PathValue("applicationId"), *body.Version, strings.TrimSpace(body.Note.Value))
	respond(w, r, http.StatusOK, a, err)
}

func (h *Handler) withdrawSignOff(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Version *int `json:"version"`
	}
	if err := platform.Decode(r, &body); err != nil {
		respondError(w, r, err)
		return
	}
	var v platform.Validator
	v.Version(body.Version)
	if err := v.Err(); err != nil {
		respondError(w, r, err)
		return
	}
	a, err := h.svc.WithdrawSignOff(r.Context(), r.PathValue("caseId"), r.PathValue("applicationId"), *body.Version)
	respond(w, r, http.StatusOK, a, err)
}
