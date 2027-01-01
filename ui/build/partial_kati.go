// Copyright 2026 The Android Open Source Project
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package build

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// fullAnalysisOnlyGoals are goals that require the entire build graph across the tree.
var fullAnalysisOnlyGoals = map[string]bool{
	"all_modules":     true,
	"checkbuild":      true,
	"cts":             true,
	"device-tests":    true,
	"docs":            true,
	"everything":      true,
	"general-tests":   true,
	"gts":             true,
	"ravenwood-tests": true,
	"sdk":             true,
	"sts":             true,
	"tests":           true,
	"tvts":            true,
	"vts":             true,
	"win_sdk":         true,
}

// droidMappedGoals are Make / ROM / partition / packaging goals satisfied by
// Soong's `droid` partial-analysis sentinel plus Make host tools.
var droidMappedGoals = map[string]bool{
	"bacon":                        true,
	"bootimage":                    true,
	"bootimage_16k":                true,
	"bootimage_debug":              true,
	"bootimage_test_harness":       true,
	"cacheimage":                   true,
	"custom_images":                true,
	"dist":                         true,
	"droid":                        true,
	"droidcore":                    true,
	"dtbimage":                     true,
	"dtboimage":                    true,
	"dtimage":                      true,
	"fastbootpackage":              true,
	"initbootimage":                true,
	"installed-file-list":          true,
	"kernel":                       true,
	"nothing":                      true,
	"odm_dlkmimage":                true,
	"odmdlkmimage":                 true,
	"odmimage":                     true,
	"odnod":                        true,
	"oem_image":                    true,
	"onod":                         true,
	"otapackage":                   true,
	"otatools":                     true,
	"otatools-package":             true,
	"pnod":                         true,
	"productimage":                 true,
	"ramdisk":                      true,
	"recoveryimage":                true,
	"sdnod":                        true,
	"senod":                        true,
	"snod":                         true,
	"superimage":                   true,
	"superimage_dist":              true,
	"superimage_empty":             true,
	"supernod":                     true,
	"sync":                         true,
	"system_dlkmimage":             true,
	"systemdlkmimage":              true,
	"systemextimage":               true,
	"systemimage":                  true,
	"target-files-package":         true,
	"updatepackage":                true,
	"userdataimage":                true,
	"vbmetacustomimages":           true,
	"vbmetaimage":                  true,
	"vbmetanod":                    true,
	"vdnod":                        true,
	"vendor_dlkmimage":             true,
	"vendorbootimage":              true,
	"vendorbootimage_debug":        true,
	"vendorbootimage_test_harness": true,
	"vendordlkmimage":              true,
	"vendorimage":                  true,
	"vendorkernelbootimage":        true,
	"vendorramdisk":                true,
	"vnod":                         true,
}

// ignoredPartialGoals are build modifiers that don't represent a target module.
var ignoredPartialGoals = map[string]bool{
	"showcommands": true,
}

func isDroidMappedGoal(arg string) bool {
	if droidMappedGoals[arg] {
		return true
	}
	if strings.HasSuffix(arg, "image") && !strings.ContainsAny(arg, "/.:_") {
		return true
	}
	if (strings.HasSuffix(arg, "-nodeps") || strings.HasSuffix(arg, "-nod")) && !strings.ContainsAny(arg, "/.:") {
		return true
	}
	return false
}

// resolveAutoPartialAnalysisTargets maps CLI build arguments to Soong partial-analysis
// targets. It returns (nil, false) when full-tree analysis is required.
func resolveAutoPartialAnalysisTargets(args []string) ([]string, bool) {
	var targets []string
	seen := make(map[string]bool)
	add := func(t string) {
		if !seen[t] {
			seen[t] = true
			targets = append(targets, t)
		}
	}

	for _, arg := range args {
		if arg == "" || strings.HasPrefix(arg, "-") || strings.Contains(arg, "=") {
			continue
		}
		if ignoredPartialGoals[arg] {
			continue
		}
		if fullAnalysisOnlyGoals[arg] {
			return nil, false
		}
		if arg == "otatools-package" {
			// A host java_genrule, not just a Make alias for droid.
			add("droid")
			add(arg)
		} else if isDroidMappedGoal(arg) {
			add("droid")
		} else {
			add(arg)
		}
	}

	if len(targets) == 0 {
		return []string{"droid"}, true
	}
	return targets, true
}

