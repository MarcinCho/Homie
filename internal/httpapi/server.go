// Package httpapi exposes the REST API under /api/v1 and mounts the static frontend.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"mealplan/internal/assets"
	"mealplan/internal/assistant"
	"mealplan/internal/auth"
	"mealplan/internal/calendar"
	"mealplan/internal/config"
	"mealplan/internal/documents"
	"mealplan/internal/finance"
	"mealplan/internal/mealprep"
	"mealplan/internal/nutrition"
	"mealplan/internal/pantry"
	"mealplan/internal/plan"
	"mealplan/internal/product"
	"mealplan/internal/recipe"
	"mealplan/internal/reminders"
	"mealplan/internal/shopping"
	"mealplan/internal/tasks"
)

// Deps carries the use-case services the handlers call.
type Deps struct {
	Recipes     *recipe.Service
	Products    *product.Service
	Plan        *plan.Service
	Shopping    *shopping.Service
	Nutrition   *nutrition.Service
	Pantry      *pantry.Service
	MealPrep    *mealprep.Service
	Tasks       *tasks.Service
	Payments    *finance.Service
	Assets      *assets.Service
	Importer    Importer
	Assistant   *assistant.Service
	Documents   *documents.Service
	Calendar    *calendar.Service
	Reminders   *reminders.Service
	HealthCheck func(context.Context) error
}

type Server struct {
	auth   *auth.Service
	deps   Deps
	cfg    config.Config
	static http.Handler
	log    *slog.Logger

	importLimit     *limiter
	textImportLimit *limiter
	publicLimit     *limiter
	registerLimit   *limiter
	forgotLimit     *limiter
}

func New(a *auth.Service, d Deps, cfg config.Config, static http.Handler, log *slog.Logger) *Server {
	return &Server{
		auth:            a,
		deps:            d,
		cfg:             cfg,
		static:          static,
		log:             log,
		importLimit:     newLimiter(10, time.Minute),
		textImportLimit: newLimiter(60, time.Minute),
		publicLimit:     newLimiter(20, time.Minute),
		registerLimit:   newLimiter(10, time.Minute),
		forgotLimit:     newLimiter(5, time.Minute),
	}
}

type route struct {
	pattern string
	handler http.Handler
}

