package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	_ "github.com/jackc/pgx/v5/stdlib"

	httpapi "purdue-sentiment-exchange/internal/http"
	"purdue-sentiment-exchange/internal/matching"
	"purdue-sentiment-exchange/internal/store"
)

func main() {
	addr := getenv("PORT", "8080")
	dbURL := getenv("DATABASE_URL", "postgres://purdue:purdue@localhost:5432/sentiment_exchange?sslmode=disable")

	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		log.Fatalf("failed to open db: %v", err)
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		log.Fatalf("failed to ping db: %v", err)
	}

	store := store.NewPostgresStore(db)
	engine := matching.NewEngine(store)

	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(60 * time.Second))

	handler := httpapi.NewHandler(store, engine)
	handler.RegisterRoutes(r)

	// Static frontend
	webDir := getenv("WEB_DIR", "web")
	r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(http.Dir(webDir))))
	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, filepath.Join(webDir, "index.html"))
	})

	seedMarketMaker(context.Background(), store)

	log.Printf("listening on :%s", addr)
	if err := http.ListenAndServe(":"+addr, r); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func seedMarketMaker(ctx context.Context, s store.Store) {
	const handle = "market_maker"
	const balance = 1_000_000.0

	user, _, err := s.CreateUser(ctx, handle, balance)
	if err != nil {
		existing, err2 := s.GetUserByHandle(ctx, handle)
		if err2 != nil {
			log.Printf("market maker init failed: %v", err)
			return
		}
		user = *existing
	}

	assets, err := s.ListAssets(ctx)
	if err != nil {
		log.Printf("market maker failed to list assets: %v", err)
		return
	}
	for _, a := range assets {
		qty := 1000.0
		avg := a.CurrentIndexValue
		if err := s.UpsertPosition(ctx, user.ID, a.ID, qty, avg); err != nil {
			log.Printf("market maker failed seeding %s: %v", a.Symbol, err)
		}
	}
}
