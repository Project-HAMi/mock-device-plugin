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
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	dp "k8s.io/kubelet/pkg/apis/deviceplugin/v1beta1"
)

func TestMockDevicesFitInKubeletMessage(t *testing.T) {
	for _, tt := range []struct {
		name    string
		count   int
		wantMin int
		wantMax int
	}{
		{"negative", -5, 0, 0},
		{"small", 10, 10, 10},
		{"2 x 80 GB", 163840, 100000, 163839},
	} {
		t.Run(tt.name, func(t *testing.T) {
			devs := mockDevices("gpumem", tt.count)
			if len(devs) < tt.wantMin || len(devs) > tt.wantMax {
				t.Errorf("got %d devices, want %d to %d", len(devs), tt.wantMin, tt.wantMax)
			}
			if size := proto.Size(&dp.ListAndWatchResponse{Devices: devs}); size > 4<<20 {
				t.Errorf("message is %d bytes, kubelet accepts %d", size, 4<<20)
			}
		})
	}
}

func TestListAndWatchSendsOnlyChanges(t *testing.T) {
	old := watchInterval
	watchInterval = 5 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	stream := &watchStream{ctx: ctx, sent: make(chan struct{}, 100)}
	p := &MockPlugin{ManagedResource: "gpumem"}
	done := make(chan struct{})
	go func() {
		_ = p.ListAndWatch(&dp.Empty{}, stream)
		close(done)
	}()
	defer func() {
		cancel()
		<-done
		watchInterval = old
	}()
	wantOne := func(when string) {
		t.Helper()
		select {
		case <-stream.sent:
		case <-time.After(10 * time.Second):
			t.Fatalf("no list %s", when)
		}
		time.Sleep(100 * time.Millisecond)
		if got := len(stream.sent); got != 0 {
			t.Fatalf("%d extra lists %s", got, when)
		}
	}
	wantOne("at the start")
	p.SetCount(5)
	wantOne("after a change")
}

func TestDevicesAreUniqueAndHealthy(t *testing.T) {
	ids := map[string]bool{}
	for _, dev := range mockDevices("gpumem", 100) {
		if dev.Health != dp.Healthy {
			t.Fatalf("%s is %s", dev.ID, dev.Health)
		}
		ids[dev.ID] = true
	}
	if len(ids) != 100 {
		t.Errorf("%d different ids, want 100", len(ids))
	}
}

func TestAllocateAnswersEveryContainer(t *testing.T) {
	response, err := (&MockPlugin{}).Allocate(context.Background(), &dp.AllocateRequest{
		ContainerRequests: []*dp.ContainerAllocateRequest{{}, {}},
	})
	if err != nil || len(response.ContainerResponses) != 2 {
		t.Errorf("got %v, %v, want 2 responses", response, err)
	}
}
