package http

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"purdue-sentiment-exchange/internal/matching"
	"purdue-sentiment-exchange/internal/store"
)

type Handler struct {
	store  store.Store
	engine *matching.Engine
}

func NewHandler(store store.Store, engine *matching.Engine) *Handler {
	return &Handler{store: store, engine: engine}
}

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/health", h.handleHealth)
	r.Get("/users", h.handleListUsers)
	r.Post("/users", h.handleCreateUser)
	r.Get("/assets", h.handleListAssets)
	r.Get("/positions", h.handleGetPositions)
	r.Post("/orders", h.handleCreateOrder)
	r.Get("/orders", h.handleListOrders)
	r.Get("/trades", h.handleListTrades)
	r.Post("/debug/seed_position", h.handleSeedPosition)
	r.Get("/market_summary", h.handleMarketSummary)
	r.Get("/orderbook", h.handleOrderBook)
	r.Get("/asset_trades", h.handleAssetTrades)
}

func (h *Handler) handleHealth(w http.ResponseWriter, r *http.Request) {
	respondJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Handle string `json:"handle"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if req.Handle == "" {
		respondError(w, http.StatusBadRequest, "handle is required")
		return
	}

	user, account, err := h.store.CreateUser(r.Context(), req.Handle, 1000.0)
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	respondJSON(w, http.StatusCreated, map[string]interface{}{
		"id":             user.ID,
		"handle":         user.Handle,
		"points_balance": account.PointsBalance,
	})
}

func (h *Handler) handleListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := h.store.ListUsers(r.Context())
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	respondJSON(w, http.StatusOK, users)
}

func (h *Handler) handleListAssets(w http.ResponseWriter, r *http.Request) {
	assets, err := h.store.ListAssets(r.Context())
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	respondJSON(w, http.StatusOK, assets)
}

func (h *Handler) handleGetPositions(w http.ResponseWriter, r *http.Request) {
	userID := r.URL.Query().Get("user_id")
	if userID == "" {
		respondError(w, http.StatusBadRequest, "user_id is required")
		return
	}
	positions, balance, err := h.store.ListPositionsByUser(r.Context(), userID)
	if err != nil {
		if err == store.ErrNotFound {
			respondError(w, http.StatusNotFound, "user not found")
		} else {
			respondError(w, http.StatusInternalServerError, err.Error())
		}
		return
	}
	respondJSON(w, http.StatusOK, map[string]interface{}{
		"user_id":        userID,
		"points_balance": balance,
		"positions":      positions,
	})
}

func (h *Handler) handleCreateOrder(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID   string  `json:"user_id"`
		AssetID  string  `json:"asset_id"`
		Side     string  `json:"side"`
		Price    float64 `json:"price"`
		Quantity float64 `json:"quantity"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if req.UserID == "" || req.AssetID == "" || req.Side == "" {
		respondError(w, http.StatusBadRequest, "user_id, asset_id, and side are required")
		return
	}
	if req.Price <= 0 || req.Quantity <= 0 {
		respondError(w, http.StatusBadRequest, "price and quantity must be positive")
		return
	}

	if _, err := h.store.GetUser(r.Context(), req.UserID); err != nil {
		status := http.StatusInternalServerError
		if err == store.ErrNotFound {
			status = http.StatusNotFound
		}
		respondError(w, status, "user not found")
		return
	}
	if _, err := h.store.GetAsset(r.Context(), req.AssetID); err != nil {
		status := http.StatusInternalServerError
		if err == store.ErrNotFound {
			status = http.StatusNotFound
		}
		respondError(w, status, "asset not found")
		return
	}

	side := store.Side(req.Side)
	if side != store.SideBuy && side != store.SideSell {
		respondError(w, http.StatusBadRequest, "side must be BUY or SELL")
		return
	}

	order := store.Order{
		UserID:            req.UserID,
		AssetID:           req.AssetID,
		Side:              side,
		Price:             req.Price,
		Quantity:          req.Quantity,
		RemainingQuantity: req.Quantity,
		Status:            store.StatusOpen,
	}

	// Pre-checks
	if side == store.SideBuy {
		account, err := h.store.GetAccount(r.Context(), req.UserID)
		if err != nil {
			respondError(w, http.StatusInternalServerError, err.Error())
			return
		}
		exposure, err := h.store.GetOpenBuyExposure(r.Context(), req.UserID)
		if err != nil {
			respondError(w, http.StatusInternalServerError, err.Error())
			return
		}
		available := account.PointsBalance - exposure
		if available < req.Price*req.Quantity {
			order.Status = store.StatusRejected
			order.Reason = toNullString("insufficient points balance")
		}
	} else {
		pos, err := h.store.GetPosition(r.Context(), req.UserID, req.AssetID)
		if err != nil {
			if err != store.ErrNotFound {
				respondError(w, http.StatusInternalServerError, err.Error())
				return
			}
		}
		qty := 0.0
		if pos != nil {
			qty = pos.Quantity
		}
		if qty < req.Quantity {
			order.Status = store.StatusRejected
			order.Reason = toNullString("insufficient asset quantity")
		}
	}

	created, err := h.store.InsertOrder(r.Context(), order)
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// If rejected, short-circuit.
	if created.Status == store.StatusRejected {
		respondJSON(w, http.StatusOK, map[string]interface{}{
			"order":  created,
			"trades": []store.Trade{},
		})
		return
	}

	updatedOrder, trades, err := h.engine.ProcessOrder(r.Context(), created)
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"order":  updatedOrder,
		"trades": trades,
	})
}

