# Purdue Sentiment Exchange

Turn campus vibes into tradable indexes. This demo lets Purdue students buy and sell playful sentiment markets (CS workload stress, housing tightness, dining satisfaction, parking pain, weather misery, exam crunch, hackathon hype) using points only. It is for learning, demos, and experimentation—**not real money.**

## What it does
- Seeded assets plus an auto-created market maker provide immediate liquidity.
- Users register and get starter points, then place BUY/SELL limit orders.
- Orders match on price-time priority; balances, positions, and trades stay consistent.
- Browser UI shows market header, order book depth, recent trades, portfolio, open orders, and fills.

## Quick start
```bash
# 1) Start Postgres with seeded assets
docker-compose up -d

# 2) Run the API + static frontend
go run ./cmd/api
# visit: http://localhost:8080
```

Environment knobs:
- `PORT` (default `8080`)
- `DATABASE_URL` (default `postgres://purdue:purdue@localhost:5432/sentiment_exchange?sslmode=disable`)
- `WEB_DIR` (default `web`)

## API overview
- `POST /users` create a user with starter points; `GET /users` list.
- `GET /assets` list tradable sentiment indexes.
- `POST /orders` place a limit order; `GET /orders?user_id=` list a user’s orders.
- `GET /positions?user_id=` portfolio + balance; `GET /trades?user_id=` trade history.
- `GET /market_summary?asset_id=` last/BB/BA/volume; `GET /orderbook?asset_id=` depth.
- `GET /asset_trades?asset_id=` recent trades for an asset.
- `POST /debug/seed_position` helper to seed a user position for demos.

## Project layout
- `cmd/api/main.go` entrypoint, routing, static file serving, market maker seeding.
- `internal/http` request handlers and validation.
- `internal/matching` in-memory order books + matching engine.
- `internal/store` store interface and Postgres implementation.
- `db/` schema and seeded assets.
- `web/` single-page UI (vanilla JS/CSS).

## Notes
- Demo-only points economy; no authentication or real currency.
- Data resets if you reset the Postgres volume.