func (s *Server) routes() []route {
	return []route{
		{"GET /api/v1/auth/status", http.HandlerFunc(s.handleStatus)},
		{"POST /api/v1/auth/setup", s.public(s.handleSetup)},
		{"POST /api/v1/auth/register", s.public(s.handleRegister)},
		{"POST /api/v1/auth/verify", s.public(s.handleVerify)},
		{"POST /api/v1/auth/login", s.public(s.handleLogin)},
		{"POST /api/v1/auth/logout", s.private(s.handleLogout)},
		{"POST /api/v1/auth/password", s.private(s.handleChangePassword)},
		{"DELETE /api/v1/auth/account", s.private(s.handleDeleteAccount)},
		{"POST /api/v1/auth/forgot", s.public(s.handleForgot)},
		{"POST /api/v1/auth/reset", s.public(s.handleReset)},
		{"GET /api/v1/auth/me", s.private(s.handleMe)},
		{"GET /api/v1/me/account", s.private(s.handleMeAccount)},
		{"POST /api/v1/auth/invites", s.private(s.handleCreateInvite)},
		{"GET /api/v1/auth/invites", s.private(s.handleListInvites)},
		{"DELETE /api/v1/auth/invites/{id}", s.private(s.handleRevokeInvite)},
		{"GET /api/v1/auth/invitations/{token}", http.HandlerFunc(s.handleInviteInfo)},
		{"POST /api/v1/auth/invitations/{token}/accept", s.public(s.handleAcceptInvite)},
		{"GET /api/v1/household/members", s.private(s.handleMembers)},
		{"GET /api/v1/household/usage", s.private(s.handleHouseholdUsage)},
		{"GET /api/v1/recipes", s.private(s.handleListRecipes)},
		{"POST /api/v1/recipes", s.private(s.handleCreateRecipe)},
		{"GET /api/v1/recipes/{id}", s.private(s.handleGetRecipe)},
		{"PUT /api/v1/recipes/{id}", s.private(s.handleUpdateRecipe)},
		{"DELETE /api/v1/recipes/{id}", s.private(s.handleDeleteRecipe)},
		{"POST /api/v1/recipes/import/url", s.private(s.handleImportURL)},
		{"POST /api/v1/recipes/import/text", s.private(s.handleImportText)},
		{"GET /api/v1/products", s.private(s.handleListProducts)},
		{"POST /api/v1/products", s.private(s.handleCreateProduct)},
		{"PUT /api/v1/products/{id}", s.private(s.handleUpdateProduct)},
		{"DELETE /api/v1/products/{id}", s.private(s.handleDeleteProduct)},
		{"POST /api/v1/products/{id}/assign", s.private(s.handleAssignProduct)},
		{"GET /api/v1/products/{id}/usage", s.private(s.handleProductUsage)},
		{"POST /api/v1/products/{id}/merge", s.private(s.handleMergeProducts)},
		{"PATCH /api/v1/household/members/{id}", s.private(s.handleChangeRole)},
		{"DELETE /api/v1/household/members/{id}", s.private(s.handleRemoveMember)},
		{"GET /api/v1/plan/{week}", s.private(s.handleGetWeek)},
		{"POST /api/v1/plan/{week}/entries", s.private(s.handleAddEntry)},
		{"PUT /api/v1/plan/{week}/entries/{id}", s.private(s.handleEditEntry)},
		{"DELETE /api/v1/plan/{week}/entries/{id}", s.private(s.handleRemoveEntry)},
		{"POST /api/v1/plan/{week}/copy", s.private(s.handleCopyWeek)},
		{"GET /api/v1/me/nutrition", s.private(s.handleGetNutrition)},
		{"PUT /api/v1/me/nutrition", s.private(s.handlePutNutrition)},
		{"GET /api/v1/me/nutrition/days", s.private(s.handleNutritionDays)},
		{"POST /api/v1/me/food-log", s.private(s.handleAddFoodLog)},
		{"DELETE /api/v1/me/food-log/{id}", s.private(s.handleDeleteFoodLog)},
		{"GET /api/v1/shopping", s.private(s.handleListShopping)},
		{"POST /api/v1/shopping/generate", s.private(s.handleGenerateShopping)},
		{"POST /api/v1/shopping/items", s.private(s.handleAddShoppingItem)},
		{"PATCH /api/v1/shopping/items/{id}", s.private(s.handlePatchShoppingItem)},
		{"DELETE /api/v1/shopping/items/{id}", s.private(s.handleDeleteShoppingItem)},
		{"POST /api/v1/shopping/move-to-pantry", s.private(s.handleMoveToPantry)},
		{"GET /api/v1/pantry", s.private(s.handleListPantry)},
		{"POST /api/v1/pantry", s.private(s.handleAddPantry)},
		{"POST /api/v1/pantry/review", s.private(s.handleReviewPantry)},
		{"PUT /api/v1/pantry/{id}", s.private(s.handleUpdatePantry)},
		{"DELETE /api/v1/pantry/{id}", s.private(s.handleDeletePantry)},
		{"GET /api/v1/prep/sessions", s.private(s.handleListSessions)},
		{"POST /api/v1/prep/sessions", s.private(s.handleCreateSession)},
		{"PUT /api/v1/prep/sessions/{id}", s.private(s.handleUpdateSession)},
		{"DELETE /api/v1/prep/sessions/{id}", s.private(s.handleDeleteSession)},
		{"POST /api/v1/prep/sessions/{id}/dishes", s.private(s.handleAddDish)},
		{"PUT /api/v1/prep/dishes/{id}", s.private(s.handleUpdateDish)},
		{"DELETE /api/v1/prep/dishes/{id}", s.private(s.handleDeleteDish)},
		{"POST /api/v1/prep/dishes/{id}/freeze", s.private(s.handleFreezeDish)},
		{"GET /api/v1/freezer", s.private(s.handleListFreezer)},
		{"POST /api/v1/freezer", s.private(s.handleAddFreezer)},
		{"PUT /api/v1/freezer/{id}", s.private(s.handleUpdateFreezer)},
		{"DELETE /api/v1/freezer/{id}", s.private(s.handleDeleteFreezer)},
		{"GET /api/v1/household/settings", s.private(s.handleGetHouseholdSettings)},
		{"PUT /api/v1/household/settings", s.private(s.handlePutHouseholdSettings)},
		{"GET /api/v1/household/assistant", s.private(s.handleGetAssistant)},
		{"PUT /api/v1/household/assistant", s.private(s.handlePutAssistant)},
		{"DELETE /api/v1/household/assistant", s.private(s.handleDeleteAssistantKey)},
		{"POST /api/v1/household/assistant/test", s.private(s.handleTestAssistant)},
		{"POST /api/v1/assistant/ingredients", s.private(s.handleAssistantIngredients)},
		{"GET /api/v1/assistant/ingredient-candidates", s.private(s.handleIngredientCandidates)},
		{"GET /api/v1/assistant/product-batches", s.private(s.handleProductBatches)},
		{"POST /api/v1/assistant/duplicates", s.private(s.handleAssistantDuplicates)},
		{"GET /api/v1/documents", s.private(s.handleListDocuments)},
		{"POST /api/v1/documents", s.private(s.handleUploadDocument)},
		{"GET /api/v1/documents/{id}", s.private(s.handleGetDocument)},
		{"GET /api/v1/documents/{id}/file", s.private(s.handleDownloadDocument)},
		{"PATCH /api/v1/documents/{id}", s.private(s.handlePatchDocument)},
		{"DELETE /api/v1/documents/{id}", s.private(s.handleDeleteDocument)},
		{"GET /api/v1/tasks", s.private(s.handleListTasks)},
		{"POST /api/v1/tasks", s.private(s.handleCreateTask)},
		{"GET /api/v1/tasks/{id}", s.private(s.handleGetTask)},
		{"PATCH /api/v1/tasks/{id}", s.private(s.handlePatchTask)},
		{"DELETE /api/v1/tasks/{id}", s.private(s.handleDeleteTask)},
		{"GET /api/v1/payments", s.private(s.handleListPayments)},
		{"POST /api/v1/payments", s.private(s.handleCreatePayment)},
		{"GET /api/v1/payments/summary", s.private(s.handlePaymentSummary)},
		{"GET /api/v1/payments/{id}", s.private(s.handleGetPayment)},
		{"PATCH /api/v1/payments/{id}", s.private(s.handlePatchPayment)},
		{"DELETE /api/v1/payments/{id}", s.private(s.handleDeletePayment)},
		{"GET /api/v1/assets", s.private(s.handleListAssets)},
		{"POST /api/v1/assets", s.private(s.handleCreateAsset)},
		{"GET /api/v1/assets/{id}", s.private(s.handleGetAsset)},
		{"PATCH /api/v1/assets/{id}", s.private(s.handlePatchAsset)},
		{"DELETE /api/v1/assets/{id}", s.private(s.handleDeleteAsset)},
		{"GET /api/v1/household/calendar-token", s.private(s.handleGetCalendarToken)},
		{"POST /api/v1/household/calendar-token", s.private(s.handleRotateCalendarToken)},
		{"DELETE /api/v1/household/calendar-token", s.private(s.handleRevokeCalendarToken)},
		{"GET /api/v1/calendar/{token}.ics", http.HandlerFunc(s.handleCalendarFeed)},
		{"GET /api/v1/me/reminders", s.private(s.handleGetReminders)},
		{"PUT /api/v1/me/reminders", s.private(s.handlePutReminders)},
		{"POST /api/v1/me/push-subscription", s.private(s.handleSubscribePush)},
		{"DELETE /api/v1/me/push-subscription", s.private(s.handleUnsubscribePush)},
	}
}

// Routes lists the registered API route patterns (used to keep openapi.yaml in sync).
func (s *Server) Routes() []string {
	var out []string
	for _, r := range s.routes() {
		out = append(out, r.pattern)
	}
	return out
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealthz)
	for _, r := range s.routes() {
		mux.Handle(strings.TrimSuffix(r.pattern, ".ics"), r.handler)
	}
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "no such API endpoint")
	})
	mux.Handle("/", s.static)
	return s.recoverer(s.securityHeaders(mux))
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	if s.deps.HealthCheck != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := s.deps.HealthCheck(ctx); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
