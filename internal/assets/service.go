// Package assets implements household inventory and warranty tracking.
package assets

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"mealplan/internal/auth"
	"mealplan/internal/domain"
	"mealplan/internal/store"
)

const (
	dateLayout        = "2006-01-02"
	maxNameLen        = 200
	maxShortTextLen   = 100
	maxNotesLen       = 2000
	minPriceCents     = 1
	maxPriceCents     = 100_000_000
	minWarrantyMonths = 1
	maxWarrantyMonths = 240
	expiringSoonDays  = 30
	maxFilterDays     = 365
)

// Categories lists all allowed asset categories.
var Categories = []string{"electronics", "appliance", "furniture", "garden", "vehicle", "hobby", "other"}

// ValidCategory reports whether c is a known asset category.
func ValidCategory(c string) bool {
	for _, v := range Categories {
		if c == v {
			return true
		}
	}
	return false
}

// Warranty status values computed server-side.
const (
	WarrantyNone     = "none"
	WarrantyExpired  = "expired"
	WarrantyExpiring = "expiring"
	WarrantyActive   = "active"
)

// Viewer describes the authenticated caller for permission checks (e.g. sensitive receipt linking).
type Viewer struct {
	HouseholdID string
	UserID      string
	Admin       bool
}

// Repo is the persistence interface required by the assets service.
type Repo interface {
	CreateAsset(ctx context.Context, a domain.Asset) error
	AssetByID(ctx context.Context, householdID, id string) (domain.Asset, error)
	ListAssets(ctx context.Context, householdID string, f domain.AssetFilter) ([]domain.Asset, error)
	UpdateAsset(ctx context.Context, a domain.Asset) error
	DeleteAsset(ctx context.Context, householdID, id string) error
	DocumentByID(ctx context.Context, householdID, id string) (domain.Document, error)
}

// AssetView pairs a persisted Asset with its server-computed WarrantyStatus.
type AssetView struct {
	domain.Asset
	WarrantyStatus string
}

// Opt represents an optional, nullable field in a PATCH request.
type Opt[T any] struct {
	Set   bool
	Null  bool
	Value T
}

// CreateInput holds fields for creating a new asset.
type CreateInput struct {
	Name              string
	Category          string
	PurchasedOn       *string
	PriceCents        *int64
	WarrantyMonths    *int
	WarrantyUntil     *string
	SerialNumber      *string
	Location          *string
	Notes             string
	ReceiptDocumentID *string
}

// PatchInput holds partial updates for an existing asset.
type PatchInput struct {
	Name              Opt[string]
	Category          Opt[string]
	PurchasedOn       Opt[string]
	PriceCents        Opt[int64]
	WarrantyMonths    Opt[int]
	WarrantyUntil     Opt[string]
	SerialNumber      Opt[string]
	Location          Opt[string]
	Notes             Opt[string]
	ReceiptDocumentID Opt[string]
}

// ListFilter restricts the list of assets returned by Service.List.
type ListFilter struct {
	Q                      string
	Category               string
	WarrantyExpiringWithin *int
}

// Service manages household assets and warranty calculations.
type Service struct {
	repo Repo
	now  func() time.Time
}

// New creates an assets Service. If now is nil, time.Now is used.
func New(repo Repo, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{repo: repo, now: now}
}

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{domain.ErrInvalid}, a...)...)
}

// ComputeWarrantyStatus computes the warranty status relative to today (UTC date).
func ComputeWarrantyStatus(warrantyUntil *string, now time.Time) string {
	if warrantyUntil == nil || *warrantyUntil == "" {
		return WarrantyNone
	}
	today := now.UTC().Format(dateLayout)
	if *warrantyUntil < today {
		return WarrantyExpired
	}
	soon := now.UTC().AddDate(0, 0, expiringSoonDays).Format(dateLayout)
	if *warrantyUntil <= soon {
		return WarrantyExpiring
	}
	return WarrantyActive
}

func (s *Service) view(a domain.Asset) AssetView {
	return AssetView{
		Asset:          a,
		WarrantyStatus: ComputeWarrantyStatus(a.WarrantyUntil, s.now()),
	}
}

