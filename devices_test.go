package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestTrackingDeviceImportAndColors(t *testing.T) {
	a, alice, bob := testApp(t)
	handler := a.routes()
	create := func(session, name string) trackingDevice {
		body := fmt.Sprintf(`{"name":%q}`, name)
		return decode[trackingDevice](t, request(t, handler, "POST", "/api/devices", session, "", strings.NewReader(body), 201))
	}
	watch := create(alice, "Smart Watch")
	other := create(bob, "Unrelated")

	key := func(name, time string) string {
		body := fmt.Sprintf(`{"name":%q}`, name)
		response := request(t, handler, "POST", "/api/keys", alice, "", strings.NewReader(body), 201)
		secret := decode[struct{ Key string }](t, response).Key
		payload := fmt.Sprintf(`{"lat":49,"lon":11,"time":%q}`, time)
		request(t, handler, "POST", "/api/upload", "", secret, strings.NewReader(payload), 204)
		return secret
	}
	key("Phone", "2025-01-01T10:00:00Z")
	secondKey := key("GPS Tracker", "2025-01-01T10:01:00Z")
	devices := decode[[]trackingDevice](t, request(t, handler, "GET", "/api/devices", alice, "", nil, 200))
	colors := map[string]bool{importPreviewColor: true}
	for _, device := range devices {
		if !deviceColorPattern.MatchString(device.Color) || colors[device.Color] || device.ID == other.ID {
			t.Fatalf("invalid, conflicting, or unrelated device: %+v", device)
		}
		colors[device.Color] = true
	}
	if len(devices) != 3 {
		t.Fatalf("expected one import device and two GPSLogger devices, got %+v", devices)
	}

	const gpx = `<gpx>
		<trk><trkseg><trkpt lat="48" lon="10"><time>2025-01-01T09:00:00Z</time></trkpt></trkseg></trk>
		<trk><trkseg><trkpt lat="48.1" lon="10.1"><time>2025-01-01T09:01:00Z</time></trkpt></trkseg></trk>
	</gpx>`
	const routePath = "/api/route?from=1735689600000&to=1735776000000"
	getRoute := func() routeResult {
		return decode[routeResult](t, request(t, handler, "GET", routePath, alice, "", nil, 200))
	}
	base := "/api/import?format=gpx&deviceId="
	importPath := fmt.Sprintf("%s%d", base, watch.ID)
	request(t, handler, "POST", fmt.Sprintf("%s%d", base, other.ID), alice, "", strings.NewReader(gpx), 404)
	preview := decode[importSummary](t, request(t, handler, "POST", importPath+"&preview=1", alice, "", strings.NewReader(gpx), 200))
	if preview.Added != 2 || len(preview.Preview) != 2 || !preview.Preview[1].BreakBefore || getRoute().Count != 2 {
		t.Fatal("preview must show both tracks and leave stored fixes unchanged")
	}
	imported := decode[importSummary](t, request(t, handler, "POST", importPath, alice, "", strings.NewReader(gpx), 200))
	if imported.Added != 2 || len(imported.Preview) != 0 {
		t.Fatalf("unexpected import result: %+v", imported)
	}
	phone := getRoute().Devices["device-1"]
	repeat := decode[importSummary](t, request(t, handler, "POST", fmt.Sprintf("%s%d", base, phone.ID), alice, "", strings.NewReader(gpx), 200))
	if repeat.Duplicates != 2 || repeat.Added != 0 {
		t.Fatalf("assigning a different device must not bypass deduplication: %+v", repeat)
	}

	const csv = "time,lat,lon\n2025-01-01T09:02:00Z,48.2,10.2\n"
	csvPath := fmt.Sprintf("/api/import?format=csv&deviceId=%d", phone.ID)
	csvPreview := decode[importSummary](t, request(t, handler, "POST", csvPath+"&preview=1", alice, "", strings.NewReader(csv), 200))
	if len(csvPreview.Preview) != 1 || csvPreview.Preview[0].Lat != 48.2 {
		t.Fatalf("unexpected CSV preview: %+v", csvPreview)
	}
	request(t, handler, "POST", csvPath, alice, "", strings.NewReader(csv), 200)
	devicePath := fmt.Sprintf("/api/devices/%d", watch.ID)
	const edit = `{"name":"Running Watch","color":"#2573ac"}`
	request(t, handler, "PATCH", devicePath, bob, "", strings.NewReader(edit), 404)
	saved := decode[trackingDevice](t, request(t, handler, "PATCH", devicePath, alice, "", strings.NewReader(edit), 200))
	request(t, handler, "PATCH", fmt.Sprintf("/api/devices/%d", phone.ID), alice, "", strings.NewReader(edit), 409)
	request(t, handler, "DELETE", "/api/keys/2", alice, "", nil, 204)
	request(t, handler, "POST", "/api/upload", "", secondKey, strings.NewReader(`{}`), 401)

	route := getRoute()
	if route.Count != 5 || len(route.Devices) != 5 || route.Devices["device-1"] != phone || route.Devices["device-2"].Name != "GPS Tracker" {
		t.Fatalf("unexpected attribution for saved tracks: %+v", route.Devices)
	}
	if len(route.Streams) != 5 {
		t.Fatalf("expected an independent summary for each track, got %d summaries", len(route.Streams))
	}
	for _, summary := range route.Streams {
		if summary.Count != 1 || summary.Distance != 0 || summary.Latest.Stream != summary.Stream {
			t.Fatalf("summary combined independent tracks: %+v", summary)
		}
	}
	for _, point := range route.Points {
		switch point.Lat {
		case 48, 48.1:
			if route.Devices[point.Stream] != saved {
				t.Fatal("imported track lost its device or the edited color")
			}
		case 48.2:
			if route.Devices[point.Stream] != phone {
				t.Fatal("GPSLogger CSV and live uploads should share the selected device")
			}
		}
	}
}

func TestTrackingDeviceMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tracker.sqlite")
	db, err := openDB(path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`
		DROP TABLE tracking_device_streams;
		DROP TABLE tracking_devices;
		PRAGMA user_version = 2;
		INSERT INTO users (id, issuer, subject, name) VALUES (1, 'test', 'alice', 'Alice');
		INSERT INTO device_keys (id, user_id, name, hash, revoked)
		VALUES (3, 1, 'Phone', x'01', NULL), (9, 1, 'Previous phone', x'02', 5);
		INSERT INTO points (user_id, stream, recorded_at, lat, lon)
		VALUES (1, 'device-9', 100, 49, 11), (1, 'import-old-1', 101, 50, 12);
	`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}

	for range 2 {
		db, err := openDB(path)
		if err != nil {
			t.Fatal(err)
		}
		var count int
		var activeColor, revokedColor, trackName string
		err = db.QueryRow(`
			SELECT COUNT(*), MAX(CASE s.stream WHEN 'device-3' THEN d.color END),
				MAX(CASE s.stream WHEN 'device-9' THEN d.color END),
				MAX(CASE p.stream WHEN 'device-9' THEN d.name END)
			FROM tracking_device_streams s JOIN tracking_devices d ON d.id = s.device_id
			LEFT JOIN points p ON p.user_id = s.user_id AND p.stream = s.stream
		`).Scan(&count, &activeColor, &revokedColor, &trackName)
		db.Close()
		if err != nil {
			t.Fatal(err)
		}
		if count != 2 || activeColor == "" || revokedColor == "" || activeColor == revokedColor || trackName != "Previous phone" {
			t.Fatal("migration failed to preserve track identities and give each logger a persistent color")
		}
	}
}

func TestPreviewGeometrySampling(t *testing.T) {
	points := make([]fix, maxPreviewPoints*2)
	breakIndex := maxPreviewPoints + 1
	for i := range points {
		points[i] = fix{Lat: float64(i) / 1000, Time: int64(i * 1000), Stream: "1", BreakBefore: i == breakIndex}
	}
	preview := previewGeometry(points)
	if len(preview) != maxPreviewPoints || preview[0].Lat != 0 || preview[len(preview)-1].Lat != 7.999 {
		t.Fatal("preview sampling must be bounded and keep endpoints")
	}
	breaks := 0
	for _, point := range preview {
		if point.BreakBefore {
			breaks++
			if point.Lat < float64(breakIndex)/1000 {
				t.Fatal("preview break moved before the original boundary")
			}
		}
	}
	if breaks != 1 {
		t.Fatalf("expected one preserved segment break, got %d", breaks)
	}
}
