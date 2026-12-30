// Copyright 2026 Future Gadget Laboratories.
//
// Licensed under the Apache License, Version 2.0. See licenses/APL.txt.

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestLoadCopyRefused checks the refusal on the real command path. --url
// points at a listener that must never be dialed, and --src does not exist,
// so the refusal has to come before the backup or the target is opened.
func TestLoadCopyRefused(t *testing.T) {
	ln := mustListen(t, "127.0.0.1:0")
	defer ln.Close()
	dialed := make(chan struct{}, 1)
	go func() {
		if conn, err := ln.Accept(); err == nil {
			_ = conn.Close()
			dialed <- struct{}{}
		}
	}()
	base := []string{
		"--url", "postgresql://root@" + ln.Addr().String() + "/defaultdb?sslmode=disable",
		"--src", filepath.Join(t.TempDir(), "missing", "latest"), "--load=copy",
	}
	for _, tc := range []struct {
		name  string
		extra []string
	}{
		{name: "plain"},
		{name: "swap", extra: []string{"--force"}},
		{name: "in_place", extra: []string{"--force=in-place"}},
		{name: "plan", extra: []string{"--plan"}},
		{name: "plan_json", extra: []string{"--plan", "--json"}},
		{name: "implicit_s3_auth", extra: []string{"--s3-import-auth=implicit"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := capturePlan(t, append(append([]string{}, base...), tc.extra...))
			if code != 2 {
				t.Fatalf("exit %d, want 2\n%s", code, stderr)
			}
			if missingAny(stderr, "--load=copy is refused", "BYTES", "STRING COLLATE", "25P02", "--load=import", "supported loader") {
				t.Fatalf("refusal text:\n%s", stderr)
			}
			if tc.name == "plan_json" {
				assertRefusalJSON(t, stdout)
			}
		})
	}
	select {
	case <-dialed:
		t.Fatal("the refused restore connected to the target")
	case <-time.After(50 * time.Millisecond):
	}
}

func assertRefusalJSON(t *testing.T, stdout string) {
	t.Helper()
	var res RestoreResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("json: %v\n%s", err, stdout)
	}
	if res.OK || res.Plan != nil || !strings.Contains(res.Error, "STRING COLLATE") {
		t.Fatalf("result = %+v", res)
	}
}

func TestNormalizeLoadMode(t *testing.T) {
	if _, err := normalizeRestoreOptions(RestoreOptions{Load: "copy"}); !errors.Is(err, errCopyLoadRefused) {
		t.Fatalf("copy = %v", err)
	}
	if _, err := normalizeRestoreOptions(RestoreOptions{Load: "bogus"}); err == nil || errors.Is(err, errCopyLoadRefused) {
		t.Fatalf("bogus = %v", err)
	}
	opt, err := normalizeRestoreOptions(RestoreOptions{})
	if err != nil || opt.Load != "import" {
		t.Fatalf("default load = %q, %v", opt.Load, err)
	}
}

func arrayManifest(casts ...string) Manifest {
	table := TableEntry{Database: "app", Schema: "public", Name: "t", RowCount: 1}
	for i := range casts {
		table.Columns = append(table.Columns, string(rune('a'+i)))
	}
	table.ArraySQL = casts
	return Manifest{FormatVersion: formatVersion, Databases: []string{"app"}, Tables: []TableEntry{table}}
}

func TestOldArrayCastWarnings(t *testing.T) {
	old := arrayManifest("", "CHAR[]", "bit[]", "VARCHAR[]", "VARBIT[]", "DECIMAL[]", "TIMESTAMP[]", "text[]")
	got := oldArrayCastWarnings(old, nil)
	if len(got) != 2 {
		t.Fatalf("pre-fix warnings = %q", got)
	}
	if missingAny(got[0], "app.public.t column b", "CHAR[]", "one character", "new backup") {
		t.Fatalf("CHAR warning = %s", got[0])
	}
	if missingAny(got[1], "app.public.t column c", "bit[]", "rejects") {
		t.Fatalf("BIT warning = %s", got[1])
	}
	fixed := arrayManifest("", "CHAR(5)[]", "CHAR(1)[]", "bit(3)[]", "bit(1)[]", "VARCHAR(4)[]", "VARCHAR[]", "DECIMAL(6,2)[]", "text[]")
	if got := oldArrayCastWarnings(fixed, nil); len(got) != 0 {
		t.Fatalf("post-fix warnings = %q", got)
	}
	if got := oldArrayCastWarnings(old, map[string]bool{"other": true}); len(got) != 0 {
		t.Fatalf("unselected database warnings = %q", got)
	}
	old.Tables[0].RowCount = 0
	if got := oldArrayCastWarnings(old, nil); len(got) != 0 {
		t.Fatalf("empty table warnings = %q", got)
	}
}

// TestFixedCastsAreNotFlagged ties the check to what backup writes. Width 1
// is explicit in format_type, so CHAR[] and BIT[] columns are not reported.
func TestFixedCastsAreNotFlagged(t *testing.T) {
	for _, tc := range []struct{ typname, formatted, withMod string }{
		{"_bpchar", "character[]", "character(1)[]"},
		{"_bpchar", "character[]", "character(5)[]"},
		{"_bit", "bit[]", "bit(1)[]"},
		{"_bit", "bit[]", "bit(3)[]"},
	} {
		cast, err := arrayCastSQL(tc.typname, tc.formatted, tc.withMod)
		if err != nil || bareCastEffect(cast) != "" {
			t.Errorf("%s: cast %q, %v is flagged", tc.withMod, cast, err)
		}
	}
}

