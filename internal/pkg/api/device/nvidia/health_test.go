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

package nvidia

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

func TestGetResource_SkipsUnhealthyCards(t *testing.T) {
	dev := InitNvidiaDevice(NvidiaConfig{
		ResourceCountName:            "nvidia.com/gpu",
		ResourceMemoryName:           "nvidia.com/gpumem",
		ResourceCoreName:             "nvidia.com/gpucores",
		ResourceMemoryPercentageName: "nvidia.com/gpumem-percentage",
	})
	node := &corev1.Node{}
	node.Annotations = map[string]string{RegisterAnnos: `[{"id":"A","devmem":1000,"devcore":100,"health":true},{"id":"B","devmem":1000,"devcore":100,"health":false}]`}
	node.Status.Capacity = corev1.ResourceList{"nvidia.com/gpu": resource.MustParse("10")}
	got := dev.GetResource(node)
	if got["gpumem"] != 1000 || got["gpucores"] != 100 || got["gpumem-percentage"] != 100 {
		t.Errorf("got %v, want one card", got)
	}
}

func TestGetResource_IgnoresScore(t *testing.T) {
	dev := InitNvidiaDevice(NvidiaConfig{ResourceCountName: "nvidia.com/gpu", ResourceMemoryName: "nvidia.com/gpumem"})
	for _, score := range []string{"", "broken"} {
		node := &corev1.Node{}
		node.Annotations = map[string]string{
			RegisterAnnos:               `[{"id":"A","devmem":1000,"devcore":100,"health":true}]`,
			"hami.io/node-nvidia-score": score,
		}
		node.Status.Capacity = corev1.ResourceList{"nvidia.com/gpu": resource.MustParse("1")}
		if got := dev.GetResource(node)["gpumem"]; got != 1000 {
			t.Errorf("score %q: gpumem = %d, want 1000", score, got)
		}
	}
}

func TestGetResource_SkipsCardsHAMiIgnores(t *testing.T) {
	dev := InitNvidiaDevice(NvidiaConfig{ResourceCountName: "nvidia.com/gpu", ResourceMemoryName: "nvidia.com/gpumem"})
	node := &corev1.Node{}
	node.Annotations = map[string]string{RegisterAnnos: `[
		{"id":"A","devmem":1,"health":true,"mode":"hami-core"},
		{"id":"B","devmem":10,"health":true,"mode":"remote"},
		{"id":"C","devmem":100,"health":true,"mode":"mps-v3"},
		{"id":"D","devmem":1000,"health":true,"mode":"mps-v3","custominfo":{"mpsV3ComputeStrategy":"namespace-cap"}}]`}
	node.Status.Capacity = corev1.ResourceList{"nvidia.com/gpu": resource.MustParse("4")}
	if got := dev.GetResource(node)["gpumem"]; got != 1001 {
		t.Errorf("gpumem = %d, want 1001", got)
	}
}
