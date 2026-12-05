// Copyright (c) the go-aiquota authors.
// SPDX-License-Identifier: BSD-3-Clause

// Package stamp is the file `aiquota status` leaves behind and the
// `quotaclaim` hook reads: the moment a usage limit was last MEASURED, per
// window, with a verdict. It holds no credential — only percentages, reset
// times and the plan name.
//
// The gate exists because a limit asserted from memory or from an old error
// message ("resets Nov 12") outlived the plan change that made it false
// (2026-11-09). A claim about a limit is admissible only next to a recent
// measurement; this file is that measurement's receipt.
package stamp

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Verdict is the three-valued answer. Unknown is never folded into either of
// the others: "could not read" is not "available" and not "exhausted".
type Verdict string

const (
	Available Verdict = "available"
	Exhausted Verdict = "exhausted"
	Unknown   Verdict = "unknown"
	// NotAvailable is a WINDOW's verdict only: the provider listed the window
	// without a value (utilization null). It says nothing about the account
	// and takes no part in Overall.
	NotAvailable Verdict = "n/a"
)

// Version is the schema version written to every stamp.
const Version = 1

// Window is one measured usage window.
type Window struct {
	Account      string  `json:"account"`
	Label        string  `json:"label"`
	Used         float64 `json:"used"`
	Limit        float64 `json:"limit"`
	UsedPercent  float64 `json:"used_percent"`
	ResetsAtUnix int64   `json:"resets_at_unix"`
	Verdict      Verdict `json:"verdict"`
	Plan         string  `json:"plan,omitempty"`
	// PlanName is the plan's product name as the provider shows it ("Ultra"
	// for a Claude plan whose Plan is "max"), for display only; "" when the
	// provider reported none.
	PlanName string `json:"plan_name,omitempty"`
	Note     string `json:"note,omitempty"`
}

// maxPlanName bounds a display name, as the provider plugin does.
const maxPlanName = 64

// PlanLabel is how a plan is printed: "Ultra (max)" when the provider named
// it, the plan kind alone otherwise, "unknown" when there is neither.
//
// The name is untrusted (a plugin, or a stamp file on disk), and the proto
// contract asks hosts to escape it: a name that is not valid UTF-8, longer
// than maxPlanName bytes, or holding a rune that is not printable (escape
// sequences, bidi and zero-width controls, non-ASCII spaces, line breaks) is
// dropped, never printed.
func PlanLabel(kind, name string) string {
	name = strings.TrimSpace(name)
	if !printableName(name) {
		name = ""
	}
	switch {
	case name != "" && kind != "" && !strings.EqualFold(name, kind):
		return name + " (" + kind + ")"
	case name != "":
		return name
	case kind != "":
		return kind
	}
	return "unknown"
}

func printableName(s string) bool {
	if len(s) > maxPlanName || !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if !unicode.IsPrint(r) {
			return false
		}
	}
	return true
}

// Stamp is the whole receipt of one `aiquota status` run.
type Stamp struct {
	Version  int       `json:"version"`
	At       time.Time `json:"at"`
	Plans    []string  `json:"plans,omitempty"`
	Windows  []Window  `json:"windows"`
	Verdict  Verdict   `json:"verdict"`
	Problems []string  `json:"problems,omitempty"`
	// Stale is set, with the reason, when this is an earlier reading served
	// again because the endpoint could not be asked (rate limited). At is
	// still the moment it was really measured, so age checks stay honest.
	Stale string `json:"stale,omitempty"`
}

// Overall folds window verdicts: exhausted beats unknown beats available, and
// no window at all is unknown (nothing was measured).
func Overall(ws []Window) Verdict {
	if len(ws) == 0 {
		return Unknown
	}
	out := Available
	measured := false
	for _, w := range ws {
		switch w.Verdict {
		case Exhausted:
			return Exhausted
		case Available:
			measured = true
		case NotAvailable:
		default:
			out = Unknown
		}
	}
	if !measured && out == Available {
		return Unknown // every window was listed without a value: nothing was measured
	}
	return out
}

// DefaultPath is os.UserConfigDir()/aiquota/last-status.json.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "aiquota", "last-status.json"), nil
}

// Write stores s at path atomically (temp file in the same directory, then
// rename), mode 0600 in a 0700 directory.
func Write(path string, s Stamp) error {
	if s.Version == 0 {
		s.Version = Version
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(path, ".last-status-*", append(data, '\n'))
}

// tempFile is the part of *os.File atomicWrite uses; a test substitutes one
// whose Write or Close fails.
type tempFile interface {
	Name() string
	Write([]byte) (int, error)
	Close() error
}

// createTemp is os.CreateTemp, replaceable by a test.
var createTemp = func(dir, pattern string) (tempFile, error) {
	f, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return nil, err
	}
	return f, nil
}

// atomicWrite stores data at path: a temp file in the same directory, then a
// rename, mode 0600 in a 0700 directory.
func atomicWrite(path, pattern string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := createTemp(dir, pattern)
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// ErrNoStamp means no measurement was ever recorded at the path.
var ErrNoStamp = errors.New("stamp: no measurement recorded")

// Read loads the stamp at path. A missing file is ErrNoStamp.
func Read(path string) (Stamp, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Stamp{}, ErrNoStamp
	}
	if err != nil {
		return Stamp{}, err
	}
	var s Stamp
	if err := json.Unmarshal(data, &s); err != nil {
		return Stamp{}, fmt.Errorf("stamp: %s: %w", path, err)
	}
	return s, nil
}

// Age is how old the measurement is at now (never negative).
func (s Stamp) Age(now time.Time) time.Duration {
	if d := now.Sub(s.At); d > 0 {
		return d
	}
	return 0
}
