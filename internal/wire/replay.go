package wire

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	nct "hamgit.ir/hamed19/nct-go-engine"
)

// Request is a version 1 replay request. Settings are applied over Pine defaults.
type Request struct {
	Mode     nct.Mode        `json:"mode"`
	Settings json.RawMessage `json:"settings"`
	Bars     []nct.Bar       `json:"bars"`
	Trace    bool            `json:"trace"`
}

// Decode parses one request and rejects extra values or unknown fields.
func Decode(in io.Reader) (Request, nct.Settings, error) {
	var req Request
	dec := json.NewDecoder(in)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		return req, nct.Settings{}, fmt.Errorf("read request: %w", err)
	}
	if err := dec.Decode(new(json.RawMessage)); !errors.Is(err, io.EOF) {
		return req, nct.Settings{}, fmt.Errorf("expected exactly one JSON request")
	}
	if req.Mode == "" {
		req.Mode = nct.ComplexMode
	}
	s := nct.DefaultSettings(req.Mode)
	if len(req.Settings) > 0 {
		dec = json.NewDecoder(bytes.NewReader(req.Settings))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&s); err != nil {
			return req, s, fmt.Errorf("read settings: %w", err)
		}
		if s.Mode != req.Mode {
			return req, s, fmt.Errorf("settings mode must equal request mode")
		}
	}
	return req, s, nil
}

// Replay writes one snapshot, or one NDJSON line per bar in trace mode.
func Replay(ctx context.Context, w io.Writer, req Request, s nct.Settings) error {
	enc := json.NewEncoder(w)
	var visit func(nct.Snapshot) error
	if req.Trace {
		visit = func(state nct.Snapshot) error { return enc.Encode(state) }
	}
	final, err := nct.Replay(ctx, req.Bars, s, visit)
	if err != nil {
		return err
	}
	if !req.Trace {
		return enc.Encode(final)
	}
	return nil
}
