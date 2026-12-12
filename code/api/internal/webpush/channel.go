package webpush

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"sync"
	"time"

	wp "github.com/SherClockHolmes/webpush-go"

	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/notifications"
)

const (
	sendTimeout = 4 * time.Second
	messageTTL  = 24 * 60 * 60
)

type sender interface {
	send(ctx context.Context, payload []byte, sub Subscription) (int, error)
}

type vapidSender struct {
	cfg    Config
	client *http.Client
}

func (s vapidSender) send(ctx context.Context, payload []byte, sub Subscription) (int, error) {
	own := make([]byte, len(payload))
	copy(own, payload)
	resp, err := wp.SendNotificationWithContext(ctx, own, &wp.Subscription{
		Endpoint: sub.Endpoint,
		Keys:     wp.Keys{P256dh: sub.P256dh, Auth: sub.Auth},
	}, &wp.Options{
		HTTPClient:      s.client,
		Subscriber:      s.cfg.subscriber(),
		VAPIDPublicKey:  s.cfg.PublicKey,
		VAPIDPrivateKey: s.cfg.PrivateKey,
		TTL:             messageTTL,
		Urgency:         wp.UrgencyNormal,
	})
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return resp.StatusCode, nil
}

type message struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
	Body  string `json:"body"`
	Link  string `json:"link,omitempty"`
	Count int    `json:"count"`
	Tag   string `json:"tag"`
}

type Channel struct {
	store  store
	sender sender
}

func newChannel(cfg Config) *Channel {
	return &Channel{
		store: lazyStore{},
		sender: vapidSender{cfg: cfg, client: &http.Client{
			Timeout:       sendTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}},
	}
}

type lazyStore struct{}

func (lazyStore) pg(ctx context.Context) (pgStore, error) {
	pool, err := db.Pool(ctx)
	if err != nil {
		return pgStore{}, err
	}
	return pgStore{pool: pool}, nil
}

func (l lazyStore) list(ctx context.Context, userID int) ([]Subscription, error) {
	s, err := l.pg(ctx)
	if err != nil {
		return nil, err
	}
	return s.list(ctx, userID)
}

func (l lazyStore) remove(ctx context.Context, ids []int) error {
	s, err := l.pg(ctx)
	if err != nil {
		return err
	}
	return s.remove(ctx, ids)
}

func (l lazyStore) touch(ctx context.Context, ids []int) error {
	s, err := l.pg(ctx)
	if err != nil {
		return err
	}
	return s.touch(ctx, ids)
}

func (c *Channel) Deliver(ctx context.Context, n notifications.Notification) error {
	subs, err := c.store.list(ctx, n.UserID)
	if err != nil {
		return err
	}
	if len(subs) == 0 {
		return nil
	}
	payload, err := json.Marshal(message{
		ID: n.ID, Title: n.Title, Body: n.Body, Link: n.Link, Count: n.Count, Tag: "n-" + strconv.Itoa(n.ID),
	})
	if err != nil {
		return err
	}

	var (
		mu       sync.Mutex
		wg       sync.WaitGroup
		gone, ok []int
	)
	for _, sub := range subs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sendCtx, cancel := context.WithTimeout(ctx, sendTimeout)
			defer cancel()
			status, err := c.sender.send(sendCtx, payload, sub)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err != nil:
				log.Printf("webpush: send to subscription %d: %v", sub.ID, err)
			case status == http.StatusNotFound || status == http.StatusGone:
				gone = append(gone, sub.ID)
			case status >= 200 && status < 300:
				ok = append(ok, sub.ID)
			default:
				log.Printf("webpush: subscription %d answered %d", sub.ID, status)
			}
		}()
	}
	wg.Wait()

	var errs []error
	if len(gone) > 0 {
		if err := c.store.remove(ctx, gone); err != nil {
			errs = append(errs, fmt.Errorf("remove expired: %w", err))
		}
	}
	if len(ok) > 0 {
		if err := c.store.touch(ctx, ok); err != nil {
			errs = append(errs, fmt.Errorf("touch: %w", err))
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("webpush: %v", errs)
	}
	return nil
}

var registerOnce sync.Once

func Register() {
	cfg := ConfigFromEnv()
	if !cfg.Enabled() {
		return
	}
	registerOnce.Do(func() { notifications.Register(newChannel(cfg)) })
}