func parseDate(s string) (time.Time, error) {
	t, err := time.Parse(dateLayout, s)
	if err != nil || t.Format(dateLayout) != s {
		return time.Time{}, invalid("date must be in YYYY-MM-DD format")
	}
	return t.UTC(), nil
}

func addMonthsClamped(d time.Time, months int) time.Time {
	y, m, day := d.Date()
	total := y*12 + int(m) - 1 + months
	ny := total / 12
	nm := time.Month(total%12 + 1)
	lastDay := time.Date(ny, nm+1, 0, 0, 0, 0, 0, time.UTC).Day()
	if day > lastDay {
		day = lastDay
	}
	return time.Date(ny, nm, day, 0, 0, 0, 0, time.UTC)
}

func validateName(raw string) (string, error) {
	if domain.HasControl(raw) {
		return "", invalid("name must not contain control characters")
	}
	t := strings.TrimSpace(raw)
	n := utf8.RuneCountInString(t)
	if n < 1 || n > maxNameLen {
		return "", invalid("name must be 1 to %d characters", maxNameLen)
	}
	return t, nil
}

func validateOptionalShortText(field string, raw *string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	if domain.HasControl(*raw) {
		return nil, invalid("%s must not contain control characters", field)
	}
	t := strings.TrimSpace(*raw)
	if t == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(t) > maxShortTextLen {
		return nil, invalid("%s must be at most %d characters", field, maxShortTextLen)
	}
	return &t, nil
}

func validateNotes(raw string) (string, error) {
	if domain.HasControl(raw) {
		return "", invalid("notes must not contain control characters")
	}
	t := strings.TrimSpace(raw)
	if utf8.RuneCountInString(t) > maxNotesLen {
		return "", invalid("notes must be at most %d characters", maxNotesLen)
	}
	return t, nil
}

func validatePriceCents(v *int64) (*int64, error) {
	if v == nil {
		return nil, nil
	}
	if *v < minPriceCents || *v > maxPriceCents {
		return nil, invalid("priceCents must be between %d and %d", minPriceCents, maxPriceCents)
	}
	c := *v
	return &c, nil
}

func validateWarrantyMonths(v *int) (*int, error) {
	if v == nil {
		return nil, nil
	}
	if *v < minWarrantyMonths || *v > maxWarrantyMonths {
		return nil, invalid("warrantyMonths must be between %d and %d", minWarrantyMonths, maxWarrantyMonths)
	}
	m := *v
	return &m, nil
}

func (s *Service) validateReceipt(ctx context.Context, v Viewer, docID *string) (*string, error) {
	if docID == nil || strings.TrimSpace(*docID) == "" {
		return nil, nil
	}
	id := strings.TrimSpace(*docID)
	doc, err := s.repo.DocumentByID(ctx, v.HouseholdID, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, invalid("receiptDocumentId does not refer to a document in this household")
		}
		return nil, err
	}
	if doc.Sensitive && !v.Admin {
		return nil, auth.ErrForbidden
	}
	return &id, nil
}

func resolveWarranty(purchasedOn *string, months *int, until *string) (*int, *string, error) {
	if months != nil && until != nil {
		return nil, nil, invalid("warrantyMonths and warrantyUntil cannot both be set")
	}
	if months != nil {
		if purchasedOn == nil {
			return nil, nil, invalid("warrantyMonths requires purchasedOn")
		}
		pDate, err := parseDate(*purchasedOn)
		if err != nil {
			return nil, nil, err
		}
		computed := addMonthsClamped(pDate, *months).Format(dateLayout)
		return months, &computed, nil
	}
	if until != nil {
		if _, err := parseDate(*until); err != nil {
			return nil, nil, err
		}
		return nil, until, nil
	}
	return nil, nil, nil
}

