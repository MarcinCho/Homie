package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"mealplan/internal/assets"
	"mealplan/internal/domain"
)

type assetJSON struct {
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	Category          string    `json:"category"`
	PurchasedOn       *string   `json:"purchasedOn"`
	PriceCents        *int64    `json:"priceCents"`
	WarrantyMonths    *int      `json:"warrantyMonths"`
	WarrantyUntil     *string   `json:"warrantyUntil"`
	WarrantyStatus    string    `json:"warrantyStatus"`
	SerialNumber      *string   `json:"serialNumber"`
	Location          *string   `json:"location"`
	Notes             string    `json:"notes"`
	ReceiptDocumentID *string   `json:"receiptDocumentId"`
	CreatedAt         time.Time `json:"createdAt"`
	UpdatedAt         time.Time `json:"updatedAt"`
	CreatedBy         *string   `json:"createdBy"`
}

func toAssetJSON(v assets.AssetView) assetJSON {
	return assetJSON{
		ID:                v.ID,
		Name:              v.Name,
		Category:          v.Category,
		PurchasedOn:       v.PurchasedOn,
		PriceCents:        v.PriceCents,
		WarrantyMonths:    v.WarrantyMonths,
		WarrantyUntil:     v.WarrantyUntil,
		WarrantyStatus:    v.WarrantyStatus,
		SerialNumber:      v.SerialNumber,
		Location:          v.Location,
		Notes:             v.Notes,
		ReceiptDocumentID: v.ReceiptDocumentID,
		CreatedAt:         v.CreatedAt,
		UpdatedAt:         v.UpdatedAt,
		CreatedBy:         v.CreatedBy,
	}
}

type assetOptField[T any] struct {
	assets.Opt[T]
}

func (o *assetOptField[T]) UnmarshalJSON(data []byte) error {
	o.Set = true
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		o.Null = true
		var zero T
		o.Value = zero
		return nil
	}
	o.Null = false
	return json.Unmarshal(data, &o.Value)
}

func assetViewerFrom(r *http.Request) assets.Viewer {
	p := principalFrom(r)
	return assets.Viewer{
		HouseholdID: p.HouseholdID,
		UserID:      p.UserID,
		Admin:       p.Role == domain.RoleAdmin,
	}
}

func (s *Server) handleListAssets(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := assets.ListFilter{
		Q:        q.Get("q"),
		Category: q.Get("category"),
	}
	if raw := q.Get("warranty_expiring_within"); raw != "" {
		days, err := strconv.Atoi(raw)
		if err != nil {
			s.fail(w, r, fmt.Errorf("%w: warranty_expiring_within must be an integer", domain.ErrInvalid))
			return
		}
		f.WarrantyExpiringWithin = &days
	}
	items, err := s.deps.Assets.List(r.Context(), assetViewerFrom(r), f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]assetJSON, 0, len(items))
	for _, a := range items {
		out = append(out, toAssetJSON(a))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (s *Server) handleCreateAsset(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name              string  `json:"name"`
		Category          string  `json:"category"`
		PurchasedOn       *string `json:"purchasedOn"`
		PriceCents        *int64  `json:"priceCents"`
		WarrantyMonths    *int    `json:"warrantyMonths"`
		WarrantyUntil     *string `json:"warrantyUntil"`
		SerialNumber      *string `json:"serialNumber"`
		Location          *string `json:"location"`
		Notes             string  `json:"notes"`
		ReceiptDocumentID *string `json:"receiptDocumentId"`
	}
	if !decode(w, r, &in) {
		return
	}
	v, err := s.deps.Assets.Create(r.Context(), assetViewerFrom(r), assets.CreateInput{
		Name:              in.Name,
		Category:          in.Category,
		PurchasedOn:       in.PurchasedOn,
		PriceCents:        in.PriceCents,
		WarrantyMonths:    in.WarrantyMonths,
		WarrantyUntil:     in.WarrantyUntil,
		SerialNumber:      in.SerialNumber,
		Location:          in.Location,
		Notes:             in.Notes,
		ReceiptDocumentID: in.ReceiptDocumentID,
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toAssetJSON(v))
}

func (s *Server) handleGetAsset(w http.ResponseWriter, r *http.Request) {
	v, err := s.deps.Assets.Get(r.Context(), assetViewerFrom(r), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toAssetJSON(v))
}

func (s *Server) handlePatchAsset(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name              assetOptField[string] `json:"name"`
		Category          assetOptField[string] `json:"category"`
		PurchasedOn       assetOptField[string] `json:"purchasedOn"`
		PriceCents        assetOptField[int64]  `json:"priceCents"`
		WarrantyMonths    assetOptField[int]    `json:"warrantyMonths"`
		WarrantyUntil     assetOptField[string] `json:"warrantyUntil"`
		SerialNumber      assetOptField[string] `json:"serialNumber"`
		Location          assetOptField[string] `json:"location"`
		Notes             assetOptField[string] `json:"notes"`
		ReceiptDocumentID assetOptField[string] `json:"receiptDocumentId"`
	}
	if !decode(w, r, &in) {
		return
	}
	v, err := s.deps.Assets.Patch(r.Context(), assetViewerFrom(r), r.PathValue("id"), assets.PatchInput{
		Name:              in.Name.Opt,
		Category:          in.Category.Opt,
		PurchasedOn:       in.PurchasedOn.Opt,
		PriceCents:        in.PriceCents.Opt,
		WarrantyMonths:    in.WarrantyMonths.Opt,
		WarrantyUntil:     in.WarrantyUntil.Opt,
		SerialNumber:      in.SerialNumber.Opt,
		Location:          in.Location.Opt,
		Notes:             in.Notes.Opt,
		ReceiptDocumentID: in.ReceiptDocumentID.Opt,
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toAssetJSON(v))
}

func (s *Server) handleDeleteAsset(w http.ResponseWriter, r *http.Request) {
	if err := s.deps.Assets.Delete(r.Context(), assetViewerFrom(r), r.PathValue("id")); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
