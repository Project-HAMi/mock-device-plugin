/*
Copyright 2026 The HAMi Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package mock

import (
	"sort"
	"strings"
	"testing"
	"time"
)

// set calls SetResource and returns the announced names, or "" if there were none.
func set(t *testing.T, l *MockLister, resources map[string]int) string {
	t.Helper()
	done := make(chan struct{})
	go func() {
		l.SetResource(resources)
		close(done)
	}()
	select {
	case names := <-l.ResUpdateChan:
		<-done
		sort.Strings(names)
		for _, name := range names {
			if l.pluginsMap[name] == nil {
				l.NewPlugin(name)
			}
		}
		return strings.Join(names, ",")
	case <-done:
		return ""
	case <-time.After(5 * time.Second):
		t.Fatal("SetResource blocked")
		return ""
	}
}

func TestSetResourceNameChanges(t *testing.T) {
	l := NewMockLister("huawei.com")
	if got := set(t, l, map[string]int{"memory": 0}); got != "" {
		t.Fatalf("announced %q without devices", got)
	}
	if got := set(t, l, map[string]int{"memory": 10}); got != "memory" {
		t.Fatalf("announced %q, want memory", got)
	}
	if got := set(t, l, map[string]int{"memory": 10, "core": 100}); got != "core,memory" {
		t.Fatalf("announced %q, want core,memory", got)
	}
	if got := l.pluginsMap["core"].GetCount(); got != 100 {
		t.Errorf("core = %d, want 100", got)
	}
	if got := set(t, l, map[string]int{"memory": 20}); got != "" {
		t.Errorf("announced %q again", got)
	}
	if core, mem := l.pluginsMap["core"].GetCount(), l.pluginsMap["memory"].GetCount(); core != 0 || mem != 20 {
		t.Errorf("core = %d, memory = %d, want 0 and 20", core, mem)
	}
}

func TestSetResourceSkipsEmptyName(t *testing.T) {
	l := NewMockLister("huawei.com")
	if got := set(t, l, map[string]int{"": 98304}); got != "" {
		t.Errorf("announced %q for an empty name", got)
	}
	if len(l.announced) != 0 {
		t.Errorf("announced = %v, want none", l.announced)
	}
}
