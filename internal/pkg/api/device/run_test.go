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
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
)

type stoppedDevice struct{ release chan struct{} }

func (stoppedDevice) CommonWord() string                                 { return "stopped" }
func (stoppedDevice) GetNodeDevices(*corev1.Node) ([]*DeviceInfo, error) { return nil, nil }
func (stoppedDevice) GetResource(*corev1.Node) map[string]int            { return nil }
func (d stoppedDevice) RunManager()                                      { <-d.release }

func TestRunManagersReturnsWhenManagersStop(t *testing.T) {
	t.Setenv("NODE_NAME", "node")
	a, b := make(chan struct{}), make(chan struct{})
	DevicesMap = map[string]Devices{"a": stoppedDevice{a}, "b": stoppedDevice{b}}
	defer func() { DevicesMap = nil }()
	done := make(chan error, 1)
	go func() { done <- RunManagers() }()
	close(a)
	select {
	case err := <-done:
		t.Fatalf("RunManagers returned %v while a manager was running", err)
	case <-time.After(100 * time.Millisecond):
	}
	close(b)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("RunManagers did not return")
	}
}

func TestRunManagersNeedsNodeName(t *testing.T) {
	t.Setenv("NODE_NAME", "")
	if err := RunManagers(); err == nil {
		t.Error("no error without NODE_NAME")
	}
}