// Create validates and persists a new household asset.
func (s *Service) Create(ctx context.Context, v Viewer, in CreateInput) (AssetView, error) {
	name, err := validateName(in.Name)
	if err != nil {
		return AssetView{}, err
	}
	cat := in.Category
	if cat == "" {
		cat = "other"
	}
	if !ValidCategory(cat) {
		return AssetView{}, invalid("invalid category %q", cat)
	}

	var purchasedOn *string
	if in.PurchasedOn != nil && *in.PurchasedOn != "" {
		if _, err := parseDate(*in.PurchasedOn); err != nil {
			return AssetView{}, err
		}
		p := *in.PurchasedOn
		purchasedOn = &p
	}

	priceCents, err := validatePriceCents(in.PriceCents)
	if err != nil {
		return AssetView{}, err
	}
	months, err := validateWarrantyMonths(in.WarrantyMonths)
	if err != nil {
		return AssetView{}, err
	}
	var until *string
	if in.WarrantyUntil != nil && *in.WarrantyUntil != "" {
		u := *in.WarrantyUntil
		until = &u
	}
	months, until, err = resolveWarranty(purchasedOn, months, until)
	if err != nil {
		return AssetView{}, err
	}

	serial, err := validateOptionalShortText("serialNumber", in.SerialNumber)
	if err != nil {
		return AssetView{}, err
	}
	loc, err := validateOptionalShortText("location", in.Location)
	if err != nil {
		return AssetView{}, err
	}
	notes, err := validateNotes(in.Notes)
	if err != nil {
		return AssetView{}, err
	}
	receiptID, err := s.validateReceipt(ctx, v, in.ReceiptDocumentID)
	if err != nil {
		return AssetView{}, err
	}

	now := s.now().UTC()
	var createdBy *string
	if v.UserID != "" {
		u := v.UserID
		createdBy = &u
	}

	a := domain.Asset{
		ID:                auth.NewID(),
		HouseholdID:       v.HouseholdID,
		Name:              name,
		Category:          cat,
		PurchasedOn:       purchasedOn,
		PriceCents:        priceCents,
		WarrantyMonths:    months,
		WarrantyUntil:     until,
		SerialNumber:      serial,
		Location:          loc,
		Notes:             notes,
		ReceiptDocumentID: receiptID,
		CreatedAt:         now,
		UpdatedAt:         now,
		CreatedBy:         createdBy,
	}
	if err := s.repo.CreateAsset(ctx, a); err != nil {
		return AssetView{}, err
	}
	return s.view(a), nil
}

// Get returns a single asset in the caller's household with its computed warranty status.
func (s *Service) Get(ctx context.Context, v Viewer, id string) (AssetView, error) {
	a, err := s.repo.AssetByID(ctx, v.HouseholdID, id)
	if err != nil {
		return AssetView{}, err
	}
	return s.view(a), nil
}

// List returns household assets matching the filter, each with its computed warranty status.
func (s *Service) List(ctx context.Context, v Viewer, f ListFilter) ([]AssetView, error) {
	if domain.HasControl(f.Q) {
		return nil, invalid("q must not contain control characters")
	}
	if f.Category != "" && !ValidCategory(f.Category) {
		return nil, invalid("invalid category %q", f.Category)
	}
	df := domain.AssetFilter{
		Q:        strings.TrimSpace(f.Q),
		Category: f.Category,
	}
	if f.WarrantyExpiringWithin != nil {
		days := *f.WarrantyExpiringWithin
		if days < 0 || days > maxFilterDays {
			return nil, invalid("warranty_expiring_within must be between 0 and %d", maxFilterDays)
		}
		today := s.now().UTC()
		df.WarrantyExpiringFrom = today.Format(dateLayout)
		df.WarrantyExpiringTo = today.AddDate(0, 0, days).Format(dateLayout)
	}

	items, err := s.repo.ListAssets(ctx, v.HouseholdID, df)
	if err != nil {
		return nil, err
	}
	out := make([]AssetView, 0, len(items))
	for _, a := range items {
		out = append(out, s.view(a))
	}
	return out, nil
}

