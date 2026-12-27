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

func TestIsN2DepfilePathError(t *testing.T) {
	cases := []struct {
		line string
		want bool
	}{
		{
			line: "n2: error: out/soong/build.ninja:116750: used generated file out/soong/.intermediates/art/libartservice/service/service-art.stubs.source.system_server/android_common/meta_lic, but has no dependency path to it",
			want: true,
		},
		{
			line: "n2: error: out/soong/build.ninja:123: used generated file out/soong/.intermediates/art/compiler/libartd-compiler/linux_glibc_x86_64/meta_lic, but has no dependency path to it",
			want: true,
		},
		{
			line: "clang++: error: linker command failed with exit code 1",
			want: false,
		},
		{
			line: "n2: error: missing input file foo.c",
			want: false,
		},
	}
	for _, tc := range cases {
		if got := isN2DepfilePathError(tc.line); got != tc.want {
			t.Errorf("isN2DepfilePathError(%q) = %v, want %v", tc.line, got, tc.want)
		}
	}
}
