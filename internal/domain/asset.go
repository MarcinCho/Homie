package domain

import "time"

// Asset represents a household inventory item with optional purchase and warranty tracking.
type Asset struct {
	ID                string
	HouseholdID       string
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
	CreatedAt         time.Time
	UpdatedAt         time.Time
	CreatedBy         *string
}

// AssetFilter restricts the list of assets returned by the store.
type AssetFilter struct {
	Q                    string
	Category             string
	WarrantyExpiringFrom string
	WarrantyExpiringTo   string
}
