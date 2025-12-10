package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type Side string

type OrderStatus string

const (
	SideBuy  Side = "BUY"
	SideSell Side = "SELL"

	StatusOpen            OrderStatus = "OPEN"
	StatusPartiallyFilled OrderStatus = "PARTIALLY_FILLED"
	StatusFilled          OrderStatus = "FILLED"
	StatusCancelled       OrderStatus = "CANCELLED"
	StatusRejected        OrderStatus = "REJECTED"
)

var (
	ErrNotFound = errors.New("not found")
)

type User struct {
	ID        string    `json:"id"`
	Handle    string    `json:"handle"`
	CreatedAt time.Time `json:"created_at"`
}

type Account struct {
	ID            string    `json:"id"`
	UserID        string    `json:"user_id"`
	PointsBalance float64   `json:"points_balance"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type Asset struct {
	ID                string    `json:"id"`
	Symbol            string    `json:"symbol"`
	DisplayName       string    `json:"display_name"`
	Description       string    `json:"description"`
	CurrentIndexValue float64   `json:"current_index_value"`
	CreatedAt         time.Time `json:"created_at"`
}

type Position struct {
	ID       string  `json:"id"`
	UserID   string  `json:"user_id"`
	AssetID  string  `json:"asset_id"`
	Quantity float64 `json:"quantity"`
	AvgPrice float64 `json:"avg_price"`
}

// PositionView is returned for user portfolios.
type PositionView struct {
	AssetID     string  `json:"asset_id"`
	AssetSymbol string  `json:"asset_symbol"`
	Quantity    float64 `json:"quantity"`
	AvgPrice    float64 `json:"avg_price"`
}

type Order struct {
	ID                string         `json:"id"`
	UserID            string         `json:"user_id"`
	AssetID           string         `json:"asset_id"`
	AssetSymbol       string         `json:"asset_symbol,omitempty"`
	AssetName         string         `json:"asset_name,omitempty"`
	Side              Side           `json:"side"`
	Price             float64        `json:"price"`
	Quantity          float64        `json:"quantity"`
	RemainingQuantity float64        `json:"remaining_quantity"`
	Status            OrderStatus    `json:"status"`
	Reason            sql.NullString `json:"reason"`
	CreatedAt         time.Time      `json:"created_at"`
	UpdatedAt         time.Time      `json:"updated_at"`
}

type Trade struct {
	ID          string    `json:"id"`
	AssetID     string    `json:"asset_id"`
	AssetSymbol string    `json:"asset_symbol,omitempty"`
	BuyOrderID  string    `json:"buy_order_id"`
	SellOrderID string    `json:"sell_order_id"`
	BuyerID     string    `json:"buyer_id"`
	SellerID    string    `json:"seller_id"`
	Price       float64   `json:"price"`
	Quantity    float64   `json:"quantity"`
	ExecutedAt  time.Time `json:"executed_at"`
}

type MarketSummary struct {
	AssetID        string   `json:"asset_id"`
	AssetSymbol    string   `json:"asset_symbol"`
	LastTradePrice *float64 `json:"last_trade_price"`
	BestBidPrice   *float64 `json:"best_bid_price"`
	BestAskPrice   *float64 `json:"best_ask_price"`
	TradeCount     int64    `json:"trade_count"`
	TotalVolume    float64  `json:"total_volume"`
}

type PriceLevel struct {
	Price    float64 `json:"price"`
	Quantity float64 `json:"quantity"`
}

type OrderBook struct {
	AssetID string       `json:"asset_id"`
	Bids    []PriceLevel `json:"bids"`
	Asks    []PriceLevel `json:"asks"`
}

type Store interface {
	WithTx(ctx context.Context, fn func(TxStore) error) error

	CreateUser(ctx context.Context, handle string, initialBalance float64) (User, Account, error)
	GetUser(ctx context.Context, id string) (*User, error)
	GetUserByHandle(ctx context.Context, handle string) (*User, error)
	ListUsers(ctx context.Context) ([]User, error)
	GetAsset(ctx context.Context, id string) (*Asset, error)
	ListAssets(ctx context.Context) ([]Asset, error)
	GetAccount(ctx context.Context, userID string) (*Account, error)
	GetOpenBuyExposure(ctx context.Context, userID string) (float64, error)
	GetPosition(ctx context.Context, userID, assetID string) (*Position, error)
	UpsertPosition(ctx context.Context, userID, assetID string, qty, avgPrice float64) error
	GetMarketSummary(ctx context.Context, assetID string) (MarketSummary, error)
	GetOrderBook(ctx context.Context, assetID string) (OrderBook, error)
	GetAssetTrades(ctx context.Context, assetID string, limit int) ([]Trade, error)

	InsertOrder(ctx context.Context, order Order) (Order, error)
	UpdateOrder(ctx context.Context, tx TxStore, order *Order) error

	ListOrdersByUser(ctx context.Context, userID string) ([]Order, error)
	ListTradesByUser(ctx context.Context, userID string) ([]Trade, error)
	ListPositionsByUser(ctx context.Context, userID string) ([]PositionView, float64, error)
}

type TxStore interface {
	ExecuteTrade(ctx context.Context, buyOrder, sellOrder *Order, price, quantity float64) (Trade, error)
	UpdateOrder(ctx context.Context, order *Order) error
}
