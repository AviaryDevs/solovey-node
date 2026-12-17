//go:build linux

package conformance

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/AviaryDevs/solovey-platform/containerfacts"
	"github.com/AviaryDevs/solovey-platform/memoryevidence"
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

func TestSharedPlatformObservesLocalProcessWithoutContainerAuthority(t *testing.T) {
	facts, err := containerfacts.ObserveSelf()
	if err != nil {
		t.Fatal(err)
	}
	if facts.UID != os.Geteuid() || facts.GID != os.Getegid() || !facts.CapabilitiesKnown ||
		(!facts.Mounts.Has("/", "ro", "") && !facts.Mounts.Has("/", "rw", "")) {
		t.Fatalf("current process and mount facts are incomplete: %+v", facts)
	}
}

func TestSharedPlatformReadsAdmittedMemoryHierarchy(t *testing.T) {
	root := t.TempDir()
	leaf := filepath.Join(root, "fixture")
	if err := os.Mkdir(leaf, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]string{"memory.current": "25\n", "memory.max": "100\n", "memory.high": "40\n"} {
		if err := os.WriteFile(filepath.Join(leaf, name), []byte(value), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// These are file fixtures, not a change to a live cgroup. Broker-side
	// mount and peer attestation is not necessary to exercise the reader.
	limits, err := memoryevidence.ReadDescendantHeadroom(root, "/fixture")
	if err != nil || !limits.Hard.Finite || limits.Hard.Bytes != 75 || !limits.High.Finite || limits.High.Bytes != 15 {
		t.Fatalf("read-only memory evidence = %+v, %v", limits, err)
	}
}
