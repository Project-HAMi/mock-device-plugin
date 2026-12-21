/*
Copyright 2024 The HAMi Authors.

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
	"cmp"
	"errors"
	"fmt"

	"github.com/Project-HAMi/mock-device-plugin/internal/pkg/api/device"
	"github.com/Project-HAMi/mock-device-plugin/internal/pkg/dpm"
	"github.com/Project-HAMi/mock-device-plugin/internal/pkg/mock"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/klog/v2"
)

const (
	RegisterAnnos       = "hami.io/node-nvidia-register"
	NvidiaGPUDevice     = "NVIDIA"
	NvidiaGPUCommonWord = "GPU"
	Vendor              = "nvidia.com"
)

// NvidiaConfig is the part of the HAMi config the mock reads.
type NvidiaConfig struct {
	ResourceCountName            string `yaml:"resourceCountName"`
	ResourceMemoryName           string `yaml:"resourceMemoryName"`
	ResourceCoreName             string `yaml:"resourceCoreName"`
	ResourceMemoryPercentageName string `yaml:"resourceMemoryPercentageName"`
	MemoryFactor                 int32  `yaml:"memoryFactor"`
}

type NvidiaGPUDevices struct {
	config NvidiaConfig
}

func InitNvidiaDevice(nvconfig NvidiaConfig) *NvidiaGPUDevices {
	klog.InfoS("initializing nvidia device", "resourceName", nvconfig.ResourceCountName, "resourceMem", nvconfig.ResourceMemoryName)
	return &NvidiaGPUDevices{
		config: nvconfig,
	}
}

func (dev *NvidiaGPUDevices) CommonWord() string {
	return NvidiaGPUDevice
}

func (dev *NvidiaGPUDevices) GetNodeDevices(n *corev1.Node) ([]*device.DeviceInfo, error) {
	devEncoded, ok := n.Annotations[RegisterAnnos]
	if !ok {
		return []*device.DeviceInfo{}, errors.New("annos not found " + RegisterAnnos)
	}
	nodedevices, jsonErr := device.UnMarshalNodeDevices(devEncoded)
	if jsonErr != nil {
		klog.Infof("decode error. try to decode with old method. error %s", jsonErr.Error())
		var err error
		nodedevices, err = device.DecodeNodeDevices(devEncoded)
		if err != nil {
			err = fmt.Errorf("not JSON: %w, not CSV: %w", jsonErr, err)
			klog.ErrorS(err, "failed to decode node devices", "node", n.Name, "device annotation", devEncoded)
			return []*device.DeviceInfo{}, err
		}
	}
	if len(nodedevices) == 0 {
		klog.InfoS("no nvidia gpu device found", "node", n.Name, "device annotation", devEncoded)
		return []*device.DeviceInfo{}, errors.New("no gpu found on node")
	}
	return nodedevices, nil
}

func (dev *NvidiaGPUDevices) GetResource(n *corev1.Node) map[string]int {
	memoryResourceName := device.GetResourceName(dev.config.ResourceMemoryName)
	coreResourceName := device.GetResourceName(dev.config.ResourceCoreName)
	memoryPercentageName := device.GetResourceName(dev.config.ResourceMemoryPercentageName)
	resourceMap := map[string]int{
		memoryResourceName:   0,
		coreResourceName:     0,
		memoryPercentageName: 0,
	}
	if !device.CheckHealthy(n, dev.config.ResourceCountName) {
		klog.Infof("device %s is unhealthy on this node", dev.CommonWord())
		return resourceMap
	}
	devs, err := dev.GetNodeDevices(n)
	if err != nil {
		klog.Infof("no device %s on this node: %v", NvidiaGPUCommonWord, err)
		return resourceMap
	}
	for _, val := range devs {
		if !schedulable(val) {
			continue
		}
		resourceMap[memoryResourceName] += int(val.Devmem)
		resourceMap[coreResourceName] += cores(val)
		resourceMap[memoryPercentageName] += 100
	}
	if dev.config.MemoryFactor > 1 {
		rawMemory := resourceMap[memoryResourceName]
		resourceMap[memoryResourceName] /= int(dev.config.MemoryFactor)
		klog.InfoS("Update memory", "raw", rawMemory, "after", resourceMap[memoryResourceName], "factor", dev.config.MemoryFactor)
	}
	klog.InfoS("Add resources",
		memoryResourceName,
		resourceMap[memoryResourceName],
		coreResourceName,
		resourceMap[coreResourceName],
		memoryPercentageName,
		resourceMap[memoryPercentageName],
	)
	return resourceMap
}

// cores is what the pods on a card can request in total. On MIG and MPS v3 cards
// HAMi charges the slice, not the request, so each of the count pods can ask for 100.
func cores(d *device.DeviceInfo) int {
	if d.Mode == "mig" || d.Mode == "mps-v3" {
		return max(int(d.Devcore), 100*int(d.Count))
	}
	return int(d.Devcore)
}

// schedulable is false for cards HAMi never gives to a pod: GPUs served
// remotely, and MPS v3 GPUs registered without a compute strategy.
func schedulable(d *device.DeviceInfo) bool {
	switch d.Mode {
	case "remote":
		return false
	case "mps-v3":
		strategy := d.CustomInfo["mpsV3ComputeStrategy"]
		return strategy == "namespace-cap" || strategy == "server-timeslice"
	}
	return true
}

// vendor returns the domain of the configured resource names.
func (dev *NvidiaGPUDevices) vendor() string {
	return cmp.Or(device.GetVendorName(dev.config.ResourceMemoryName, dev.config.ResourceCoreName, dev.config.ResourceMemoryPercentageName), Vendor)
}

func (dev *NvidiaGPUDevices) RunManager() {
	lmock := mock.NewMockLister(dev.vendor())
	go device.Register(lmock, dev)
	mockmanager := dpm.NewManager(lmock)
	klog.Infof("Running mocking dp: %s", dev.CommonWord())
	mockmanager.Run()
}
