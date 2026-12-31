package fsgen

import (
	"android/soong/android"
	"android/soong/cc"
	"android/soong/java"
	"android/soong/phony"
	"slices"
	"testing"
)

func TestR4AdditionalEvents(t *testing.T) {
	for _, tc := range []struct{ label, root string }{
		{"full", ""}, {"partial", "droid"},
	} {
		t.Run(tc.label, func(t *testing.T) {
			result := android.GroupFixturePreparers(
				java.PrepareForTestWithJavaDefaultModules, android.PrepareForTestWithFilegroup, android.PrepareForTestWithNamespace, cc.PrepareForTestWithCcBuildComponents, android.PrepareForTestWithAllowMissingDependencies, prepareForTestWithFsgenBuildComponents, phony.PrepareForTestWithPhony, prepareMockRamdiksNodeList,
				android.PrepareForTestWithHostTools("merge-event-log-tags"),
				android.FixtureRegisterWithContext(func(c android.RegistrationContext) {
					c.RegisterParallelSingletonType("logtags", android.LogtagsSingleton).SupportsPartial().AddToolDeps("merge-event-log-tags")
				}),
				android.FixtureMergeMockFs(android.MockFS{
					"build/soong/fsgen/Android.bp":               []byte(`soong_filesystem_creator{name:"probe_creator"}`),
					"external/avb/test/data/testkey_rsa4096.pem": nil,
					"extra1.logtags":                             nil, "extra2.logtags": nil, "extra3.logtags": nil, "skip.logtags": nil, "orphan.logtags": nil, "skip.java": nil, "fg.logtags": nil, "nested.logtags": nil, "target.logtags": nil, "host.logtags": nil, "wide/Wide.logtags": nil, "os.logtags": nil, "native.logtags": nil, "src/dir/EventLogTags.logtags": nil, "defaults.logtags": nil,
				}),
				android.FixtureModifyConfig(func(c android.Config) {
					c.TestProductVariables.PartitionVarsForSoongMigrationOnlyDoNotUse.ProductPackagesSet = createProductPackagesSet([]string{"ordinary"})
				}),
				android.FixtureModifyContext(func(c *android.TestContext) { c.SetPartialAnalysisTargets(tc.root) }),
			).RunTestWithBp(t, `
 phony{name:"droid"}
 phony{name:"ordinary"}
 filegroup{name:"extra_group",device_common_srcs:["extra1.logtags"],device_first_srcs:["extra2.logtags"]}
 filegroup{name:"excluded",srcs:["skip.java","skip.logtags"],exclude_srcs:["skip.logtags"]}
 filegroup{name:"orphan",srcs:["orphan.logtags"]}
 java_library{name:"excluded_sample",srcs:[":excluded"],platform_apis:true}
 java_library{name:"extra_consumer",srcs:[":extra_group"],platform_apis:true}
 java_library_host{name:"host_target",target:{host:{srcs:["extra3.logtags"]}}}
 filegroup{name:"fg_logs",srcs:["fg.logtags"]}
 filegroup{name:"child",srcs:["nested.logtags"]}
 filegroup{name:"parent",srcs:[":child"]}
 java_library{name:"from_filegroup",srcs:[":fg_logs"],platform_apis:true}
 java_library{name:"from_nested",srcs:[":parent"],platform_apis:true}
 java_library{name:"from_os_block",target:{android:{srcs:["target.logtags"]}},platform_apis:true}
 java_library_host{name:"hostonly",srcs:["host.logtags"]}
 java_library{name:"wide_glob",srcs:["wide/*"],platform_apis:true}
 java_library{name:"from_select",srcs:select(os(),{"android":["os.logtags"],default:[]}),platform_apis:true}
 java_defaults{name:"tag_defaults",srcs:["defaults.logtags"]}
 java_library{name:"from_default",defaults:["tag_defaults"],platform_apis:true}
 java_library{name:"tv_tags",srcs:["src/**/*.logtags"],platform_apis:true}
 cc_binary{name:"native_sample",logtags:["native.logtags"]}
 java_library{name:"other",srcs:["unrelated.java"],platform_apis:true}
 `)

			tags := result.SingletonForTests(t, "logtags").Output(".intermediates/all-event-log-tags.txt")
			all := slices.Concat(tags.Inputs.Strings(), tags.Implicits.Strings())
			t.Logf("included: %v", all)
			if slices.Contains(all, "skip.logtags") || slices.Contains(all, "orphan.logtags") {
				t.Fatal("excluded or orphan source leaked")
			}
			for _, name := range []string{"extra1.logtags", "extra2.logtags", "extra3.logtags", "fg.logtags", "nested.logtags", "target.logtags", "host.logtags", "wide/Wide.logtags", "os.logtags", "native.logtags", "src/dir/EventLogTags.logtags", "defaults.logtags"} {
				t.Run(name, func(t *testing.T) {
					if !slices.Contains(all, name) {
						t.Errorf("log tag input %s missing from singleton", name)
					}
				})
			}
			if tc.root != "" {
				var seen bool
				result.TestContext.VisitAllModuleProxies(func(m android.ModuleProxy) {
					if m.Name() == "other" {
						seen = true
					}
				})
				if seen {
					t.Errorf("unrelated module was active")
				}
			}
		})
	}
}
