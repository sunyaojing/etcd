// Copyright 2016 The etcd Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package clientv3

import (
	"context"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	"google.golang.org/grpc/metadata"

	"go.etcd.io/etcd/api/v3/mvccpb"
)

func TestEvent(t *testing.T) {
	tests := []struct {
		ev       *Event
		isCreate bool
		isModify bool
	}{{
		ev: &Event{
			Type: EventTypePut,
			Kv: &mvccpb.KeyValue{
				CreateRevision: 3,
				ModRevision:    3,
			},
		},
		isCreate: true,
	}, {
		ev: &Event{
			Type: EventTypePut,
			Kv: &mvccpb.KeyValue{
				CreateRevision: 3,
				ModRevision:    4,
			},
		},
		isModify: true,
	}}
	for i, tt := range tests {
		if tt.isCreate && !tt.ev.IsCreate() {
			t.Errorf("#%d: event should be Create event", i)
		}
		if tt.isModify && !tt.ev.IsModify() {
			t.Errorf("#%d: event should be Modify event", i)
		}
	}
}

// TestStreamKeyFromCtx tests the streamKeyFromCtx function to ensure it correctly
// formats metadata as a map[string][]string when extracting metadata from the context.
//
// The fmt package in Go guarantees that maps are printed in a consistent order,
// sorted by the keys. This test verifies that the streamKeyFromCtx function
// produces the expected formatted string representation of metadata maps when called with
// various context scenarios.
func TestStreamKeyFromCtx(t *testing.T) {
	tests := []struct {
		name     string
		ctx      context.Context
		expected string
	}{
		{
			name: "multiple keys",
			ctx: metadata.NewOutgoingContext(t.Context(), metadata.MD{
				"key1": []string{"value1"},
				"key2": []string{"value2a", "value2b"},
			}),
			expected: "map[key1:[value1] key2:[value2a value2b]]",
		},
		{
			name:     "no keys",
			ctx:      metadata.NewOutgoingContext(t.Context(), metadata.MD{}),
			expected: "map[]",
		},
		{
			name: "only one key",
			ctx: metadata.NewOutgoingContext(t.Context(), metadata.MD{
				"key1": []string{"value1", "value1a"},
			}),
			expected: "map[key1:[value1 value1a]]",
		},
		{
			name:     "no metadata",
			ctx:      t.Context(),
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			actual := streamKeyFromCtx(tt.ctx)
			if actual != tt.expected {
				t.Errorf("streamKeyFromCtx() = %v, expected %v", actual, tt.expected)
			}
		})
	}
}

func TestWarnIfBufBacklogged(t *testing.T) {
	tests := []struct {
		name            string
		bufLen          int
		nextBufWarnLen  int
		wantLogs        int
		wantNextWarnLen int
	}{
		{
			name:            "does not print log when not exceeding warn threshold",
			bufLen:          watcherStreamBufWarnThreshold - 1,
			nextBufWarnLen:  watcherStreamBufWarnThreshold,
			wantLogs:        0,
			wantNextWarnLen: watcherStreamBufWarnThreshold,
		},
		{
			name:            "logs when exceeding warn threshold",
			bufLen:          watcherStreamBufWarnThreshold + 1,
			nextBufWarnLen:  watcherStreamBufWarnThreshold,
			wantLogs:        1,
			wantNextWarnLen: watcherStreamBufWarnThreshold * 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core, logs := observer.New(zap.WarnLevel)
			w := &watchGRPCStream{lg: zap.New(core)}
			ws := &watcherStream{
				buf:            make([]*WatchResponse, tt.bufLen),
				nextBufWarnLen: tt.nextBufWarnLen,
			}

			w.warnIfBufBacklogged(ws)

			if logs.Len() != tt.wantLogs {
				t.Fatalf("expected %d warning logs, got %d", tt.wantLogs, logs.Len())
			}
			if ws.nextBufWarnLen != tt.wantNextWarnLen {
				t.Fatalf("expected nextBufWarnLen %d, got %d", tt.wantNextWarnLen, ws.nextBufWarnLen)
			}
		})
	}
}

func TestServeSubstreamResetsBufWarnLenWhenBufferDrained(t *testing.T) {
	core, logs := observer.New(zap.WarnLevel)
	ctx, cancel := context.WithCancel(t.Context())
	buf := make([]*WatchResponse, watcherStreamBufWarnThreshold)
	for i := range buf {
		buf[i] = &WatchResponse{}
	}
	w := &watchGRPCStream{
		ctx:      ctx,
		closingc: make(chan *watcherStream, 1),
		lg:       zap.New(core),
	}
	ws := &watcherStream{
		initReq:        watchRequest{ctx: t.Context()},
		outc:           make(chan WatchResponse, 1),
		recvc:          make(chan *WatchResponse),
		donec:          make(chan struct{}),
		buf:            buf,
		nextBufWarnLen: watcherStreamBufWarnThreshold,
	}

	w.warnIfBufBacklogged(ws)
	if logs.Len() != 1 {
		t.Fatalf("expected 1 warning log, got %d", logs.Len())
	}
	if ws.nextBufWarnLen != watcherStreamBufWarnThreshold*2 {
		t.Fatalf("expected nextBufWarnLen %d, got %d", watcherStreamBufWarnThreshold*2, ws.nextBufWarnLen)
	}

	w.wg.Add(1)
	go w.serveSubstream(ws, make(chan struct{}))

	for range watcherStreamBufWarnThreshold {
		<-ws.outc
	}
	cancel()
	<-ws.donec

	if ws.nextBufWarnLen != watcherStreamBufWarnThreshold {
		t.Fatalf("expected nextBufWarnLen reset to %d, got %d", watcherStreamBufWarnThreshold, ws.nextBufWarnLen)
	}
}
