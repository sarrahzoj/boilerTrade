package matching

import (
	"context"
	"testing"
	"time"

	"purdue-sentiment-exchange/internal/store"
)

func TestExactMatch(t *testing.T) {
	ms := newMockStore()
	// seller owns 10 units
	ms.positions["seller"]["asset"] = positionState{quantity: 10, avgPrice: 20}
	ms.accounts["buyer"] = 1000
	ms.accounts["seller"] = 0

	engine := NewEngine(ms)

	sellOrder := store.Order{ID: "sell1", UserID: "seller", AssetID: "asset", Side: store.SideSell, Price: 50, Quantity: 5, RemainingQuantity: 5, Status: store.StatusOpen, CreatedAt: time.Now()}
	if _, _, err := engine.ProcessOrder(context.Background(), sellOrder); err != nil {
		t.Fatalf("sell order processing failed: %v", err)
	}

	buyOrder := store.Order{ID: "buy1", UserID: "buyer", AssetID: "asset", Side: store.SideBuy, Price: 50, Quantity: 5, RemainingQuantity: 5, Status: store.StatusOpen, CreatedAt: time.Now().Add(time.Millisecond)}
	updated, trades, err := engine.ProcessOrder(context.Background(), buyOrder)
	if err != nil {
		t.Fatalf("buy order processing failed: %v", err)
	}
	if updated.Status != store.StatusFilled || updated.RemainingQuantity != 0 {
		t.Fatalf("expected buy order filled, got status %s remaining %f", updated.Status, updated.RemainingQuantity)
	}
	if len(trades) != 1 || trades[0].Quantity != 5 || trades[0].Price != 50 {
		t.Fatalf("unexpected trades: %+v", trades)
	}
	if ms.accounts["buyer"] != 1000-250 {
		t.Fatalf("buyer balance mismatch, got %f", ms.accounts["buyer"])
	}
	if ms.accounts["seller"] != 250 {
		t.Fatalf("seller balance mismatch, got %f", ms.accounts["seller"])
	}
	posBuyer := ms.positions["buyer"]["asset"]
	if posBuyer.quantity != 5 {
		t.Fatalf("buyer position qty expected 5 got %f", posBuyer.quantity)
	}
	posSeller := ms.positions["seller"]["asset"]
	if posSeller.quantity != 5 {
		t.Fatalf("seller position qty expected 5 got %f", posSeller.quantity)
	}
}

func TestPricePriority(t *testing.T) {
	ms := newMockStore()
	ms.positions["seller"]["asset"] = positionState{quantity: 20, avgPrice: 10}
	ms.accounts["buyer"] = 1000

	engine := NewEngine(ms)

	// Two sell orders different prices
	o1 := store.Order{ID: "s1", UserID: "seller", AssetID: "asset", Side: store.SideSell, Price: 45, Quantity: 5, RemainingQuantity: 5, Status: store.StatusOpen, CreatedAt: time.Now()}
	o2 := store.Order{ID: "s2", UserID: "seller", AssetID: "asset", Side: store.SideSell, Price: 40, Quantity: 5, RemainingQuantity: 5, Status: store.StatusOpen, CreatedAt: time.Now().Add(time.Second)}
	engine.ProcessOrder(context.Background(), o1)
	engine.ProcessOrder(context.Background(), o2)

	buy := store.Order{ID: "b1", UserID: "buyer", AssetID: "asset", Side: store.SideBuy, Price: 50, Quantity: 6, RemainingQuantity: 6, Status: store.StatusOpen, CreatedAt: time.Now().Add(2 * time.Second)}
	_, trades, err := engine.ProcessOrder(context.Background(), buy)
	if err != nil {
		t.Fatalf("process buy failed: %v", err)
	}
	if len(trades) != 2 {
		t.Fatalf("expected 2 trades, got %d", len(trades))
	}
	if trades[0].Price != 40 || trades[0].Quantity != 5 {
		t.Fatalf("first trade should hit best price 40, got %+v", trades[0])
	}
	if trades[1].Price != 45 || trades[1].Quantity != 1 {
		t.Fatalf("second trade should hit price 45, got %+v", trades[1])
	}
}

// --- test helpers ---
type positionState struct {
	quantity float64
	avgPrice float64
}

type mockStore struct {
	accounts  map[string]float64
	positions map[string]map[string]positionState
	orders    map[string]*store.Order
	trades    []store.Trade
	users     map[string]store.User
	assets    map[string]store.Asset
}

type mockTx struct {
	s *mockStore
}

func newMockStore() *mockStore {
	return &mockStore{
		accounts:  make(map[string]float64),
		positions: map[string]map[string]positionState{"seller": {}, "buyer": {}},
		orders:    make(map[string]*store.Order),
		users:     make(map[string]store.User),
		assets:    make(map[string]store.Asset),
	}
}

func (m *mockStore) WithTx(ctx context.Context, fn func(store.TxStore) error) error {
	return fn(&mockTx{s: m})
}

func (m *mockStore) CreateUser(ctx context.Context, handle string, initialBalance float64) (store.User, store.Account, error) {
	u := store.User{ID: handle, Handle: handle}
	m.users[u.ID] = u
	m.accounts[u.ID] = initialBalance
	return u, store.Account{UserID: u.ID, PointsBalance: initialBalance}, nil
}

func (m *mockStore) GetUser(ctx context.Context, id string) (*store.User, error) {
	u, ok := m.users[id]
	if !ok {
		return nil, store.ErrNotFound
	}
	return &u, nil
}
func (m *mockStore) GetUserByHandle(ctx context.Context, handle string) (*store.User, error) {
	for _, u := range m.users {
		if u.Handle == handle {
			return &u, nil
		}
	}
	return nil, store.ErrNotFound
}
func (m *mockStore) ListUsers(ctx context.Context) ([]store.User, error) {
	var res []store.User
	for _, u := range m.users {
		res = append(res, u)
	}
	return res, nil
}

