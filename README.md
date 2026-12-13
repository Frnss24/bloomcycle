# BloomCycle — Kalender Mens (Go + Neon + PWA)

Aplikasi kalender menstruasi yang simpel, lembut, dan siap di-install sebagai **PWA (Progressive Web App)** di HP.

## Fitur Utama
- **Kalender Mens Interaktif**: Catat hari haid, volume aliran (`Ringan`, `Sedang`, `Deras`), mood/gejala, dan catatan singkat.
- **Prediksi Otomatis**: Menghitung rata-rata siklus, perkiraan haid berikutnya, serta masa subur & ovulasi dari data yang tercatat.
- **Riwayat Siklus**: Daftar periode haid sebelumnya beserta durasi dan panjang siklus.
- **PWA Siap Install**: Bisa di-install ke Home Screen iPhone (Safari) maupun Android (Chrome).
- **Backend Golang + Neon PostgreSQL**: Satu server Go yang langsung menyajikan frontend PWA (`embed.FS`) dan REST API yang terhubung ke Neon DB (auto-migrate tabel saat startup).

## Cara Menjalankan

1. **Siapkan Database Neon**
   - Buat project gratis di [console.neon.tech](https://console.neon.tech).
   - Salin connection string PostgreSQL-nya.

2. **Konfigurasi Environment**
   ```bash
   cp .env.example .env
   ```
   Edit `.env` dan isi `DATABASE_URL` dengan connection string Neon milikmu.

3. **Jalankan Server Go**
   Pastikan Go (>= 1.22) sudah terinstall:
   ```bash
   go mod tidy
   go run .
   ```
   Buka `http://localhost:8080` di browser.

## Struktur Folder
- `main.go` — Entry point server HTTP Go + embed aset `web/`
- `internal/db/db.go` — Koneksi `pgxpool` ke Neon PostgreSQL + auto-migration (`daily_logs`, `app_settings`)
- `internal/cycle/cycle.go` — Logika pengelompokan siklus & prediksi haid/masa subur
- `internal/handler/api.go` — REST API (`/api/health`, `/api/summary`, `/api/logs`, `/api/settings`)
- `web/` — Frontend PWA (`index.html`, `styles.css`, `app.js`, `manifest.webmanifest`, `sw.js`, `icons/icon.svg`)
