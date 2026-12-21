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

package config

import (
	"flag"
	"os"

	"gopkg.in/yaml.v2"
	"k8s.io/klog/v2"

	"github.com/Project-HAMi/mock-device-plugin/internal/pkg/api/device"
	"github.com/Project-HAMi/mock-device-plugin/internal/pkg/api/device/ascend"
	"github.com/Project-HAMi/mock-device-plugin/internal/pkg/api/device/hygon"
	"github.com/Project-HAMi/mock-device-plugin/internal/pkg/api/device/nvidia"
)

type Config struct {
	NvidiaConfig nvidia.NvidiaConfig `yaml:"nvidia"`
	HygonConfig  hygon.HygonConfig   `yaml:"hygon"`
	VNPUs        ascend.VNPUs        `yaml:"vnpus"`
}

var (
	configFile string
)

func LoadConfig(path string) (*Config, error) {
	klog.Infof("Reading config file from path: %s", path)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var yamlData Config
	if err := yaml.Unmarshal(data, &yamlData); err != nil {
		return nil, err
	}
	klog.Info("Successfully read and parsed config file")
	return &yamlData, nil
}

func InitDevicesWithConfig(config *Config) error {
	device.DevicesMap = make(map[string]device.Devices)
	for _, dev := range ascend.InitDevices(config.VNPUs) {
		commonWord := dev.CommonWord()
		device.DevicesMap[commonWord] = dev
		klog.Infof("Ascend device %s initialized", commonWord)
	}
	hygonDevice := hygon.InitDCUDevice(config.HygonConfig)
	if hygonDevice != nil {
		device.DevicesMap[hygonDevice.CommonWord()] = hygonDevice
	}
	nvidiaDevice := nvidia.InitNvidiaDevice(config.NvidiaConfig)
	if nvidiaDevice != nil {
		device.DevicesMap[nvidiaDevice.CommonWord()] = nvidiaDevice
	}
	return nil
}

func InitDevices() {
	if len(device.DevicesMap) > 0 {
		klog.Info("Devices are already initialized, skipping initialization")
		return
	}
	klog.Infof("Loading device configuration from file: %s", configFile)
	config, err := LoadConfig(configFile)
	if err != nil {
		klog.Fatalf("Failed to load device config file %s: %v", configFile, err)
	}
	klog.Infof("Loaded config: %v", config)
	err = InitDevicesWithConfig(config)
	if err != nil {
		klog.Fatalf("Failed to initialize devices: %v", err)
	}
}

func GlobalFlagSet() {
	flag.StringVar(&configFile, "device-config-file", "", "Path to the device config file")
}
