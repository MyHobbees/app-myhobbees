package webpush

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	wp "github.com/SherClockHolmes/webpush-go"

	"github.com/myhobbees/api/internal/notifications"
)

func testKeys(t *testing.T) (p256dh, auth string) {
	t.Helper()
	priv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	secret := make([]byte, 16)
	if _, err := rand.Read(secret); err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(priv.PublicKey().Bytes()), base64.RawURLEncoding.EncodeToString(secret)
}

func testConfig(t *testing.T) Config {
	t.Helper()
	priv, pub, err := wp.GenerateVAPIDKeys()
	if err != nil {
		t.Fatal(err)
	}
	return Config{PublicKey: pub, PrivateKey: priv, Subject: "https://app.example.test"}
}

// --- Config ---

func TestConfigEnabled(t *testing.T) {
	cases := []struct {
		name string
		cfg  Config
		want bool
	}{
		{"all set", Config{PublicKey: "a", PrivateKey: "b", Subject: "https://x.test"}, true},
		{"mailto subject", Config{PublicKey: "a", PrivateKey: "b", Subject: "mailto:ops@x.test"}, true},
		{"no keys", Config{Subject: "https://x.test"}, false},
		{"no private key", Config{PublicKey: "a", Subject: "https://x.test"}, false},
		{"no public key", Config{PrivateKey: "b", Subject: "https://x.test"}, false},
		{"plain http subject", Config{PublicKey: "a", PrivateKey: "b", Subject: "http://localhost:8081"}, false},
		{"no subject", Config{PublicKey: "a", PrivateKey: "b"}, false},
	}
	for _, c := range cases {
		if got := c.cfg.Enabled(); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
	if got := (Config{Subject: "mailto:ops@x.test"}).subscriber(); got != "ops@x.test" {
		t.Errorf("mailto prefix must be stripped, got %q", got)
	}
}

func TestConfigFromEnvSubjectFallback(t *testing.T) {
	t.Setenv("WEBPUSH_VAPID_PUBLIC_KEY", " pub ")
	t.Setenv("WEBPUSH_VAPID_PRIVATE_KEY", "priv")
	t.Setenv("WEBPUSH_SUBJECT", "")
	t.Setenv("APP_BASE_URL", "https://app.example.test")
	cfg := ConfigFromEnv()
	if cfg.PublicKey != "pub" || cfg.Subject != "https://app.example.test" || !cfg.Enabled() {
		t.Fatalf("unexpected config %+v", cfg)
	}
	t.Setenv("WEBPUSH_SUBJECT", "mailto:ops@x.test")
	if got := ConfigFromEnv().Subject; got != "mailto:ops@x.test" {
		t.Fatalf("WEBPUSH_SUBJECT must win, got %q", got)
	}
	t.Setenv("WEBPUSH_VAPID_PRIVATE_KEY", "")
	if ConfigFromEnv().Enabled() {
		t.Fatal("missing private key must disable the channel")
	}
}

// --- Validate ---

func TestValidate(t *testing.T) {
	p256dh, auth := testKeys(t)
	ok := "https://fcm.googleapis.com/fcm/send/abc"
	cases := []struct {
		name     string
		endpoint string
		p256dh   string
		auth     string
		valid    bool
	}{
		{"fcm", ok, p256dh, auth, true},
		{"mozilla", "https://updates.push.services.mozilla.com/wpush/v2/abc", p256dh, auth, true},
		{"apple", "https://web.push.apple.com/abc", p256dh, auth, true},
		{"windows", "https://db5p.notify.windows.com/?token=abc", p256dh, auth, true},
		{"other google api", "https://storage.googleapis.com/x", p256dh, auth, false},
		{"other mozilla host", "https://evil.push.services.mozilla.com/x", p256dh, auth, false},
		{"explicit 443", "https://fcm.googleapis.com:443/x", p256dh, auth, true},
		{"http", "http://fcm.googleapis.com/x", p256dh, auth, false},
		{"unknown host", "https://evil.example.com/x", p256dh, auth, false},
		{"suffix trick", "https://notgoogleapis.com/x", p256dh, auth, false},
		{"userinfo", "https://fcm.googleapis.com@evil.example.com/x", p256dh, auth, false},
		{"other port", "https://fcm.googleapis.com:8443/x", p256dh, auth, false},
		{"loopback", "https://127.0.0.1/x", p256dh, auth, false},
		{"empty", "", p256dh, auth, false},
		{"too long", "https://fcm.googleapis.com/" + strings.Repeat("a", 2100), p256dh, auth, false},
		{"missing p256dh", ok, "", auth, false},
		{"missing auth", ok, p256dh, "", false},
		{"short p256dh", ok, auth, auth, false},
		{"long auth", ok, p256dh, p256dh, false},
		{"garbage keys", ok, "!!!", "???", false},
	}
	for _, c := range cases {
		err := Validate(c.endpoint, c.p256dh, c.auth)
		if (err == nil) != c.valid {
			t.Errorf("%s: err=%v, want valid=%v", c.name, err, c.valid)
		}
	}
}

// --- Deliver ---

type fakeStore struct {
	mu      sync.Mutex
	subs    []Subscription
	listErr error
	removed []int
	touched []int
}

func (f *fakeStore) list(context.Context, int) ([]Subscription, error) { return f.subs, f.listErr }

func (f *fakeStore) remove(_ context.Context, ids []int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.removed = append(f.removed, ids...)
	return nil
}

func (f *fakeStore) touch(_ context.Context, ids []int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.touched = append(f.touched, ids...)
	return nil
}

type fakeSender struct {
	mu       sync.Mutex
	statuses map[int]int
	errs     map[int]error
	payloads [][]byte
}

func (f *fakeSender) send(_ context.Context, payload []byte, sub Subscription) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.payloads = append(f.payloads, payload)
	if err := f.errs[sub.ID]; err != nil {
		return 0, err
	}
	return f.statuses[sub.ID], nil
}

