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

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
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

func TestConfigValuesReachTheDevices(t *testing.T) {
	path := filepath.Join(t.TempDir(), "device-config.yaml")
	data := `
nvidia: {resourceCountName: nvidia.com/gpu, resourceMemoryName: nvidia.com/gpumem, memoryFactor: 10}
hygon: {resourcePrefix: dcu, memoryFactor: 10}
vnpus:
  configs:
  - {commonWord: A, resourceName: huawei.com/A, resourceMemoryName: huawei.com/A-memory, memoryFactor: 10}
`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	config, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	InitDevicesWithConfig(config)
	defer func() { device.DevicesMap = nil }()
	card := `[{"id":"a","devmem":1000,"health":true}]`
	one := resource.MustParse("1")
	node := &corev1.Node{}
	node.Annotations = map[string]string{
		"hami.io/node-nvidia-register": card,
		"hami.io/node-register-A":      card,
		"hami.io/node-dcu-register":    "a,2,1000,100,Z100L,0,true,0,hami-core:",
	}
	node.Status.Capacity = corev1.ResourceList{"nvidia.com/gpu": one, "hygon.com/dcunum": one, "huawei.com/A": one}
	for name, memory := range map[string]string{"NVIDIA": "gpumem", "DCU": "dcumem", "A": "A-memory"} {
		if got := device.DevicesMap[name].GetResource(node)[memory]; got != 100 {
			t.Errorf("%s %s = %d, want 100", name, memory, got)
		}
	}
}

func TestLoadConfigReportsErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "device-config.yaml")
	if _, err := LoadConfig(path); err == nil {
		t.Error("no error for a missing file")
	}
	if err := os.WriteFile(path, []byte("nvidia:\n  memoryFactor: ten\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(path); err == nil {
		t.Error("no error for a broken file")
	}
}
