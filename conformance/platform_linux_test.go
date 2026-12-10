//go:build linux

package conformance

import (
	"testing"

	"github.com/AviaryDevs/solovey-platform/mountevidence"
)

func TestReadOnlyPlatformObservation(t *testing.T) {
	target := t.TempDir()
	first, err := mountevidence.ObserveUniqueMount(target)
	if err != nil {
		t.Fatal(err)
	}
	second, err := mountevidence.ObserveUniqueMount(target)
	if err != nil {
		t.Fatal(err)
	}
	if first.Target != target || first.MountID == 0 || len(first.Revision) != 64 || second.Revision != first.Revision {
		t.Fatalf("unbound or unstable mount observation: %+v and %+v", first, second)
	}
}
