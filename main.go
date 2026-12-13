package main

import (
	"context"
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"

	"appuntukmycewek/internal/db"
	"appuntukmycewek/internal/handler"
	"appuntukmycewek/internal/push"
)

//go:embed web/*
var webFS embed.FS

func main() {
	_ = godotenv.Load()

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL belum diset. Salin .env.example ke .env lalu isi connection string Neon PostgreSQL.")
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	store, err := db.Connect(ctx, databaseURL)
	if err != nil {
		log.Fatalf("gagal terhubung ke Neon database: %v", err)
	}
	defer store.Pool.Close()

	pushSvc, err := push.NewService(ctx, store)
	if err != nil {
		log.Fatalf("gagal inisialisasi web push: %v", err)
	}
	schedulerCtx, schedulerCancel := context.WithCancel(context.Background())
	defer schedulerCancel()
	pushSvc.StartScheduler(schedulerCtx)

	mux := http.NewServeMux()
	api := &handler.API{Store: store, Push: pushSvc}
	api.RegisterRoutes(mux)

	staticSub, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatalf("gagal memuat aset web: %v", err)
	}
	fileServer := http.FileServer(http.FS(staticSub))
	mux.Handle("/", withSecurityAndCacheHeaders(fileServer))

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("BloomCycle berjalan di http://localhost:%s", port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	_ = srv.Shutdown(shutdownCtx)
	log.Println("Server berhenti dengan rapi.")
}

func withSecurityAndCacheHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/sw.js" {
			w.Header().Set("Cache-Control", "no-cache")
		}
		next.ServeHTTP(w, r)
	})
}
