package conformance

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/AviaryDevs/solovey-runtime/config/candidate"
	"github.com/AviaryDevs/solovey-runtime/config/entityprojection"
	"github.com/AviaryDevs/solovey-runtime/config/tagrefs"
	"github.com/AviaryDevs/solovey-runtime/core/configcheck"
)

func TestSharedCandidateUsesDesiredStateWithoutPanel(t *testing.T) {
	rows := tagrefs.ProjectionRows{Outbounds: []tagrefs.Entity{
		{ID: 3, Type: "block", Tag: "reject", Options: json.RawMessage(`{}`)},
		{ID: 5, Type: "fixture-not-linked", Tag: "preserved", Options: json.RawMessage(`{"stored":true}`)},
		{ID: 6, Type: "core-failover", Tag: "bundle", Options: json.RawMessage(`{"outbounds":["reject","preserved"]}`)},
	}}
	var renders int
	input := candidate.Input{
		Base:        []byte(`{"route":{"final":"reject","rules":[]}}`),
		ReadDesired: func() (tagrefs.ProjectionRows, error) { return rows, nil },
		Outbounds: func(selected []tagrefs.Entity) ([]json.RawMessage, error) {
			renders++
			if len(selected) != 1 || selected[0].ID != 3 {
				t.Fatalf("shared eligibility did not select the serving rows: %+v", selected)
			}
			return []json.RawMessage{json.RawMessage(`{"type":"block","tag":"reject"}`)}, nil
		},
	}
	result, err := candidate.Build(input, candidate.Policy{})
	if err != nil || len(result.Eligibility.Omitted) != 2 || renders != 1 {
		t.Fatalf("in-memory desired state did not run through the shared pipeline: %+v, %v", result.Eligibility, err)
	}
	var config struct {
		Outbounds []struct{ Type, Tag string }
		Route     struct{ Final string }
	}
	if err := json.Unmarshal(result.Config, &config); err != nil || len(config.Outbounds) != 1 || config.Outbounds[0].Tag != "reject" || config.Route.Final != "reject" {
		t.Fatalf("candidate lost emitted rows or routing: %+v, %v", config, err)
	}
	if err := (configcheck.DryChecker{}).ValidateConfigShape(result.Config); err != nil {
		t.Fatalf("shared provider decoder rejected the complete candidate: %v", err)
	}
	input.Base = []byte(`{"route":{"final":"bundle","rules":[]}}`)
	result, err = candidate.Build(input, candidate.Policy{})
	var rejection *entityprojection.Rejection
	if !errors.As(err, &rejection) || rejection.ReasonCode() != "CAPABILITY_REFERENCE_UNAVAILABLE" || len(result.Eligibility.References) != 1 || result.Eligibility.References[0].Entity.ID != 6 || renders != 1 || result.Config != nil {
		t.Fatalf("referenced unavailable group reached rendering: %+v, %v", result.Eligibility, err)
	}
	if string(rows.Outbounds[1].Options) != `{"stored":true}` {
		t.Fatal("eligibility changed preserved desired state")
	}
}
