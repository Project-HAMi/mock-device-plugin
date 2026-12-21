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

package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Project-HAMi/mock-device-plugin/internal/pkg/api/device"
)

func TestInitDevicesFromConfig(t *testing.T) {
	for name, vnpus := range map[string]string{
		"flat list": "vnpus:\n- commonWord: Ascend910B4\n",
		"nested":    "vnpus:\n  hamiVnpuMode: template\n  configs:\n  - commonWord: Ascend910B4\n",
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "device-config.yaml")
			data := "nvidia:\n  resourceCountName: nvidia.com/gpu\nhygon:\n  resourcePrefix: hcu\nunknown: {}\n" + vnpus
			if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
			config, err := LoadConfig(path)
			if err != nil {
				t.Fatal(err)
			}
			if got := config.NvidiaConfig.ResourceCountName; got != "nvidia.com/gpu" {
				t.Errorf("nvidia count name = %q", got)
			}
			InitDevicesWithConfig(config)
			defer func() { device.DevicesMap = nil }()
			for _, want := range []string{"NVIDIA", "DCU", "Ascend910B4"} {
				if device.DevicesMap[want] == nil {
					t.Errorf("%s missing in %v", want, device.DevicesMap)
				}
			}
		})
	}
}
