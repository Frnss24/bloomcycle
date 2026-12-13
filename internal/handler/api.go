package handler

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"appuntukmycewek/internal/cycle"
	"appuntukmycewek/internal/db"
	"appuntukmycewek/internal/push"
)

// API handles REST endpoints for the period tracker PWA.
type API struct {
	Store *db.Store
	Push  *push.Service
}

// SummaryResponse is returned by GET /api/summary.
type SummaryResponse struct {
	Logs       []db.DailyLog       `json:"logs"`
	Cycles     []cycle.PeriodCycle `json:"cycles"`
	Prediction cycle.Prediction    `json:"prediction"`
	Settings   db.Settings         `json:"settings"`
}

// RegisterRoutes attaches all API routes to the given ServeMux.
func (a *API) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/health", a.handleHealth)
	mux.HandleFunc("GET /api/summary", a.handleSummary)
	mux.HandleFunc("POST /api/logs", a.handleUpsertLog)
	mux.HandleFunc("POST /api/logs/range", a.handleUpsertRange)
	mux.HandleFunc("DELETE /api/logs/{date}", a.handleDeleteLog)
	mux.HandleFunc("PUT /api/settings", a.handleUpdateSettings)
	mux.HandleFunc("GET /api/push/vapid-public-key", a.handleVAPIDPublicKey)
	mux.HandleFunc("POST /api/push/subscribe", a.handlePushSubscribe)
	mux.HandleFunc("POST /api/push/unsubscribe", a.handlePushUnsubscribe)
	mux.HandleFunc("POST /api/push/test", a.handlePushTest)
}

func (a *API) handleHealth(w http.ResponseWriter, r *http.Request) {
	if err := a.Store.Pool.Ping(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"status": "error",
			"error":  "database unreachable",
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *API) handleSummary(w http.ResponseWriter, r *http.Request) {
	logs, err := a.Store.ListLogs(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "gagal mengambil data catatan")
		return
	}
	settings, err := a.Store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "gagal mengambil pengaturan")
		return
	}

	cycles, pred := cycle.Analyze(logs, settings, time.Now())
	if cycles == nil {
		cycles = []cycle.PeriodCycle{}
	}

	writeJSON(w, http.StatusOK, SummaryResponse{
		Logs:       logs,
		Cycles:     cycles,
		Prediction: pred,
		Settings:   settings,
	})
}

func (a *API) handleUpsertLog(w http.ResponseWriter, r *http.Request) {
	var req db.DailyLog
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "format JSON tidak valid")
		return
	}

	if _, err := time.Parse("2006-01-02", req.LogDate); err != nil {
		writeError(w, http.StatusBadRequest, "tanggal harus berformat YYYY-MM-DD")
		return
	}

	req.Flow = strings.TrimSpace(req.Flow)
	req.Note = strings.TrimSpace(req.Note)
	if !req.IsPeriod {
		req.Flow = ""
	} else if req.Flow == "" {
		req.Flow = "sedang"
	}

	if err := a.Store.UpsertLog(r.Context(), req); err != nil {
		writeError(w, http.StatusInternalServerError, "gagal menyimpan catatan")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":  true,
		"log": req,
	})
}

type periodRangeRequest struct {
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	Flow      string `json:"flow"`
}

