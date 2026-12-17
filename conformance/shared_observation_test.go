package conformance

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/AviaryDevs/solovey-host/componenthost/deploymentidentity"
	"github.com/AviaryDevs/solovey-host/componenthost/resources"
	inbound "github.com/AviaryDevs/solovey-host/coreruntime/inboundcontrol"
	identity "github.com/AviaryDevs/solovey-host/networkidentity"
	"github.com/AviaryDevs/solovey-host/resourcepressure"
	"github.com/AviaryDevs/solovey-platform/network/localevidence"
	"github.com/AviaryDevs/solovey-runtime/config/semanticjson"
	"github.com/AviaryDevs/solovey-runtime/core/failover"
	"github.com/AviaryDevs/solovey-runtime/core/inboundmutation"
	"github.com/AviaryDevs/solovey-runtime/core/inboundshape"
	"github.com/AviaryDevs/solovey-runtime/core/resourceinventory"
	"github.com/AviaryDevs/solovey-runtime/core/transportshape"
)

// The companion Core test uses the live provider. This read port isolates
// typed observation from sockets and credentials; no listener is started here.
type configuredInboundFixture struct{ digest string }

func TestSharedFallbackMutationReturnsNativeBeforeImage(t *testing.T) {
	before := []byte(`{"fallback":{"server":"configured.example.invalid","server_port":443},"listen_port":9443}`)
	target := inboundmutation.Target{Server: "127.0.0.1", Port: 8443}
	updated, previous, err := inboundmutation.PatchTrojanFallback(before, target)
	if err != nil || previous.Server != "configured.example.invalid" || previous.Port != 443 {
		t.Fatalf("native fallback mutation lost its before-image: %v", err)
	}
	restored, applied, err := inboundmutation.PatchTrojanFallback(updated, previous)
	if err != nil || string(restored) != string(before) || applied != target {
		t.Fatalf("native before-image did not restore the original options: %v", err)
	}
}

func (r configuredInboundFixture) LookupInbound(tag string) (bool, string, string, bool) {
	return true, "socks", tag, true
}

func (r configuredInboundFixture) LookupInboundExact(tag string) (bool, string, string, string, uint64, bool) {
	return true, "socks", tag, r.digest, 3, true
}

func TestSharedTypedInboundObservationRequiresExactRevision(t *testing.T) {
	const configured = `{"type":"socks","tag":"fixture-socks","listen":"127.0.0.1","listen_port":1080,"users":[{"username":"fixture-user","password":"fixture-secret"}]}`
	raw := json.RawMessage(configured)
	digest, err := semanticjson.Digest(raw)
	if err != nil {
		t.Fatal(err)
	}
	source := inboundshape.Source{ID: 8, Tag: "fixture-socks", Type: "socks", Options: raw, Configured: raw, ExpectedRuntimeDigest: digest}
	observe := func(actual string) inbound.InboundFallbackSnapshotV1 {
		return inboundshape.Inspect(source, inbound.CoreRuntimeIdentityV1{}, configuredInboundFixture{actual}, inboundshape.CapabilityPolicy{})
	}
	match := observe(digest)
	if match.InboundDatabaseID != 8 || match.Listener.Port != 1080 || !match.Authentication.Expected || match.Authentication.Count != 1 ||
		match.ConfigurationRevision == "" || !match.Effective.ConfigurationProven {
		t.Fatalf("typed local observation lost admitted facts: %+v", match)
	}
	stale := observe(strings.Repeat("c", 64))
	if stale.Effective.ConfigurationProven || stale.ConfigurationRevision != match.ConfigurationRevision {
		t.Fatalf("unmatched provider state became proof of saved configuration: %+v", stale)
	}
	projection, err := json.Marshal(match)
	if err != nil || strings.Contains(string(projection), "fixture-user") || strings.Contains(string(projection), "fixture-secret") {
		t.Fatal("observation is not a serializable redacted fact", err)
	}
}

func TestSharedFailoverUsesAdmittedProbeAndSelector(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	monitor := failover.NewMonitor(func() time.Time { return now })
	group := failover.Group{Tag: "fixture", Members: []string{"local-a", "local-b"}, Enabled: true,
		Interval: time.Second, Hysteresis: 2, AllDownPolicy: failover.AllDownPolicyBlock}
	active, switches := "local-a", 0
	up := true
	ports := failover.Ports{
		Probe:  func(_ context.Context, member, _ string) bool { return up && member == "local-b" },
		Active: func(string) (string, bool) { return active, true },
		Select: func(_, next string) error { active, switches = next, switches+1; return nil },
	}
	if got, ran, err := monitor.Tick(t.Context(), group, "", ports); err != nil || !ran || got.Decision.Reason != "failover" || active != "local-b" || switches != 1 {
		t.Fatalf("shared monitor failed to select a live member: %+v, ran=%v, err=%v", got, ran, err)
	}
	if _, ran, err := monitor.Tick(t.Context(), group, "", ports); ran || err != nil || switches != 1 {
		t.Fatal("early tick was not inert")
	}
	now = now.Add(group.Interval)
	up = false
	if got, ran, err := monitor.Tick(t.Context(), group, "", ports); err != nil || !ran || !got.AllDownEdge || active != failover.FailoverRejectOutboundTag || switches != 2 {
		t.Fatalf("all-down policy bypassed the shared decision: %+v, ran=%v, err=%v", got, ran, err)
	}
}

