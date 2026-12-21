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

package device

import (
	"errors"
	"k8s.io/klog/v2"
	"testing"

	"gotest.tools/v3/assert"
)

func Test_DecodeNodeDevices(t *testing.T) {
	tests := []struct {
		name string
		args string
		want struct {
			di  []*DeviceInfo
			err error
		}
	}{
		{
			name: "args is invalid",
			args: "a",
			want: struct {
				di  []*DeviceInfo
				err error
			}{
				di:  []*DeviceInfo{},
				err: errors.New("node annotations not decode successfully"),
			},
		},
		{
			name: "str is old format",
			args: "GPU-ebe7c3f7-303d-558d-435e-99a160631fe4,10,7680,100,NVIDIA-Tesla P4,0,true:",
			want: struct {
				di  []*DeviceInfo
				err error
			}{
				di: []*DeviceInfo{
					{
						ID:      "GPU-ebe7c3f7-303d-558d-435e-99a160631fe4",
						Index:   0,
						Count:   10,
						Devmem:  7680,
						Devcore: 100,
						Type:    "NVIDIA-Tesla P4",
						Mode:    "hami-core",
						Numa:    0,
						Health:  true,
					},
				},
				err: nil,
			},
		},
		{
			name: "str is new format",
			args: "GPU-ebe7c3f7-303d-558d-435e-99a160631fe4,10,7680,100,NVIDIA-Tesla P4,0,true,1,hami-core:",
			want: struct {
				di  []*DeviceInfo
				err error
			}{
				di: []*DeviceInfo{
					{
						ID:      "GPU-ebe7c3f7-303d-558d-435e-99a160631fe4",
						Index:   1,
						Count:   10,
						Devmem:  7680,
						Devcore: 100,
						Type:    "NVIDIA-Tesla P4",
						Mode:    "hami-core",
						Numa:    0,
						Health:  true,
					},
				},
				err: nil,
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := DecodeNodeDevices(test.args)
			assert.DeepEqual(t, test.want.di, got)
			if err != nil {
				assert.DeepEqual(t, test.want.err.Error(), err.Error())
			}
		})
	}
}

func Test_UnMarshalNodeDevices_Malformed(t *testing.T) {
	got, err := UnMarshalNodeDevices(`[null,{"id":"a","devmem":1000}]`)
	assert.NilError(t, err)
	assert.Equal(t, len(got), 1)
	assert.Equal(t, got[0].ID, "a")

	for _, anno := range []string{`[{"id":"a","devmem":-1}]`, `[{"id":"a","devcore":-1}]`} {
		_, err := UnMarshalNodeDevices(anno)
		assert.ErrorContains(t, err, "negative")
	}
}

func Test_DecodeNodeDevices_RejectsBadFields(t *testing.T) {
	for _, anno := range []string{
		"a,10,81920MB,100,P4,0,true,0,hami-core:",
		"a,10,99999999999,100,P4,0,true,0,hami-core:",
		"a,10,-1,100,P4,0,true,0,hami-core:",
		"a,ten,7680,100,P4,0,true,0,hami-core:",
		"a,10,7680,100,P4,x,true,0,hami-core:",
		"a,10,7680,100,P4,0,maybe,0,hami-core:",
		"a,10,7680,100,P4,0,true,x,hami-core:",
		"a,10,7680,100,P4,0,true,0,hami-core:b",
	} {
		if got, err := DecodeNodeDevices(anno); err == nil {
			t.Errorf("%s: no error, got %+v", anno, got)
		}
	}
}

func TestGetVendorName(t *testing.T) {
	for _, tt := range []struct {
		names []string
		want  string
		logs  bool
	}{
		{[]string{"", "a.io/core"}, "a.io", false},
		{[]string{"a.io/mem", "a.io/core"}, "a.io", false},
		{[]string{"a.io/mem", "b.io/core"}, "a.io", true},
		{[]string{"plain"}, "", false},
	} {
		before := klog.Stats.Error.Lines()
		if got := GetVendorName(tt.names...); got != tt.want {
			t.Errorf("%v: got %q, want %q", tt.names, got, tt.want)
		}
		if logs := klog.Stats.Error.Lines() > before; logs != tt.logs {
			t.Errorf("%v: logged %v, want %v", tt.names, logs, tt.logs)
		}
	}
}
