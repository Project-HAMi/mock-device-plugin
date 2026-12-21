/*
Copyright 2025 The HAMi Authors.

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

package hygon

import (
	"testing"

	"github.com/Project-HAMi/mock-device-plugin/internal/pkg/api/device"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestDCUDevices_GetResource(t *testing.T) {

	config := HygonConfig{
		ResourceCountName:  "hygon.com/dcunum",
		ResourceMemoryName: "hygon.com/dcumem",
		ResourceCoreName:   "hygon.com/dcucores",
	}

	t.Run("WithValidAnnotation", func(t *testing.T) {
		dev := InitDCUDevice(config)

		node := corev1.Node{
			ObjectMeta: metav1.ObjectMeta{
				Name: "test-node-1",
				Annotations: map[string]string{
					RegisterAnnos: "DCU-TR3A380008110601,4,65520,100,DCU-K100_AI,0,true,2,hami:DCU-TPYX300018090901,4,65520,100,DCU-K100_AI,0,true,3,hami:DCU-TPYX300009040801,4,65520,100,DCU-K100_AI,0,true,4,hami:DCU-TR3A380013080301,4,65520,100,DCU-K100_AI,0,true,5,hami:DCU-TPYX300003040301,4,65520,100,DCU-K100_AI,0,true,0,hami:DCU-TPYX360008060301,4,65520,100,DCU-K100_AI,0,true,1,hami:",
				},
			},
			Status: corev1.NodeStatus{
				Capacity: corev1.ResourceList{
					corev1.ResourceName(config.ResourceCountName): resource.MustParse("4"),
				},
			},
		}

		result := dev.GetResource(&node)
		resourceName := device.GetResourceName(config.ResourceMemoryName)

		expectedTotalMemory := 65520 * 6

		if result[resourceName] != expectedTotalMemory {
			t.Errorf("Expected total memory %d, got %d", expectedTotalMemory, result[resourceName])
		}

		// cores are summed from per-card devcore (6 cards x 100)
		coreName := device.GetResourceName(config.ResourceCoreName)
		expectedTotalCores := 100 * 6
		if result[coreName] != expectedTotalCores {
			t.Errorf("Expected total cores %d, got %d", expectedTotalCores, result[coreName])
		}
	})

	t.Run("WithoutResourceCoreName", func(t *testing.T) {
		// When resourceCoreName is not configured, only memory is registered.
		cfg := HygonConfig{
			ResourceCountName:  "hygon.com/dcunum",
			ResourceMemoryName: "hygon.com/dcumem",
		}
		dev := InitDCUDevice(cfg)
		node := corev1.Node{
			ObjectMeta: metav1.ObjectMeta{
				Name: "test-node-2",
				Annotations: map[string]string{
					RegisterAnnos: "DCU-A,4,65520,100,DCU-K100_AI,0,true,0,hami:",
				},
			},
			Status: corev1.NodeStatus{
				Capacity: corev1.ResourceList{
					corev1.ResourceName(cfg.ResourceCountName): resource.MustParse("4"),
				},
			},
		}
		result := dev.GetResource(&node)
		if _, ok := result["dcucores"]; ok {
			t.Errorf("did not expect a core resource key, got map %v", result)
		}
		if result[device.GetResourceName(cfg.ResourceMemoryName)] != 65520 {
			t.Errorf("expected memory 65520, got %d", result[device.GetResourceName(cfg.ResourceMemoryName)])
		}
	})
}

func TestDCUDevices_RegisterAnnotationFollowsPrefix(t *testing.T) {
	tests := []struct {
		name   string
		config HygonConfig
		anno   string
	}{
		{"current HAMi default", HygonConfig{ResourcePrefix: "hcu", ResourceCountName: "hygon.com/hcunum", ResourceMemoryName: "hygon.com/hcumem", ResourceCoreName: "hygon.com/hcucores"}, "hami.io/node-hcu-register"},
		{"dcu prefix", HygonConfig{ResourcePrefix: "dcu", ResourceCountName: "hygon.com/dcunum", ResourceMemoryName: "hygon.com/dcumem", ResourceCoreName: "hygon.com/dcucores"}, "hami.io/node-dcu-register"},
		{"custom names keep the prefix annotation", HygonConfig{ResourcePrefix: "hcu", ResourceCountName: "hygon.com/dcunum", ResourceMemoryName: "hygon.com/dcumem", ResourceCoreName: "hygon.com/dcucores"}, "hami.io/node-hcu-register"},
		{"no prefix, dcu names", HygonConfig{ResourceCountName: "hygon.com/dcunum", ResourceMemoryName: "hygon.com/dcumem", ResourceCoreName: "hygon.com/dcucores"}, "hami.io/node-dcu-register"},
		{"no prefix, hcu names", HygonConfig{ResourceCountName: "hygon.com/hcunum", ResourceMemoryName: "hygon.com/hcumem", ResourceCoreName: "hygon.com/hcucores"}, "hami.io/node-hcu-register"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			node := corev1.Node{
				ObjectMeta: metav1.ObjectMeta{
					Name:        "test-node",
					Annotations: map[string]string{tt.anno: "DCU-A,2,16384,100,Z100L,0,true,0,hami-core:"},
				},
				Status: corev1.NodeStatus{
					Capacity: corev1.ResourceList{corev1.ResourceName(tt.config.ResourceCountName): resource.MustParse("2")},
				},
			}
			got := InitDCUDevice(tt.config).GetResource(&node)
			if mem := got[device.GetResourceName(tt.config.ResourceMemoryName)]; mem != 16384 {
				t.Errorf("memory = %d, want 16384", mem)
			}
			if cores := got[device.GetResourceName(tt.config.ResourceCoreName)]; cores != 100 {
				t.Errorf("cores = %d, want 100", cores)
			}
		})
	}
}

func TestResolveNames(t *testing.T) {
	names := func(prefix, count, mem, cores string) HygonConfig {
		return HygonConfig{ResourcePrefix: prefix, ResourceCountName: count, ResourceMemoryName: mem, ResourceCoreName: cores}
	}
	hcu := names("hcu", "hygon.com/hcunum", "hygon.com/hcumem", "hygon.com/hcucores")
	dcu := names("dcu", "hygon.com/dcunum", "hygon.com/dcumem", "hygon.com/dcucores")
	for _, tt := range []struct {
		name         string
		config, want HygonConfig
	}{
		{"nothing set", HygonConfig{}, hcu},
		{"only the prefix", names(" dcu ", "", "", ""), dcu},
		{"dcu prefix with the hcu chart defaults", names("dcu", hcu.ResourceCountName, hcu.ResourceMemoryName, hcu.ResourceCoreName), dcu},
		{"own names", names("dcu", "a.b/n", "a.b/m", "a.b/c"), names("dcu", "a.b/n", "a.b/m", "a.b/c")},
		{"old dcu config without cores", names("", "hygon.com/dcunum", "hygon.com/dcumem", ""), names("dcu", "hygon.com/dcunum", "hygon.com/dcumem", "")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := resolveNames(tt.config); got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
