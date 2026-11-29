package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

const importPreviewColor = "#d900a7"

var devicePalette = []string{
	"#0072b2", "#009e73", "#8e44ad", "#e69f00", "#d62929", "#16849c",
	"#c45b19", "#64852c", "#cc79a7", "#5464d2", "#16745d", "#a65c3a",
}

var deviceColorPattern = regexp.MustCompile(`^#[0-9a-f]{6}$`)

type trackingDevice struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

func loggerStream(keyID int64) string {
	return "device-" + strconv.FormatInt(keyID, 10)
}

func migrateTrackingDevices(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err := tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version >= 3 {
		return nil
	}
	if _, err := tx.Exec(`
		CREATE TABLE tracking_devices (
			id INTEGER PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			name TEXT NOT NULL, color TEXT NOT NULL, UNIQUE (user_id, color), UNIQUE (user_id, id)
		);
		CREATE TABLE tracking_device_streams (
			user_id INTEGER NOT NULL, stream TEXT NOT NULL, device_id INTEGER NOT NULL,
			PRIMARY KEY (user_id, stream),
			FOREIGN KEY (user_id, device_id) REFERENCES tracking_devices(user_id, id) ON DELETE CASCADE
		);
	`); err != nil {
		return err
	}
	type oldKey struct {
		id, owner int64
		name      string
	}
	rows, err := tx.Query("SELECT id, user_id, name FROM device_keys ORDER BY id")
	if err != nil {
		return err
	}
	defer rows.Close()
	var keys []oldKey
	for rows.Next() {
		var key oldKey
		if err := rows.Scan(&key.id, &key.owner, &key.name); err != nil {
			return err
		}
		keys = append(keys, key)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	ctx := context.Background()
	for _, key := range keys {
		device, err := insertTrackingDevice(ctx, tx, key.owner, key.name, "")
		if err != nil {
			return err
		}
		if err := assignDeviceStream(ctx, tx, key.owner, loggerStream(key.id), device.ID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec("PRAGMA user_version = 3"); err != nil {
		return err
	}
	return tx.Commit()
}

func assignDeviceStream(ctx context.Context, tx *sql.Tx, userID int64, stream string, deviceID int64) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO tracking_device_streams (user_id, stream, device_id) VALUES (?, ?, ?)", userID, stream, deviceID)
	return err
}

func availableDeviceColor(ctx context.Context, tx *sql.Tx, userID int64) (string, error) {
	rows, err := tx.QueryContext(ctx, "SELECT color FROM tracking_devices WHERE user_id = ?", userID)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	used := map[string]bool{importPreviewColor: true}
	for rows.Next() {
		var color string
		if err := rows.Scan(&color); err != nil {
			return "", err
		}
		used[color] = true
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	for _, color := range devicePalette {
		if !used[color] {
			return color, nil
		}
	}
	for index := 1; index < 1<<24; index++ {
		color := fmt.Sprintf("#%06x", (index*0x9e3779)&0xffffff)
		if !used[color] {
			return color, nil
		}
	}
	return "", errors.New("device colors exhausted")
}

func insertTrackingDevice(ctx context.Context, tx *sql.Tx, userID int64, name, color string) (trackingDevice, error) {
	device := trackingDevice{Name: name, Color: color}
	if color == "" {
		var err error
		device.Color, err = availableDeviceColor(ctx, tx, userID)
		if err != nil {
			return device, err
		}
	}
	err := tx.QueryRowContext(ctx, `INSERT INTO tracking_devices (user_id, name, color) VALUES (?, ?, ?)
		ON CONFLICT (user_id, color) DO NOTHING RETURNING id`, userID, name, device.Color).Scan(&device.ID)
	return device, err
}

func (a *app) listDevices(w http.ResponseWriter, r *http.Request, user account) {
	rows, err := a.reader().QueryContext(r.Context(), "SELECT id, name, color FROM tracking_devices WHERE user_id = ? ORDER BY name COLLATE NOCASE, id", user.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	defer rows.Close()
	devices := []trackingDevice{}
	for rows.Next() {
		var device trackingDevice
		if err := rows.Scan(&device.ID, &device.Name, &device.Color); err != nil {
			serverError(w, err)
			return
		}
		devices = append(devices, device)
	}
	if err := rows.Err(); err != nil {
		serverError(w, err)
		return
	}
	jsonResponse(w, http.StatusOK, devices)
}

func readDeviceInput(w http.ResponseWriter, r *http.Request, automaticColor bool) (trackingDevice, bool) {
	var input trackingDevice
	if !readJSON(w, r, &input) {
		return input, false
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" || len(input.Name) > 100 {
		problem(w, http.StatusBadRequest, "Enter a device name up to 100 bytes")
		return input, false
	}
	input.Color = strings.ToLower(strings.TrimSpace(input.Color))
	if automaticColor && input.Color == "" {
		return input, true
	}
	if !deviceColorPattern.MatchString(input.Color) || input.Color == importPreviewColor {
		problem(w, http.StatusBadRequest, "Choose a valid device color other than the import preview color")
		return input, false
	}
	return input, true
}

func (a *app) createDevice(w http.ResponseWriter, r *http.Request, user account) {
	input, ok := readDeviceInput(w, r, true)
	if !ok {
		return
	}
	ctx := r.Context()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		serverError(w, err)
		return
	}
	defer tx.Rollback()
	device, err := insertTrackingDevice(ctx, tx, user.ID, input.Name, input.Color)
	if errors.Is(err, sql.ErrNoRows) {
		problem(w, http.StatusConflict, "Another device already uses this color")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		serverError(w, err)
		return
	}
	jsonResponse(w, http.StatusCreated, device)
}

func (a *app) updateDevice(w http.ResponseWriter, r *http.Request, user account) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		problem(w, http.StatusBadRequest, "Invalid tracking device ID")
		return
	}
	input, ok := readDeviceInput(w, r, false)
	if !ok {
		return
	}
	result, err := a.db.ExecContext(r.Context(), "UPDATE OR IGNORE tracking_devices SET name = ?, color = ? WHERE user_id = ? AND id = ?", input.Name, input.Color, user.ID, id)
	if err != nil {
		serverError(w, err)
		return
	}
	if count, _ := result.RowsAffected(); count == 0 {
		var exists bool
		err := a.reader().QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM tracking_devices WHERE user_id = ? AND id = ?)", user.ID, id).Scan(&exists)
		if err != nil {
			serverError(w, err)
			return
		}
		if exists {
			problem(w, http.StatusConflict, "Another device already uses this color")
		} else {
			problem(w, http.StatusNotFound, "Tracking device not found")
		}
		return
	}
	jsonResponse(w, http.StatusOK, trackingDevice{ID: id, Name: input.Name, Color: input.Color})
}
