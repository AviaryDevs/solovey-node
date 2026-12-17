package conformance

import (
	"errors"
	"testing"

	"github.com/AviaryDevs/solovey-host/componenthost/resources"
	"github.com/AviaryDevs/solovey-host/hostref"
	"github.com/AviaryDevs/solovey-host/network/intent"
	"github.com/AviaryDevs/solovey-host/network/planning"
	"github.com/AviaryDevs/solovey-host/networkidentity"
	"github.com/AviaryDevs/solovey-platform/capability"
	"github.com/AviaryDevs/solovey-runtime/network/planner"
)

func TestSharedPlannerFencesLocalCandidate(t *testing.T) {
	revision := networkidentity.Revision
	local := hostref.Local()
	listener := planner.ResourceBinding{
		ResourceRef: "core:inbound:fixture", Owner: "inbounds",
		DesiredRevision: revision("inbound"), EndpointRevision: revision("local-listener"),
	}
	intent := planner.Intent{
		HostRef: local, Owner: "server-protection", ResourceRef: planner.ProtectionResourceRef,
		DesiredRevision: revision("filtered-peers"), InputRevision: revision("fixture"),
		Purpose: "protection_enforcement", Resources: []planner.ResourceBinding{listener},
	}
	// The adapter presents controlled network facts only. No network writer is
	// linked and neither this fixture nor plan acceptance is kernel authority.
	facts := planner.Facts{
		HostRef: local, Revision: revision("peer-inventory"), CapabilityRevision: revision("adapter"),
		Capability:        capability.Fact{Availability: capability.Available, Backend: "closed-nft-adapter", Reason: "controlled-fixture"},
		InventoryComplete: true, Resources: []planner.ResourceBinding{listener},
	}
	plan, err := planner.Compile(intent, facts)
	if err != nil {
		t.Fatal(err)
	}
	owned := plan.Resources()
	if len(owned) != 1 || owned[0].HostRef != local || owned[0].ResourceRef != intent.ResourceRef ||
		owned[0].PlanRevision != plan.Revision() || owned[0].Allocation != planner.ProtectionAllocation {
		t.Fatalf("unexpected allocated ownership: %+v", owned)
	}
	digest := revision("validated-candidate")
	accepted, err := planner.Accept(plan, facts, digest)
	if err != nil {
		t.Fatal(err)
	}
	if err := planner.CheckAccepted(accepted, facts, digest); err != nil {
		t.Fatalf("exact candidate was rejected: %v", err)
	}
	assertConflict := func(err error, reason planner.Reason) {
		t.Helper()
		var conflict *planner.Conflict
		if !errors.As(err, &conflict) || conflict.Reason != reason {
			t.Fatalf("want conflict %s, got %v", reason, err)
		}
	}
	assertConflict(planner.CheckAccepted(accepted, facts, revision("unvalidated-candidate")), planner.CandidateChanged)
	facts.Revision = revision("stale-inventory-fence")
	assertConflict(planner.CheckAccepted(accepted, facts, digest), planner.StalePlan)
	rollback := planner.RollbackIntent{
		HostRef: local, Owner: intent.Owner, ResourceRef: intent.ResourceRef,
		CurrentRevision: plan.Revision(), CurrentSemantic: digest,
		CurrentMembership: revision("peers"), CheckpointDigest: revision("before-image"),
	}
	if err := planner.CheckRollback(rollback); err != nil {
		t.Fatalf("exact rollback identity was rejected: %v", err)
	}
	rollback.CheckpointDigest = ""
	if err := planner.CheckRollback(rollback); err != nil {
		t.Fatalf("rollback without an optional checkpoint digest was rejected: %v", err)
	}
	rollback.CheckpointDigest = "invalid-before-image-digest"
	assertConflict(planner.CheckRollback(rollback), planner.InvalidIntent)
}

func TestSharedProtectionPlannerAcceptsHostContractWithoutComponent(t *testing.T) {
	revision := networkidentity.Revision
	binding := intent.ResourceBinding{ResourceRef: "core:inbound:fixture", Owner: "inbounds", DesiredRevision: revision("inbound"), EndpointRevision: revision("listener")}
	input := intent.Intent{HostRef: hostref.Local(), Owner: "server-protection", ResourceRef: planning.ProtectionResourceRef,
		DesiredRevision: revision("policy"), InputRevision: revision("input"), Purpose: "protection_enforcement", Resources: []intent.ResourceBinding{binding}}
	facts := planning.Facts{HostRef: input.HostRef, Revision: revision("inventory"), CapabilityRevision: revision("adapter"), InventoryComplete: true,
		Capability: planning.CapabilityFact{Availability: planning.CapabilityAvailable, Backend: "closed-nft-adapter", Reason: "fixture"}, Resources: input.Resources}
	port := planner.ProtectionPort{}
	plan, err := port.CompileProtection(intent.ProtectionEnforcementIntent{Binding: input, ArtifactRevision: input.DesiredRevision, Mode: planning.ProtectionEndpointMode,
		Limits: intent.ProtectionLimits{MaxElements: 4096, DefaultTTLSeconds: 14400, MaxTTLSeconds: 86400},
		Rates:  intent.ProtectionRates{Gray: intent.PacketLimit{Rate: 5, Burst: 10}, Rate: intent.PacketLimit{Rate: 20, Burst: 40}, Quarantine: intent.PacketLimit{Rate: 2, Burst: 4}},
		Endpoints: []intent.ProtectionEndpoint{{Binding: binding, Key: resources.PublicEndpointKey{Network: resources.NetworkTCP,
			AddressFamily: resources.AddressFamilyIPv4, BindAddress: "127.0.0.1", Port: 8443}}}}, facts)
	if err != nil {
		t.Fatal(err)
	}
	digest := revision("candidate")
	receipt, err := port.Accept(plan, facts, digest)
	if err != nil || receipt.PlanRevision() != plan.Revision() || port.CheckAccepted(receipt, facts, digest) != nil {
		t.Fatalf("shared port did not preserve accepted candidate identity: %v", err)
	}
	var conflict *planning.Conflict
	if err := port.CheckAccepted(struct{ planning.Accepted }{receipt}, facts, digest); !errors.As(err, &conflict) || conflict.Reason != planning.CandidateChanged {
		t.Fatalf("lookalike receipt was not rejected: %v", err)
	}
}
