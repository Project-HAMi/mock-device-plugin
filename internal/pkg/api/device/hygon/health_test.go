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

package hygon

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

// Pods on a failed card keep their units, so the kubelet needs the full amount
// to admit pods for the other cards. HAMi itself skips the failed card.
func TestGetResource_CountsUnhealthyCards(t *testing.T) {
	dev := InitDCUDevice(HygonConfig{
		ResourceCountName:  "hygon.com/hcunum",
		ResourceMemoryName: "hygon.com/hcumem",
		ResourceCoreName:   "hygon.com/hcucores",
	})
	node := &corev1.Node{}
	node.Annotations = map[string]string{RegisterAnnos: "A,2,1000,100,Z100L,0,true,0,hami-core:B,2,1000,100,Z100L,0,false,1,hami-core:"}
	node.Status.Capacity = corev1.ResourceList{"hygon.com/hcunum": resource.MustParse("4")}
	got := dev.GetResource(node)
	if got["hcumem"] != 2000 || got["hcucores"] != 200 {
		t.Errorf("got %v, want two cards", got)
	}
}

func TestGetResource_SkipsTheOtherFamily(t *testing.T) {
	dev := InitDCUDevice(HygonConfig{ResourcePrefix: "hcu"})
	node := &corev1.Node{}
	node.Annotations = map[string]string{RegisterAnnos: "A,2,1,100,Z100L,0,true,0,hami-core:B,2,10,100,DCU-K100_AI,0,true,1,hami-core:C,2,100,100,HCU-K100_AI,0,true,2,hami-core:"}
	node.Status.Capacity = corev1.ResourceList{"hygon.com/hcunum": resource.MustParse("4")}
	if got := dev.GetResource(node)["hcumem"]; got != 101 {
		t.Errorf("hcumem = %d, want 101", got)
	}
}

func TestGetResource_CountsAndFactor(t *testing.T) {
	dev := InitDCUDevice(HygonConfig{MemoryFactor: 2})
	node := &corev1.Node{}
	node.Annotations = map[string]string{RegisterAnnos: "A,2,1000,50,Z100L,0,true,0,hami-core:"}
	for count, want := range map[string][2]int{"1": {500, 50}, "0": {0, 0}} {
		node.Status.Capacity = corev1.ResourceList{"hygon.com/hcunum": resource.MustParse(count)}
		got := dev.GetResource(node)
		if got["hcumem"] != want[0] || got["hcucores"] != want[1] {
			t.Errorf("count %s: got %v, want %v", count, got, want)
		}
	}
}
