package db

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// DailyLog represents a single day's period and symptom entry.
type DailyLog struct {
	LogDate   string   `json:"log_date"` // YYYY-MM-DD
	IsPeriod  bool     `json:"is_period"`
	Flow      string   `json:"flow"`     // "", "ringan", "sedang", "deras"
	Symptoms  []string `json:"symptoms"` // e.g., ["kram", "lelah"]
	Note      string   `json:"note"`
	UpdatedAt string   `json:"updated_at,omitempty"`
}

// Settings holds user-configurable cycle preferences.
type Settings struct {
	DisplayName        string `json:"display_name"`
	DefaultCycleLength int    `json:"default_cycle_length"`
	DefaultPeriodDays  int    `json:"default_period_days"`
}

// Store wraps the PostgreSQL connection pool for Neon.
type Store struct {
	Pool *pgxpool.Pool
}

// Connect initializes a pgxpool connection to Neon PostgreSQL and runs migrations.
func Connect(ctx context.Context, databaseURL string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}

	cfg.MaxConns = 10
	cfg.MinConns = 1
	cfg.MaxConnLifetime = 30 * time.Minute
	cfg.MaxConnIdleTime = 5 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping neon db: %w", err)
	}

	store := &Store{Pool: pool}
	if err := store.migrate(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("migrate schema: %w", err)
	}

	return store, nil
}

func (s *Store) migrate(ctx context.Context) error {
	const schema = `
CREATE TABLE IF NOT EXISTS daily_logs (
	log_date DATE PRIMARY KEY,
	is_period BOOLEAN NOT NULL DEFAULT FALSE,
	flow TEXT NOT NULL DEFAULT '',
	symptoms TEXT[] NOT NULL DEFAULT '{}',
	note TEXT NOT NULL DEFAULT '',
	updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS app_settings (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	display_name TEXT NOT NULL DEFAULT 'Sayang',
	default_cycle_length INTEGER NOT NULL DEFAULT 28,
	default_period_days INTEGER NOT NULL DEFAULT 5,
	updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO app_settings (id, display_name, default_cycle_length, default_period_days)
VALUES (1, 'Sayang', 28, 5)
ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS push_subscriptions (
	endpoint TEXT PRIMARY KEY,
	p256dh TEXT NOT NULL,
	auth TEXT NOT NULL,
	created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS push_config (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	vapid_public TEXT NOT NULL,
	vapid_private TEXT NOT NULL,
	last_notified_date TEXT NOT NULL DEFAULT ''
);
`
	_, err := s.Pool.Exec(ctx, schema)
	return err
}

// ListLogs returns all daily logs ordered by date ascending.
func (s *Store) ListLogs(ctx context.Context) ([]DailyLog, error) {
	const query = `
		SELECT to_char(log_date, 'YYYY-MM-DD'), is_period, flow, symptoms, note, to_char(updated_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"')
		FROM daily_logs
		ORDER BY log_date ASC
	`
	rows, err := s.Pool.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	logs := make([]DailyLog, 0)
	for rows.Next() {
		var l DailyLog
		if err := rows.Scan(&l.LogDate, &l.IsPeriod, &l.Flow, &l.Symptoms, &l.Note, &l.UpdatedAt); err != nil {
			return nil, err
		}
		if l.Symptoms == nil {
			l.Symptoms = []string{}
		}
		logs = append(logs, l)
	}
	return logs, rows.Err()
}

// UpsertLog inserts or updates a daily log entry.
func (s *Store) UpsertLog(ctx context.Context, l DailyLog) error {
	if l.Symptoms == nil {
		l.Symptoms = []string{}
	}
	const query = `
		INSERT INTO daily_logs (log_date, is_period, flow, symptoms, note, updated_at)
		VALUES ($1::date, $2, $3, $4, $5, NOW())
		ON CONFLICT (log_date) DO UPDATE SET
			is_period = EXCLUDED.is_period,
			flow = EXCLUDED.flow,
			symptoms = EXCLUDED.symptoms,
			note = EXCLUDED.note,
			updated_at = NOW()
	`
	_, err := s.Pool.Exec(ctx, query, l.LogDate, l.IsPeriod, l.Flow, l.Symptoms, l.Note)
	return err
}

// UpsertPeriodRange marks all dates from startDate through endDate (inclusive) as period days.
func (s *Store) UpsertPeriodRange(ctx context.Context, startDate, endDate, flow string) error {
	const query = `
		INSERT INTO daily_logs (log_date, is_period, flow, symptoms, note, updated_at)
		SELECT gs::date, TRUE, $3, '{}', '', NOW()
		FROM generate_series($1::date, $2::date, '1 day'::interval) AS gs
		ON CONFLICT (log_date) DO UPDATE SET
			is_period = TRUE,
			flow = CASE WHEN daily_logs.flow = '' THEN EXCLUDED.flow ELSE daily_logs.flow END,
			updated_at = NOW()
	`
	_, err := s.Pool.Exec(ctx, query, startDate, endDate, flow)
	return err
}