// TestVerifyAndRestoreReportOldArrayCasts runs both commands on a small backup
// directory. The restore stops when it connects to a closed port, after the
// warning is already printed.
func TestVerifyAndRestoreReportOldArrayCasts(t *testing.T) {
	for _, tc := range []struct {
		name, cast string
		want       bool
	}{
		{"before_fix", "CHAR[]", true},
		{"after_fix", "CHAR(5)[]", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := writeArrayBackup(t, tc.cast)
			checkVerifyOldCasts(t, src, tc.want)
			checkRestoreOldCasts(t, src, tc.want)
		})
	}
}

// checkVerifyOldCasts checks the warning from runVerify, the human verify
// output, and verify --json.
func checkVerifyOldCasts(t *testing.T, src string, want bool) {
	t.Helper()
	loc, err := parseLocation(src, "", "", "", "", "auto")
	if err != nil {
		t.Fatal(err)
	}
	res, err := runVerify(context.Background(), loc, loc.String())
	if err != nil || !res.OK || (len(res.Warnings) == 1) != want {
		t.Fatalf("verify = %+v, %v", res, err)
	}
	stdout := captureStdout(t, func() {
		if code := cmdVerify([]string{"--src", src}); code != 0 {
			t.Errorf("verify exit %d", code)
		}
	})
	if strings.Contains(stdout, "warning: app.public.t column c") != want {
		t.Fatalf("verify output:\n%s", stdout)
	}
	checkVerifyJSON(t, src, want)
}

// checkVerifyJSON checks verify --json, which carries the warning under
// "warnings".
func checkVerifyJSON(t *testing.T, src string, want bool) {
	t.Helper()
	stdout := captureStdout(t, func() {
		if code := cmdVerify([]string{"--src", src, "--json"}); code != 0 {
			t.Errorf("verify --json exit %d", code)
		}
	})
	var verifyJSON VerifyResult
	if err := json.Unmarshal([]byte(stdout), &verifyJSON); err != nil {
		t.Fatalf("verify --json: %v\n%s", err, stdout)
	}
	if !verifyJSON.OK || hasOldCastWarning(jsonWarnings(t, stdout)) != want {
		t.Fatalf("verify --json = %+v\n%s", verifyJSON, stdout)
	}
}

// checkRestoreOldCasts runs each restore form on the backup. Each form logs
// the warning to stderr before the connection fails. A closed port makes every
// form exit 1.
func checkRestoreOldCasts(t *testing.T, src string, want bool) {
	t.Helper()
	for _, mode := range []struct {
		name    string
		extra   []string
		jsonOut bool
	}{
		{name: "restore"},
		{name: "restore_json", extra: []string{"--json"}, jsonOut: true},
		{name: "plan", extra: []string{"--plan"}},
		{name: "plan_json", extra: []string{"--plan", "--json"}, jsonOut: true},
	} {
		t.Run(mode.name, func(t *testing.T) {
			checkRestoreForm(t, src, mode.extra, mode.jsonOut, want)
		})
	}
}

// checkRestoreForm runs one restore form against a closed port and checks the
// stderr warning. For JSON forms it also checks "warnings" in the failed result.
func checkRestoreForm(t *testing.T, src string, extra []string, jsonOut, want bool) {
	t.Helper()
	args := append([]string{"--url", closedURL(t), "--src", src}, extra...)
	code, stdout, stderr := capturePlan(t, args)
	if code != 1 {
		t.Fatalf("exit %d, want 1\n%s", code, stderr)
	}
	if strings.Contains(stderr, "warning: app.public.t column c") != want {
		t.Fatalf("stderr:\n%s", stderr)
	}
	if !jsonOut {
		return
	}
	var res RestoreResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("json: %v\n%s", err, stdout)
	}
	if res.OK || hasOldCastWarning(jsonWarnings(t, stdout)) != want {
		t.Fatalf("result = %+v\n%s", res, stdout)
	}
}

// jsonWarnings returns the "warnings" array of a JSON object. It reads the raw
// key, so a renamed JSON tag leaves the list empty and the callers fail.
func jsonWarnings(t *testing.T, body string) []string {
	t.Helper()
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body), &obj); err != nil {
		t.Fatalf("json object: %v\n%s", err, body)
	}
	var warnings []string
	if raw, ok := obj["warnings"]; ok {
		if err := json.Unmarshal(raw, &warnings); err != nil {
			t.Fatalf("warnings: %v\n%s", err, body)
		}
	}
	return warnings
}

// hasOldCastWarning reports whether warnings name the app.public.t column c
// that writeArrayBackup gives a CHAR[] cast.
func hasOldCastWarning(warnings []string) bool {
	for _, w := range warnings {
		if strings.Contains(w, "app.public.t column c") {
			return true
		}
	}
	return false
}

func closedURL(t *testing.T) string {
	t.Helper()
	return "postgresql://root@" + reserveLoopback(t) + "/defaultdb?sslmode=disable&connect_timeout=2"
}

func writeArrayBackup(t *testing.T, cast string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "20261015T143012.000Z-a1b2c3d4")
	digest := func(path, body string, rows int64) FileDigest {
		full := filepath.Join(dir, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256([]byte(body))
		return FileDigest{Path: path, SHA256: hex.EncodeToString(sum[:]), Bytes: int64(len(body)), RowCount: rows}
	}
	manifest := Manifest{
		FormatVersion: formatVersion, Compression: "none", DataFormat: "pgcopy", Databases: []string{"app"},
		ObjectsFile: digest("objects.json", `{"format_version":1}`, 0),
		Tables: []TableEntry{{
			Database: "app", Schema: "public", Name: "t", Columns: []string{"id", "c"},
			ArraySQL: []string{"", cast}, RowCount: 1,
			Files: []FileDigest{digest("data/app/public/t.pgcopy", "1\tARRAY['abcde']::"+cast+"\n", 1)},
		}},
	}
	body, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	digest("manifest.json", string(body), 0)
	return dir
}
