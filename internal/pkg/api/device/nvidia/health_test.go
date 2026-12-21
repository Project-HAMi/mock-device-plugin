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
	"bytes"
	"io"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/klog/v2"
)

// Pods on a failed card keep their units, so the kubelet needs the full amount
// to admit pods for the other cards. HAMi itself skips the failed card.
func TestGetResource_CountsUnhealthyCards(t *testing.T) {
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
	if got["gpumem"] != 2000 || got["gpucores"] != 200 || got["gpumem-percentage"] != 200 {
		t.Errorf("got %v, want two cards", got)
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
		{"id":"D","devmem":1000,"health":true,"mode":"mps-v3","custominfo":{"mpsV3ComputeStrategy":"namespace-cap"}},
		{"id":"E","devmem":10000,"health":true,"mode":"mps-v3","custominfo":{"mpsV3ComputeStrategy":"server-timeslice"}}]`}
	node.Status.Capacity = corev1.ResourceList{"nvidia.com/gpu": resource.MustParse("4")}
	if got := dev.GetResource(node)["gpumem"]; got != 11001 {
		t.Errorf("gpumem = %d, want 11001", got)
	}
}

func TestGetResource_CountsAndFactor(t *testing.T) {
	dev := InitNvidiaDevice(NvidiaConfig{
		ResourceCountName: "nvidia.com/gpu", ResourceMemoryName: "nvidia.com/gpumem",
		ResourceCoreName: "nvidia.com/gpucores", MemoryFactor: 2,
	})
	node := &corev1.Node{}
	node.Annotations = map[string]string{RegisterAnnos: `[{"id":"A","devmem":1000,"devcore":50,"health":true}]`}
	for count, want := range map[string][2]int{"1": {500, 50}, "0": {0, 0}} {
		node.Status.Capacity = corev1.ResourceList{"nvidia.com/gpu": resource.MustParse(count)}
		got := dev.GetResource(node)
		if got["gpumem"] != want[0] || got["gpucores"] != want[1] {
			t.Errorf("count %s: got %v, want %v", count, got, want)
		}
	}
}

func TestGetResource_LogsWhyACardIsMissing(t *testing.T) {
	var out bytes.Buffer
	klog.LogToStderr(false)
	klog.SetOutput(&out)
	defer func() {
		klog.SetOutput(io.Discard)
		klog.LogToStderr(true)
	}()
	for _, c := range []struct{ anno, want string }{
		{"", "annos not found " + RegisterAnnos},
		{`[{"id":"A","devmem":"81920"}]`, "not JSON: json: cannot unmarshal string"},
	} {
		out.Reset()
		node := &corev1.Node{}
		if c.anno != "" {
			node.Annotations = map[string]string{RegisterAnnos: c.anno}
		}
		node.Status.Capacity = corev1.ResourceList{"nvidia.com/gpu": resource.MustParse("1")}
		InitNvidiaDevice(NvidiaConfig{ResourceCountName: "nvidia.com/gpu"}).GetResource(node)
		klog.Flush()
		if !strings.Contains(out.String(), "on this node: "+c.want) {
			t.Errorf("%q missing in %q", c.want, out.String())
		}
	}
}

func TestGetResource_CoresOfSlicedCards(t *testing.T) {
	dev := InitNvidiaDevice(NvidiaConfig{ResourceCountName: "nvidia.com/gpu", ResourceCoreName: "nvidia.com/gpucores"})
	for card, want := range map[string]int{
		`{"count":7,"devcore":100,"health":true,"mode":"hami-core"}`:                                                    100,
		`{"count":7,"devcore":100,"health":true,"mode":"mig"}`:                                                          700,
		`{"count":8,"devcore":100,"health":true,"mode":"mps-v3","custominfo":{"mpsV3ComputeStrategy":"namespace-cap"}}`: 800,
		`{"devcore":100,"health":true,"mode":"mig"}`:                                                                    100,
	} {
		node := &corev1.Node{}
		node.Annotations = map[string]string{RegisterAnnos: "[" + card + "]"}
		node.Status.Capacity = corev1.ResourceList{"nvidia.com/gpu": resource.MustParse("1")}
		if got := dev.GetResource(node)["gpucores"]; got != want {
			t.Errorf("%s: gpucores = %d, want %d", card, got, want)
		}
	}
}