// Patch partially updates an existing asset and recomputes warrantyUntil when appropriate.
func (s *Service) Patch(ctx context.Context, v Viewer, id string, in PatchInput) (AssetView, error) {
	a, err := s.repo.AssetByID(ctx, v.HouseholdID, id)
	if err != nil {
		return AssetView{}, err
	}

	if in.Name.Set {
		if in.Name.Null {
			return AssetView{}, invalid("name cannot be null")
		}
		name, err := validateName(in.Name.Value)
		if err != nil {
			return AssetView{}, err
		}
		a.Name = name
	}
	if in.Category.Set {
		if in.Category.Null || !ValidCategory(in.Category.Value) {
			return AssetView{}, invalid("invalid category")
		}
		a.Category = in.Category.Value
	}
	if in.PurchasedOn.Set {
		if in.PurchasedOn.Null || in.PurchasedOn.Value == "" {
			a.PurchasedOn = nil
		} else {
			if _, err := parseDate(in.PurchasedOn.Value); err != nil {
				return AssetView{}, err
			}
			p := in.PurchasedOn.Value
			a.PurchasedOn = &p
		}
	}
	if in.PriceCents.Set {
		if in.PriceCents.Null {
			a.PriceCents = nil
		} else {
			pc, err := validatePriceCents(&in.PriceCents.Value)
			if err != nil {
				return AssetView{}, err
			}
			a.PriceCents = pc
		}
	}
	if in.SerialNumber.Set {
		if in.SerialNumber.Null {
			a.SerialNumber = nil
		} else {
			sn, err := validateOptionalShortText("serialNumber", &in.SerialNumber.Value)
			if err != nil {
				return AssetView{}, err
			}
			a.SerialNumber = sn
		}
	}
	if in.Location.Set {
		if in.Location.Null {
			a.Location = nil
		} else {
			loc, err := validateOptionalShortText("location", &in.Location.Value)
			if err != nil {
				return AssetView{}, err
			}
			a.Location = loc
		}
	}
	if in.Notes.Set {
		if in.Notes.Null {
			a.Notes = ""
		} else {
			notes, err := validateNotes(in.Notes.Value)
			if err != nil {
				return AssetView{}, err
			}
			a.Notes = notes
		}
	}
	if in.ReceiptDocumentID.Set {
		if in.ReceiptDocumentID.Null || strings.TrimSpace(in.ReceiptDocumentID.Value) == "" {
			a.ReceiptDocumentID = nil
		} else {
			docID, err := s.validateReceipt(ctx, v, &in.ReceiptDocumentID.Value)
			if err != nil {
				return AssetView{}, err
			}
			a.ReceiptDocumentID = docID
		}
	}

	// Warranty resolution on PATCH.
	bothSet := in.WarrantyMonths.Set && !in.WarrantyMonths.Null && in.WarrantyUntil.Set && !in.WarrantyUntil.Null
	if bothSet {
		return AssetView{}, invalid("warrantyMonths and warrantyUntil cannot both be set")
	}

	if in.WarrantyMonths.Set {
		if in.WarrantyMonths.Null {
			a.WarrantyMonths = nil
			if !in.WarrantyUntil.Set {
				a.WarrantyUntil = nil
			}
		} else {
			m, err := validateWarrantyMonths(&in.WarrantyMonths.Value)
			if err != nil {
				return AssetView{}, err
			}
			a.WarrantyMonths = m
			a.WarrantyUntil = nil
		}
	}

	if in.WarrantyUntil.Set {
		if in.WarrantyUntil.Null || in.WarrantyUntil.Value == "" {
			a.WarrantyUntil = nil
			if !in.WarrantyMonths.Set {
				a.WarrantyMonths = nil
			}
		} else {
			u := in.WarrantyUntil.Value
			a.WarrantyUntil = &u
			a.WarrantyMonths = nil
		}
	}

	// Recompute warrantyUntil whenever warrantyMonths is active (e.g. purchasedOn changed).
	if a.WarrantyMonths != nil {
		months, until, err := resolveWarranty(a.PurchasedOn, a.WarrantyMonths, nil)
		if err != nil {
			return AssetView{}, err
		}
		a.WarrantyMonths = months
		a.WarrantyUntil = until
	} else if a.WarrantyUntil != nil {
		if _, err := parseDate(*a.WarrantyUntil); err != nil {
			return AssetView{}, err
		}
	}

	a.UpdatedAt = s.now().UTC()
	if err := s.repo.UpdateAsset(ctx, a); err != nil {
		return AssetView{}, err
	}
	return s.view(a), nil
}

// Delete removes an asset belonging to the caller's household.
func (s *Service) Delete(ctx context.Context, v Viewer, id string) error {
	return s.repo.DeleteAsset(ctx, v.HouseholdID, id)
}
