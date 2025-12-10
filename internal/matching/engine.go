package matching

import (
	"context"
	"sort"
	"sync"

	"purdue-sentiment-exchange/internal/store"
)

// Engine keeps in-memory books and coordinates matching + DB writes.
type Engine struct {
	store store.Store
	mu    sync.Mutex

	buyBooks  map[string][]*store.Order
	sellBooks map[string][]*store.Order
}

func NewEngine(s store.Store) *Engine {
	return &Engine{
		store:     s,
		buyBooks:  make(map[string][]*store.Order),
		sellBooks: make(map[string][]*store.Order),
	}
}

func (e *Engine) ProcessOrder(ctx context.Context, order store.Order) (store.Order, []store.Trade, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	trades := []store.Trade{}
	original := make(map[*store.Order]orderSnapshot)

	buyBook := e.buyBooks[order.AssetID]
	sellBook := e.sellBooks[order.AssetID]
	snap(original, &order)

	err := e.store.WithTx(ctx, func(tx store.TxStore) error {
		switch order.Side {
		case store.SideBuy:
			for order.RemainingQuantity > 0 {
				if len(sellBook) == 0 {
					break
				}
				best := sellBook[0]
				if best.Price > order.Price {
					break
				}
				if best.RemainingQuantity <= 0 {
					sellBook = sellBook[1:]
					continue
				}
				snap(original, best)
				tradeQty := min(order.RemainingQuantity, best.RemainingQuantity)
				tradePrice := best.Price
				trade, err := tx.ExecuteTrade(ctx, &order, best, tradePrice, tradeQty)
				if err != nil {
					return err
				}
				trades = append(trades, trade)
				if best.RemainingQuantity == 0 {
					sellBook = sellBook[1:]
				}
			}
		case store.SideSell:
			for order.RemainingQuantity > 0 {
				if len(buyBook) == 0 {
					break
				}
				best := buyBook[0]
				if best.Price < order.Price {
					break
				}
				if best.RemainingQuantity <= 0 {
					buyBook = buyBook[1:]
					continue
				}
				snap(original, best)
				tradeQty := min(order.RemainingQuantity, best.RemainingQuantity)
				tradePrice := best.Price
				trade, err := tx.ExecuteTrade(ctx, best, &order, tradePrice, tradeQty)
				if err != nil {
					return err
				}
				trades = append(trades, trade)
				if best.RemainingQuantity == 0 {
					buyBook = buyBook[1:]
				}
			}
		}

		if order.RemainingQuantity > 0 {
			if len(trades) > 0 {
				order.Status = store.StatusPartiallyFilled
			} else {
				order.Status = store.StatusOpen
			}
			if err := tx.UpdateOrder(ctx, &order); err != nil {
				return err
			}
		} else if len(trades) == 0 {
			// Nothing matched but somehow no remaining quantity; ensure DB consistent
			order.Status = store.StatusFilled
			if err := tx.UpdateOrder(ctx, &order); err != nil {
				return err
			}
		}
		return nil
	})

	if err != nil {
		for o, snap := range original {
			o.Status = snap.status
			o.RemainingQuantity = snap.remaining
		}
		return order, trades, err
	}

	// Only mutate books after transaction commits.
	if order.RemainingQuantity > 0 {
		switch order.Side {
		case store.SideBuy:
			buyBook = insertBuy(buyBook, &order)
		case store.SideSell:
			sellBook = insertSell(sellBook, &order)
		}
	}
	e.buyBooks[order.AssetID] = buyBook
	e.sellBooks[order.AssetID] = sellBook

	return order, trades, nil
}

func insertBuy(book []*store.Order, order *store.Order) []*store.Order {
	book = append(book, order)
	sort.Slice(book, func(i, j int) bool {
		if book[i].Price == book[j].Price {
			return book[i].CreatedAt.Before(book[j].CreatedAt)
		}
		return book[i].Price > book[j].Price
	})
	return book
}

func insertSell(book []*store.Order, order *store.Order) []*store.Order {
	book = append(book, order)
	sort.Slice(book, func(i, j int) bool {
		if book[i].Price == book[j].Price {
			return book[i].CreatedAt.Before(book[j].CreatedAt)
		}
		return book[i].Price < book[j].Price
	})
	return book
}

type orderSnapshot struct {
	remaining float64
	status    store.OrderStatus
}

func snap(m map[*store.Order]orderSnapshot, o *store.Order) {
	if _, ok := m[o]; ok {
		return
	}
	m[o] = orderSnapshot{remaining: o.RemainingQuantity, status: o.Status}
}

func min(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}