// DeleteLog removes a daily log by date (YYYY-MM-DD).
func (s *Store) DeleteLog(ctx context.Context, date string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM daily_logs WHERE log_date = $1::date`, date)
	return err
}

// GetSettings retrieves the singleton app settings.
func (s *Store) GetSettings(ctx context.Context) (Settings, error) {
	var st Settings
	err := s.Pool.QueryRow(ctx, `
		SELECT display_name, default_cycle_length, default_period_days
		FROM app_settings
		WHERE id = 1
	`).Scan(&st.DisplayName, &st.DefaultCycleLength, &st.DefaultPeriodDays)
	return st, err
}

// UpdateSettings updates the singleton app settings.
func (s *Store) UpdateSettings(ctx context.Context, st Settings) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE app_settings
		SET display_name = $1,
			default_cycle_length = $2,
			default_period_days = $3,
			updated_at = NOW()
		WHERE id = 1
	`, st.DisplayName, st.DefaultCycleLength, st.DefaultPeriodDays)
	return err
}

// PushSubscription represents a browser Web Push subscription.
type PushSubscription struct {
	Endpoint string `json:"endpoint"`
	P256dh   string `json:"p256dh"`
	Auth     string `json:"auth"`
}

// VAPIDConfig holds persisted VAPID keys and the last daily reminder date.
type VAPIDConfig struct {
	PublicKey        string
	PrivateKey       string
	LastNotifiedDate string
}

// GetOrCreateVAPIDConfig returns existing VAPID keys or saves newly generated ones.
func (s *Store) GetOrCreateVAPIDConfig(ctx context.Context, gen func() (pub, priv string, err error)) (VAPIDConfig, error) {
	var cfg VAPIDConfig
	err := s.Pool.QueryRow(ctx, `
		SELECT vapid_public, vapid_private, last_notified_date
		FROM push_config WHERE id = 1
	`).Scan(&cfg.PublicKey, &cfg.PrivateKey, &cfg.LastNotifiedDate)
	if err == nil {
		return cfg, nil
	}

	pub, priv, genErr := gen()
	if genErr != nil {
		return cfg, genErr
	}

	_, err = s.Pool.Exec(ctx, `
		INSERT INTO push_config (id, vapid_public, vapid_private, last_notified_date)
		VALUES (1, $1, $2, '')
		ON CONFLICT (id) DO NOTHING
	`, pub, priv)
	if err != nil {
		return cfg, err
	}

	// Re-read in case of concurrent insert.
	err = s.Pool.QueryRow(ctx, `
		SELECT vapid_public, vapid_private, last_notified_date
		FROM push_config WHERE id = 1
	`).Scan(&cfg.PublicKey, &cfg.PrivateKey, &cfg.LastNotifiedDate)
	return cfg, err
}

// SetLastNotifiedDate records the YYYY-MM-DD date when the daily reminder was sent.
func (s *Store) SetLastNotifiedDate(ctx context.Context, date string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE push_config SET last_notified_date = $1 WHERE id = 1`, date)
	return err
}

// SaveSubscription upserts a browser Web Push subscription.
func (s *Store) SaveSubscription(ctx context.Context, sub PushSubscription) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO push_subscriptions (endpoint, p256dh, auth)
		VALUES ($1, $2, $3)
		ON CONFLICT (endpoint) DO UPDATE SET
			p256dh = EXCLUDED.p256dh,
			auth = EXCLUDED.auth
	`, sub.Endpoint, sub.P256dh, sub.Auth)
	return err
}

// DeleteSubscription removes a push subscription by endpoint.
func (s *Store) DeleteSubscription(ctx context.Context, endpoint string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM push_subscriptions WHERE endpoint = $1`, endpoint)
	return err
}

// ListSubscriptions returns all active push subscriptions.
func (s *Store) ListSubscriptions(ctx context.Context) ([]PushSubscription, error) {
	rows, err := s.Pool.Query(ctx, `SELECT endpoint, p256dh, auth FROM push_subscriptions`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var subs []PushSubscription
	for rows.Next() {
		var sub PushSubscription
		if err := rows.Scan(&sub.Endpoint, &sub.P256dh, &sub.Auth); err != nil {
			return nil, err
		}
		subs = append(subs, sub)
	}
	return subs, rows.Err()
}
