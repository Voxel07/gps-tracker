package main

import (
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

func TestPublicShareLinks(t *testing.T) {
	a, alice, bob := testApp(t)
	handler := a.routes()
	created := request(t, handler, "POST", "/api/keys", alice, "", strings.NewReader(`{"name":"Phone"}`), 201)
	key := decode[struct{ Key string }](t, created).Key
	for _, payload := range []string{
		`{"lat":51.5,"lon":0.1,"time":"2025-01-01T09:00:00Z"}`,
		`{"lat":51.51,"lon":0.11,"time":"2025-01-01T09:01:00Z"}`,
	} {
		request(t, handler, "POST", "/api/upload", "", key, strings.NewReader(payload), 204)
	}
	const from, to = 1735689600000, 1735776000000
	route := decode[routeResult](t, request(t, handler, "GET", fmt.Sprintf("/api/route?from=%d&to=%d", from, to), alice, "", nil, 200))
	stream := route.Streams[0].Stream

	create := func(session, body string, status int) share {
		t.Helper()
		out := request(t, handler, "POST", "/api/shares", session, "", strings.NewReader(body), status)
		if status != http.StatusCreated {
			return share{}
		}
		return decode[share](t, out)
	}
	create(alice, fmt.Sprintf(`{"title":" ","from":%d,"to":%d}`, from, to), 400)
	create(alice, fmt.Sprintf(`{"title":"Walk","from":%d,"to":%d}`, to, from), 400)
	create(alice, fmt.Sprintf(`{"title":"Walk","from":%d,"to":%d,"expiresAt":%d}`, from, to, time.Now().Add(-time.Minute).UnixMilli()), 400)
	create(alice, fmt.Sprintf(`{"title":"Walk","from":%d,"to":%d,"stream":"device-999"}`, from, to), 404)
	create(bob, fmt.Sprintf(`{"title":"Walk","from":%d,"to":%d,"stream":%q}`, from, to, stream), 404)
	walk := create(alice, fmt.Sprintf(`{"title":"Walk","from":%d,"to":%d,"stream":%q}`, from, to, stream), 201)
	if walk.URL != "https://tracker.example/share/"+walk.Token || !validShareToken(walk.Token) {
		t.Fatalf("unexpected share link %q", walk.URL)
	}

	if list := decode[[]share](t, request(t, handler, "GET", "/api/shares", alice, "", nil, 200)); len(list) != 1 || list[0].Device == nil || list[0].Device.Name != "Phone" || list[0].PIN != walk.PIN {
		t.Fatalf("owner share list = %+v", list)
	}
	if list := decode[[]share](t, request(t, handler, "GET", "/api/shares", bob, "", nil, 200)); len(list) != 0 {
		t.Fatal("another account can list the share")
	}

	if !validSharePIN(walk.PIN) {
		t.Fatalf("share PIN %q is not 8 digits", walk.PIN)
	}
	view := func(token, pin string, status int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest("GET", "/api/public/shares/"+token, nil)
		if pin != "" {
			req.Header.Set("X-Share-PIN", pin)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("viewing share with PIN %q returned %d, want %d: %s", pin, rec.Code, status, rec.Body.String())
		}
		return rec
	}
	wrongPIN := fmt.Sprintf("%08d", (mustAtoi(t, walk.PIN)+1)%100_000_000)

	// Nothing about the route is visible without the PIN.
	if body := view(walk.Token, "", 401).Body.String(); strings.Contains(body, "Walk") || !strings.Contains(body, "pinRequired") {
		t.Fatalf("share without PIN returned %s", body)
	}
	view(walk.Token, "1234", 401)
	public := view(walk.Token, walk.PIN, 200)
	if public.Header().Get("Referrer-Policy") != "strict-origin" || public.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("public share response may leak or cache the token")
	}
	shared := decode[struct {
		Title string
		Route routeResult
	}](t, public)
	if shared.Title != "Walk" || shared.Route.Count != 2 || len(shared.Route.Points) != 2 || shared.Route.Distance == 0 {
		t.Fatalf("public share returned %+v", shared)
	}
	for _, point := range shared.Route.Points {
		if point.ID != 0 || point.Revision != 0 || point.Stream != "route-1" {
			t.Fatalf("public share exposes internal point data: %+v", point)
		}
	}
	if device, ok := shared.Route.Devices["route-1"]; !ok || device.Name != "Phone" {
		t.Fatalf("public share devices = %+v", shared.Route.Devices)
	}

	// Wrong PINs lock the link for a while, even for the right PIN.
	for attempt := 1; attempt < maxPINAttempts; attempt++ {
		if body := view(walk.Token, wrongPIN, 401).Body.String(); !strings.Contains(body, plural(maxPINAttempts-attempt, "attempt")+" left") {
			t.Fatalf("attempt %d returned %s", attempt, body)
		}
	}
	if view(walk.Token, wrongPIN, 429).Header().Get("Retry-After") == "" {
		t.Fatal("locked share has no Retry-After")
	}
	view(walk.Token, walk.PIN, 429)
	if _, err := a.db.Exec("UPDATE shares SET locked_until = ? WHERE id = ?", time.Now().Add(-time.Second).UnixMilli(), walk.ID); err != nil {
		t.Fatal(err)
	}
	view(walk.Token, wrongPIN, 401)
	view(walk.Token, walk.PIN, 200)
	var failed int
	if err := a.db.QueryRow("SELECT failed_attempts FROM shares WHERE id = ?", walk.ID).Scan(&failed); err != nil || failed != 0 {
		t.Fatalf("correct PIN left %d failed attempts (%v)", failed, err)
	}

	// Parallel guesses are counted one by one, so they cannot exceed the limit.
	codes := make(chan int, 40)
	var wg sync.WaitGroup
	for guess := range 40 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest("GET", "/api/public/shares/"+walk.Token, nil)
			req.Header.Set("X-Share-PIN", fmt.Sprintf("%08d", guess))
			if fmt.Sprintf("%08d", guess) == walk.PIN {
				req.Header.Set("X-Share-PIN", wrongPIN)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			codes <- rec.Code
		}()
	}
	wg.Wait()
	close(codes)
	counts := map[int]int{}
	for code := range codes {
		counts[code]++
	}
	if counts[http.StatusUnauthorized] != maxPINAttempts-1 || counts[http.StatusTooManyRequests] != 40-(maxPINAttempts-1) {
		t.Fatalf("parallel guesses returned %v", counts)
	}
	if _, err := a.db.Exec("UPDATE shares SET locked_until = NULL, failed_attempts = 0 WHERE id = ?", walk.ID); err != nil {
		t.Fatal(err)
	}

	page := func(path string) int {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		return rec.Code
	}
	if code := page("/share/" + walk.Token); code == http.StatusNotFound || code == http.StatusFound || code == http.StatusUnauthorized {
		t.Fatalf("valid share page returned %d", code)
	}
	// With a built frontend, the share page's own scripts and styles load without a session.
	for path := range shareAssets {
		if code := page(path); code != http.StatusOK {
			t.Fatalf("share asset %s returned %d", path, code)
		}
	}
	if code := page("/share/" + strings.Repeat("a", 43)); code != http.StatusNotFound {
		t.Fatalf("unknown share page returned %d", code)
	}
	view("not-a-token", walk.PIN, 404)

	// Expired links stop working without being deleted.
	if _, err := a.db.Exec("UPDATE shares SET expires_at = ? WHERE id = ?", time.Now().Add(-time.Second).UnixMilli(), walk.ID); err != nil {
		t.Fatal(err)
	}
	view(walk.Token, walk.PIN, 404)

	request(t, handler, "DELETE", fmt.Sprintf("/api/shares/%d", walk.ID), bob, "", nil, 404)
	request(t, handler, "DELETE", fmt.Sprintf("/api/shares/%d", walk.ID), alice, "", nil, 204)
	if list := decode[[]share](t, request(t, handler, "GET", "/api/shares", alice, "", nil, 200)); len(list) != 0 {
		t.Fatal("revoked share is still listed")
	}
}

