package push

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"

	"appuntukmycewek/internal/cycle"
	"appuntukmycewek/internal/db"
)

// Payload is the JSON body delivered to the browser Service Worker.
type Payload struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
}

// Service manages Web Push VAPID keys, delivery, and daily cycle reminders.
type Service struct {
	Store     *db.Store
	PublicKey string
	privKey   string
}

// NewService loads or creates persisted VAPID keys in Neon DB.
func NewService(ctx context.Context, store *db.Store) (*Service, error) {
	cfg, err := store.GetOrCreateVAPIDConfig(ctx, func() (string, string, error) {
		priv, pub, err := webpush.GenerateVAPIDKeys()
		return pub, priv, err
	})
	if err != nil {
		return nil, err
	}
	return &Service{
		Store:     store,
		PublicKey: cfg.PublicKey,
		privKey:   cfg.PrivateKey,
	}, nil
}

// SendToAll delivers a Web Push notification to all subscribed devices and removes expired ones.
func (s *Service) SendToAll(ctx context.Context, p Payload) (int, error) {
	subs, err := s.Store.ListSubscriptions(ctx)
	if err != nil {
		return 0, err
	}
	if len(subs) == 0 {
		return 0, nil
	}

	bodyBytes, err := json.Marshal(p)
	if err != nil {
		return 0, err
	}

	sent := 0
	for _, sub := range subs {
		resp, err := webpush.SendNotification(bodyBytes, &webpush.Subscription{
			Endpoint: sub.Endpoint,
			Keys: webpush.Keys{
				P256dh: sub.P256dh,
				Auth:   sub.Auth,
			},
		}, &webpush.Options{
			Subscriber:      "mailto:bloomcycle@example.com",
			VAPIDPublicKey:  s.PublicKey,
			VAPIDPrivateKey: s.privKey,
			TTL:             86400,
		})
		if err != nil {
			log.Printf("push error (%s): %v", sub.Endpoint, err)
			continue
		}
		_ = resp.Body.Close()

		if resp.StatusCode == http.StatusGone || resp.StatusCode == http.StatusNotFound {
			_ = s.Store.DeleteSubscription(ctx, sub.Endpoint)
			continue
		}
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			sent++
		}
	}

	return sent, nil
}

// StartScheduler checks once an hour and sends at most one daily cycle reminder if applicable.
func (s *Service) StartScheduler(ctx context.Context) {
	go func() {
		// Check shortly after startup, then every hour.
		s.checkAndNotify(ctx)
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.checkAndNotify(ctx)
			}
		}
	}()
}

func (s *Service) checkAndNotify(ctx context.Context) {
	now := time.Now()
	if now.Hour() < 8 || now.Hour() > 21 {
		return
	}

	todayStr := now.Format("2006-01-02")
	cfg, err := s.Store.GetOrCreateVAPIDConfig(ctx, func() (string, string, error) {
		return s.PublicKey, s.privKey, nil
	})
	if err != nil || cfg.LastNotifiedDate == todayStr {
		return
	}

	logs, err := s.Store.ListLogs(ctx)
	if err != nil {
		return
	}
	settings, err := s.Store.GetSettings(ctx)
	if err != nil {
		return
	}

	_, pred := cycle.Analyze(logs, settings, now)
	var msg *Payload

	if pred.DaysUntilNextPeriod != nil {
		switch *pred.DaysUntilNextPeriod {
		case 2:
			msg = &Payload{
				Title: "Pengingat Lembut",
				Body:  "Perkiraan haid 2 hari lagi. Siapkan kebutuhanmu & jaga kondisi ya.",
				URL:   "/",
			}
		case 0:
			msg = &Payload{
				Title: "BloomCycle",
				Body:  "Perkiraan haid mulai hari ini. Jangan lupa catat di kalender ya.",
				URL:   "/",
			}
		}
	}

	if msg == nil && pred.OvulationDay == todayStr {
		msg = &Payload{
			Title: "Info Siklus",
			Body:  "Hari ini perkiraan puncak masa subur (ovulasi).",
			URL:   "/",
		}
	}

	if msg == nil {
		return
	}

	sent, err := s.SendToAll(ctx, *msg)
	if err == nil && sent > 0 {
		_ = s.Store.SetLastNotifiedDate(ctx, todayStr)
	}
}