func TestSharedEndpointProposalNeedsNoPanelAuthorityStore(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	revision := resources.Revision("fixture")
	snapshot := inbound.InboundFallbackSnapshotV1{
		Schema: inbound.InboundSnapshotSchemaV1, ResourceID: "core:inbound:9", InboundDatabaseID: 9,
		Tag: "fixture-trojan", Type: "trojan", ConfigurationRevision: revision, InboundOptionsDigest: revision,
		Listener:   inbound.ListenerShapeV1{Network: "tcp", Bind: "127.0.0.1", AddressFamily: "ipv4", Port: 2443},
		Capability: inbound.NativeFallbackCapabilityV1{Disposition: inbound.CapabilitySupported, CapabilityResolverRevision: revision},
		Effective:  inbound.EffectiveInboundV1{RuntimeAvailable: true, Present: true, Tag: "fixture-trojan", Type: "trojan", Revision: revision, ConfigurationProven: true},
	}
	facts := resourceinventory.ProjectFronting([]inbound.InboundFallbackSnapshotV1{snapshot}, deploymentidentity.ExpectedApplicationOwnerV1{}, now)
	if len(facts) != 1 {
		t.Fatalf("unexpected backend facts: %+v", facts)
	}
	ref, err := resources.ReferenceFrontingBackendV1(facts[0].Fact, resources.ProxyModeOff, now)
	if err != nil {
		t.Fatal(err)
	}
	id, proposal, err := resourceinventory.ProposeFrontingLease(facts, resources.AcquireEndpointLeaseRequestV1{
		RequestID: "reserve", HolderID: "fixture", Purpose: resources.EndpointLeasePurposeL4FrontingV1,
		ExactReference: ref, FreshnessSeconds: 120,
	}, now)
	if err != nil || id != 9 || proposal.State != resources.EndpointLeaseReserved {
		t.Fatalf("lease proposal=%+v id=%d error=%v", proposal, id, err)
	}
	cas := resources.EndpointLeaseCASV1{RequestID: "fence", LeaseID: proposal.LeaseID, ExpectedRevision: proposal.LeaseRevision}
	fenced, err := resourceinventory.AdvanceFrontingLease(proposal, cas, resources.EndpointLeaseFence, now)
	if err != nil || fenced.State != resources.EndpointLeaseMutationPending {
		t.Fatalf("transition=%+v error=%v", fenced, err)
	}
	if _, err := resourceinventory.AdvanceFrontingLease(fenced, cas, resources.EndpointLeaseActivate, now); !errors.Is(err, resources.ErrEndpointLeaseConflictV1) {
		t.Fatalf("old revision permitted a transition: %v", err)
	}
}

func TestSharedTransportAndInterfaceEvidenceStayReadOnly(t *testing.T) {
	outer, err := transportshape.ProjectOutbound("http", json.RawMessage(`{"server":"proxy.example.invalid","server_port":8443}`))
	if err != nil || !outer.Valid() || outer.Port != 8443 || outer.Transports() != transportshape.OuterTCP {
		t.Fatalf("shared outer transport=%+v error=%v", outer, err)
	}
	provider := localevidence.NewHostIngressScopeProviderV1()
	snapshot := provider.LocalHostNetworkIdentity(t.Context(), resources.ResourceSnapshot{})
	if snapshot.Schema != identity.SchemaV1 || !snapshot.Host.IsLocal() || snapshot.Revision == "" || len(snapshot.Interfaces) == 0 {
		t.Fatalf("local interface observation did not yield a local identity: %s (%s)", snapshot.Schema, snapshot.InterfaceEvidence.Reason)
	}
	observed, err := provider.ForwardedIngressScopesV1(t.Context(), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	for _, fact := range observed {
		if fact.ForwardedIngress {
			t.Fatal("ordinary interface observation inferred forwarding authority")
		}
	}
}

func TestSharedPressureEvaluatorRejectsStaleEvidence(t *testing.T) {
	const id = "fixture.memory.used_ratio"
	evaluator, err := resourcepressure.NewEvaluator([]resourcepressure.Threshold{{ID: id, Direction: resourcepressure.HigherIsWorse,
		Warning: .7, Constrained: .85, Critical: .95, Required: true}})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_800_000_000, 0)
	var fresh resourcepressure.Snapshot
	for range 2 {
		fresh = evaluator.Evaluate(now, []resourcepressure.Signal{{ID: id, Status: resourcepressure.ProviderSupported,
			Value: .4, Unit: "ratio", ObservedAt: now.Unix(), ExpiresAt: now.Add(resourcepressure.DefaultFreshness).Unix()}})
		now = now.Add(resourcepressure.SampleInterval)
	}
	if fresh.State != resourcepressure.StateNormal || len(fresh.Signals) != 1 {
		t.Fatalf("fresh headless signal did not establish normal pressure: %+v", fresh)
	}
	stale := evaluator.Evaluate(now.Add(resourcepressure.DefaultFreshness), fresh.Signals)
	if len(stale.Signals) != 1 || stale.Signals[0].Status == resourcepressure.ProviderSupported {
		t.Fatalf("old signal remained authoritative: %+v", stale)
	}
}
