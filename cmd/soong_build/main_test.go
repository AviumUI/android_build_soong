package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"android/soong/android"
	"android/soong/shared"
)

func TestIncrementalValidInvalidation(t *testing.T) {
	origTop, origEnv, origVars := topDir, availableEnvFile, cmdlineArgs.SoongVariables
	defer func() {
		topDir = origTop
		availableEnvFile = origEnv
		cmdlineArgs.SoongVariables = origVars
	}()
	for _, tc := range []struct {
		name           string
		absolute, tool bool
	}{
		{"relative-product", false, false},
		{"absolute-product", true, false},
		{"relative-tool", false, true},
		{"absolute-tool", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			topDir = t.TempDir()
			out := "out"
			if tc.absolute {
				out = t.TempDir()
			}
			config := android.TestConfig(out, nil, "", nil)
			availableEnvFile = filepath.Join(out, "soong/soong.environment.available")
			cmdlineArgs.SoongVariables = filepath.Join(out, "soong/soong.prod.variables")
			tool := filepath.Join(config.HostToolDir(), "soong_build")
			cache := shared.JoinPath(topDir, out, "config.cache")
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			for _, p := range []string{availableEnvFile, cmdlineArgs.SoongVariables, tool} {
				f := shared.JoinPath(topDir, p)
				must(os.MkdirAll(filepath.Dir(f), 0755))
				must(os.WriteFile(f, []byte("initial"), 0644))
				when := time.Unix(1740000000, 0)
				must(os.Chtimes(f, when, when))
			}
			c, ok := incrementalValid(config, cache)
			if ok {
				t.Fatal("first run unexpectedly valid")
			}
			if c.ProductVariableFileTimestamp == 0 || c.SoongBuildFileTimestamp == 0 {
				t.Fatalf("expected non-zero timestamps, got product=%d tool=%d", c.ProductVariableFileTimestamp, c.SoongBuildFileTimestamp)
			}
			writeConfigCache(c, cache)
			if _, ok := incrementalValid(config, cache); !ok {
				t.Fatal("unchanged files must hit the cache")
			}
			changed := cmdlineArgs.SoongVariables
			if tc.tool {
				changed = tool
			}
			f := shared.JoinPath(topDir, changed)
			must(os.WriteFile(f, []byte("next"), 0644))
			when := time.Unix(1740000010, 0)
			must(os.Chtimes(f, when, when))
			now, ok := incrementalValid(config, cache)
			if ok {
				t.Fatalf("stale cached actions still eligible after %s changed (product=%d->%d tool=%d->%d)",
					changed, c.ProductVariableFileTimestamp, now.ProductVariableFileTimestamp,
					c.SoongBuildFileTimestamp, now.SoongBuildFileTimestamp)
			}
		})
	}
}
