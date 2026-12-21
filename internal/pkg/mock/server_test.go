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

package mock

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"k8s.io/klog/v2"
	dp "k8s.io/kubelet/pkg/apis/deviceplugin/v1beta1"
)

type watchStream struct {
	dp.DevicePlugin_ListAndWatchServer
	ctx     context.Context
	sent    chan struct{}
	sendErr error
}

func (s *watchStream) Context() context.Context { return s.ctx }

func (s *watchStream) Send(*dp.ListAndWatchResponse) error {
	select {
	case s.sent <- struct{}{}:
	default:
	}
	return s.sendErr
}

func TestListAndWatchEndsOnDisconnect(t *testing.T) {
	for _, tc := range []struct {
		name          string
		sendErr, want error
	}{
		{"send error", io.ErrClosedPipe, io.ErrClosedPipe},
		{"context cancelled", nil, context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			stream := &watchStream{ctx: ctx, sent: make(chan struct{}, 1), sendErr: tc.sendErr}
			done := make(chan error, 1)
			go func() { done <- new(MockPlugin).ListAndWatch(&dp.Empty{}, stream) }()
			select {
			case <-stream.sent:
			case <-time.After(time.Second):
				t.Fatal("no initial device update")
			}
			if tc.sendErr == nil {
				cancel()
			}
			select {
			case err := <-done:
				if !errors.Is(err, tc.want) {
					t.Fatalf("got %v, want %v", err, tc.want)
				}
			case <-time.After(time.Second):
				t.Fatal("watch handler still running")
			}
		})
	}
}

func TestListAndWatchLogsTheSentCount(t *testing.T) {
	var out bytes.Buffer
	klog.LogToStderr(false)
	klog.SetOutput(&out)
	defer func() {
		klog.SetOutput(io.Discard)
		klog.LogToStderr(true)
	}()
	p := &MockPlugin{ManagedResource: "mem"}
	p.SetCount(200000)
	stream := &watchStream{ctx: context.Background(), sent: make(chan struct{}, 1), sendErr: io.ErrClosedPipe}
	_ = p.ListAndWatch(&dp.Empty{}, stream)
	klog.Flush()
	if strings.Contains(out.String(), "Device Registered mem 200000") || !strings.Contains(out.String(), "Device Registered mem 12") {
		t.Errorf("log does not show what was sent: %q", out.String())
	}
}
