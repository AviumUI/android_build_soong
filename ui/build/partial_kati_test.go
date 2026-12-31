package build

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestResolveAutoPartialAnalysisTargets(t *testing.T) {
	cases := []struct {
		name   string
		args   []string
		want   []string
		wantOk bool
	}{
		{"empty defaults to droid", nil, []string{"droid"}, true},
		{"bacon maps to droid", []string{"bacon"}, []string{"droid"}, true},
		{"otapackage and systemimage map to droid", []string{"otapackage", "systemimage", "dtboimage"}, []string{"droid"}, true},
		{"single module preserved", []string{"Settings", "SystemUI"}, []string{"Settings", "SystemUI"}, true},
		{"mixed image and module", []string{"bacon", "Settings", "showcommands", "-j8", "WITH_GMS=false"}, []string{"droid", "Settings"}, true},
		{"checkbuild disables partial", []string{"checkbuild"}, nil, false},
		{"cts disables partial", []string{"cts"}, nil, false},
		{"underscore and nodeps partition images map to droid", []string{"vendor_dlkmimage", "odm_dlkmimage", "system_dlkmimage", "systemimage-nodeps", "bootimage-nodeps", "senod", "superimage_dist", "dtimage"}, []string{"droid"}, true},
		{"host tool ending in _image stays module", []string{"build_image", "build_super_image"}, []string{"build_image", "build_super_image"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := resolveAutoPartialAnalysisTargets(tc.args)
			if ok != tc.wantOk || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("resolveAutoPartialAnalysisTargets(%v) = (%v, %v), want (%v, %v)", tc.args, got, ok, tc.want, tc.wantOk)
			}
		})
	}
}

