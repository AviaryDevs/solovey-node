package conformance

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/AviaryDevs/solovey-platform/brokerstate"
)

func TestSharedBrokerDispatchWithoutProductService(t *testing.T) {
	const bootID = "local-test-boot"
	const directory = "test-journal"
	root := filepath.Join(t.TempDir(), directory)
	journal, err := brokerstate.Open(brokerstate.Layout{
		Root: root, DirectoryName: directory, BootID: bootID,
		// The test grants only this private fixture root. An installed
		// broker must supply the actual platform ownership proof.
		VerifyOwner: func(path string) error {
			if !filepath.IsLocal(mustRelativeFixturePath(t, root, path)) {
				return errors.New("path escaped the private journal fixture")
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	payload, digest, err := brokerstate.MarshalPayload("fixture")
	if err != nil {
		t.Fatal(err)
	}
	request := brokerstate.Request{
		ProtocolVersion: brokerstate.ProtocolVersion, BootID: bootID, Role: "local-test",
		CapabilityRevision: brokerstate.Digest([]byte("fixture capabilities")), Verb: "fixture.apply",
		OperationID: "operation", RequestID: "request", IdempotencyKey: "idem",
		Fence:      brokerstate.Fence{Resource: "fixture", Sequence: 1, Token: brokerstate.Digest([]byte("fixture fence"))},
		DeadlineAt: time.Now().Add(time.Minute).UnixMilli(), Payload: payload, PayloadDigest: digest,
	}
	policy := brokerstate.DispatchPolicy{Role: "local-test", BootID: bootID, CapabilityRevision: request.CapabilityRevision, Mutation: true}
	var dispatcher brokerstate.Dispatcher
	calls := 0
	drains := 0
	firstRevision := brokerstate.Digest([]byte("initial local fixture authority"))
	nextRevision := brokerstate.Digest([]byte("next local fixture authority"))
	authority, err := brokerstate.NewAuthority("local fixture attestor", firstRevision, func() { drains++ })
	if err != nil {
		t.Fatal(err)
	}
	lease, err := authority.Acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Release()
	hooks := brokerstate.DispatchHooks{
		Recheck: func() error {
			return lease.WhileCurrent(func() error { return nil })
		},
		Begin: func(digest string, at time.Time) (*brokerstate.Response, *brokerstate.Receipt, error) {
			return journal.Begin(request, brokerstate.Digest([]byte("fixture peer")), digest, at)
		},
		Invoke: func(context.Context) (any, error) {
			calls++
			return "applied", nil
		},
		Commit: func(r *brokerstate.Receipt, response brokerstate.Response, completion brokerstate.CompletionPolicy, at time.Time) (brokerstate.Response, error) {
			return journal.Commit(request, r, response, completion, at)
		},
	}
	first := dispatcher.Dispatch(t.Context(), request, policy, nil, hooks).Response
	if !first.OK || first.Receipt == nil || calls != 1 {
		t.Fatalf("in-process operation was not committed: %+v (calls = %d)", first, calls)
	}
	replay := dispatcher.Dispatch(t.Context(), request, policy, nil, hooks).Response
	if !replay.OK || !replay.Replay || replay.Receipt == nil || replay.Receipt.ReceiptDigest != first.Receipt.ReceiptDigest || calls != 1 {
		t.Fatalf("same operation did not replay the owner journal: %+v (calls = %d)", replay, calls)
	}
	lease.Release()
	rotateContext, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if err := authority.Rotate(rotateContext, "new local fixture attestor", nextRevision); err != nil || authority.Revision() != nextRevision || drains != 1 {
		t.Fatalf("shared authority did not finish bounded rotation: %v (drains = %d)", err, drains)
	}
	denied := dispatcher.Dispatch(t.Context(), request, policy, nil, hooks).Response
	if denied.Code != brokerstate.CodeUnauthorized || denied.Receipt != nil || calls != 1 {
		t.Fatalf("retired authority got an effect or a receipt: %+v (calls = %d)", denied, calls)
	}
}

func mustRelativeFixturePath(t *testing.T, root, path string) string {
	t.Helper()
	relative, err := filepath.Rel(root, path)
	if err != nil {
		t.Fatal(err)
	}
	return relative
}