func mustAtoi(t *testing.T, value string) int {
	t.Helper()
	number, err := strconv.Atoi(value)
	if err != nil {
		t.Fatal(err)
	}
	return number
}

func TestSharePINMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tracker.sqlite")
	old, err := sql.Open("sqlite", sqliteDSN(path, false))
	if err != nil {
		t.Fatal(err)
	}
	_, err = old.Exec(`
		CREATE TABLE users (id INTEGER PRIMARY KEY, issuer TEXT NOT NULL, subject TEXT NOT NULL, name TEXT NOT NULL, immich_key BLOB, UNIQUE (issuer, subject));
		CREATE TABLE shares (
			id INTEGER PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			token TEXT NOT NULL UNIQUE, title TEXT NOT NULL, range_from INTEGER NOT NULL, range_to INTEGER NOT NULL,
			stream TEXT, created_at INTEGER NOT NULL, expires_at INTEGER
		);
		INSERT INTO users VALUES (1, 'test', 'alice', 'Alice', NULL);
		INSERT INTO shares (user_id, token, title, range_from, range_to, created_at) VALUES (1, 'a', 'One', 0, 1, 0), (1, 'b', 'Two', 0, 1, 0);`)
	_ = old.Close()
	if err != nil {
		t.Fatal(err)
	}
	db, err := openDB(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var pins []string
	rows, err := db.Query("SELECT pin FROM shares ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var pin string
		if err := rows.Scan(&pin); err != nil {
			t.Fatal(err)
		}
		pins = append(pins, pin)
	}
	if len(pins) != 2 || !validSharePIN(pins[0]) || !validSharePIN(pins[1]) {
		t.Fatalf("migrated PINs = %q", pins)
	}
}

func TestShareAssetsFromManifest(t *testing.T) {
	files := fstest.MapFS{
		".vite/manifest.json": &fstest.MapFile{Data: []byte(`{
			"index.html": {"file": "assets/index-a.js", "imports": ["_shared-c.js"], "css": ["assets/index-a.css"]},
			"share.html": {"file": "assets/share-b.js", "imports": ["_shared-c.js"], "css": ["assets/share-b.css"]},
			"_shared-c.js": {"file": "assets/shared-c.js", "css": ["assets/shared-c.css"], "assets": ["assets/logo.svg"]}
		}`)},
	}
	allowed := loadShareAssets(files)
	for _, path := range []string{"/assets/share-b.js", "/assets/share-b.css", "/assets/shared-c.js", "/assets/shared-c.css", "/assets/logo.svg"} {
		if !allowed[path] {
			t.Errorf("share asset %s is not public", path)
		}
	}
	if allowed["/assets/index-a.js"] || allowed["/assets/index-a.css"] || len(allowed) != 5 {
		t.Errorf("app assets became public: %v", allowed)
	}
}
