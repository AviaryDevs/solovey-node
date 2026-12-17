//go:build with_quic && with_grpc

package conformance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/AviaryDevs/solovey-runtime/config/baseconfig"
	"github.com/AviaryDevs/solovey-runtime/config/rules"
	"github.com/AviaryDevs/solovey-runtime/core/entityapply"
	"github.com/AviaryDevs/solovey-runtime/core/restart"
	coreruntime "github.com/AviaryDevs/solovey-runtime/core/runtime"
)

func TestSharedCoreValidatesAppliesAndRecoversOneGeneration(t *testing.T) {
	core := coreruntime.NewCore()
	t.Cleanup(func() {
		if err := core.Stop(); err != nil {
			t.Error(err)
		}
	})
	ctx := t.Context()

	invalid, err := baseconfig.MergeRuntimeConfig(
		json.RawMessage(`{"route":{"rules":[{"type":"logical","mode":"and","rules":[]}]}}`),
		baseconfig.RuntimeSections{},
	)
	if err != nil {
		t.Fatal(err)
	}
	var finding *rules.RuleConditionError
	if err := core.Start(invalid); !errors.As(err, &finding) || finding.Finding.Code != "empty_logical_rule" || core.IsRunning() {
		t.Fatalf("invalid desired state crossed the Runtime validation boundary: %v", err)
	}
	if status := core.RuntimeStatus(ctx); status.State != "stopped_by_error" || status.APIAvailable || status.Generation != "" {
		t.Fatalf("failure leaked an active generation: %+v", status)
	}

	// Only Core's existing ephemeral loopback control socket is needed. No
	// inbound, routed traffic, TUN, external DNS query or privileged operation.
	config, err := baseconfig.MergeRuntimeConfig(
		json.RawMessage(`{"log":{"disabled":true},"route":{"final":"local-choice"}}`),
		baseconfig.RuntimeSections{Outbounds: json.RawMessage(`[
			{"type":"direct","tag":"local-direct"},
			{"type":"block","tag":"local-block"},
			{"type":"selector","tag":"local-choice","outbounds":["local-direct","local-block"],"default":"local-block"}
		]`)},
	)
	if err != nil {
		t.Fatal(err)
	}
	start := func() string {
		t.Helper()
		if err := core.Start(config); err != nil {
			t.Fatal(err)
		}
		status := core.RuntimeStatus(ctx)
		if status.State != "running" || !status.APIAvailable || status.Generation == "" || status.StartedAt <= 0 {
			t.Fatalf("provider did not start its real control path: %+v", status)
		}
		view, err := core.Groups(ctx, status.Generation)
		if err != nil || view.Generation != status.Generation || len(view.Groups) != 1 {
			t.Fatalf("accepted generation lost its group: %+v %v", view, err)
		}
		group := view.Groups[0]
		if group.Tag != "local-choice" || !group.Selectable || group.Selected != "local-block" || len(group.Items) != 2 {
			t.Fatalf("provider did not compose the intended group: %+v", group)
		}
		return status.Generation
	}
	first := start()
	if err := core.Start(config); !errors.Is(err, coreruntime.ErrAlreadyRunning) {
		t.Fatalf("duplicate start lost the lifecycle fence: %v", err)
	}
	if err := core.AddOutbound([]byte(`{"type":"unsupported-fixture","tag":"rejected"}`)); err == nil {
		t.Fatal("invalid update became observable")
	}
	if err := core.ValidateOutbound("rejected"); !errors.Is(err, coreruntime.ErrOutboundNotFound) {
		t.Fatalf("invalid update acquired a resource: %v", err)
	}
	if err := core.AddOutbound([]byte(`{"type":"block","tag":"fixture-hot"}`)); err != nil {
		t.Fatal(err)
	}
	if err := core.ValidateOutbound("fixture-hot"); err != nil {
		t.Fatalf("applied config missing from the live provider: %v", err)
	}
	if err := core.RemoveOutbound("fixture-hot"); err != nil {
		t.Fatal(err)
	}
	if err := core.ValidateOutbound("fixture-hot"); !errors.Is(err, coreruntime.ErrOutboundNotFound) {
		t.Fatalf("removed config remains active: %v", err)
	}
	if status := core.RuntimeStatus(ctx); status.Generation != first {
		t.Fatalf("hot apply changed Core generation: %+v", status)
	}
	var plan entityapply.Plan
	plan.MergeOutboundChange(&entityapply.Change{ReloadIDs: []uint{5, 5}})
	serial := restart.NewManager(time.Second, nil)
	var second string
	partialCalls, recoveries := 0, 0
	apply := func() error {
		return entityapply.ApplyCommitted(plan, entityapply.CommittedCore{
			IsRunning: core.IsRunning,
			Start:     func() error { return core.Start(config) },
			ApplyObjects: func(changes entityapply.Changes) error {
				if !slices.Equal(changes.Outbounds.ReloadIDs, []uint{5}) {
					t.Fatalf("committed reload identity was not retained: %+v", changes)
				}
				partialCalls++
				// The fixture's admitted store cannot supply a usable partial row.
				return core.AddOutbound([]byte(`{"type":"unsupported-fixture","tag":"invalid-partial"}`))
			},
			Restart: func() error {
				recoveries++
				if err := core.Stop(); err != nil {
					return err
				}
				if _, err := core.Groups(ctx, first); !errors.Is(err, coreruntime.ErrCoreUnavailable) {
					return fmt.Errorf("stopped generation still readable: %v", err)
				}
				second = start()
				return nil
			},
		})
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := serial.RunBlockingContext(canceled, apply); !errors.Is(err, context.Canceled) || partialCalls != 0 || recoveries != 0 {
		t.Fatalf("canceled ownership wait crossed the apply boundary: %v", err)
	}
	if err := serial.RunBlockingContext(ctx, apply); err != nil || partialCalls != 1 || recoveries != 1 || second == "" || second == first {
		t.Fatalf("committed change did not recover exactly once: prior=%s current=%s apply=%d recovery=%d err=%v", first, second, partialCalls, recoveries, err)
	}
	if _, err := core.Groups(ctx, first); !errors.Is(err, coreruntime.ErrStaleGeneration) {
		t.Fatalf("retired Core generation remained addressable after recovery: %v", err)
	}
}
