package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
)

type PostgresStore struct {
	db *sql.DB
}

type PostgresTx struct {
	tx *sql.Tx
}

func NewPostgresStore(db *sql.DB) *PostgresStore {
	return &PostgresStore{db: db}
}

func (s *PostgresStore) WithTx(ctx context.Context, fn func(TxStore) error) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{})
	if err != nil {
		return err
	}
	wrapper := &PostgresTx{tx: tx}
	if err := fn(wrapper); err != nil {
		if rbErr := tx.Rollback(); rbErr != nil {
			return fmt.Errorf("rollback error: %v, original: %w", rbErr, err)
		}
		return err
	}
	return tx.Commit()
}

func (s *PostgresStore) CreateUser(ctx context.Context, handle string, initialBalance float64) (User, Account, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{})
	if err != nil {
		return User{}, Account{}, err
	}
	var user User
	if err := tx.QueryRowContext(ctx, "INSERT INTO users (handle) VALUES ($1) RETURNING id, handle, created_at", handle).Scan(&user.ID, &user.Handle, &user.CreatedAt); err != nil {
		tx.Rollback()
		return User{}, Account{}, err
	}

	var account Account
	if err := tx.QueryRowContext(ctx, "INSERT INTO accounts (user_id, points_balance) VALUES ($1, $2) RETURNING id, user_id, points_balance, created_at, updated_at", user.ID, initialBalance).Scan(&account.ID, &account.UserID, &account.PointsBalance, &account.CreatedAt, &account.UpdatedAt); err != nil {
		tx.Rollback()
		return User{}, Account{}, err
	}

	if err := tx.Commit(); err != nil {
		return User{}, Account{}, err
	}
	return user, account, nil
}

func (s *PostgresStore) GetUser(ctx context.Context, id string) (*User, error) {
	var u User
	err := s.db.QueryRowContext(ctx, "SELECT id, handle, created_at FROM users WHERE id=$1", id).Scan(&u.ID, &u.Handle, &u.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &u, nil
}

func (s *PostgresStore) GetUserByHandle(ctx context.Context, handle string) (*User, error) {
	var u User
	err := s.db.QueryRowContext(ctx, "SELECT id, handle, created_at FROM users WHERE handle=$1", handle).Scan(&u.ID, &u.Handle, &u.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &u, nil
}

func (s *PostgresStore) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, handle, created_at FROM users ORDER BY created_at DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var users []User
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Handle, &u.CreatedAt); err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, nil
}

