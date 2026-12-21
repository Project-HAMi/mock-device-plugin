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
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	pluginapi "k8s.io/kubelet/pkg/apis/deviceplugin/v1beta1"
)

type fakePlugin struct {
	pluginapi.UnimplementedDevicePluginServer
}

func (*fakePlugin) GetDevicePluginOptions(context.Context, *pluginapi.Empty) (*pluginapi.DevicePluginOptions, error) {
	return &pluginapi.DevicePluginOptions{}, nil
}

func (*fakePlugin) ListAndWatch(_ *pluginapi.Empty, s pluginapi.DevicePlugin_ListAndWatchServer) error {
	if err := s.Send(&pluginapi.ListAndWatchResponse{}); err != nil {
		return err
	}
	<-s.Context().Done()
	return s.Context().Err()
}

type fakeLister struct{}

func (fakeLister) GetResourceNamespace() string                  { return "example.com" }
func (fakeLister) Discover(ch chan PluginNameList)               { ch <- PluginNameList{"mem"} }
func (fakeLister) NewPlugin(string) pluginapi.DevicePluginServer { return &fakePlugin{} }

type fakeKubelet struct {
	pluginapi.UnimplementedRegistrationServer
	registered chan string
	reject     *atomic.Int32 // registrations to refuse
	known      *sync.Map     // sockets seen so far, refused like the kubelet does since 1.37
}

func (k fakeKubelet) Register(_ context.Context, r *pluginapi.RegisterRequest) (*pluginapi.Empty, error) {
	if k.reject != nil && k.reject.Add(-1) >= 0 {
		return nil, errors.New("refused")
	}
	if r.Version != pluginapi.Version || !strings.HasPrefix(r.Endpoint, "example.com_mem-") || r.Options == nil {
		return nil, fmt.Errorf("the kubelet refuses %v", r)
	}
	if _, known := k.known.LoadOrStore(r.Endpoint, true); known {
		return nil, fmt.Errorf("device plugin already connected: %s", r.Endpoint)
	}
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

// socket returns the one plugin socket in dir.
func socket(t *testing.T, dir string) string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(dir, "example.com_mem*"))
	if err != nil || len(found) != 1 {
		t.Fatalf("plugin sockets %v, %v", found, err)
	}
	return found[0]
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
	kubelet := fakeKubelet{registered: make(chan string, 10), known: &sync.Map{}}
	server := kubelet.serve(t, dir)
	kubelet.wait(t)

	server.Stop()
	server = kubelet.serve(t, dir)
	defer server.Stop()
	kubelet.wait(t)

	time.Sleep(checkInterval / 2) // Register has returned
	cancel()
	<-done
	if m.plugins["mem"].server != nil {
		t.Error("server still running after stop")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "example.com_mem*")); len(left) != 0 {
		t.Errorf("socket left behind: %v", left)
	}
}

// startManager runs m.Run against a kubelet that refuses the first registrations.
func startManager(t *testing.T, refuse int32) (string, fakeKubelet, <-chan struct{}) {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "dpm")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	kubelet := fakeKubelet{registered: make(chan string, 10), reject: &atomic.Int32{}, known: &sync.Map{}}
	kubelet.reject.Store(refuse)
	t.Cleanup(kubelet.serve(t, dir).Stop)
	m := NewManager(fakeLister{})
	m.dir = dir
	done := make(chan struct{})
	go func() {
		m.Run()
		close(done)
	}()
	return dir, kubelet, done
}

func TestManagerRegistersAgainWhenDropped(t *testing.T) {
	dir, kubelet, done := startManager(t, 2)
	kubelet.wait(t) // after two refusals

	conn, err := grpc.NewClient("unix://"+socket(t, dir),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stream, err := pluginapi.NewDevicePluginClient(conn).ListAndWatch(ctx, &pluginapi.Empty{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stream.Recv(); err != nil {
		t.Fatal(err)
	}
	cancel()
	kubelet.wait(t) // stream closed

	if err := os.Remove(socket(t, dir)); err != nil {
		t.Fatal(err)
	}
	kubelet.wait(t) // socket removed

	time.Sleep(3 * checkInterval)
	if n := len(kubelet.registered); n != 0 {
		t.Errorf("registered %d more times without a reason", n)
	}
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("still running after SIGTERM")
	}
}

func TestManagerSkipsNamesWithASlash(t *testing.T) {
	m := NewManager(fakeLister{})
	m.add(PluginNameList{"a/../kubelet.sock", "mem"})
	if len(m.plugins) != 1 || m.plugins["mem"] == nil {
		t.Errorf("plugins = %v, want only mem", m.plugins)
	}
}
