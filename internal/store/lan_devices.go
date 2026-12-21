package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

var (
	ErrNoLANDevice      = errors.New("no LAN device has this ID")
	ErrLANAddressInUse  = errors.New("LAN address already registered")
	ErrInvalidLANDevice = errors.New("invalid LAN device")
)

// LANDeviceFields are the editable fields of a manual registration.
type LANDeviceFields struct {
	Name, Address, Kind string
}

// LANDevice is an inventory entry. Its ID is independent of Tailscale.
type LANDevice struct {
	ID string
	LANDeviceFields
	CreatedAt, UpdatedAt time.Time
}

func (f LANDeviceFields) clean() (LANDeviceFields, error) {
	if !utf8.ValidString(f.Name) || strings.IndexFunc(f.Name, unicode.IsControl) >= 0 {
		return f, fmt.Errorf("%w: invalid name", ErrInvalidLANDevice)
	}
	f.Name = strings.TrimSpace(f.Name)
	if f.Name == "" || utf8.RuneCountInString(f.Name) > 100 {
		return f, fmt.Errorf("%w: name must be 1 to 100 characters", ErrInvalidLANDevice)
	}
	addr, err := netip.ParseAddr(f.Address)
	if err != nil || !addr.Is4() || !addr.IsPrivate() {
		return f, fmt.Errorf("%w: expected a private IPv4 address", ErrInvalidLANDevice)
	}
	f.Address = addr.String()
	switch f.Kind {
	case "":
		f.Kind = "other"
	case "server", "laptop", "desktop", "tablet", "phone", "other":
	default:
		return f, fmt.Errorf("%w: unknown device kind", ErrInvalidLANDevice)
	}
	return f, nil
}

// LANDevices lists registrations in name order, breaking ties by ID.
func (s *Store) LANDevices(ctx context.Context) ([]LANDevice, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,name,address,kind,created_at,updated_at
 FROM lan_devices ORDER BY name,id`)
	if err != nil {
		return nil, fmt.Errorf("list LAN devices: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []LANDevice{}
	for rows.Next() {
		var d LANDevice
		var created, updated int64
		if err := rows.Scan(&d.ID, &d.Name, &d.Address, &d.Kind, &created, &updated); err != nil {
			return nil, fmt.Errorf("read LAN device: %w", err)
		}
		d.CreatedAt, d.UpdatedAt = time.UnixMilli(created), time.UnixMilli(updated)
		out = append(out, d)
	}
	return out, rows.Err()
}

// CreateLANDevice registers a device without contacting it.
func (s *Store) CreateLANDevice(ctx context.Context, fields LANDeviceFields) (LANDevice, error) {
	f, err := fields.clean()
	if err != nil {
		return LANDevice{}, err
	}
	var id [16]byte
	_, _ = rand.Read(id[:])
	now := time.Now().UnixMilli()
	d := LANDevice{ID: "lan_" + hex.EncodeToString(id[:]), LANDeviceFields: f, CreatedAt: time.UnixMilli(now), UpdatedAt: time.UnixMilli(now)}
	_, err = s.db.ExecContext(ctx, `INSERT INTO lan_devices (id,name,address,kind,created_at,updated_at)
 VALUES (?,?,?,?,?,?)`, d.ID, d.Name, d.Address, d.Kind, now, now)
	if err != nil {
		return LANDevice{}, lanWriteError(err)
	}
	return d, nil
}

// UpdateLANDevice replaces the editable fields while preserving the ID and creation time.
func (s *Store) UpdateLANDevice(ctx context.Context, id string, fields LANDeviceFields) (LANDevice, error) {
	f, err := fields.clean()
	if err != nil {
		return LANDevice{}, err
	}
	now := time.Now().UnixMilli()
	var created int64
	err = s.db.QueryRowContext(ctx, `UPDATE lan_devices SET name=?,address=?,kind=?,updated_at=?
 WHERE id=? RETURNING created_at`, f.Name, f.Address, f.Kind, now, id).Scan(&created)
	if errors.Is(err, sql.ErrNoRows) {
		return LANDevice{}, ErrNoLANDevice
	}
	if err != nil {
		return LANDevice{}, lanWriteError(err)
	}
	return LANDevice{ID: id, LANDeviceFields: f, CreatedAt: time.UnixMilli(created), UpdatedAt: time.UnixMilli(now)}, nil
}

// Let SQLite arbitrate concurrent writes. Only the address has a UNIQUE constraint.
func lanWriteError(err error) error {
	if e, ok := errors.AsType[*sqlite.Error](err); ok && e.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE {
		return ErrLANAddressInUse
	}
	return fmt.Errorf("save LAN device: %w", err)
}

// DeleteLANDevice removes a registration by its inventory ID.
func (s *Store) DeleteLANDevice(ctx context.Context, id string) error {
	var deleted string
	err := s.db.QueryRowContext(ctx, "DELETE FROM lan_devices WHERE id=? RETURNING id", id).Scan(&deleted)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNoLANDevice
	}
	if err != nil {
		return fmt.Errorf("delete LAN device: %w", err)
	}
	return nil
}
