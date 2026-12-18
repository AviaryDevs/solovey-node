package conformance

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AviaryDevs/solovey-host/componenthost/hostsurface"
	"github.com/AviaryDevs/solovey-host/componenthost/managementevidence"
	"github.com/AviaryDevs/solovey-host/componenthost/resources"
	"github.com/AviaryDevs/solovey-runtime/config/protocol"
	"github.com/AviaryDevs/solovey-runtime/core/runtime"
	"github.com/AviaryDevs/solovey-runtime/subscriptions/external"
)

func TestSharedProtocolProjectsHistoricalOptionsThenValidatesNativeShape(t *testing.T) {
	const saved = `{"inbounds":[{"type":"hysteria","tag":"fixture","recv_window_client":0}]}`
	source := []byte(saved)
	projection, err := protocol.PrepareConfigUpgrade(source)
	if err != nil || string(source) != saved || bytes.Contains(projection.Candidate, []byte(`"recv_window_client"`)) || !bytes.Contains(projection.Candidate, []byte(`"stream_receive_window":0`)) {
		t.Fatalf("historical option was not projected with zero and source preserved: %s, %v", projection.Candidate, err)
	}
	validator := protocol.Validator{}
	if got := validator.ConfigFindings(projection.Candidate); len(got) != 0 {
		t.Fatalf("selected provider rejected the projection: %#v", got)
	}
	invalid := json.RawMessage(`{"stream_receive_window":-1}`)
	if got := validator.CurrentFindings("tuic", "outbound", "fixture", invalid); len(got) != 1 || got[0].Code != "PROTOCOL_SIZE_INVALID" {
		t.Fatalf("negative option was not rejected through Runtime: %#v", got)
	}
}

func TestSharedProbeRunsTemporaryCoreWithoutComponentComposition(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	outbounds := []json.RawMessage{json.RawMessage(`{"type":"direct","tag":"fixture"}`)}
	if result := runtime.CheckTemporaryOutbounds(ctx, outbounds, []string{"missing", "fixture"}, server.URL); !result.OK {
		t.Fatalf("shared temporary Core did not reach the admitted fixture: %+v", result)
	}
}

func TestSharedSubscriptionFetchUsesConsumerEgressPolicy(t *testing.T) {
	const sourceHeader = "X-Subscription-Fixture"
	const body = "subscription fixture"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/source":
			if r.Header.Get(sourceHeader) != "fixture" {
				http.Error(w, "missing source header", http.StatusBadRequest)
				return
			}
			http.Redirect(w, r, "/next", http.StatusFound)
		case "/next":
			if r.Header.Get(sourceHeader) != "" {
				http.Error(w, "source header crossed redirect", http.StatusBadRequest)
				return
			}
			_, _ = io.WriteString(w, body)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	destination := server.Listener.Addr().String()
	fixtureIP := netip.MustParseAddrPort(destination).Addr()
	client := external.New(external.Policy{IsBlockedAddr: func(addr netip.Addr) bool {
		return addr.Unmap() != fixtureIP
	}})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	headers := http.Header{sourceHeader: {"fixture"}}
	if got, err := client.FetchWithHeadersContext(ctx, server.URL+"/source", "", headers); err != nil || got != body {
		t.Fatalf("direct transport did not fetch the allowed source: %q, %v", got, err)
	}
	var dialed atomic.Bool
	outbound := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		if address != destination {
			return nil, errors.New("unexpected outbound fixture target")
		}
		dialed.Store(true)
		return (&net.Dialer{}).DialContext(ctx, network, address)
	}}}
	t.Cleanup(outbound.CloseIdleConnections)
	if got, err := client.FetchWithOutboundContext(ctx, server.URL+"/source", "", headers, outbound); err != nil || got != body || !dialed.Load() {
		t.Fatalf("selected dialer was not used with the same redirect checks: %q, %v", got, err)
	}
	dialed.Store(false)
	if _, err := external.New(external.Policy{}).FetchWithOutboundContext(ctx, server.URL+"/source", "", headers, outbound); err == nil || dialed.Load() {
		t.Fatalf("missing consumer policy did not block dialing: %v", err)
	}
}

type localRecoveryEvidence resources.RecoveryPathV1

func (localRecoveryEvidence) ProviderID() string { return "local-console" }
func (e localRecoveryEvidence) RecoveryPaths(context.Context, time.Time) ([]resources.RecoveryPathV1, error) {
	return []resources.RecoveryPathV1{resources.RecoveryPathV1(e)}, nil
}

func TestSharedManagementEvidenceFencesLocalConfigurationChange(t *testing.T) {
	now := time.Unix(10_000, 0).UTC()
	saved := resources.ProtectableResource{ID: "core:fixture:admin", Kind: "local_admin", Owner: "fixture", Protocol: "tcp", Listen: "127.0.0.1", Port: 2053,
		Capabilities: resources.ProtectableResourceCapabilities{ConfigRevision: strings.Repeat("a", 64), OwnerRevision: strings.Repeat("b", 64)}}
	endpoints := func() []resources.ManagementEndpointV1 {
		return managementevidence.Endpoints([]resources.ProtectableResource{saved}, hostsurface.Snapshot{}, now, func(kind string) (resources.ManagementServiceKind, bool) {
			return resources.ManagementOtherAdmin, kind == "local_admin"
		})
	}
	current := endpoints()
	if len(current) != 1 || !current[0].ConfiguredIntent || current[0].ObservedListener {
		t.Fatalf("configured Node endpoint was not kept distinct from a live listener: %#v", current)
	}
	registry := managementevidence.NewEvidenceRegistry()
	stop, err := registry.Register(localRecoveryEvidence{Schema: resources.RecoveryPathSchemaV1, ID: "local-proof", EndpointID: current[0].ID, PrincipalID: "fixture",
		Kind: string(current[0].ServiceKind), VerificationMethod: "provider_console", EvidenceProvider: "local-console", TargetOperation: "fixture", OperationBound: true,
		IndependenceClass: "provider_control_plane", VerificationState: "verified", VerifiedAt: now.Add(-time.Second).Unix(), ExpiresAt: now.Add(time.Minute).Unix(), Revision: 1,
		ConfigurationRevision: saved.Capabilities.ConfigRevision, SourceRevision: saved.Capabilities.OwnerRevision})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	snapshot := registry.Snapshot(context.Background(), now)
	if len(snapshot.Paths) != 1 || !resources.RecoveryPathFresh(managementevidence.Effective(snapshot.Paths[0], current, now), now) {
		t.Fatalf("independent recovery evidence did not reach the shared owner's fence: %#v", snapshot)
	}
	saved.Capabilities.ConfigRevision = strings.Repeat("c", 64)
	if got := managementevidence.Effective(snapshot.Paths[0], endpoints(), now); got.VerificationState != "invalidated" || resources.RecoveryPathFresh(got, now) {
		t.Fatalf("old recovery evidence survived the configuration change: %#v", got)
	}
}