func (a *API) handleUpsertRange(w http.ResponseWriter, r *http.Request) {
	var req periodRangeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "format JSON tidak valid")
		return
	}

	start, err := time.Parse("2006-01-02", req.StartDate)
	if err != nil {
		writeError(w, http.StatusBadRequest, "tanggal mulai harus berformat YYYY-MM-DD")
		return
	}
	end, err := time.Parse("2006-01-02", req.EndDate)
	if err != nil {
		writeError(w, http.StatusBadRequest, "tanggal selesai harus berformat YYYY-MM-DD")
		return
	}
	if end.Before(start) {
		writeError(w, http.StatusBadRequest, "tanggal selesai tidak boleh sebelum tanggal mulai")
		return
	}
	if int(end.Sub(start).Hours()/24)+1 > 15 {
		writeError(w, http.StatusBadRequest, "rentang haid maksimal 15 hari sekali simpan")
		return
	}

	flow := strings.TrimSpace(req.Flow)
	if flow == "" {
		flow = "sedang"
	}

	if err := a.Store.UpsertPeriodRange(r.Context(), req.StartDate, req.EndDate, flow); err != nil {
		writeError(w, http.StatusInternalServerError, "gagal menyimpan rentang haid")
		return
	}

	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *API) handleDeleteLog(w http.ResponseWriter, r *http.Request) {
	date := r.PathValue("date")
	if _, err := time.Parse("2006-01-02", date); err != nil {
		writeError(w, http.StatusBadRequest, "tanggal tidak valid")
		return
	}

	if err := a.Store.DeleteLog(r.Context(), date); err != nil {
		writeError(w, http.StatusInternalServerError, "gagal menghapus catatan")
		return
	}

	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *API) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var req db.Settings
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "format JSON tidak valid")
		return
	}

	req.DisplayName = strings.TrimSpace(req.DisplayName)
	if req.DisplayName == "" {
		req.DisplayName = "Sayang"
	}
	if req.DefaultCycleLength < 18 || req.DefaultCycleLength > 45 {
		writeError(w, http.StatusBadRequest, "panjang siklus harus antara 18 sampai 45 hari")
		return
	}
	if req.DefaultPeriodDays < 2 || req.DefaultPeriodDays > 10 {
		writeError(w, http.StatusBadRequest, "lama haid harus antara 2 sampai 10 hari")
		return
	}

	if err := a.Store.UpdateSettings(r.Context(), req); err != nil {
		writeError(w, http.StatusInternalServerError, "gagal menyimpan pengaturan")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"settings": req,
	})
}

func (a *API) handleVAPIDPublicKey(w http.ResponseWriter, r *http.Request) {
	if a.Push == nil {
		writeError(w, http.StatusServiceUnavailable, "push notification belum siap")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"public_key": a.Push.PublicKey,
	})
}

type subscribeRequest struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

func (a *API) handlePushSubscribe(w http.ResponseWriter, r *http.Request) {
	var req subscribeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "format subscription tidak valid")
		return
	}
	if req.Endpoint == "" || req.Keys.P256dh == "" || req.Keys.Auth == "" {
		writeError(w, http.StatusBadRequest, "data subscription tidak lengkap")
		return
	}

	err := a.Store.SaveSubscription(r.Context(), db.PushSubscription{
		Endpoint: req.Endpoint,
		P256dh:   req.Keys.P256dh,
		Auth:     req.Keys.Auth,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "gagal menyimpan subscription")
		return
	}

	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *API) handlePushUnsubscribe(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Endpoint string `json:"endpoint"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Endpoint == "" {
		writeError(w, http.StatusBadRequest, "endpoint tidak valid")
		return
	}
	if err := a.Store.DeleteSubscription(r.Context(), req.Endpoint); err != nil {
		writeError(w, http.StatusInternalServerError, "gagal menghapus subscription")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *API) handlePushTest(w http.ResponseWriter, r *http.Request) {
	if a.Push == nil {
		writeError(w, http.StatusServiceUnavailable, "push notification belum siap")
		return
	}
	sent, err := a.Push.SendToAll(r.Context(), push.Payload{
		Title: "BloomCycle",
		Body:  "Tes notifikasi berhasil! Pengingat siklus siap dikirim ke perangkat ini.",
		URL:   "/",
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "gagal mengirim notifikasi")
		return
	}
	if sent == 0 {
		writeError(w, http.StatusBadRequest, "belum ada perangkat yang mengaktifkan notifikasi")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":   true,
		"sent": sent,
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
