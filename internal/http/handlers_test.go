package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"purdue-sentiment-exchange/internal/matching"
	"purdue-sentiment-exchange/internal/store"
)

func TestPrecheckRejectsInsufficientBalance(t *testing.T) {
	ps := newPrecheckStore()
	ps.users["u1"] = store.User{ID: "u1", Handle: "buyer"}
	ps.assets["a1"] = store.Asset{ID: "a1", Symbol: "TEST"}
	ps.accounts["u1"] = 10

	handler := NewHandler(ps, nil) // engine unused when rejected
	r := chi.NewRouter()
	handler.RegisterRoutes(r)

	body := bytes.NewBufferString(`{"user_id":"u1","asset_id":"a1","side":"BUY","price":5,"quantity":5}`)
	req := httptest.NewRequest(http.MethodPost, "/orders", body)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var resp map[string]interface{}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	order := resp["order"].(map[string]interface{})
	if order["status"].(string) != string(store.StatusRejected) {
		t.Fatalf("expected status REJECTED, got %v", order["status"])
	}
}

// --- helpers for precheck test ---
type precheckStore struct {
	accounts  map[string]float64
	positions map[string]map[string]float64
	users     map[string]store.User
	assets    map[string]store.Asset
	orders    map[string]store.Order
}

type precheckTx struct{}

func newPrecheckStore() *precheckStore {
	return &precheckStore{
		accounts:  make(map[string]float64),
		positions: make(map[string]map[string]float64),
		users:     make(map[string]store.User),
		assets:    make(map[string]store.Asset),
		orders:    make(map[string]store.Order),
	}
}

func (p *precheckStore) WithTx(ctx context.Context, fn func(store.TxStore) error) error {
	return fn(&precheckTx{})
}
func (p *precheckStore) CreateUser(ctx context.Context, handle string, initialBalance float64) (store.User, store.Account, error) {
	return store.User{}, store.Account{}, nil
}
func (p *precheckStore) GetUser(ctx context.Context, id string) (*store.User, error) {
	u, ok := p.users[id]
	if !ok {
		return nil, store.ErrNotFound
	}
	return &u, nil
}
func (p *precheckStore) GetUserByHandle(ctx context.Context, handle string) (*store.User, error) {
	for _, u := range p.users {
		if u.Handle == handle {
			return &u, nil
		}
	}
	return nil, store.ErrNotFound
}
func (p *precheckStore) ListUsers(ctx context.Context) ([]store.User, error) {
	var res []store.User
	for _, u := range p.users {
		res = append(res, u)
	}
	return res, nil
}
func (p *precheckStore) GetAsset(ctx context.Context, id string) (*store.Asset, error) {
	a, ok := p.assets[id]
	if !ok {
		return nil, store.ErrNotFound
	}
	return &a, nil
}
func (p *precheckStore) ListAssets(ctx context.Context) ([]store.Asset, error) { return nil, nil }
func (p *precheckStore) GetAccount(ctx context.Context, userID string) (*store.Account, error) {
	bal, ok := p.accounts[userID]
	if !ok {
		return nil, store.ErrNotFound
	}
	return &store.Account{UserID: userID, PointsBalance: bal}, nil
}
func (p *precheckStore) GetOpenBuyExposure(ctx context.Context, userID string) (float64, error) {
	var exposure float64
	for _, o := range p.orders {
		if o.UserID == userID && o.Side == store.SideBuy && (o.Status == store.StatusOpen || o.Status == store.StatusPartiallyFilled) {
			exposure += o.RemainingQuantity * o.Price
		}
	}
	return exposure, nil
}
func (p *precheckStore) UpsertPosition(ctx context.Context, userID, assetID string, qty, avgPrice float64) error {
	return nil
}
func (p *precheckStore) GetPosition(ctx context.Context, userID, assetID string) (*store.Position, error) {
	userPos, ok := p.positions[userID]
	if !ok {
		return nil, store.ErrNotFound
	}
	qty, ok := userPos[assetID]
	if !ok {
		return nil, store.ErrNotFound
	}
	return &store.Position{UserID: userID, AssetID: assetID, Quantity: qty}, nil
}
func (p *precheckStore) InsertOrder(ctx context.Context, order store.Order) (store.Order, error) {
	p.orders[order.ID] = order
	return order, nil
}
func (p *precheckStore) UpdateOrder(ctx context.Context, tx store.TxStore, order *store.Order) error {
	return nil
}
func (p *precheckStore) ListOrdersByUser(ctx context.Context, userID string) ([]store.Order, error) {
	return nil, nil
}
func (p *precheckStore) ListTradesByUser(ctx context.Context, userID string) ([]store.Trade, error) {
	return nil, nil
}
func (p *precheckStore) ListPositionsByUser(ctx context.Context, userID string) ([]store.PositionView, float64, error) {
	return nil, 0, nil
}
func (p *precheckStore) GetMarketSummary(ctx context.Context, assetID string) (store.MarketSummary, error) {
	return store.MarketSummary{}, nil
}
func (p *precheckStore) GetOrderBook(ctx context.Context, assetID string) (store.OrderBook, error) {
	return store.OrderBook{}, nil
}
func (p *precheckStore) GetAssetTrades(ctx context.Context, assetID string, limit int) ([]store.Trade, error) {
	return nil, nil
}

func (p *precheckTx) ExecuteTrade(ctx context.Context, buyOrder, sellOrder *store.Order, price, quantity float64) (store.Trade, error) {
	return store.Trade{}, nil
}
func (p *precheckTx) UpdateOrder(ctx context.Context, order *store.Order) error { return nil }

var _ store.Store = (*precheckStore)(nil)
var _ store.TxStore = (*precheckTx)(nil)

// Ensure handler compiles without engine when not used
var _ *matching.Engine
