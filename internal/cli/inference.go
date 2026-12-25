package cli

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/manasseh-fikadu/bield/internal/api"
	"github.com/manasseh-fikadu/bield/internal/client"
)

func inferenceCommands() []*Command {
	const matchWhat = "<runner> is its name (such as Ollama or Ollama 2), its systemd service unit, its Docker container name, or its port on <device>. " +
		"Bield sends back the unit or container name from the runner list and refuses to act if anything else is on that port."
	return []*Command{
		{
			Name: "inference", Run: runInference,
			Summary: "list the model runners and models on every machine",
			What: "Bield finds model runners such as Ollama, vLLM and llama.cpp on machines whose agent reports them, " +
				"while finding them is turned on in Settings. " +
				"Runners are shown one row per model with their device, status, how Bield serves them, model, and state.",
			Flags: []Flag{
				{Name: "device", Arg: "device", Usage: "only the runners on this device"},
			},
		},
		{
			Name: "inference start", Args: "<device> <runner>", Min: 2, Max: 2, Admin: true,
			Run:     inferenceAction("start"),
			Summary: "start a model runner",
			What:    matchWhat + " It uses SSH for a systemd service and Docker for a container.",
		},
		{
			Name: "inference stop", Args: "<device> <runner>", Min: 2, Max: 2, Admin: true, Destructive: true,
			Run:     inferenceAction("stop"),
			Summary: "stop a model runner",
			What:    matchWhat + " It uses SSH for a systemd service and Docker for a container.",
		},
	}
}

func inferenceAction(action string) func(*Call) error {
	return func(c *Call) error {
		cl, err := c.Client()
		if err != nil {
			return err
		}
		// Viewers don't receive port, unit or container (they're secret), so fail
		// with 403 here instead of "not found".
		me, err := cl.Me(c.Ctx)
		if err != nil {
			return err
		}
		if me.Role != api.RoleAdmin {
			return &client.Error{Status: http.StatusForbidden, Message: "only admins can " + action + " a model runner"}
		}
		d, err := c.device(c.Args[0])
		if err != nil {
			return err
		}
		l, err := cl.Inference(c.Ctx, d.ID)
		if err != nil {
			return err
		}
		if !l.Find {
			return notFound("finding model runners is turned off")
		}
		r, err := pickInferenceRunner(c.cmd, d.Name, l.Runners, c.Args[1])
		if err != nil {
			return err
		}
		res, err := cl.InferenceAction(c.Ctx, d.ID, r.Port, action, api.InferenceAction{
			Unit:      r.Unit,
			UnitUser:  r.UnitUser,
			Container: r.Container,
		})
		if err != nil {
			return err
		}
		out := struct {
			Device string `json:"device"`
			Port   int    `json:"port"`
			Action string `json:"action"`
			api.InferenceActionResult
		}{d.ID, r.Port, action, res}
		return c.Print(out, func(v *View) {
			past := map[string]string{"start": "Started", "stop": "Stopped"}[action]
			v.Printf("%s %s (%s) on %s\n", past, res.Runner, res.Name, d.Name)
		})
	}
}

func pickInferenceRunner(cmd *Command, deviceName string, runners []api.InferenceRunner, query string) (api.InferenceRunner, error) {
	var found []api.InferenceRunner
	for _, r := range runners {
		if r.Status == api.InferenceGone || r.Port == 0 {
			continue
		}
		if matchesInferenceRunner(r, query) {
			found = append(found, r)
		}
	}
	switch len(found) {
	case 1:
		return found[0], nil
	case 0:
		return api.InferenceRunner{}, notFound("no model runner %q on %s; bield inference --device %s lists them", query, deviceName, deviceName)
	default:
		list := make([]string, 0, len(found))
		for _, r := range found {
			detail := fmt.Sprintf("%s on port %d", r.Name, r.Port)
			switch {
			case r.Unit != "":
				detail += " (" + r.Unit + ")"
			case r.Container != "":
				detail += " (" + r.Container + ")"
			}
			list = append(list, detail)
		}
		return api.InferenceRunner{}, usagef(cmd, "%q matches several model runners on %s: %s; give the exact name, unit, container or port",
			query, deviceName, strings.Join(list, ", "))
	}
}

func matchesInferenceRunner(r api.InferenceRunner, query string) bool {
	if strings.EqualFold(r.Name, query) {
		return true
	}
	if r.Unit != "" && r.Unit == query {
		return true
	}
	if r.Container != "" && r.Container == query {
		return true
	}
	return r.Port != 0 && strconv.Itoa(r.Port) == query
}

func runInference(c *Call) error {
	var deviceID string
	if c.Given("device") {
		d, err := c.device(c.Str("device"))
		if err != nil {
			return err
		}
		deviceID = d.ID
	}
	cl, err := c.Client()
	if err != nil {
		return err
	}
	l, err := cl.Inference(c.Ctx, deviceID)
	if err != nil {
		return err
	}
	return c.Print(l, func(v *View) {
		if !l.Find {
			v.Line("Finding model runners is turned off.")
			return
		}
		deviceNames := make(map[string]string, len(l.Runners))
		t := v.Table("DEVICE", "RUNNER", "STATUS", "SERVED", "MODEL", "STATE")
		for _, r := range l.Runners {
			deviceNames[r.Device] = r.DeviceName
			status := r.Status
			if r.Status == "error" && r.Error != "" {
				status += " " + v.Paint(dim, "("+r.Error+")")
			}
			if r.Stale {
				status += " " + v.Paint(dim, "stale")
			}
			served := string(r.Served)
			if r.Served == api.InferenceServedNo && r.ServedReason != "" {
				served += " " + v.Paint(dim, "("+r.ServedReason+")")
			}
			if len(r.Models) == 0 {
				t.Row(r.DeviceName, r.Name, status, served, "-", "-")
				continue
			}
			for _, m := range r.Models {
				state := m.State
				if state == "" {
					state = "-"
				}
				t.Row(r.DeviceName, r.Name, status, served, m.ID, state)
			}
		}
		t.Write()
		if t.Len() == 0 {
			v.Line("No model runners found.")
		}
		for _, lo := range l.LeftOut {
			if lo.Count <= 0 {
				continue
			}
			name := deviceNames[lo.Device]
			if name == "" {
				name = lo.Device
			}
			v.Printf("%s: %d more left out (agent reports up to 20 runners and 200 models a runner).\n", name, lo.Count)
		}
	})
}
