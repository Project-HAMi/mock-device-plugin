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

package dpm

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"google.golang.org/grpc"
	pluginapi "k8s.io/kubelet/pkg/apis/deviceplugin/v1beta1"
)

type fakePlugin struct {
	pluginapi.UnimplementedDevicePluginServer
}

func (*fakePlugin) GetDevicePluginOptions(context.Context, *pluginapi.Empty) (*pluginapi.DevicePluginOptions, error) {
	return &pluginapi.DevicePluginOptions{}, nil
}

type fakeLister struct{}

func (fakeLister) GetResourceNamespace() string                  { return "example.com" }
func (fakeLister) Discover(ch chan PluginNameList)               { ch <- PluginNameList{"mem"} }
func (fakeLister) NewPlugin(string) pluginapi.DevicePluginServer { return &fakePlugin{} }

type fakeKubelet struct {
	pluginapi.UnimplementedRegistrationServer
	registered chan string
}

func (k fakeKubelet) Register(_ context.Context, r *pluginapi.RegisterRequest) (*pluginapi.Empty, error) {
	k.registered <- r.ResourceName
	return &pluginapi.Empty{}, nil
}

func (k fakeKubelet) serve(t *testing.T, dir string) *grpc.Server {
	t.Helper()
	listener, err := net.Listen("unix", filepath.Join(dir, "kubelet.sock"))
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	pluginapi.RegisterRegistrationServer(server, k)
	go server.Serve(listener) //nolint:errcheck
	return server
}

func (k fakeKubelet) wait(t *testing.T) {
	t.Helper()
	select {
	case name := <-k.registered:
		if name != "example.com/mem" {
			t.Fatalf("registered %q", name)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("plugin was not registered")
	}
}

func TestManagerFollowsKubelet(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "dpm") // unix socket paths are short
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(dir) }()

	m := NewManager(fakeLister{})
	m.dir = dir
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		m.run(ctx)
		close(done)
	}()

	time.Sleep(2 * checkInterval) // the plugin starts before the kubelet
	kubelet := fakeKubelet{registered: make(chan string, 10)}
	server := kubelet.serve(t, dir)
	kubelet.wait(t)

	server.Stop()
	server = kubelet.serve(t, dir)
	defer server.Stop()
	kubelet.wait(t)

	cancel()
	<-done
	if m.plugins["mem"].server != nil {
		t.Error("server still running after stop")
	}
	if _, err := os.Stat(filepath.Join(dir, "example.com_mem")); !os.IsNotExist(err) {
		t.Errorf("socket left behind: %v", err)
	}
}
