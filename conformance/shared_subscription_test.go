package conformance

import (
	"testing"

	"github.com/AviaryDevs/solovey-host/subscriptions/canonical"
	"github.com/AviaryDevs/solovey-host/subscriptions/parseport"
	"github.com/AviaryDevs/solovey-runtime/subscriptions/parser"
)

func TestSharedSubscriptionParserHasNoFetchOrComponentRequirement(t *testing.T) {
	var source parseport.Parser = parser.SourceParser{}
	const input = "vless://11111111-1111-4111-8111-111111111111@proxy.example.invalid:443?type=ws&security=tls&path=%2Ffixture#example"
	result, err := source.Parse(t.Context(), []byte(input), parseport.Options{Format: canonical.FormatURI})
	if err != nil {
		t.Fatalf("shared URI parser rejected the fixture: %v", err)
	}
	if len(result.Outbounds) != 1 || len(result.Canonical.Connections) != 1 {
		t.Fatal("shared parser did not produce exactly one canonical endpoint")
	}
	endpoint := result.Canonical.Connections[0]
	if endpoint.Protocol != "vless" || endpoint.Endpoint.Server != "proxy.example.invalid" || endpoint.Endpoint.Port != "443" ||
		endpoint.Transport.Type != "ws" || endpoint.Transport.Path != "/fixture" || !endpoint.TLS.Enabled {
		t.Fatal("shared parser lost endpoint, transport or TLS facts")
	}
}