var (
	hostExecRefRegex = regexp.MustCompile(`\$[\({](?:HOST_OUT_EXECUTABLES[\)}]|HOST_OUT[\)}]/bin)/([A-Za-z0-9_.-]+)`)
	localDepVarRegex = regexp.MustCompile(`^\s*LOCAL_(?:SHARED_LIBRARIES|STATIC_LIBRARIES|WHOLE_STATIC_LIBRARIES|HEADER_LIBRARIES|JAVA_LIBRARIES|STATIC_JAVA_LIBRARIES|REQUIRED_MODULES|HOST_REQUIRED_MODULES|TARGET_REQUIRED_MODULES)\s*[:+?]?=\s*(.*)$`)
	validModNameRe   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.@+-]*$`)
)

// discoverKatiPartialAnalysisTargets scans Make files belonging to the active device
// (TARGET_DEVICE_DIR, PRODUCT_SOONG_NAMESPACES, and vendor/*/build/tasks) to find
// host tools and Soong library/module dependencies referenced by legacy Make rules.
// Returned names are passed as mandatory partial-analysis targets (unknown names are
// safely ignored by Blueprint).
func discoverKatiPartialAnalysisTargets(config Config) []string {
	var scanDirs []string
	seenDirs := make(map[string]bool)
	addDir := func(d string) {
		d = filepath.Clean(strings.TrimSpace(d))
		if d == "" || d == "." || seenDirs[d] {
			return
		}
		if info, err := os.Stat(d); err == nil && info.IsDir() {
			seenDirs[d] = true
			scanDirs = append(scanDirs, d)
		}
	}

	addDir(config.TargetDeviceDir())
	for _, ns := range config.ProductSoongNamespaces() {
		addDir(ns)
	}
	if matches, err := filepath.Glob(filepath.Join("vendor", "*", "build", "tasks")); err == nil {
		for _, m := range matches {
			addDir(m)
		}
	}
	// Also scan legacy hardware/ and bootable/ Android.mk trees discovered by soong_finder
	// (e.g. hardware/broadcom/wlan/bcmdhd/halutil/Android.mk when BOARD_WLAN_DEVICE=bcmdhd)
	// so Kati's module-dependency check sees Soong variants referenced by those Make modules.
	if outDir := config.OutDir(); outDir != "" {
		if data, err := os.ReadFile(filepath.Join(outDir, ".module_paths", "Android.mk.list")); err == nil {
			for _, line := range strings.Split(string(data), "\n") {
				mk := filepath.Clean(strings.TrimSpace(line))
				if strings.HasPrefix(mk, "hardware"+string(filepath.Separator)) ||
					strings.HasPrefix(mk, "bootable"+string(filepath.Separator)) {
					addDir(filepath.Dir(mk))
				}
			}
		}
	}

	var mu sync.Mutex
	found := make(map[string]bool)

	scanMkFile := func(path string, localFound map[string]bool) {
		addToken := func(tok string) {
			tok = strings.TrimSpace(tok)
			tok = strings.TrimSuffix(tok, "$(HOST_EXECUTABLE_SUFFIX)")
			if tok == "" || strings.Contains(tok, "$") || strings.Contains(tok, "/") {
				return
			}
			if validModNameRe.MatchString(tok) {
				localFound[tok] = true
			}
		}
		data, err := os.ReadFile(path)
		if err != nil || len(data) > 2*1024*1024 {
			return
		}
		rawLines := strings.Split(string(data), "\n")
		var logicalLines []string
		var cur strings.Builder
		for _, line := range rawLines {
			trimmed := strings.TrimRight(line, "\r\t ")
			if strings.HasPrefix(strings.TrimSpace(trimmed), "#") {
				continue
			}
			if strings.HasSuffix(trimmed, "\\") {
				cur.WriteString(strings.TrimSuffix(trimmed, "\\"))
				cur.WriteByte(' ')
				continue
			}
			cur.WriteString(trimmed)
			logicalLines = append(logicalLines, cur.String())
			cur.Reset()
		}
		if cur.Len() > 0 {
			logicalLines = append(logicalLines, cur.String())
		}

		for _, line := range logicalLines {
			if idx := strings.IndexByte(line, '#'); idx >= 0 {
				line = line[:idx]
			}
			for _, m := range hostExecRefRegex.FindAllStringSubmatch(line, -1) {
				if len(m) > 1 {
					addToken(m[1])
				}
			}
			if m := localDepVarRegex.FindStringSubmatch(line); len(m) > 1 {
				for _, tok := range strings.Fields(m[1]) {
					addToken(tok)
				}
			}
		}
	}

	var wg sync.WaitGroup
	for _, root := range scanDirs {
		wg.Add(1)
		go func(root string) {
			defer wg.Done()
			localFound := make(map[string]bool)
			baseDepth := strings.Count(root, string(filepath.Separator))
			_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
				if err != nil {
					return nil
				}
				if d.IsDir() {
					name := d.Name()
					if name == ".git" || name == "out" || name == "prebuilts" {
						return filepath.SkipDir
					}
					if strings.Count(p, string(filepath.Separator))-baseDepth > 4 {
						return filepath.SkipDir
					}
					return nil
				}
				if strings.HasSuffix(d.Name(), ".mk") {
					scanMkFile(p, localFound)
				}
				return nil
			})
			if len(localFound) > 0 {
				mu.Lock()
				for k := range localFound {
					found[k] = true
				}
				mu.Unlock()
			}
		}(root)
	}
	wg.Wait()

	if len(found) == 0 {
		return nil
	}
	result := make([]string, 0, len(found))
	for k := range found {
		result = append(result, k)
	}
	sort.Strings(result)
	return result
}
