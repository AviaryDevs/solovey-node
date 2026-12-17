//go:build with_observability_extra

package conformance

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	feature "github.com/AviaryDevs/solovey-component-observability-extra"
	"github.com/AviaryDevs/solovey-host/componenthost"
	"github.com/AviaryDevs/solovey-host/componenthost/manifest"
	"github.com/AviaryDevs/solovey-host/hostref"
	"github.com/AviaryDevs/solovey-host/observation"
	"github.com/AviaryDevs/solovey-host/scheduler"
	"github.com/robfig/cron/v3"
)

// A finite registration adapter, not a running cron service. Tests explicitly
// dispatch each bounded job; its cancellation/drain is the shared Host source.
type finiteComponentScheduler struct {
	mu   sync.Mutex
	next cron.EntryID
	jobs map[cron.EntryID]*scheduler.ManagedJob
	adds int
}

func newFiniteScheduler() *finiteComponentScheduler {
	return &finiteComponentScheduler{jobs: map[cron.EntryID]*scheduler.ManagedJob{}}
}
func (s *finiteComponentScheduler) AddJob(spec string, job cron.Job) (cron.EntryID, error) {
	if spec != "@every 2s" {
		return 0, errors.New("unapproved fixture schedule")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.next++
	s.adds++
	s.jobs[s.next] = scheduler.NewManagedJob(context.Background(), job, func(ctx context.Context) (context.Context, func(), error) { return ctx, func() {}, nil })
	return s.next, nil
}
func (*finiteComponentScheduler) Schedule(cron.Schedule, cron.Job) cron.EntryID { return 0 }
func (s *finiteComponentScheduler) RemoveJob(id cron.EntryID) {
	s.mu.Lock()
	job := s.jobs[id]
	s.mu.Unlock()
	if job != nil {
		job.CancelAndPrevent()
	}
}
func (s *finiteComponentScheduler) RemoveJobAndWait(ctx context.Context, id cron.EntryID) error {
	s.mu.Lock()
	job := s.jobs[id]
	s.mu.Unlock()
	if job == nil {
		return nil
	}
	job.CancelAndPrevent()
	if err := job.Wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.jobs, id)
	s.mu.Unlock()
	return nil
}
func (s *finiteComponentScheduler) first() *scheduler.ManagedJob {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.jobs[s.next]
}
func (s *finiteComponentScheduler) count() int { s.mu.Lock(); defer s.mu.Unlock(); return len(s.jobs) }

type lifecycleSampler struct {
	observations, cores atomic.Int32
	fail                bool
	entered, release    chan struct{}
}

func (s *lifecycleSampler) CurrentObservabilitySample() observation.ObservabilitySample {
	if s.entered != nil {
		close(s.entered)
		<-s.release
	}
	return observation.ObservabilitySample{DateTime: 1}
}
func (*lifecycleSampler) CurrentCoreSample() observation.CoreSample {
	return observation.CoreSample{DateTime: 1}
}
func (s *lifecycleSampler) RecordObservabilitySample(observation.ObservabilityBucket, observation.ObservabilitySample) error {
	s.observations.Add(1)
	if s.fail {
		return errors.New("sample owner unavailable")
	}
	return nil
}
func (s *lifecycleSampler) RecordCoreSample(observation.ObservabilityBucket, observation.CoreSample) error {
	s.cores.Add(1)
	return nil
}
func (*lifecycleSampler) HistoryForBucket(observation.ObservabilityBucket) ([]observation.ObservabilitySample, error) {
	return nil, nil
}
func (*lifecycleSampler) CoreHistoryForBucket(observation.ObservabilityBucket) ([]observation.CoreSample, error) {
	return nil, nil
}

func selectedEntries(catalog *componenthost.Registry[componenthost.Entry], enabledIDs ...string) func() ([]componenthost.Entry, error) {
	return func() ([]componenthost.Entry, error) {
		registered := catalog.ByID(enabledIDs)
		entries := make([]componenthost.Entry, 0, len(registered))
		for _, item := range registered {
			entries = append(entries, item.Value)
		}
		return entries, nil
	}
}

func registerObservability(t *testing.T, catalog *componenthost.Registry[componenthost.Entry], ports componenthost.Ports, warn func(...any)) string {
	t.Helper()
	descriptor := feature.Manifest()
	if descriptor.ID != "observability-extra" {
		t.Fatal("wrong accepted component descriptor")
	}
	if err := catalog.Register(descriptor, func(valid manifest.Manifest) (componenthost.Entry, error) {
		return componenthost.Entry{ID: valid.ID, Lifecycle: feature.New(warn), Ports: ports}, nil
	}); err != nil {
		t.Fatal(err)
	}
	return descriptor.ID
}

