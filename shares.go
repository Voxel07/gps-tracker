package main

import (
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxActiveShares = 100
	// Viewers get a few PIN attempts per lockout period. With 10^8 PINs that
	// keeps guessing impractical even for someone who has the link.
	maxPINAttempts  = 5
	pinLockDuration = 15 * time.Minute
)

// share is a public, read-only link to the route of one time range. Shares are
// live: edits and new uploads in the range appear on the shared page.
type share struct {
	ID        int64           `json:"id"`
	Token     string          `json:"token"`
	URL       string          `json:"url"`
	Title     string          `json:"title"`
	From      int64           `json:"from"`
	To        int64           `json:"to"`
	Stream    *string         `json:"stream"`
	Device    *trackingDevice `json:"device"`
	PIN       string          `json:"pin"`
	CreatedAt int64           `json:"createdAt"`
	ExpiresAt *int64          `json:"expiresAt"`
}

// newSharePIN returns a uniformly random 8-digit PIN.
func newSharePIN() string {
	n, err := rand.Int(rand.Reader, big.NewInt(100_000_000))
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%08d", n.Int64())
}

func validSharePIN(pin string) bool {
	if len(pin) != 8 {
		return false
	}
	for _, c := range pin {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func (a *app) shareURL(token string) string {
	return a.origin + "/share/" + token
}

func validShareToken(token string) bool {
	if len(token) != 43 {
		return false
	}
	for _, c := range token {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func (a *app) listShares(w http.ResponseWriter, r *http.Request, user account) {
	rows, err := a.reader().QueryContext(r.Context(), `
		SELECT sh.id, sh.token, sh.title, sh.range_from, sh.range_to, sh.stream, sh.pin, sh.created_at, sh.expires_at, d.id, d.name, d.color
		FROM shares sh
		LEFT JOIN tracking_device_streams s ON s.user_id = sh.user_id AND s.stream = sh.stream
		LEFT JOIN tracking_devices d ON d.user_id = s.user_id AND d.id = s.device_id
		WHERE sh.user_id = ?
		ORDER BY sh.id DESC`, user.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	defer rows.Close()
	shares := []share{}
	for rows.Next() {
		var item share
		var deviceID sql.NullInt64
		var deviceName, deviceColor sql.NullString
		if err := rows.Scan(&item.ID, &item.Token, &item.Title, &item.From, &item.To, &item.Stream, &item.PIN, &item.CreatedAt, &item.ExpiresAt,
			&deviceID, &deviceName, &deviceColor); err != nil {
			serverError(w, err)
			return
		}
		if deviceID.Valid {
			item.Device = &trackingDevice{ID: deviceID.Int64, Name: deviceName.String, Color: deviceColor.String}
		}
		item.URL = a.shareURL(item.Token)
		shares = append(shares, item)
	}
	if err := rows.Err(); err != nil {
		serverError(w, err)
		return
	}
	jsonResponse(w, http.StatusOK, shares)
}

func (a *app) createShare(w http.ResponseWriter, r *http.Request, user account) {
	var input struct {
		Title     string  `json:"title"`
		From      int64   `json:"from"`
		To        int64   `json:"to"`
		Stream    *string `json:"stream"`
		ExpiresAt *int64  `json:"expiresAt"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	input.Title = strings.TrimSpace(input.Title)
	if input.Title == "" || utf8.RuneCountInString(input.Title) > 120 {
		problem(w, http.StatusBadRequest, "Enter a title up to 120 characters")
		return
	}
	if !validTime(input.From) || !validTime(input.To) || input.From >= input.To {
		problem(w, http.StatusBadRequest, "Choose a valid date range")
		return
	}
	now := time.Now()
	if input.ExpiresAt != nil && (*input.ExpiresAt <= now.UnixMilli() || !validTime(*input.ExpiresAt)) {
		problem(w, http.StatusBadRequest, "Choose an expiry time in the future")
		return
	}
	if input.Stream != nil && *input.Stream == "" {
		input.Stream = nil
	}
	ctx := r.Context()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		serverError(w, err)
		return
	}
	defer tx.Rollback()
	if input.Stream != nil {
		var exists bool
		err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM points WHERE user_id = ? AND stream = ?)", user.ID, *input.Stream).Scan(&exists)
		if err != nil {
			serverError(w, err)
			return
		}
		if !exists {
			problem(w, http.StatusNotFound, "Route not found")
			return
		}
	}
	var active int
	err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM shares WHERE user_id = ? AND (expires_at IS NULL OR expires_at > ?)",
		user.ID, now.UnixMilli()).Scan(&active)
	if err != nil {
		serverError(w, err)
		return
	}
	if active >= maxActiveShares {
		problem(w, http.StatusConflict, "Revoke an existing share link before creating another")
		return
	}
	item := share{Token: newToken(), Title: input.Title, From: input.From, To: input.To, Stream: input.Stream,
		PIN: newSharePIN(), CreatedAt: now.UnixMilli(), ExpiresAt: input.ExpiresAt}
	err = tx.QueryRowContext(ctx, `INSERT INTO shares (user_id, token, title, range_from, range_to, stream, pin, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		user.ID, item.Token, item.Title, item.From, item.To, item.Stream, item.PIN, item.CreatedAt, item.ExpiresAt).Scan(&item.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		serverError(w, err)
		return
	}
	item.URL = a.shareURL(item.Token)
	jsonResponse(w, http.StatusCreated, item)
}

func (a *app) deleteShare(w http.ResponseWriter, r *http.Request, user account) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		problem(w, http.StatusBadRequest, "Invalid share ID")
		return
	}
	result, err := a.db.ExecContext(r.Context(), "DELETE FROM shares WHERE id = ? AND user_id = ?", id, user.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	if count, _ := result.RowsAffected(); count == 0 {
		problem(w, http.StatusNotFound, "Share link not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type activeShare struct {
	ID        int64
	UserID    int64
	Title     string
	From, To  int64
	Stream    string
	ExpiresAt *int64
}

func (a *app) lookupShare(r *http.Request, token string) (activeShare, error) {
	var item activeShare
	var stream sql.NullString
	if !validShareToken(token) {
		return item, sql.ErrNoRows
	}
	err := a.reader().QueryRowContext(r.Context(), `SELECT id, user_id, title, range_from, range_to, stream, expires_at FROM shares
		WHERE token = ? AND (expires_at IS NULL OR expires_at > ?)`, token, time.Now().UnixMilli()).
		Scan(&item.ID, &item.UserID, &item.Title, &item.From, &item.To, &stream, &item.ExpiresAt)
	item.Stream = stream.String
	return item, err
}

func publicShareHeaders(w http.ResponseWriter) {
	// The token is in the URL path. strict-origin sends tile servers only the
	// origin, which OpenStreetMap requires, and never the path with the token.
	w.Header().Set("Referrer-Policy", "strict-origin")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	w.Header().Set("Cache-Control", "no-store")
}

// publicRoute removes database IDs and internal stream names from a route that
// is shown to anyone holding the share link.
func publicRoute(route routeData) routeData {
	aliases := make(map[string]string, len(route.Streams))
	alias := func(stream string) string {
		if name, ok := aliases[stream]; ok {
			return name
		}
		name := "route-" + strconv.Itoa(len(aliases)+1)
		aliases[stream] = name
		return name
	}
	clean := func(point fix) fix {
		return fix{Time: point.Time, Lat: point.Lat, Lon: point.Lon, Stream: alias(point.Stream), Estimated: point.Estimated, BreakBefore: point.BreakBefore}
	}
	for index := range route.Streams {
		route.Streams[index].Stream = alias(route.Streams[index].Stream)
		route.Streams[index].Latest = clean(route.Streams[index].Latest)
	}
	for index := range route.Points {
		route.Points[index] = clean(route.Points[index])
	}
	if route.Latest != nil {
		latest := clean(*route.Latest)
		route.Latest = &latest
	}
	devices := make(map[string]trackingDevice, len(route.Devices))
	for stream, device := range route.Devices {
		device.ID = 0
		devices[alias(stream)] = device
	}
	// Distinct devices need distinct legend keys after their IDs are removed.
	ids := map[string]int64{}
	for stream, device := range devices {
		if _, ok := ids[device.Color]; !ok {
			ids[device.Color] = int64(len(ids) + 1)
		}
		device.ID = ids[device.Color]
		devices[stream] = device
	}
	route.Devices = devices
	return route
}

func (a *app) publicShare(w http.ResponseWriter, r *http.Request) {
	publicShareHeaders(w)
	item, err := a.lookupShare(r, r.PathValue("token"))
	if errors.Is(err, sql.ErrNoRows) {
		problem(w, http.StatusNotFound, "This shared route is unavailable. The link may have expired or been revoked.")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	if !a.checkSharePIN(w, r, item.ID) {
		return
	}
	route, err := a.loadRoute(r.Context(), item.UserID, item.From, item.To, item.Stream, false)
	if err != nil {
		serverError(w, err)
		return
	}
	jsonResponse(w, http.StatusOK, map[string]any{
		"title": item.Title, "from": item.From, "to": item.To, "expiresAt": item.ExpiresAt, "route": publicRoute(route),
	})
}

// checkSharePIN verifies the PIN a viewer sent in the X-Share-PIN header and
// writes the error response when it is missing, wrong or temporarily locked.
// The check runs in a write transaction, which SQLite serializes, so parallel
// guesses cannot get past the attempt limit.
func (a *app) checkSharePIN(w http.ResponseWriter, r *http.Request, shareID int64) bool {
	pin := r.Header.Get("X-Share-PIN")
	if pin == "" {
		jsonResponse(w, http.StatusUnauthorized, map[string]any{"error": "Enter the 8-digit PIN to view this route.", "pinRequired": true})
		return false
	}
	ctx := r.Context()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		serverError(w, err)
		return false
	}
	defer tx.Rollback()
	var stored string
	var failed int
	var lockedUntil int64
	err = tx.QueryRowContext(ctx, "SELECT pin, failed_attempts, COALESCE(locked_until, 0) FROM shares WHERE id = ?", shareID).
		Scan(&stored, &failed, &lockedUntil)
	if errors.Is(err, sql.ErrNoRows) {
		problem(w, http.StatusNotFound, "This shared route is unavailable. The link may have expired or been revoked.")
		return false
	}
	if err != nil {
		serverError(w, err)
		return false
	}
	now := time.Now()
	locked := func(until int64) bool {
		minutes := int(time.UnixMilli(until).Sub(now).Minutes()) + 1
		w.Header().Set("Retry-After", strconv.Itoa(minutes*60))
		jsonResponse(w, http.StatusTooManyRequests, map[string]any{
			"error": "Too many wrong PINs. Try again in " + plural(minutes, "minute") + ".", "pinRequired": true,
		})
		return false
	}
	if lockedUntil > now.UnixMilli() {
		return locked(lockedUntil)
	}
	if validSharePIN(pin) && stored != "" && subtle.ConstantTimeCompare([]byte(pin), []byte(stored)) == 1 {
		if failed > 0 || lockedUntil > 0 {
			if _, err := tx.ExecContext(ctx, "UPDATE shares SET failed_attempts = 0, locked_until = NULL WHERE id = ?", shareID); err != nil {
				serverError(w, err)
				return false
			}
		}
		if err := tx.Commit(); err != nil {
			serverError(w, err)
			return false
		}
		return true
	}
	failed++
	var until any
	if failed >= maxPINAttempts {
		lockedUntil = now.Add(pinLockDuration).UnixMilli()
		until, failed = lockedUntil, 0
	}
	if _, err := tx.ExecContext(ctx, "UPDATE shares SET failed_attempts = ?, locked_until = ? WHERE id = ?", failed, until, shareID); err != nil {
		serverError(w, err)
		return false
	}
	if err := tx.Commit(); err != nil {
		serverError(w, err)
		return false
	}
	if until != nil {
		return locked(lockedUntil)
	}
	jsonResponse(w, http.StatusUnauthorized, map[string]any{
		"error": "Wrong PIN. " + plural(maxPINAttempts-failed, "attempt") + " left.", "pinRequired": true,
	})
	return false
}

func plural(count int, noun string) string {
	if count == 1 {
		return "1 " + noun
	}
	return strconv.Itoa(count) + " " + noun + "s"
}

func (a *app) sharePage(w http.ResponseWriter, r *http.Request) {
	publicShareHeaders(w)
	_, err := a.lookupShare(r, r.PathValue("token"))
	if errors.Is(err, sql.ErrNoRows) {
		authPage(w, http.StatusNotFound, "Link unavailable", "This shared route does not exist anymore. The link may have expired or been revoked.", "", "")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	page, err := fs.ReadFile(dist, "share.html")
	if err != nil {
		http.Error(w, "Build the frontend with bun run build in web/.", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(page)
}

// shareAssets lists the built files the public share page loads. They are the
// only assets served without signing in.
var shareAssets = loadShareAssets(dist)

func loadShareAssets(files fs.FS) map[string]bool {
	allowed := map[string]bool{}
	if files == nil {
		return allowed
	}
	data, err := fs.ReadFile(files, ".vite/manifest.json")
	if err != nil {
		return allowed
	}
	var manifest map[string]struct {
		File    string   `json:"file"`
		CSS     []string `json:"css"`
		Assets  []string `json:"assets"`
		Imports []string `json:"imports"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		log.Printf("read Vite manifest: %v", err)
		return allowed
	}
	visited := map[string]bool{}
	var visit func(key string)
	visit = func(key string) {
		chunk, ok := manifest[key]
		if !ok || visited[key] {
			return
		}
		visited[key] = true
		for _, file := range append(append([]string{chunk.File}, chunk.CSS...), chunk.Assets...) {
			if strings.HasPrefix(file, "assets/") {
				allowed["/"+file] = true
			}
		}
		for _, imported := range chunk.Imports {
			visit(imported)
		}
	}
	visit("share.html")
	return allowed
}
