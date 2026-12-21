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
	"testing"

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
			if size := (&dp.ListAndWatchResponse{Devices: devs}).Size(); size > 4<<20 {
				t.Errorf("message is %d bytes, kubelet accepts %d", size, 4<<20)
			}
		})
	}
}
