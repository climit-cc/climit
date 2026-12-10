package profile

import (
	"reflect"
	"testing"

	"github.com/climit-cc/climit/internal/ys"
	"github.com/glojurelang/glojure/pkg/lang"
)

func TestTransferSettingsPreservesNativeValues(t *testing.T) {
	plugin := map[string]any{"csv": map[string]any{"columns": []any{"a", "b"}}}
	input := map[string]any{"enabled": false}
	selected := ys.Strings([]string{"enabled", "indent", "plugins"})
	got := ys.NativeMap(snapshotSettings(selected, ys.Map(input), plugin))
	want := map[string]any{"enabled": false, "indent": nil, "plugins": plugin}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("snapshot = %#v", got)
	}
	before := map[string]any{"indent": 2, "other": 7}
	copied := ys.NativeMap(copyFields(ys.Map(before), selected, ys.Map(got)))
	if !reflect.DeepEqual(copied, map[string]any{"enabled": false, "other": 7}) {
		t.Fatalf("copied fields = %#v", copied)
	}
	old := map[string]any{"csv": plugin["csv"], "other": 7}
	apis := lang.NewFnFunc0(func() any { return ys.Strings([]string{"csv"}) })
	native := lang.NewFnFunc1(func(v any) any { return ys.NativeMap(v) })
	merged := ys.NativeMap(mergeSettings(ys.Map(old), ys.Map(input),
		ys.Strings([]string{"enabled"}), selected, apis, native))
	want = map[string]any{"other": 7, "enabled": false, "plugins": plugin}
	if !reflect.DeepEqual(merged, want) {
		t.Fatalf("merged legacy settings = %#v", merged)
	}
}