func TestDeliverCleansUpExpiredSubscriptions(t *testing.T) {
	store := &fakeStore{subs: []Subscription{{ID: 1}, {ID: 2}, {ID: 3}, {ID: 4}, {ID: 5}}}
	sender := &fakeSender{
		statuses: map[int]int{1: 201, 2: 410, 3: 404, 4: 500},
		errs:     map[int]error{5: errors.New("network down")},
	}
	ch := &Channel{store: store, sender: sender}

	err := ch.Deliver(context.Background(), notifications.Notification{
		ID: 7, UserID: 9, Title: "Ta box est en route", Body: "Suis ton colis", Link: "https://track.test/1", Count: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Ints(store.removed)
	if len(store.removed) != 2 || store.removed[0] != 2 || store.removed[1] != 3 {
		t.Fatalf("410 and 404 must be removed, got %v", store.removed)
	}
	if len(store.touched) != 1 || store.touched[0] != 1 {
		t.Fatalf("only the 2xx subscription is touched, got %v", store.touched)
	}
	if len(sender.payloads) != 5 {
		t.Fatalf("expected one send per subscription, got %d", len(sender.payloads))
	}
	var msg map[string]any
	if err := json.Unmarshal(sender.payloads[0], &msg); err != nil {
		t.Fatal(err)
	}
	if msg["title"] != "Ta box est en route" || msg["link"] != "https://track.test/1" || msg["tag"] != "n-7" || msg["id"] != float64(7) || msg["count"] != float64(2) {
		t.Fatalf("unexpected payload %v", msg)
	}
}

func TestDeliverWithoutSubscriptionSendsNothing(t *testing.T) {
	sender := &fakeSender{}
	ch := &Channel{store: &fakeStore{}, sender: sender}
	if err := ch.Deliver(context.Background(), notifications.Notification{ID: 1, UserID: 1, Title: "x"}); err != nil {
		t.Fatal(err)
	}
	if len(sender.payloads) != 0 {
		t.Fatal("no subscription means no send")
	}
}

func TestDeliverReportsListFailure(t *testing.T) {
	ch := &Channel{store: &fakeStore{listErr: errors.New("db down")}, sender: &fakeSender{}}
	if err := ch.Deliver(context.Background(), notifications.Notification{ID: 1, UserID: 1, Title: "x"}); err == nil {
		t.Fatal("expected the store error")
	}
}

// --- Real library against a local push service ---

type pushService struct {
	*httptest.Server
	mu      sync.Mutex
	status  int
	headers http.Header
	body    int
}

func newPushService(t *testing.T, status int) *pushService {
	t.Helper()
	ps := &pushService{status: status}
	ps.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ps.mu.Lock()
		defer ps.mu.Unlock()
		ps.headers = r.Header.Clone()
		buf := make([]byte, 8192)
		n, _ := r.Body.Read(buf)
		ps.body = n
		w.WriteHeader(ps.status)
	}))
	t.Cleanup(ps.Close)
	return ps
}