func (h *Handler) handleListOrders(w http.ResponseWriter, r *http.Request) {
	userID := r.URL.Query().Get("user_id")
	if userID == "" {
		respondError(w, http.StatusBadRequest, "user_id is required")
		return
	}
	orders, err := h.store.ListOrdersByUser(r.Context(), userID)
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	respondJSON(w, http.StatusOK, orders)
}

func (h *Handler) handleListTrades(w http.ResponseWriter, r *http.Request) {
	userID := r.URL.Query().Get("user_id")
	if userID == "" {
		respondError(w, http.StatusBadRequest, "user_id is required")
		return
	}
	trades, err := h.store.ListTradesByUser(r.Context(), userID)
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	respondJSON(w, http.StatusOK, trades)
}

func (h *Handler) handleMarketSummary(w http.ResponseWriter, r *http.Request) {
	assetID := r.URL.Query().Get("asset_id")
	if assetID == "" {
		respondError(w, http.StatusBadRequest, "asset_id is required")
		return
	}
	summary, err := h.store.GetMarketSummary(r.Context(), assetID)
	if err != nil {
		status := http.StatusInternalServerError
		if err == store.ErrNotFound {
			status = http.StatusNotFound
		}
		respondError(w, status, err.Error())
		return
	}
	respondJSON(w, http.StatusOK, summary)
}

func (h *Handler) handleOrderBook(w http.ResponseWriter, r *http.Request) {
	assetID := r.URL.Query().Get("asset_id")
	if assetID == "" {
		respondError(w, http.StatusBadRequest, "asset_id is required")
		return
	}
	book, err := h.store.GetOrderBook(r.Context(), assetID)
	if err != nil {
		status := http.StatusInternalServerError
		if err == store.ErrNotFound {
			status = http.StatusNotFound
		}
		respondError(w, status, err.Error())
		return
	}
	respondJSON(w, http.StatusOK, book)
}

func (h *Handler) handleAssetTrades(w http.ResponseWriter, r *http.Request) {
	assetID := r.URL.Query().Get("asset_id")
	if assetID == "" {
		respondError(w, http.StatusBadRequest, "asset_id is required")
		return
	}
	limit := 50
	if l := r.URL.Query().Get("limit"); l != "" {
		if val, err := strconv.Atoi(l); err == nil && val > 0 {
			limit = val
		}
	}
	trades, err := h.store.GetAssetTrades(r.Context(), assetID, limit)
	if err != nil {
		status := http.StatusInternalServerError
		if err == store.ErrNotFound {
			status = http.StatusNotFound
		}
		respondError(w, status, err.Error())
		return
	}
	respondJSON(w, http.StatusOK, trades)
}

func respondError(w http.ResponseWriter, status int, msg string) {
	respondJSON(w, status, map[string]string{"error": msg})
}

func respondJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(payload)
}

func toNullString(s string) sql.NullString {
	return sql.NullString{String: s, Valid: true}
}

// Debug helper to seed a position for a user/asset.
func (h *Handler) handleSeedPosition(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID   string  `json:"user_id"`
		AssetID  string  `json:"asset_id"`
		Quantity float64 `json:"quantity"`
		AvgPrice float64 `json:"avg_price"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if req.UserID == "" || req.AssetID == "" || req.Quantity <= 0 || req.AvgPrice <= 0 {
		respondError(w, http.StatusBadRequest, "user_id, asset_id, quantity, avg_price required")
		return
	}
	if err := h.store.UpsertPosition(r.Context(), req.UserID, req.AssetID, req.Quantity, req.AvgPrice); err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	respondJSON(w, http.StatusOK, map[string]string{"status": "seeded"})
}
