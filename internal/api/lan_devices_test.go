package api_test

import (
	"encoding/json"
	"net/http"
	"net/netip"
	"strings"
	"testing"

	"github.com/manasseh-fikadu/bield/internal/api"
	"github.com/manasseh-fikadu/bield/internal/store"
)

const lanPath = "/api/lan-devices"
const lanBody = `{"name":"Demo inventory fixture","address":"192.168.240.13"}`

func TestLANDevices(t *testing.T) {
	t.Parallel()
	h := api.New(withStore(t, testTailnet(), testStore(t), api.Options{}))
	call := func(method, path, body string, want int) string {
		t.Helper()
		rec := send(t, h, method, path, laptopIP, body)
		if rec.Code != want {
			t.Fatalf("%s %s = %d %s, want %d", method, path, rec.Code, rec.Body, want)
		}
		return strings.TrimSpace(rec.Body.String())
	}
	if got := call("GET", lanPath, "", 200); got != "[]" {
		t.Fatalf("empty inventory = %s", got)
	}
	var d api.LANDevice
	raw := call("POST", lanPath, lanBody, 201)
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(d.ID, "lan_") || d.Kind != api.DeviceKindOther || d.Name != "Demo inventory fixture" || d.Address != "192.168.240.13" || d.CreatedAt.IsZero() {
		t.Fatalf("created = %+v", d)
	}
	path := lanPath + "/" + d.ID
	call("POST", lanPath, lanBody, 409)
	call("PUT", lanPath+"/laptop", lanBody, 404)
	call("DELETE", lanPath+"/laptop", "", 404)
	call("GET", "/api/devices/"+d.ID+"/history", "", 404)
	for _, body := range []string{
		`{"name":"Demo","address":"127.0.0.1"}`,
		`{"name":"Demo","address":"192.168.240.13","kind":"invalid"}`,
		strings.TrimSuffix(lanBody, "}") + `,"id":"laptop"}`,
		strings.TrimSuffix(lanBody, "}") + `,"notes":"private"}`,
		lanBody + " {}", strings.Repeat(" ", 4096) + lanBody,
	} {
		call("POST", lanPath, body, 400)
		call("PUT", path, body, 400)
	}
	if got := call("GET", lanPath, "", 200); got != "["+raw+"]" {
		t.Fatalf("after rejected writes = %s", got)
	}
	updated := call("PUT", path, `{"name":"Updated fixture","address":"10.240.0.14","kind":"server"}`, 200)
	var u api.LANDevice
	if err := json.Unmarshal([]byte(updated), &u); err != nil {
		t.Fatal(err)
	}
	if u.ID != d.ID || u.Kind != api.DeviceKindServer || u.CreatedAt != d.CreatedAt || u.Name != "Updated fixture" || u.Address != "10.240.0.14" {
		t.Fatalf("updated = %+v", u)
	}
	for _, from := range []netip.Addr{laptopIP, phoneIP} {
		rec := send(t, h, "GET", "/api/snapshot", from, "")
		if rec.Code != 200 || strings.Contains(rec.Body.String(), d.ID) || strings.Contains(rec.Body.String(), u.Address) || strings.Contains(rec.Body.String(), u.Name) {
			t.Fatal("expected a snapshot without LAN data")
		}
	}
	call("DELETE", path, "", 204)
	call("DELETE", path, "", 404)
	if got := call("GET", lanPath, "", 200); got != "[]" {
		t.Fatalf("after delete = %s", got)
	}
	rec := send(t, h, "GET", "/api/events", phoneIP, "")
	var list api.EventList
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &list) != nil {
		t.Fatalf("events = %d %s", rec.Code, rec.Body)
	}
	want := map[string]bool{"Registered a LAN device": true, "Updated a LAN device": true, "Removed a LAN device": true}
	for _, e := range list.Events {
		if !want[e.Message] || e.DeviceID != "" || e.Actor != "" || e.Kind != api.EventKindDevice {
			t.Fatalf("unexpected viewer event: %+v", e)
		}
		delete(want, e.Message)
	}
	if len(want) != 0 {
		t.Fatalf("missing events: %v", want)
	}
}

func TestLANDeviceAccess(t *testing.T) {
	t.Parallel()
	st := testStore(t)
	h := api.New(withStore(t, testTailnet(), st, api.Options{}))
	token := newToken(t, st, "demo", store.Admin, alice)
	agent := enrolled(t, st, "laptop")
	for _, method := range []string{"GET", "POST", "PUT", "DELETE"} {
		path := lanPath
		if method == "PUT" || method == "DELETE" {
			path += "/lan_demo"
		}
		for _, tt := range []struct {
			name  string
			from  netip.Addr
			token string
		}{
			{"unknown", strangerIP, ""}, {"viewer", phoneIP, ""}, {"admin token", laptopIP, token}, {"agent alone", serverIP, agent},
		} {
			req := newRequestBody(t, method, path, tt.from, strings.NewReader(lanBody))
			if tt.token != "" {
				req.Header.Set("Authorization", "Bearer "+tt.token)
			}
			if rec := serve(h, req); rec.Code != http.StatusForbidden {
				t.Errorf("%s as %s = %d", method, tt.name, rec.Code)
			}
		}
		if method != "GET" {
			req := newRequestBody(t, method, path, laptopIP, strings.NewReader(lanBody))
			req.Header.Del(api.CSRFHeader)
			if rec := serve(h, req); rec.Code != http.StatusForbidden {
				t.Errorf("%s without CSRF header = %d", method, rec.Code)
			}
		}
	}
}