func TestDiscoverKatiPartialAnalysisTargets(t *testing.T) {
	tmp := t.TempDir()
	devDir := filepath.Join(tmp, "device", "oem", "foo")
	if err := os.MkdirAll(devDir, 0o755); err != nil {
		t.Fatal(err)
	}
	mk := `
# comment with LOCAL_SHARED_LIBRARIES := ignored_lib
MKDTBOIMG := $(HOST_OUT_EXECUTABLES)/mkdtboimg$(HOST_EXECUTABLE_SUFFIX)
CUSTOM := $(HOST_OUT)/bin/my_custom_tool
BRACED := ${HOST_OUT_EXECUTABLES}/my_braced_tool
LOCAL_SHARED_LIBRARIES := \
    libfoo_hal \
    $(DYNAMIC_VAR) \
    libbar_ext
LOCAL_REQUIRED_MODULES += my_firmware_cfg # trailing comment must not match art
`
	if err := os.WriteFile(filepath.Join(devDir, "Android.mk"), []byte(mk), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := Config{&configImpl{
		targetDeviceDir: devDir,
	}}
	got := discoverKatiPartialAnalysisTargets(cfg)
	want := []string{"libbar_ext", "libfoo_hal", "mkdtboimg", "my_braced_tool", "my_custom_tool", "my_firmware_cfg"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("discoverKatiPartialAnalysisTargets() = %v, want %v", got, want)
	}
}

func TestNinjaBuildDir(t *testing.T) {
	env := Environment{environ: []string{
		"OUT_DIR=out",
		"TARGET_PRODUCT=avium_gsi_arm64",
		"TARGET_BUILD_VARIANT=userdebug",
	}}
	n2Cfg := Config{&configImpl{
		environ:      &env,
		ninjaCommand: NINJA_N2,
	}}
	wantN2 := filepath.Join("out", "n2", "avium_gsi_arm64-userdebug")
	if got := n2Cfg.NinjaBuildDir(); got != wantN2 {
		t.Fatalf("NinjaBuildDir() for n2 = %q, want %q", got, wantN2)
	}

	ninjaCfg := Config{&configImpl{
		environ:      &env,
		ninjaCommand: NINJA_NINJA,
	}}
	if got := ninjaCfg.NinjaBuildDir(); got != "out" {
		t.Fatalf("NinjaBuildDir() for ninja = %q, want %q", got, "out")
	}

	emptyEnv := Environment{environ: []string{"OUT_DIR=out"}}
	noProdCfg := Config{&configImpl{
		environ:      &emptyEnv,
		ninjaCommand: NINJA_N2,
	}}
	if got := noProdCfg.NinjaBuildDir(); got != "out" {
		t.Fatalf("NinjaBuildDir() without product = %q, want %q", got, "out")
	}
}

func TestPartialAnalysisPaths(t *testing.T) {
	env := Environment{environ: []string{
		"OUT_DIR=out",
		"TARGET_PRODUCT=lineage_mondrian",
		"TARGET_BUILD_VARIANT=userdebug",
	}}
	cfg := Config{&configImpl{environ: &env}}
	wantDir := filepath.Join("out", "soong", "partial_analysis", "lineage_mondrian-userdebug")
	if got := cfg.PartialAnalysisRequestedModulesFromFile(); got != filepath.Join(wantDir, "partial_analysis_requested_modules.txt") {
		t.Fatalf("PartialAnalysisRequestedModulesFromFile() = %q, want under %q", got, wantDir)
	}
	if got := cfg.PartialAnalysisAvailableModulesFromFile(); got != filepath.Join(wantDir, "partial_analysis_available_modules.txt") {
		t.Fatalf("PartialAnalysisAvailableModulesFromFile() = %q, want under %q", got, wantDir)
	}
	if got := cfg.PartialAnalysisTimestamp(); got != filepath.Join(wantDir, "partial_analysis_timestamp.txt") {
		t.Fatalf("PartialAnalysisTimestamp() = %q, want under %q", got, wantDir)
	}

	emptyEnv := Environment{environ: []string{"OUT_DIR=out"}}
	noProdCfg := Config{&configImpl{environ: &emptyEnv}}
	if got := noProdCfg.PartialAnalysisTimestamp(); got != filepath.Join("out", "partial_analysis_timestamp.txt") {
		t.Fatalf("PartialAnalysisTimestamp() without product = %q, want %q", got, filepath.Join("out", "partial_analysis_timestamp.txt"))
	}
}

func TestPartialAnalysisLateProductConfig(t *testing.T) {
	cases := []struct {
		name         string
		initProd     string
		initVariant  string
		finalProd    string
		finalVariant string
	}{
		{"late variant default", "prod", "", "prod", "eng"},
		{"late product and variant", "", "", "aosp_arm64", "eng"},
		{"changed product", "prod_a", "user", "prod_b", "user"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := Environment{environ: []string{"OUT_DIR=out"}}
			if tc.initProd != "" {
				env.Set("TARGET_PRODUCT", tc.initProd)
			}
			if tc.initVariant != "" {
				env.Set("TARGET_BUILD_VARIANT", tc.initVariant)
			}
			cfg := Config{&configImpl{
				environ:             &env,
				autoPartialAnalysis: true,
			}}
			// Simulate runMakeProductConfig filling in / updating product and variant.
			cfg.Environment().Set("TARGET_PRODUCT", tc.finalProd)
			cfg.Environment().Set("TARGET_BUILD_VARIANT", tc.finalVariant)

			wantDir := filepath.Join("out", "soong", "partial_analysis", tc.finalProd+"-"+tc.finalVariant)
			if got := filepath.Dir(cfg.partialAnalysisRequestFile()); got != wantDir {
				t.Fatalf("partialAnalysisRequestFile dir = %q, want %q", got, wantDir)
			}
			if got := filepath.Dir(cfg.PartialAnalysisAvailableModulesFromFile()); got != wantDir {
				t.Fatalf("PartialAnalysisAvailableModulesFromFile dir = %q, want %q", got, wantDir)
			}
			if got := filepath.Dir(cfg.PartialAnalysisTimestamp()); got != wantDir {
				t.Fatalf("PartialAnalysisTimestamp dir = %q, want %q", got, wantDir)
			}
		})
	}
}
