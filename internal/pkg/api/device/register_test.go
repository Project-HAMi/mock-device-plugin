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

package device

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Project-HAMi/mock-device-plugin/internal/pkg/mock"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/klog/v2"
)

type namedDevice struct{ stoppedDevice }

func (namedDevice) GetResource(n *corev1.Node) map[string]int { return map[string]int{n.Name: 1} }

func TestRegisterReadsItsNode(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/nodes/node-a" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"kind":"Node","apiVersion":"v1","metadata":{"name":"node-a"}}`))
	}))
	defer api.Close()
	kubeconfig := filepath.Join(t.TempDir(), "config")
	data := "apiVersion: v1\nkind: Config\ncurrent-context: c\ncontexts: [{name: c, context: {cluster: c}}]\nclusters: [{name: c, cluster: {server: \"" + api.URL + "\"}}]\n"
	if err := os.WriteFile(kubeconfig, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KUBECONFIG", kubeconfig)
	t.Setenv("NODE_NAME", "node-a")
	lister := mock.NewMockLister("example.com")
	go Register(lister, namedDevice{})
	select {
	case names := <-lister.ResUpdateChan:
		if len(names) != 1 || names[0] != "node-a" {
			t.Errorf("announced %v", names)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("nothing announced")
	}

	out := &logs{lines: make(chan string, 100)}
	klog.LogToStderr(false)
	klog.SetOutput(out)
	defer func() {
		klog.SetOutput(io.Discard)
		klog.LogToStderr(true)
	}()
	t.Setenv("NODE_NAME", "node-b") // the API server answers 404
	asked := make(chan struct{}, 1)
	go Register(lister, spyDevice{asked: asked})
	for deadline := time.After(10 * time.Second); ; {
		select {
		case line := <-out.lines:
			if !strings.Contains(line, "Get node error: ") {
				continue
			}
			select {
			case <-asked:
				t.Error("resources were computed without a node")
			case <-time.After(500 * time.Millisecond):
			}
			return
		case <-asked:
			t.Fatal("resources were computed without a node")
		case <-deadline:
			t.Fatal("API error not logged")
		}
	}
}

type logs struct{ lines chan string }

func (l *logs) Write(p []byte) (int, error) {
	select {
	case l.lines <- string(p):
	default:
	}
	return len(p), nil
}

type spyDevice struct {
	stoppedDevice
	asked chan struct{}
}

func (d spyDevice) GetResource(*corev1.Node) map[string]int {
	d.asked <- struct{}{}
	return nil
}