func (s *PostgresStore) GetAsset(ctx context.Context, id string) (*Asset, error) {
	var a Asset
	err := s.db.QueryRowContext(ctx, "SELECT id, symbol, display_name, description, current_index_value, created_at FROM assets WHERE id=$1", id).Scan(&a.ID, &a.Symbol, &a.DisplayName, &a.Description, &a.CurrentIndexValue, &a.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &a, nil
}

func (s *PostgresStore) ListAssets(ctx context.Context) ([]Asset, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, symbol, display_name, description, current_index_value, created_at FROM assets ORDER BY symbol")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var assets []Asset
	for rows.Next() {
		var a Asset
		if err := rows.Scan(&a.ID, &a.Symbol, &a.DisplayName, &a.Description, &a.CurrentIndexValue, &a.CreatedAt); err != nil {
			return nil, err
		}
		assets = append(assets, a)
	}
	return assets, nil
}

func (s *PostgresStore) GetAccount(ctx context.Context, userID string) (*Account, error) {
	var acc Account
	err := s.db.QueryRowContext(ctx, "SELECT id, user_id, points_balance, created_at, updated_at FROM accounts WHERE user_id=$1", userID).Scan(&acc.ID, &acc.UserID, &acc.PointsBalance, &acc.CreatedAt, &acc.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &acc, nil
}

func (s *PostgresStore) GetPosition(ctx context.Context, userID, assetID string) (*Position, error) {
	var p Position
	err := s.db.QueryRowContext(ctx, "SELECT id, user_id, asset_id, quantity, avg_price FROM positions WHERE user_id=$1 AND asset_id=$2", userID, assetID).Scan(&p.ID, &p.UserID, &p.AssetID, &p.Quantity, &p.AvgPrice)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

func (s *PostgresStore) GetOpenBuyExposure(ctx context.Context, userID string) (float64, error) {
	var exposure sql.NullFloat64
	if err := s.db.QueryRowContext(ctx, `
        SELECT SUM(remaining_quantity * price) FROM orders
        WHERE user_id=$1 AND side='BUY' AND status IN ('OPEN','PARTIALLY_FILLED')
    `, userID).Scan(&exposure); err != nil {
		return 0, err
	}
	if exposure.Valid {
		return exposure.Float64, nil
	}
	return 0, nil
}

func (s *PostgresStore) UpsertPosition(ctx context.Context, userID, assetID string, qty, avgPrice float64) error {
	_, err := s.db.ExecContext(ctx, `
        INSERT INTO positions (user_id, asset_id, quantity, avg_price)
        VALUES ($1,$2,$3,$4)
        ON CONFLICT (user_id, asset_id) DO UPDATE SET quantity = EXCLUDED.quantity, avg_price = EXCLUDED.avg_price
    `, userID, assetID, qty, avgPrice)
	return err
}

func (s *PostgresStore) InsertOrder(ctx context.Context, order Order) (Order, error) {
	err := s.db.QueryRowContext(ctx, `
	        INSERT INTO orders (user_id, asset_id, side, price, quantity, remaining_quantity, status, reason)
	        VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
	        RETURNING id, created_at, updated_at
    `, order.UserID, order.AssetID, order.Side, order.Price, order.Quantity, order.RemainingQuantity, order.Status, order.Reason).Scan(&order.ID, &order.CreatedAt, &order.UpdatedAt)
	if err != nil {
		return Order{}, err
	}
	return order, nil
}

func (s *PostgresStore) UpdateOrder(ctx context.Context, tx TxStore, order *Order) error {
	return tx.UpdateOrder(ctx, order)
}

func (s *PostgresStore) ListOrdersByUser(ctx context.Context, userID string) ([]Order, error) {
	rows, err := s.db.QueryContext(ctx, `
        SELECT o.id, o.user_id, o.asset_id, a.symbol, a.display_name, o.side, o.price, o.quantity, o.remaining_quantity, o.status, o.reason, o.created_at, o.updated_at
        FROM orders o
        JOIN assets a ON o.asset_id = a.id
        WHERE o.user_id=$1
        ORDER BY o.created_at DESC
    `, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var orders []Order
	for rows.Next() {
		var o Order
		if err := rows.Scan(&o.ID, &o.UserID, &o.AssetID, &o.AssetSymbol, &o.AssetName, &o.Side, &o.Price, &o.Quantity, &o.RemainingQuantity, &o.Status, &o.Reason, &o.CreatedAt, &o.UpdatedAt); err != nil {
			return nil, err
		}
		orders = append(orders, o)
	}
	return orders, nil
}

func (s *PostgresStore) ListTradesByUser(ctx context.Context, userID string) ([]Trade, error) {
	rows, err := s.db.QueryContext(ctx, `
        SELECT t.id, t.asset_id, a.symbol, t.buy_order_id, t.sell_order_id, t.buyer_id, t.seller_id, t.price, t.quantity, t.executed_at
        FROM trades t
        JOIN assets a ON a.id = t.asset_id
        WHERE t.buyer_id=$1 OR t.seller_id=$1
        ORDER BY t.executed_at DESC
    `, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var trades []Trade
	for rows.Next() {
		var t Trade
		if err := rows.Scan(&t.ID, &t.AssetID, &t.AssetSymbol, &t.BuyOrderID, &t.SellOrderID, &t.BuyerID, &t.SellerID, &t.Price, &t.Quantity, &t.ExecutedAt); err != nil {
			return nil, err
		}
		trades = append(trades, t)
	}
	return trades, nil
}

func (s *PostgresStore) ListPositionsByUser(ctx context.Context, userID string) ([]PositionView, float64, error) {
	account, err := s.GetAccount(ctx, userID)
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.db.QueryContext(ctx, `
        SELECT p.asset_id, a.symbol, p.quantity, p.avg_price
        FROM positions p
        JOIN assets a ON p.asset_id = a.id
        WHERE p.user_id=$1
        ORDER BY a.symbol
    `, userID)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var positions []PositionView
	for rows.Next() {
		var p PositionView
		if err := rows.Scan(&p.AssetID, &p.AssetSymbol, &p.Quantity, &p.AvgPrice); err != nil {
			return nil, 0, err
		}
		positions = append(positions, p)
	}
	return positions, account.PointsBalance, nil
}

// PostgresTx helpers
func (t *PostgresTx) UpdateOrder(ctx context.Context, order *Order) error {
	return t.tx.QueryRowContext(ctx, `
        UPDATE orders SET remaining_quantity=$1, status=$2, updated_at=now()
        WHERE id=$3
        RETURNING updated_at
    `, order.RemainingQuantity, order.Status, order.ID).Scan(&order.UpdatedAt)
}

func (t *PostgresTx) getPositionForUpdate(ctx context.Context, userID, assetID string) (*Position, error) {
	var p Position
	err := t.tx.QueryRowContext(ctx, `
        SELECT id, user_id, asset_id, quantity, avg_price
        FROM positions WHERE user_id=$1 AND asset_id=$2 FOR UPDATE
    `, userID, assetID).Scan(&p.ID, &p.UserID, &p.AssetID, &p.Quantity, &p.AvgPrice)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

func (t *PostgresTx) upsertBuyerPosition(ctx context.Context, userID, assetID string, qty, price float64) error {
	pos, err := t.getPositionForUpdate(ctx, userID, assetID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			_, err = t.tx.ExecContext(ctx, `
                INSERT INTO positions (user_id, asset_id, quantity, avg_price) VALUES ($1,$2,$3,$4)
            `, userID, assetID, qty, price)
			return err
		}
		return err
	}
	newQty := pos.Quantity + qty
	newAvg := ((pos.Quantity * pos.AvgPrice) + (qty * price)) / newQty
	_, err = t.tx.ExecContext(ctx, `UPDATE positions SET quantity=$1, avg_price=$2 WHERE id=$3`, newQty, newAvg, pos.ID)
	return err
}

func (t *PostgresTx) reduceSellerPosition(ctx context.Context, userID, assetID string, qty float64) error {
	pos, err := t.getPositionForUpdate(ctx, userID, assetID)
	if err != nil {
		return err
	}
	newQty := pos.Quantity - qty
	if newQty < -1e-6 {
		return fmt.Errorf("position would go negative")
	}
	newAvg := pos.AvgPrice
	if newQty == 0 {
		newAvg = 0
	}
	_, err = t.tx.ExecContext(ctx, `UPDATE positions SET quantity=$1, avg_price=$2 WHERE id=$3`, newQty, newAvg, pos.ID)
	return err
}

func (t *PostgresTx) updateAccounts(ctx context.Context, buyerID, sellerID string, total float64) error {
	var buyerBal float64
	if err := t.tx.QueryRowContext(ctx, `SELECT points_balance FROM accounts WHERE user_id=$1 FOR UPDATE`, buyerID).Scan(&buyerBal); err != nil {
		return err
	}
	if buyerBal-total < -1e-6 {
		return fmt.Errorf("insufficient funds for execution")
	}
	if _, err := t.tx.ExecContext(ctx, `UPDATE accounts SET points_balance = points_balance - $1, updated_at=now() WHERE user_id=$2`, total, buyerID); err != nil {
		return err
	}
	if _, err := t.tx.ExecContext(ctx, `UPDATE accounts SET points_balance = points_balance + $1, updated_at=now() WHERE user_id=$2`, total, sellerID); err != nil {
		return err
	}
	return nil
}

func (s *PostgresStore) GetMarketSummary(ctx context.Context, assetID string) (MarketSummary, error) {
	var summary MarketSummary
	summary.AssetID = assetID
	if err := s.db.QueryRowContext(ctx, `SELECT symbol FROM assets WHERE id=$1`, assetID).Scan(&summary.AssetSymbol); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return summary, ErrNotFound
		}
		return summary, err
	}

	var last sql.NullFloat64
	if err := s.db.QueryRowContext(ctx, `
        SELECT price FROM trades WHERE asset_id=$1 ORDER BY executed_at DESC LIMIT 1
    `, assetID).Scan(&last); err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			return summary, err
		}
	}
	if last.Valid {
		v := last.Float64
		summary.LastTradePrice = &v
	}

	// best bid
	var bestBid sql.NullFloat64
	if err := s.db.QueryRowContext(ctx, `
        SELECT MAX(price) FROM orders
        WHERE asset_id=$1 AND side='BUY' AND status IN ('OPEN','PARTIALLY_FILLED')
    `, assetID).Scan(&bestBid); err != nil {
		return summary, err
	}
	if bestBid.Valid {
		v := bestBid.Float64
		summary.BestBidPrice = &v
	}

	// best ask
	var bestAsk sql.NullFloat64
	if err := s.db.QueryRowContext(ctx, `
        SELECT MIN(price) FROM orders
        WHERE asset_id=$1 AND side='SELL' AND status IN ('OPEN','PARTIALLY_FILLED')
    `, assetID).Scan(&bestAsk); err != nil {
		return summary, err
	}
	if bestAsk.Valid {
		v := bestAsk.Float64
		summary.BestAskPrice = &v
	}

	if err := s.db.QueryRowContext(ctx, `
        SELECT COUNT(*), COALESCE(SUM(quantity),0) FROM trades WHERE asset_id=$1
    `, assetID).Scan(&summary.TradeCount, &summary.TotalVolume); err != nil {
		return summary, err
	}
	return summary, nil
}

func (s *PostgresStore) GetOrderBook(ctx context.Context, assetID string) (OrderBook, error) {
	book := OrderBook{AssetID: assetID}
	rows, err := s.db.QueryContext(ctx, `
        SELECT side, price, SUM(remaining_quantity) as qty
        FROM orders
        WHERE asset_id=$1 AND status IN ('OPEN','PARTIALLY_FILLED')
        GROUP BY side, price
    `, assetID)
	if err != nil {
		return book, err
	}
	defer rows.Close()
	for rows.Next() {
		var side Side
		var price, qty float64
		if err := rows.Scan(&side, &price, &qty); err != nil {
			return book, err
		}
		level := PriceLevel{Price: price, Quantity: qty}
		if side == SideBuy {
			book.Bids = append(book.Bids, level)
		} else {
			book.Asks = append(book.Asks, level)
		}
	}
	sort.Slice(book.Bids, func(i, j int) bool { return book.Bids[i].Price > book.Bids[j].Price })
	sort.Slice(book.Asks, func(i, j int) bool { return book.Asks[i].Price < book.Asks[j].Price })
	return book, nil
}

func (s *PostgresStore) GetAssetTrades(ctx context.Context, assetID string, limit int) ([]Trade, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, `
        SELECT t.id, t.asset_id, a.symbol, t.buy_order_id, t.sell_order_id, t.buyer_id, t.seller_id, t.price, t.quantity, t.executed_at
        FROM trades t
        JOIN assets a ON a.id = t.asset_id
        WHERE t.asset_id=$1
        ORDER BY t.executed_at DESC
        LIMIT $2
    `, assetID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var trades []Trade
	for rows.Next() {
		var t Trade
		if err := rows.Scan(&t.ID, &t.AssetID, &t.AssetSymbol, &t.BuyOrderID, &t.SellOrderID, &t.BuyerID, &t.SellerID, &t.Price, &t.Quantity, &t.ExecutedAt); err != nil {
			return nil, err
		}
		trades = append(trades, t)
	}
	return trades, nil
}

func (t *PostgresTx) ExecuteTrade(ctx context.Context, buyOrder, sellOrder *Order, price, quantity float64) (Trade, error) {
	if quantity <= 0 {
		return Trade{}, fmt.Errorf("quantity must be positive")
	}
	total := price * quantity
	if err := t.updateAccounts(ctx, buyOrder.UserID, sellOrder.UserID, total); err != nil {
		return Trade{}, err
	}
	if err := t.upsertBuyerPosition(ctx, buyOrder.UserID, buyOrder.AssetID, quantity, price); err != nil {
		return Trade{}, err
	}
	if err := t.reduceSellerPosition(ctx, sellOrder.UserID, sellOrder.AssetID, quantity); err != nil {
		return Trade{}, err
	}

	buyOrder.RemainingQuantity -= quantity
	sellOrder.RemainingQuantity -= quantity

	if buyOrder.RemainingQuantity <= 0 {
		buyOrder.Status = StatusFilled
		buyOrder.RemainingQuantity = 0
	} else {
		buyOrder.Status = StatusPartiallyFilled
	}

	if sellOrder.RemainingQuantity <= 0 {
		sellOrder.Status = StatusFilled
		sellOrder.RemainingQuantity = 0
	} else {
		sellOrder.Status = StatusPartiallyFilled
	}

	if err := t.UpdateOrder(ctx, buyOrder); err != nil {
		return Trade{}, err
	}
	if err := t.UpdateOrder(ctx, sellOrder); err != nil {
		return Trade{}, err
	}

	var trade Trade
	if err := t.tx.QueryRowContext(ctx, `
        INSERT INTO trades (asset_id, buy_order_id, sell_order_id, buyer_id, seller_id, price, quantity)
        VALUES ($1,$2,$3,$4,$5,$6,$7)
        RETURNING id, asset_id, buy_order_id, sell_order_id, buyer_id, seller_id, price, quantity, executed_at
    `, buyOrder.AssetID, buyOrder.ID, sellOrder.ID, buyOrder.UserID, sellOrder.UserID, price, quantity).
		Scan(&trade.ID, &trade.AssetID, &trade.BuyOrderID, &trade.SellOrderID, &trade.BuyerID, &trade.SellerID, &trade.Price, &trade.Quantity, &trade.ExecutedAt); err != nil {
		return Trade{}, err
	}
	return trade, nil
}
