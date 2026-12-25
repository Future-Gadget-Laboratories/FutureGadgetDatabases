// Copyright 2021 The Cockroach Authors.
//
// Use of this software is governed by the Business Source License
// included in the file licenses/BSL.txt.
//
// As of the Change Date specified in that file, in accordance with
// the Business Source License, use of this software will be governed
// by the Apache License, Version 2.0, included in the file
// licenses/APL.txt.

package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cockroachdb/cockroach/pkg/testutils"
	"github.com/cockroachdb/cockroach/pkg/util/leaktest"
	"github.com/cockroachdb/cockroach/pkg/util/log"
	"github.com/stretchr/testify/require"
)

func TestExecutableNames(t *testing.T) {
	defer leaktest.AfterTest(t)()
	defer log.Scope(t).Close(t)
	defer func() { autoCompletePath = "" }()

	oldUse := cockroachCmd.Use
	defer func() { cockroachCmd.Use = oldUse }()
	oldArgs := os.Args
	defer func() { os.Args = oldArgs }()
	oldDir, err := os.Getwd()
	require.NoError(t, err)
	tempDir := t.TempDir()
	require.NoError(t, os.Chdir(tempDir))
	defer func() { require.NoError(t, os.Chdir(oldDir)) }()

	for _, tc := range []struct {
		binary string
		name   string
	}{{binary: "fgdb", name: "fgdb"}, {binary: "fgdb.exe", name: "fgdb"}, {binary: "cockroach", name: "cockroach"}, {binary: "cockroach-oss", name: "cockroach"}} {
		t.Run(tc.binary, func(t *testing.T) {
			os.Args = []string{tc.binary}
			name := executableCommandName()
			require.Equal(t, tc.name, name)
			cockroachCmd.Use = name + " [command] (flags)"
			usage := cockroachCmd.UsageString()
			require.Contains(t, usage, "Usage:\n  "+name+" [command] (flags)")
			require.Contains(t, versionCmd.UsageString(), name+" version")

			var completion bytes.Buffer
			require.NoError(t, cockroachCmd.GenBashCompletion(&completion))
			require.Contains(t, completion.String(), "__start_"+name)

			autoCompletePath = ""
			require.NoError(t, Run([]string{"gen", "autocomplete", "bash"}))
			require.FileExists(t, filepath.Join(tempDir, name+".bash"))
		})
	}
}

func TestGenMan(t *testing.T) {
	defer leaktest.AfterTest(t)()
	defer log.Scope(t).Close(t)

	// Generate man pages in a temp directory.
	manpath := t.TempDir()
	if err := Run([]string{"gen", "man", "--path=" + manpath}); err != nil {
		t.Fatal(err)
	}

	// Ensure we have a sane number of man pages.
	count := 0
	err := filepath.Walk(manpath, func(path string, info os.FileInfo, err error) error {
		if strings.HasSuffix(path, ".1") && !info.IsDir() {
			count++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if min := 20; count < min {
		t.Errorf("number of man pages (%d) < minimum (%d)", count, min)
	}
}

func TestGenAutocomplete(t *testing.T) {
	defer leaktest.AfterTest(t)()
	defer log.Scope(t).Close(t)

	// Get a unique path to which we can write our autocomplete files.
	acdir := t.TempDir()

	for _, tc := range []struct {
		shell  string
		expErr string
	}{
		{shell: ""},
		{shell: "bash"},
		{shell: "fish"},
		{shell: "zsh"},
		{shell: "bad", expErr: `invalid argument "bad" for "cockroach gen autocomplete"`},
	} {
		t.Run("shell="+tc.shell, func(t *testing.T) {
			const minsize = 1000
			acpath := filepath.Join(acdir, "output-"+tc.shell)

			args := []string{"gen", "autocomplete", "--out=" + acpath}
			if len(tc.shell) > 0 {
				args = append(args, tc.shell)
			}
			err := Run(args)
			if tc.expErr == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else {
				if !testutils.IsError(err, tc.expErr) {
					t.Fatalf("expected error %s, found %v", tc.expErr, err)
				}
				return
			}

			info, err := os.Stat(acpath)
			if err != nil {
				t.Fatal(err)
			}
			if size := info.Size(); size < minsize {
				t.Fatalf("autocomplete file size (%d) < minimum (%d)", size, minsize)
			}
		})
	}
}