func TestVapidSenderSignsAndEncrypts(t *testing.T) {
	ps := newPushService(t, http.StatusCreated)
	p256dh, auth := testKeys(t)
	s := vapidSender{cfg: testConfig(t), client: &http.Client{Timeout: 5 * time.Second}}

	status, err := s.send(context.Background(), []byte(`{"title":"x"}`), Subscription{Endpoint: ps.URL + "/push/abc", P256dh: p256dh, Auth: auth})
	if err != nil || status != http.StatusCreated {
		t.Fatalf("status=%d err=%v", status, err)
	}
	if got := ps.headers.Get("Authorization"); !strings.HasPrefix(got, "vapid t=") || !strings.Contains(got, ", k=") {
		t.Fatalf("missing VAPID authorization: %q", got)
	}
	if ps.headers.Get("Content-Encoding") != "aes128gcm" || ps.headers.Get("TTL") != "86400" {
		t.Fatalf("unexpected headers %v", ps.headers)
	}
	if ps.body == 0 {
		t.Fatal("expected an encrypted body")
	}
}

func TestVapidSenderRejectsBadKeys(t *testing.T) {
	ps := newPushService(t, http.StatusCreated)
	s := vapidSender{cfg: testConfig(t), client: &http.Client{Timeout: 5 * time.Second}}
	if _, err := s.send(context.Background(), []byte("x"), Subscription{Endpoint: ps.URL, P256dh: "AAAA", Auth: "AAAA"}); err == nil {
		t.Fatal("invalid subscription keys must fail before any request")
	}
}

// --- Postgres-backed ---

func testPool(t *testing.T) (context.Context, *poolHandle) {
	t.Helper()
	port := os.Getenv("TEST_DB_PORT")
	if port == "" {
		port = "5433"
	}
	for k, v := range map[string]string{"DB_HOST": "localhost", "DB_PORT": port, "DB_NAME": "myhobbees_loc", "DB_USERNAME": "myhobbees", "DB_PASSWORD": "myhobbees", "DB_SSLMODE": "disable"} {
		t.Setenv(k, v)
	}
	return openTestPool(t)
}

