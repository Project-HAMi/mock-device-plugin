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

package main

import (
	"flag"
	"testing"

	"k8s.io/klog/v2"
)

func TestSyncKlogFlags(t *testing.T) {
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	fs.Int("v", 0, "")
	fs.String("device-config-file", "", "")
	if err := fs.Parse([]string{"-v=5", "-device-config-file=x"}); err != nil {
		t.Fatal(err)
	}
	syncKlogFlags(fs)
	if !klog.V(5).Enabled() || klog.V(6).Enabled() {
		t.Error("klog verbosity does not follow -v=5")
	}
}
