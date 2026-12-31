// Copyright (C) 2026 The Android Open Source Project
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

package fsgen

import (
	"slices"
	"testing"

	"android/soong/android"
)

func TestGetFromModuleName(t *testing.T) {
	m := &moduleToInstallationProps{
		baseModuleNameToPropsMap: make(map[string][]installationProperties),
		moduleToPropsMap:         make(map[string]installationProperties),
	}

	// Setup mock data for a fully qualified module
	fqName := "//device/google/cuttlefish:my_module"
	prop := installationProperties{
		Namespace: "device/google/cuttlefish",
	}
	m.moduleToPropsMap[fqName] = prop

	// 1. Test resolving via Fully Qualified Name (The buggy path)
	name, resProp, ok := m.GetFromModuleName(fqName)
	if !ok {
		t.Fatalf("Expected GetFromModuleName to succeed for fully qualified name %s", fqName)
	}
	if name != fqName {
		t.Errorf("Expected resolved name to be %s, got %s", fqName, name)
	}
	if resProp.Namespace != prop.Namespace {
		t.Errorf("Expected resolved namespace to be %s, got %s", prop.Namespace, resProp.Namespace)
	}

	// Setup mock data for base name mapping
	baseName := "my_module"
	m.baseModuleNameToPropsMap[baseName] = []installationProperties{prop}

	// 2. Test resolving via Base Name (The standard path)
	name, resProp, ok = m.GetFromModuleName(baseName)
	if !ok {
		t.Fatalf("Expected GetFromModuleName to succeed for base name %s", baseName)
	}
	if name != fqName {
		t.Errorf("Expected resolved name to be %s, got %s", fqName, name)
	}
	if resProp.Namespace != prop.Namespace {
		t.Errorf("Expected resolved namespace to be %s, got %s", prop.Namespace, resProp.Namespace)
	}
}

func TestKatiWifiTargets(t *testing.T) {
	for _, tc := range []struct {
		name, board, google string
		wantBcm, wantGoogle bool
	}{
		{"unset", "", "", false, false},
		{"qualcomm", "qcwcn", "true", false, false},
		{"synaptics", "synadhd", "", false, false},
		{"other", "bcmdhd-extra", "", false, false},
		{"broadcom", "bcmdhd", "", true, false},
		{"explicit false", "bcmdhd", "false", true, false},
		{"broadcom with wrapper", "bcmdhd", "true", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			vars := map[string]string{}
			if tc.board != "" {
				vars["board_wlan_device"] = tc.board
			}
			if tc.google != "" {
				vars["google_wifi_config_lib"] = tc.google
			}
			config := android.TestConfig(t.TempDir(), nil, "", nil)
			config.TestProductVariables.VendorVars = map[string]map[string]string{"wifi": vars}
			got := katiWifiTargets(config.VendorConfig("wifi"))
			var want []string
			if tc.wantBcm {
				want = []string{"libc", "libcrypto", "libcutils", "libnl", "libutils", "libwifi-hal", "libwifi-hal-bcm", "libwifi-system-iface"}
			}
			if tc.wantGoogle {
				want = append(want, "google_wifi_firmware_config_version_c_wrapper")
			}
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Fatalf("got %v, want %v", got, want)
			}
		})
	}
}