func TestSaveUpsertCapAndDelete(t *testing.T) {
	ctx, h := testPool(t)
	userA, userB := h.newUser(t, "a"), h.newUser(t, "b")
	p256dh, auth := testKeys(t)
	endpoint := "https://fcm.googleapis.com/fcm/send/" + h.unique

	if err := Save(ctx, h.pool, userA, endpoint, p256dh, auth); err != nil {
		t.Fatal(err)
	}
	if err := Save(ctx, h.pool, userB, endpoint, p256dh, auth); err != nil {
		t.Fatal(err)
	}
	if n := h.count(t, "endpoint = $1", endpoint); n != 1 {
		t.Fatalf("same endpoint must stay a single row, got %d", n)
	}
	if n := h.count(t, "endpoint = $1 AND app_user_id = $2", endpoint, userB); n != 1 {
		t.Fatal("the endpoint must be reassigned to the latest user")
	}

	if err := Delete(ctx, h.pool, userA, endpoint); err != nil {
		t.Fatal(err)
	}
	if n := h.count(t, "endpoint = $1", endpoint); n != 1 {
		t.Fatal("another user cannot delete the subscription")
	}
	if err := Delete(ctx, h.pool, userB, endpoint); err != nil {
		t.Fatal(err)
	}
	if n := h.count(t, "endpoint = $1", endpoint); n != 0 {
		t.Fatal("the owner deletes the subscription")
	}

	for i := 0; i < maxSubscriptionsPerUser+3; i++ {
		if err := Save(ctx, h.pool, userA, endpoint+"/"+string(rune('a'+i)), p256dh, auth); err != nil {
			t.Fatal(err)
		}
	}
	if n := h.count(t, "app_user_id = $1", userA); n != maxSubscriptionsPerUser {
		t.Fatalf("subscriptions per user must be capped, got %d", n)
	}
}

func TestDeliverEndToEndRemovesGoneSubscription(t *testing.T) {
	ctx, h := testPool(t)
	user := h.newUser(t, "e2e")
	live := newPushService(t, http.StatusCreated)
	gone := newPushService(t, http.StatusGone)
	p256dh, auth := testKeys(t)
	for _, endpoint := range []string{live.URL + "/live", gone.URL + "/gone"} {
		if err := Save(ctx, h.pool, user, endpoint, p256dh, auth); err != nil {
			t.Fatal(err)
		}
	}
	ch := &Channel{
		store:  pgStore{pool: h.pool},
		sender: vapidSender{cfg: testConfig(t), client: &http.Client{Timeout: 5 * time.Second}},
	}
	if err := ch.Deliver(ctx, notifications.Notification{ID: 1, UserID: user, Title: "Ta box est en route"}); err != nil {
		t.Fatal(err)
	}
	if n := h.count(t, "app_user_id = $1", user); n != 1 {
		t.Fatalf("the 410 subscription must be deleted, %d left", n)
	}
	if n := h.count(t, "app_user_id = $1 AND endpoint = $2", user, live.URL+"/live"); n != 1 {
		t.Fatal("the healthy subscription must stay")
	}
}

func TestNotifyDeliversThroughRegisteredChannel(t *testing.T) {
	ctx, h := testPool(t)
	user := h.newUser(t, "notify")
	svc := newPushService(t, http.StatusCreated)
	p256dh, auth := testKeys(t)
	if err := Save(ctx, h.pool, user, svc.URL+"/notify", p256dh, auth); err != nil {
		t.Fatal(err)
	}
	cfg := testConfig(t)
	t.Setenv("WEBPUSH_VAPID_PUBLIC_KEY", cfg.PublicKey)
	t.Setenv("WEBPUSH_VAPID_PRIVATE_KEY", cfg.PrivateKey)
	t.Setenv("WEBPUSH_SUBJECT", cfg.Subject)
	Register()

	received := func() bool {
		svc.mu.Lock()
		defer svc.mu.Unlock()
		return svc.headers != nil
	}

	if _, err := h.pool.Exec(ctx, `INSERT INTO notification_preferences (app_user_id, shipment) VALUES ($1, FALSE)`, user); err != nil {
		t.Fatal(err)
	}
	payload := notifications.Payload{Title: "Ta box est en route"}
	if _, err := notifications.Notify(ctx, h.pool, user, notifications.TypeShipment, payload); err != nil {
		t.Fatal(err)
	}
	if received() {
		t.Fatal("a disabled category must not reach the push channel")
	}

	if _, err := h.pool.Exec(ctx, `UPDATE notification_preferences SET shipment = TRUE WHERE app_user_id = $1`, user); err != nil {
		t.Fatal(err)
	}
	if _, err := notifications.Notify(ctx, h.pool, user, notifications.TypeShipment, payload); err != nil {
		t.Fatal(err)
	}
	if !received() {
		t.Fatal("an enabled category must reach the push channel")
	}
}
