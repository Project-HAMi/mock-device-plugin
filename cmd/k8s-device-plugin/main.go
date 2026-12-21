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

// Kubernetes (k8s) device plugin to enable registration of AMD GPU to a container cluster
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/HAMi/mock-device-plugin/internal/pkg/api/device"
	"github.com/HAMi/mock-device-plugin/internal/pkg/config"

	"k8s.io/klog/v2"
)

var gitDescribe string

func main() {
	versions := [...]string{
		"HAMi mock device plugin for Kubernetes",
		fmt.Sprintf("%s version %s", os.Args[0], gitDescribe),
	}

	flag.Usage = func() {
		for _, v := range versions {
			fmt.Fprintf(os.Stderr, "%s\n", v)
		}
		fmt.Fprintln(os.Stderr, "Usage:")
		flag.PrintDefaults()
	}
	config.GlobalFlagSet()
	flag.Parse()
	syncKlogFlags(flag.CommandLine)
	klog.Infof("Starting mock device plugin %s", gitDescribe)
	config.InitDevices()
	if err := device.RunManagers(); err != nil {
		klog.Fatalf("Failed to run device managers: %v", err)
	}
}

// syncKlogFlags hands the parsed flags to klog. glog, used by the device plugin
// manager, already owns -v and the other names on the command line.
func syncKlogFlags(parsed *flag.FlagSet) {
	klogFlags := flag.NewFlagSet("klog", flag.ContinueOnError)
	klog.InitFlags(klogFlags)
	parsed.Visit(func(f *flag.Flag) {
		if klogFlags.Lookup(f.Name) != nil {
			if err := klogFlags.Set(f.Name, f.Value.String()); err != nil {
				klog.Errorf("Failed to set klog flag %s: %v", f.Name, err)
			}
		}
	})
}
