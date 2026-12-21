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

package ascend

import "testing"

// Pods on a failed card keep their units, so the kubelet needs the full amount
// to admit pods for the other cards. HAMi itself skips the failed card.
func TestGetResource_CountsUnhealthyCards(t *testing.T) {
	anno := `[{"id":"A","devmem":1000,"health":true},{"id":"B","index":1,"devmem":1000,"health":false}]`
	node := newAscendNode("Ascend910B4", "huawei.com/Ascend910B4", anno, "8")
	got := newDev("huawei.com/Ascend910B4-core", 0, true).GetResource(node)
	if got["Ascend910B4-memory"] != 2000 || got["Ascend910B4-core"] != 200 {
		t.Errorf("got %v, want two cards", got)
	}
}