func TestSharedComponentLifecycleUsesAcceptedFeatureAndAllReadinessCases(t *testing.T) {
	for _, state := range []string{"ABSENT", "INSTALLED_DISABLED", "ENABLED_UNSUPPORTED", "ENABLED_UNHEALTHY", "ENABLED_HEALTHY", "UNKNOWN"} {
		t.Run(state, func(t *testing.T) {
			schedule := newFiniteScheduler()
			sampler := &lifecycleSampler{fail: state == "ENABLED_UNHEALTHY"}
			var warnings atomic.Int32
			var catalog componenthost.Registry[componenthost.Entry]
			var observations componenthost.LifecycleObservations
			lifecycle := componenthost.NewSupervisor(observations.NewPublisher(), nil)
			id := "observability-extra"
			if state != "ABSENT" {
				ports := componenthost.Ports{Host: hostref.Local(), Scheduler: schedule, ObservationSampler: sampler}
				if state == "ENABLED_UNSUPPORTED" {
					ports.Scheduler = nil
				}
				id = registerObservability(t, &catalog, ports, func(...any) { warnings.Add(1) })
			}
			admit := selectedEntries(&catalog, id)
			if state == "INSTALLED_DISABLED" {
				admit = selectedEntries(&catalog)
			}
			_, registered := catalog.Lookup(id)
			if registered != (state != "ABSENT") {
				t.Fatal("registration and installation selection are not independent")
			}
			err := lifecycle.Reconcile(t.Context(), admit)
			if state == "ENABLED_UNSUPPORTED" {
				if err == nil || lifecycle.Retained(id) || schedule.count() != 0 || observations.Describe(id, true, true).Phase != componenthost.LifecycleStartFailed {
					t.Fatal("missing lifecycle capability became active")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if state == "ABSENT" || state == "INSTALLED_DISABLED" {
				if lifecycle.Retained(id) || lifecycle.ComponentStarted(id) || schedule.adds != 0 || sampler.observations.Load() != 0 {
					t.Fatal("inactive component has owned activity")
				}
				return
			}
			err = lifecycle.Reconcile(t.Context(), admit)
			if err != nil || !lifecycle.ComponentStarted(id) || schedule.adds != 1 || schedule.count() != 1 {
				t.Fatal("repeated lifecycle duplicated registration", err)
			}
			job := schedule.first()
			if state == "UNKNOWN" {
				if sampler.observations.Load() != 0 {
					t.Fatal("Start fabricated sampling Health")
				}
			} else {
				job.Run()
				if state == "ENABLED_UNHEALTHY" {
					if warnings.Load() != 1 || sampler.cores.Load() != 0 {
						t.Fatal("failed sample became healthy")
					}
				} else if warnings.Load() != 0 || sampler.observations.Load() != 1 || sampler.cores.Load() != 1 {
					t.Fatal("actual sampling not verified")
				}
			}
			err = lifecycle.Reconcile(t.Context(), selectedEntries(&catalog))
			if err != nil || lifecycle.Retained(id) || schedule.count() != 0 || observations.Describe(id, true, true).Phase != componenthost.LifecycleStopped {
				t.Fatal("disable did not release drained resources", err)
			}
			before := sampler.observations.Load()
			job.Run()
			if sampler.observations.Load() != before {
				t.Fatal("disabled worker remained active")
			}
			if err := lifecycle.Stop(t.Context()); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestSharedComponentLifecycleRetainsIncompleteDrainAndLeavesNoWorker(t *testing.T) {
	schedule := newFiniteScheduler()
	sampler := &lifecycleSampler{entered: make(chan struct{}), release: make(chan struct{})}
	var catalog componenthost.Registry[componenthost.Entry]
	var observations componenthost.LifecycleObservations
	lifecycle := componenthost.NewSupervisor(observations.NewPublisher(), nil)
	id := registerObservability(t, &catalog, componenthost.Ports{Host: hostref.Local(), Scheduler: schedule, ObservationSampler: sampler}, nil)
	if err := lifecycle.Reconcile(t.Context(), selectedEntries(&catalog, id)); err != nil {
		t.Fatal(err)
	}
	job := schedule.first()
	done := make(chan struct{})
	go func() { job.Run(); close(done) }()
	var release sync.Once
	unblock := func() { release.Do(func() { close(sampler.release) }) }
	t.Cleanup(unblock)
	<-sampler.entered
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := lifecycle.Stop(ctx)
	if !errors.Is(err, context.Canceled) || !lifecycle.Retained(id) || schedule.count() != 1 || observations.Describe(id, true, true).Phase != componenthost.LifecycleStopFailed {
		t.Fatal("incomplete shutdown lost instance or registration", err)
	}
	unblock()
	<-done
	err = lifecycle.Stop(t.Context())
	if err != nil || lifecycle.Retained(id) || schedule.count() != 0 || observations.Describe(id, true, true).Phase != componenthost.LifecycleStopped {
		t.Fatal("drain retry failed", err)
	}
	before := sampler.observations.Load()
	job.Run()
	if sampler.observations.Load() != before {
		t.Fatal("orphan worker after stop-and-drain")
	}
}
