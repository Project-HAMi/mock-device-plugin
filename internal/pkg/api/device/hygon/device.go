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
	"errors"
	"fmt"
	"strings"

	"github.com/Project-HAMi/mock-device-plugin/internal/pkg/api/device"
	"github.com/Project-HAMi/mock-device-plugin/internal/pkg/dpm"
	"github.com/Project-HAMi/mock-device-plugin/internal/pkg/mock"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/klog/v2"
)

type HygonConfig struct {
	ResourcePrefix     string `yaml:"resourcePrefix"`
	ResourceCountName  string `yaml:"resourceCountName"`
	ResourceMemoryName string `yaml:"resourceMemoryName"`
	ResourceCoreName   string `yaml:"resourceCoreName"`
	MemoryFactor       int32  `yaml:"memoryFactor"`
}

type DCUDevices struct {
}

var (
	HygonResourceCount  string
	HygonResourceMemory string
	HygonResourceCores  string
	MemoryFactor        int32
	RegisterAnnos       string
	prefix              string
)

const (
	HygonDCUDevice     = "DCU"
	HygonDCUCommonWord = "DCU"
)

func InitDCUDevice(config HygonConfig) *DCUDevices {
	config = resolveNames(config)
	HygonResourceCount = config.ResourceCountName
	HygonResourceMemory = config.ResourceMemoryName
	HygonResourceCores = config.ResourceCoreName
	MemoryFactor = config.MemoryFactor
	prefix = config.ResourcePrefix
	RegisterAnnos = fmt.Sprintf("hami.io/node-%s-register", config.ResourcePrefix)
	return &DCUDevices{}
}

// resolveNames fills in the prefix and the resource names like HygonConfig.Apply in HAMi.
// HAMi configs from before resourcePrefix existed use dcu names and the dcu annotation,
// their names are taken as they are.
func resolveNames(config HygonConfig) HygonConfig {
	config.ResourcePrefix = strings.TrimSpace(config.ResourcePrefix)
	if config.ResourcePrefix == "" {
		if strings.HasPrefix(config.ResourceCountName, "hygon.com/dcu") {
			config.ResourcePrefix = "dcu"
			return config
		}
		config.ResourcePrefix = "hcu"
	}
	config.ResourceCountName = resolveName(config.ResourceCountName, config.ResourcePrefix, "num")
	config.ResourceMemoryName = resolveName(config.ResourceMemoryName, config.ResourcePrefix, "mem")
	config.ResourceCoreName = resolveName(config.ResourceCoreName, config.ResourcePrefix, "cores")
	return config
}

// resolveName derives an empty name from the prefix. HAMi also replaces the old
// hcu chart default when the prefix is another one.
func resolveName(configured, prefix, suffix string) string {
	name := strings.TrimSpace(configured)
	if name == "" || name == "hygon.com/hcu"+suffix {
		return "hygon.com/" + prefix + suffix
	}
	return name
}

// matchesPrefix is false for a card of the other family, which HAMi does not schedule.
func matchesPrefix(model string) bool {
	model = strings.ToLower(model)
	return strings.Contains(model, prefix) || !strings.Contains(model, "hcu") && !strings.Contains(model, "dcu")
}

func (dev *DCUDevices) CommonWord() string {
	return HygonDCUCommonWord
}

func (dev *DCUDevices) GetNodeDevices(n *corev1.Node) ([]*device.DeviceInfo, error) {
	devEncoded, ok := n.Annotations[RegisterAnnos]
	if !ok {
		return []*device.DeviceInfo{}, errors.New("annos not found " + RegisterAnnos)
	}
	nodedevices, err := device.DecodeNodeDevices(devEncoded)
	if err != nil {
		klog.ErrorS(err, "failed to decode node devices", "node", n.Name, "device annotation", devEncoded)
		return []*device.DeviceInfo{}, err
	}
	for idx := range nodedevices {
		nodedevices[idx].DeviceVendor = HygonDCUCommonWord
	}
	if len(nodedevices) == 0 {
		klog.InfoS("no gpu device found", "node", n.Name, "device annotation", devEncoded)
		return []*device.DeviceInfo{}, errors.New("no gpu found on node")
	}
	devDecoded := device.EncodeNodeDevices(nodedevices)
	klog.V(5).InfoS("nodes device information", "node", n.Name, "nodedevices", devDecoded)
	return nodedevices, nil
}

func (dev *DCUDevices) GetResource(n *corev1.Node) map[string]int {
	memoryResourceName := device.GetResourceName(HygonResourceMemory)
	resourceMap := map[string]int{
		memoryResourceName: 0,
	}
	// HAMi consumes the DCU core resource (e.g. hygon.com/dcucores) for compute
	// partitioning, so register it as allocatable too when the config declares it.
	// core and memory must share resourceMap from the first call so that
	// MockLister registers both plugins in a single shot.
	hasCore := HygonResourceCores != ""
	var coreResourceName string
	if hasCore {
		coreResourceName = device.GetResourceName(HygonResourceCores)
		resourceMap[coreResourceName] = 0
	}
	if !device.CheckHealthy(n, HygonResourceCount) {
		klog.Infof("device %s is unhealthy on this node", dev.CommonWord())
		return resourceMap
	}
	devs, err := dev.GetNodeDevices(n)
	if err != nil {
		klog.Infof("no device %s on this node", dev.CommonWord())
		return resourceMap
	}
	for _, val := range devs {
		if !val.Health || !matchesPrefix(val.Type) {
			continue
		}
		resourceMap[memoryResourceName] += int(val.Devmem)
		if hasCore {
			resourceMap[coreResourceName] += int(val.Devcore)
		}
	}
	if MemoryFactor > 1 {
		rawMemory := resourceMap[memoryResourceName]
		resourceMap[memoryResourceName] /= int(MemoryFactor)
		klog.InfoS("Update memory", "raw", rawMemory, "after", resourceMap[memoryResourceName], "factor", MemoryFactor)
	}
	klog.InfoS("Add resources", memoryResourceName, resourceMap[memoryResourceName])
	if hasCore {
		klog.InfoS("Add resources", coreResourceName, resourceMap[coreResourceName])
	}
	return resourceMap
}

func (dev *DCUDevices) RunManager() {
	lmock := mock.NewMockLister(device.GetVendorName(HygonResourceMemory))
	go device.Register(lmock, dev)
	mockmanager := dpm.NewManager(lmock)
	klog.Infof("Running mocking dp: %s", dev.CommonWord())
	mockmanager.Run()
}
