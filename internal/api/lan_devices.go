package api

import (
	"errors"
	"net/http"

	"github.com/manasseh-fikadu/bield/internal/store"
)

func lanDevice(d store.LANDevice) LANDevice {
	return LANDevice{
		ID: d.ID, Name: d.Name, Address: d.Address, Kind: DeviceKind(d.Kind),
		CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt,
	}
}

func (h *handler) listLANDevices(w http.ResponseWriter, r *http.Request) {
	devices, err := h.opts.Store.LANDevices(r.Context())
	if err != nil {
		h.fail(w, r, "list LAN devices", err)
		return
	}
	out := make([]LANDevice, len(devices))
	for i, d := range devices {
		out[i] = lanDevice(d)
	}
	h.writeJSON(w, r, http.StatusOK, out)
}

func (h *handler) saveLANDevice(w http.ResponseWriter, r *http.Request) {
	var body SetLANDevice
	if !h.readJSONUpTo(w, r, &body, 4096) {
		return
	}
	fields := store.LANDeviceFields{Name: body.Name, Address: body.Address, Kind: string(body.Kind)}
	var d store.LANDevice
	var err error
	status, message := http.StatusOK, "Updated a LAN device"
	if r.Method == http.MethodPost {
		status, message = http.StatusCreated, "Registered a LAN device"
		d, err = h.opts.Store.CreateLANDevice(r.Context(), fields)
	} else {
		d, err = h.opts.Store.UpdateLANDevice(r.Context(), r.PathValue("id"), fields)
	}
	if err != nil {
		h.lanDeviceError(w, r, err)
		return
	}
	// Viewers can read activity. Keep registration details and IDs out of events.
	h.logAction(r, EventKindDevice, "", message)
	h.writeJSON(w, r, status, lanDevice(d))
}

func (h *handler) deleteLANDevice(w http.ResponseWriter, r *http.Request) {
	if err := h.opts.Store.DeleteLANDevice(r.Context(), r.PathValue("id")); err != nil {
		h.lanDeviceError(w, r, err)
		return
	}
	h.logAction(r, EventKindDevice, "", "Removed a LAN device")
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) lanDeviceError(w http.ResponseWriter, r *http.Request, err error) {
	var status int
	switch {
	case errors.Is(err, store.ErrInvalidLANDevice):
		status = http.StatusBadRequest
	case errors.Is(err, store.ErrLANAddressInUse):
		status = http.StatusConflict
	case errors.Is(err, store.ErrNoLANDevice):
		status = http.StatusNotFound
	default:
		h.fail(w, r, "change LAN inventory", err)
		return
	}
	h.writeJSON(w, r, status, ErrorBody{Error: err.Error()})
}
