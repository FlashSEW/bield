package store_test

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/manasseh-fikadu/bield/internal/store"
)

func TestLANDeviceLifecycle(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "bield.db")
	s := openStore(t, path, nil)
	if got, err := s.LANDevices(ctx); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("initial inventory = %v, %v", got, err)
	}
	native := store.DeviceSettings{DisplayName: "Demo node"}
	if err := s.SetDeviceSettings(ctx, "demo-node", native); err != nil {
		t.Fatal(err)
	}
	f := store.LANDeviceFields{Name: "  Demo  ", Address: "192.168.240.10"}
	d, err := s.CreateLANDevice(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(d.ID, "lan_") || d.Kind != "other" || d.Name != "Demo" || d.CreatedAt.IsZero() || d.CreatedAt != d.UpdatedAt {
		t.Fatalf("created = %+v", d)
	}
	f.Address = "172.19.240.11"
	second, err := s.CreateLANDevice(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateLANDevice(ctx, d.ID, f); !errors.Is(err, store.ErrLANAddressInUse) {
		t.Fatalf("conflict = %v", err)
	}
	if got, err := s.LANDevices(ctx); err != nil || len(got) != 2 || !slices.Contains(got, d) || !slices.Contains(got, second) {
		t.Fatalf("after conflict = %v, %v", got, err)
	}
	f = store.LANDeviceFields{Name: "Demo storage", Address: "10.240.0.12", Kind: "server"}
	before := time.Now().UnixMilli()
	updated, err := s.UpdateLANDevice(ctx, d.ID, f)
	if err != nil {
		t.Fatal(err)
	}
	if updated.ID != d.ID || updated.CreatedAt != d.CreatedAt || updated.UpdatedAt.UnixMilli() < before || updated.LANDeviceFields != f {
		t.Fatalf("updated = %+v", updated)
	}
	if err := s.DeleteLANDevice(ctx, second.ID); err != nil {
		t.Fatal(err)
	}
	closeStore(t, s)
	s = openStore(t, path, nil)
	if got, err := s.LANDevices(ctx); err != nil || !slices.Equal(got, []store.LANDevice{updated}) {
		t.Fatalf("reopened = %v, %v", got, err)
	}
	for _, id := range []string{"demo-node", second.ID} {
		if _, err := s.UpdateLANDevice(ctx, id, f); !errors.Is(err, store.ErrNoLANDevice) {
			t.Errorf("update missing = %v", err)
		}
		if err := s.DeleteLANDevice(ctx, id); !errors.Is(err, store.ErrNoLANDevice) {
			t.Errorf("delete missing = %v", err)
		}
	}
	if got, err := s.DeviceSettings(ctx); err != nil || len(got) != 1 || got["demo-node"].DisplayName != native.DisplayName {
		t.Fatalf("native settings = %v, %v", got, err)
	}
}

func TestLANDeviceValidation(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	s := openStore(t, filepath.Join(t.TempDir(), "bield.db"), nil)
	name := strings.Repeat("界", 100)
	const addr = "10.240.0.1"
	d, err := s.CreateLANDevice(ctx, store.LANDeviceFields{Name: name, Address: addr})
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct{ name, label, address, kind string }{
		{"blank", "  ", addr, ""},
		{"long", name + "x", addr, ""},
		{"control", "test\n", addr, ""},
		{"invalid UTF8", "\xff", addr, ""},
		{"unknown kind", name, addr, "router"},
		{"hostname", name, "example.invalid", ""},
		{"URL", name, "https://example.invalid", ""},
		{"port", name, addr + ":80", ""},
		{"prefix", name, addr + "/24", ""},
		{"loopback", name, "127.0.0.1", ""},
		{"shared", name, "100.64.0.1", ""},
		{"link local", name, "169.254.1.1", ""},
		{"outside private", name, "192.0.2.1", ""},
		{"mapped", name, "::ffff:" + addr, ""},
		{"IPv6", name, "fd00::1", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := store.LANDeviceFields{Name: tt.label, Address: tt.address, Kind: tt.kind}
			if _, err := s.CreateLANDevice(ctx, f); !errors.Is(err, store.ErrInvalidLANDevice) {
				t.Errorf("create = %v", err)
			}
			if _, err := s.UpdateLANDevice(ctx, d.ID, f); !errors.Is(err, store.ErrInvalidLANDevice) {
				t.Errorf("update = %v", err)
			}
		})
	}
	if got, err := s.LANDevices(ctx); err != nil || !slices.Equal(got, []store.LANDevice{d}) {
		t.Fatalf("after rejected writes = %v, %v", got, err)
	}
	for _, kind := range []string{"server", "laptop", "desktop", "tablet", "phone", "other"} {
		f := d.LANDeviceFields
		f.Kind = kind
		if got, err := s.UpdateLANDevice(ctx, d.ID, f); err != nil || got.Kind != kind {
			t.Errorf("kind %s = %v, %v", kind, got, err)
		}
	}
}

func TestLANDeviceConcurrentRegistration(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	s := openStore(t, filepath.Join(t.TempDir(), "bield.db"), nil)
	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() {
			<-start
			_, err := s.CreateLANDevice(ctx, store.LANDeviceFields{Name: "Demo", Address: "10.240.0.1"})
			results <- err
		}()
	}
	close(start)
	a, b := <-results, <-results
	if a == nil {
		a, b = b, a
	}
	if !errors.Is(a, store.ErrLANAddressInUse) || b != nil {
		t.Fatalf("expected one registration and one conflict, got %v and %v", a, b)
	}
}
