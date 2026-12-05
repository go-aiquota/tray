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

func TestStatusbarTooltipShowsThePlanDisplayName(t *testing.T) {
	code, sb := statusbarOf(t, ultra())
	if code != 0 || !strings.Contains(sb.Tooltip, "(Ultra (max))") {
		t.Errorf("code %d, tooltip lacks %q:\n%s", code, "(Ultra (max))", sb.Tooltip)
	}
}

// The plugin withholds the name when the profile disagrees with the stored
// plan: the row is then the kind alone.
func TestStatusWithoutADisplayNameShowsTheKind(t *testing.T) {
	f := ultra()
	f.cc.PlanDisplayName = ""
	code, out, st := runStatus(t, f, "status")
	if code != 0 || !strings.Contains(out, "Plan: max\n") {
		t.Errorf("code %d, output lacks %q:\n%s", code, "Plan: max", out)
	}
	for _, w := range st.Windows {
		if w.PlanName != "" {
			t.Errorf("window %q: plan name %q, want none", w.Label, w.PlanName)
		}
	}
}

// A plugin that does not filter the name cannot reach the terminal with it.
func TestStatusDropsAnUnprintableDisplayName(t *testing.T) {
	f := ultra()
	f.cc.PlanDisplayName = "\x1b]0;owned\aUltra"
	code, out, _ := runStatus(t, f, "status")
	if code != 0 || strings.Contains(out, "\x1b") || !strings.Contains(out, "Plan: max\n") {
		t.Errorf("code %d, output:\n%q", code, out)
	}
	_, sb := statusbarOf(t, f)
	if strings.Contains(sb.Tooltip, "\x1b") || !strings.Contains(sb.Tooltip, "(max)") {
		t.Errorf("tooltip %q", sb.Tooltip)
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