func (m *mockStore) GetAsset(ctx context.Context, id string) (*store.Asset, error) {
	a, ok := m.assets[id]
	if !ok {
		return nil, store.ErrNotFound
	}
	return &a, nil
}

func (m *mockStore) ListAssets(ctx context.Context) ([]store.Asset, error) { return nil, nil }
func (m *mockStore) GetAccount(ctx context.Context, userID string) (*store.Account, error) {
	bal, ok := m.accounts[userID]
	if !ok {
		return nil, store.ErrNotFound
	}
	return &store.Account{UserID: userID, PointsBalance: bal}, nil
}
func (m *mockStore) GetPosition(ctx context.Context, userID, assetID string) (*store.Position, error) {
	posMap, ok := m.positions[userID]
	if !ok {
		return nil, store.ErrNotFound
	}
	pos, ok := posMap[assetID]
	if !ok {
		return nil, store.ErrNotFound
	}
	return &store.Position{UserID: userID, AssetID: assetID, Quantity: pos.quantity, AvgPrice: pos.avgPrice}, nil
}

func (m *mockStore) InsertOrder(ctx context.Context, order store.Order) (store.Order, error) {
	m.orders[order.ID] = &order
	return order, nil
}
func (m *mockStore) GetOpenBuyExposure(ctx context.Context, userID string) (float64, error) {
	var exposure float64
	for _, o := range m.orders {
		if o.UserID == userID && o.Side == store.SideBuy && (o.Status == store.StatusOpen || o.Status == store.StatusPartiallyFilled) {
			exposure += o.RemainingQuantity * o.Price
		}
	}
	return exposure, nil
}
func (m *mockStore) UpsertPosition(ctx context.Context, userID, assetID string, qty, avgPrice float64) error {
	if _, ok := m.positions[userID]; !ok {
		m.positions[userID] = make(map[string]positionState)
	}
	m.positions[userID][assetID] = positionState{quantity: qty, avgPrice: avgPrice}
	return nil
}
func (m *mockStore) UpdateOrder(ctx context.Context, tx store.TxStore, order *store.Order) error {
	return tx.UpdateOrder(ctx, order)
}
func (m *mockStore) ListOrdersByUser(ctx context.Context, userID string) ([]store.Order, error) {
	return nil, nil
}
func (m *mockStore) ListTradesByUser(ctx context.Context, userID string) ([]store.Trade, error) {
	return m.trades, nil
}
func (m *mockStore) ListPositionsByUser(ctx context.Context, userID string) ([]store.PositionView, float64, error) {
	return nil, 0, nil
}
func (m *mockStore) GetMarketSummary(ctx context.Context, assetID string) (store.MarketSummary, error) {
	return store.MarketSummary{}, nil
}
func (m *mockStore) GetOrderBook(ctx context.Context, assetID string) (store.OrderBook, error) {
	return store.OrderBook{}, nil
}
func (m *mockStore) GetAssetTrades(ctx context.Context, assetID string, limit int) ([]store.Trade, error) {
	return nil, nil
}

func (t *mockTx) ExecuteTrade(ctx context.Context, buyOrder, sellOrder *store.Order, price, quantity float64) (store.Trade, error) {
	total := price * quantity
	t.s.accounts[buyOrder.UserID] -= total
	t.s.accounts[sellOrder.UserID] += total

	// buyer position
	if _, ok := t.s.positions[buyOrder.UserID]; !ok {
		t.s.positions[buyOrder.UserID] = make(map[string]positionState)
	}
	pos := t.s.positions[buyOrder.UserID][buyOrder.AssetID]
	newQty := pos.quantity + quantity
	newAvg := price
	if pos.quantity > 0 {
		newAvg = ((pos.quantity * pos.avgPrice) + (quantity * price)) / newQty
	}
	t.s.positions[buyOrder.UserID][buyOrder.AssetID] = positionState{quantity: newQty, avgPrice: newAvg}

	// seller position
	if _, ok := t.s.positions[sellOrder.UserID]; !ok {
		t.s.positions[sellOrder.UserID] = make(map[string]positionState)
	}
	spos := t.s.positions[sellOrder.UserID][sellOrder.AssetID]
	t.s.positions[sellOrder.UserID][sellOrder.AssetID] = positionState{quantity: spos.quantity - quantity, avgPrice: spos.avgPrice}

	buyOrder.RemainingQuantity -= quantity
	if buyOrder.RemainingQuantity <= 0 {
		buyOrder.Status = store.StatusFilled
		buyOrder.RemainingQuantity = 0
	} else {
		buyOrder.Status = store.StatusPartiallyFilled
	}
	sellOrder.RemainingQuantity -= quantity
	if sellOrder.RemainingQuantity <= 0 {
		sellOrder.Status = store.StatusFilled
		sellOrder.RemainingQuantity = 0
	} else {
		sellOrder.Status = store.StatusPartiallyFilled
	}

	trade := store.Trade{ID: "t", AssetID: buyOrder.AssetID, BuyerID: buyOrder.UserID, SellerID: sellOrder.UserID, Price: price, Quantity: quantity}
	t.s.trades = append(t.s.trades, trade)
	return trade, nil
}

func (t *mockTx) UpdateOrder(ctx context.Context, order *store.Order) error {
	if existing, ok := t.s.orders[order.ID]; ok {
		existing.Status = order.Status
		existing.RemainingQuantity = order.RemainingQuantity
	} else {
		t.s.orders[order.ID] = order
	}
	return nil
}
