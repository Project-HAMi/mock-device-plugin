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

// Package dpm serves device plugins and keeps them registered with the kubelet.
package dpm

import (
	"context"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"k8s.io/klog/v2"
	pluginapi "k8s.io/kubelet/pkg/apis/deviceplugin/v1beta1"
)

const (
	// checkInterval is how often the kubelet socket is checked and failed starts are retried.
	checkInterval   = time.Second
	registerTimeout = 5 * time.Second
)

// PluginNameList holds resource names without their namespace.
type PluginNameList []string

// Lister reports resource names and creates a plugin for each of them.
type Lister interface {
	GetResourceNamespace() string
	Discover(chan PluginNameList)
	NewPlugin(string) pluginapi.DevicePluginServer
}

// Manager runs one gRPC server per resource.
type Manager struct {
	lister  Lister
	dir     string
	plugins map[string]*plugin
	kubelet os.FileInfo
}

func NewManager(lister Lister) *Manager {
	return &Manager{lister: lister, dir: pluginapi.DevicePluginPath, plugins: map[string]*plugin{}}
}

// Run serves the plugins until the process is asked to stop.
func (m *Manager) Run() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGQUIT, syscall.SIGINT)
	defer stop()
	m.run(ctx)
}

func (m *Manager) run(ctx context.Context) {
	names := make(chan PluginNameList)
	go m.lister.Discover(names)
	ticker := time.NewTicker(checkInterval)
	defer ticker.Stop()
	defer m.stopAll()
	for {
		select {
		case <-ctx.Done():
			return
		case list := <-names:
			m.add(list)
		case <-ticker.C:
		}
		m.sync(ctx)
	}
}

func (m *Manager) add(names PluginNameList) {
	for _, name := range names {
		if strings.Contains(name, "/") { // would leave the plugin directory
			klog.Errorf("Resource name %q is not valid", name)
			continue
		}
		if m.plugins[name] == nil {
			m.plugins[name] = &plugin{
				impl:     m.lister.NewPlugin(name),
				resource: m.lister.GetResourceNamespace() + "/" + name,
				dir:      m.dir,
			}
		}
	}
}

// sync registers every plugin again when the kubelet socket was replaced, and
// starts the plugins that are not running or that the kubelet dropped.
func (m *Manager) sync(ctx context.Context) {
	socket, err := os.Stat(filepath.Join(m.dir, filepath.Base(pluginapi.KubeletSocket)))
	if err != nil {
		m.stopAll()
		m.kubelet = nil
		return
	}
	if m.kubelet == nil || !os.SameFile(m.kubelet, socket) || !m.kubelet.ModTime().Equal(socket.ModTime()) {
		m.stopAll()
		m.kubelet = socket
	}
	for _, p := range m.plugins {
		if p.serving() {
			continue
		}
		p.stop()
		if err := p.start(ctx); err != nil {
			klog.Errorf("Failed to register %s, will retry: %v", p.resource, err)
			continue
		}
		klog.Infof("Registered %s", p.resource)
	}
}

func (m *Manager) stopAll() {
	for _, p := range m.plugins {
		p.stop()
	}
}

type plugin struct {
	impl     pluginapi.DevicePluginServer
	resource string
	dir      string
	endpoint string
	server   *grpc.Server
	listener net.Listener
	watch    *watch
}

// watch notes the end of ListAndWatch, after which the kubelet reports the resource as unhealthy.
type watch struct {
	pluginapi.DevicePluginServer
	ended atomic.Bool
}

func (w *watch) ListAndWatch(e *pluginapi.Empty, s pluginapi.DevicePlugin_ListAndWatchServer) error {
	defer w.ended.Store(true)
	return w.DevicePluginServer.ListAndWatch(e, s)
}

// serving is false when the kubelet closed the stream or another instance removed the socket.
func (p *plugin) serving() bool {
	if p.server == nil || p.watch.ended.Load() {
		return false
	}
	_, err := os.Stat(filepath.Join(p.dir, p.endpoint))
	return err == nil
}

// start listens on a new socket every time. The kubelet refuses a socket it
// still knows from another instance, and since 1.37 it never recovers from that.
func (p *plugin) start(ctx context.Context) error {
	p.endpoint = strings.ReplaceAll(p.resource, "/", "_") + "-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	listener, err := net.Listen("unix", filepath.Join(p.dir, p.endpoint))
	if err != nil {
		return err
	}
	p.server, p.listener, p.watch = grpc.NewServer(), listener, &watch{DevicePluginServer: p.impl}
	pluginapi.RegisterDevicePluginServer(p.server, p.watch)
	go func(server *grpc.Server) {
		if err := server.Serve(listener); err != nil {
			klog.Errorf("Server for %s stopped: %v", p.resource, err)
		}
	}(p.server)
	if err := p.register(ctx); err != nil {
		p.stop()
		return err
	}
	return nil
}

func (p *plugin) register(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, registerTimeout)
	defer cancel()
	conn, err := grpc.NewClient("unix://"+filepath.Join(p.dir, filepath.Base(pluginapi.KubeletSocket)),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	options, err := p.impl.GetDevicePluginOptions(ctx, &pluginapi.Empty{})
	if err != nil {
		return err
	}
	_, err = pluginapi.NewRegistrationClient(conn).Register(ctx, &pluginapi.RegisterRequest{
		Version:      pluginapi.Version,
		Endpoint:     p.endpoint,
		ResourceName: p.resource,
		Options:      options,
	})
	return err
}

// stop also removes the socket, because closing a unix listener unlinks it. The
// listener is closed here too, the server does not own it until Serve has run.
func (p *plugin) stop() {
	if p.server != nil {
		p.server.Stop()
		_ = p.listener.Close()
		p.server = nil
	}
}
