// Copyright (c) the go-aiquota authors.
// SPDX-License-Identifier: BSD-3-Clause

package main

import (
	"strings"
	"testing"

	"github.com/go-aiquota/proto/quotapb"
)

// ultra is the shape of a Claude Ultra login (profile read 2026-12-05):
// organization_type claude_max, so the kind stays "max", and the profile's
// plan_display_name "Ultra" travels beside it.
func ultra() *fake {
	f := one(nil)
	f.ccErr = nil
	f.cc = &quotapb.QuotaSnapshot{PlanKind: "max", PlanDisplayName: "Ultra", Windows: []*quotapb.QuotaWindow{
		win("Session (5hr)", 10, r5h), win("Weekly (7 day)", 20, rWeek),
	}}
	return f
}

func TestStatusShowsThePlanDisplayNameBesideTheKind(t *testing.T) {
	code, out, st := runStatus(t, ultra(), "status")
	if code != 0 {
		t.Fatalf("code %d:\n%s", code, out)
	}
	if !strings.Contains(out, "Plan: Ultra (max)") {
		t.Errorf("output lacks %q:\n%s", "Plan: Ultra (max)", out)
	}
	if len(st.Windows) == 0 {
		t.Fatalf("no window in the stamp: %+v", st)
	}
	for _, w := range st.Windows {
		if w.Plan != "max" || w.PlanName != "Ultra" {
			t.Errorf("window %q: plan %q name %q, want max / Ultra", w.Label, w.Plan, w.PlanName)
		}
	}
}

func TestModelShowsThePlanDisplayNameBesideTheKind(t *testing.T) {
	code, out, _ := runStatus(t, ultra(), "status", "--model", "sonnet")
	if code != 0 {
		t.Fatalf("code %d:\n%s", code, out)
	}
	if !strings.Contains(out, "Plan: Ultra (max)") {
		t.Errorf("output lacks %q:\n%s", "Plan: Ultra (max)", out)
	}
}
