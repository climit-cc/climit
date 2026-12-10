// Copyright 2026 The CLImit Contributors
// SPDX-License-Identifier: Apache-2.0

package ys

import (
	"sync"

	_ "github.com/climit-cc/climit/internal/generated/commands"
	_ "github.com/climit-cc/climit/internal/generated/definition"
	_ "github.com/climit-cc/climit/internal/generated/dialogs"
	_ "github.com/climit-cc/climit/internal/generated/feedback"
	_ "github.com/climit-cc/climit/internal/generated/forms"
	_ "github.com/climit-cc/climit/internal/generated/input"
	_ "github.com/climit-cc/climit/internal/generated/layout"
	_ "github.com/climit-cc/climit/internal/generated/lifecycle"
	_ "github.com/climit-cc/climit/internal/generated/panels"
	_ "github.com/climit-cc/climit/internal/generated/panes"
	_ "github.com/climit-cc/climit/internal/generated/session"
	_ "github.com/climit-cc/climit/internal/generated/settings"
	_ "github.com/climit-cc/climit/internal/generated/transfer"
	_ "github.com/climit-cc/climit/internal/generated/view"
	ysruntime "github.com/gloathub/ys-v0-glj/runtime"
	"github.com/glojurelang/glojure/pkg/glj"
	"github.com/glojurelang/glojure/pkg/lang"
)

func Function(namespace, name string) func(...any) any {
	resolve := sync.OnceValue(func() lang.IFn {
		ysruntime.Load()
		glj.Var("clojure.core", "require").Invoke(lang.NewSymbol(namespace))
		return glj.Var(namespace, name)
	})
	return func(args ...any) any { return resolve().Invoke(args...) }
}

func Ints(items []int) *lang.Vector {
	values := make([]any, len(items))
	for i, value := range items {
		values[i] = value
	}
	return lang.NewVector(values...)
}

func Values(items []string) []any {
	values := make([]any, len(items))
	for i, v := range items {
		values[i] = v
	}
	return values
}
func Strings(items []string) *lang.Vector { return lang.NewVector(Values(items)...) }
func StringList(v any) []string {
	items := make([]string, lang.Count(v))
	for i := range items {
		items[i] = Item(v, i).(string)
	}
	return items
}

func Item(value any, index int) any {
	item, _ := lang.Nth(value, index)
	return item
}

func Int(value any) int { return int(lang.AsInt64(value)) }

// Map copies the string keys across the runtime boundary. Values retain
// their native types so the host codec can serialize nested settings.
func Map(fields map[string]any) lang.IPersistentMap {
	pairs := make([]any, 0, 2*len(fields))
	for key, value := range fields {
		pairs = append(pairs, key, value)
	}
	return lang.NewMap(pairs...)
}

func NativeMap(value any) map[string]any {
	fields := make(map[string]any, lang.Count(value))
	for entries := lang.Seq(value); entries != nil; entries = entries.Next() {
		entry := entries.First()
		fields[Item(entry, 0).(string)] = Item(entry, 1)
	}
	return fields
}

// IndexAction adapts a host operation on a numbered pane or output.
func IndexAction(fn func(int)) lang.IFn {
	return lang.NewFnFunc1(func(index any) any { fn(Int(index)); return nil })
}
