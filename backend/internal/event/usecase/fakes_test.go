package usecase

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/ARAFATH-SH/researchsphere/backend/internal/event/domain"
)

// In-memory fakes of the venue store, the import's own store and its feeds, for the rules of
// FR-14, FR-15.1 and FR-14.5. The SQL is tested by the integration tests.

// venueFields is the fixed list of migration 000039, as the store returns it.
var venueFields = func() []domain.Field {
	keys := []string{"medical_imaging", "explainable_ai", "bangla_nlp", "climate_modelling", "public_health_epidemiology",
		"materials_science", "robotics", "agri_remote_sensing", "renewable_energy", "water_resources", "cybersecurity",
		"genomics_bioinformatics", "development_economics", "education_technology", "structural_engineering",
		"urban_transport", "marine_fisheries", "wireless_networks", "drug_discovery", "mental_health", "other"}
	out := make([]domain.Field, len(keys))
	for i, k := range keys {
		out[i] = domain.Field{Key: k, Label: k}
	}
	return out
}()

// fakeVenueStore keeps venues and audit rows. Its transactor (venueTx) puts them back on a
// failed transaction, as a rollback would.
type fakeVenueStore struct {
	mu         sync.Mutex
	venues     map[string]domain.Venue
	removed    map[string]bool
	actions    []domain.Action
	queries    []domain.Query
	next       int
	fieldsErr  error
	adminErr   error
	updateErr  error
	importLock int
	lowPrio    int
}

var _ domain.Store = (*fakeVenueStore)(nil)

func newFakeVenueStore() *fakeVenueStore {
	return &fakeVenueStore{venues: map[string]domain.Venue{}, removed: map[string]bool{}}
}

func (s *fakeVenueStore) Fields(context.Context) ([]domain.Field, error) {
	return venueFields, s.fieldsErr
}

func (s *fakeVenueStore) List(_ context.Context, q domain.Query) (domain.Page, error) {
	s.queries = append(s.queries, q)
	return domain.Page{Total: len(s.venues)}, nil
}

func (s *fakeVenueStore) Get(_ context.Context, id string) (domain.Venue, error) {
	v, ok := s.venues[id]
	if !ok || s.removed[id] {
		return domain.Venue{}, domain.ErrNotFound
	}
	return v, nil
}

func (s *fakeVenueStore) GetForUpdate(ctx context.Context, id string) (domain.Venue, error) {
	return s.Get(ctx, id)
}

func (s *fakeVenueStore) Create(_ context.Context, v domain.Venue, _ string) (string, error) {
	s.next++
	v.ID = fmt.Sprintf("venue%03d", s.next)
	s.venues[v.ID] = v
	return v.ID, nil
}

func (s *fakeVenueStore) Update(_ context.Context, v domain.Venue) error {
	if s.updateErr != nil {
		return s.updateErr
	}
	old := s.venues[v.ID]
	v.LockedAt = old.LockedAt
	s.venues[v.ID] = v
	return nil
}

func (s *fakeVenueStore) Lock(_ context.Context, id string, at time.Time) error {
	v := s.venues[id]
	if v.LockedAt.IsZero() {
		v.LockedAt = at
	}
	s.venues[id] = v
	return nil
}

func (s *fakeVenueStore) Remove(_ context.Context, id, _, _ string, _ time.Time) error {
	if _, ok := s.venues[id]; !ok || s.removed[id] {
		return domain.ErrNotFound
	}
	s.removed[id] = true
	return nil
}

func (s *fakeVenueStore) Record(_ context.Context, a domain.Action) error {
	s.actions = append(s.actions, a)
	return nil
}

func (s *fakeVenueStore) AdminName(_ context.Context, userID string) (string, error) {
	return "Name of " + userID, s.adminErr
}

func (s *fakeVenueStore) LockImports(context.Context) error {
	s.importLock++
	return nil
}

func (s *fakeVenueStore) ImportedByKeys(_ context.Context, source domain.Source, keys []string) (map[string]domain.Imported, error) {
	out := map[string]domain.Imported{}
	for _, v := range s.venues {
		if v.Source == source && slices.Contains(keys, v.SourceKey) {
			out[v.SourceKey] = domain.Imported{Venue: v, Removed: s.removed[v.ID]}
		}
	}
	return out, nil
}

func (s *fakeVenueStore) LowEmbeddingPriority(context.Context) error {
	s.lowPrio++
	return nil
}

// venueTx runs fn and, when it fails, puts the venue store back as it was.
type venueTx struct {
	store *fakeVenueStore
	calls int
}

func (x *venueTx) InTx(ctx context.Context, fn func(context.Context) error) error {
	x.calls++
	s := x.store
	s.mu.Lock()
	venues, removed, actions, next := maps.Clone(s.venues), maps.Clone(s.removed), slices.Clone(s.actions), s.next
	s.mu.Unlock()
	err := fn(ctx)
	if err != nil {
		s.mu.Lock()
		s.venues, s.removed, s.actions, s.next = venues, removed, actions, next
		s.mu.Unlock()
	}
	return err
}

// fakeWatcher counts the changes it was told of.
type fakeWatcher struct {
	mu sync.Mutex
	n  int
}

func (w *fakeWatcher) VenuesChanged(context.Context) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.n++
}

func (w *fakeWatcher) count() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.n
}

// fakeSyncStore keeps the import's own state.
type fakeSyncStore struct {
	mu        sync.Mutex
	states    map[domain.Source]domain.SourceState
	files     map[domain.Source][]domain.RepoFile
	runs      []domain.SyncRun // as started
	finished  []domain.SyncRun
	links     map[string]domain.LinkCheck
	saved     map[string]domain.LinkCheck
	staleFail int
	lockErr   error
}

func newFakeSyncStore() *fakeSyncStore {
	return &fakeSyncStore{states: map[domain.Source]domain.SourceState{}, files: map[domain.Source][]domain.RepoFile{},
		links: map[string]domain.LinkCheck{}}
}

func (s *fakeSyncStore) LockSource(_ context.Context, source domain.Source) (domain.SourceState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lockErr != nil {
		return domain.SourceState{}, s.lockErr
	}
	st := s.states[source]
	st.Source = source
	return st, nil
}

func (s *fakeSyncStore) SaveSource(_ context.Context, st domain.SourceState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	repo := s.states[st.Source].Repo
	st.Repo = repo
	s.states[st.Source] = st
	return nil
}

func (s *fakeSyncStore) SaveRepoState(_ context.Context, source domain.Source, r domain.RepoState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.states[source]
	st.Source, st.Repo = source, r
	s.states[source] = st
	return nil
}

func (s *fakeSyncStore) Sources(context.Context) ([]domain.SourceState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Collect(maps.Values(s.states)), nil
}

func (s *fakeSyncStore) Files(_ context.Context, source domain.Source) ([]domain.RepoFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.files[source], nil
}

func (s *fakeSyncStore) SaveFiles(_ context.Context, source domain.Source, full bool, files []domain.RepoFile, deleted []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.files[source] = mergeFiles(s.files[source], domain.RepoFetch{Changed: true, Full: full, Files: files, Deleted: deleted})
	return nil
}

func (s *fakeSyncStore) StartRun(_ context.Context, r domain.SyncRun) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r.ID = fmt.Sprintf("run%d", len(s.runs)+1)
	s.runs = append(s.runs, r)
	return r.ID, nil
}

func (s *fakeSyncStore) FinishRun(_ context.Context, r domain.SyncRun) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.finished = append(s.finished, r)
	return nil
}

func (s *fakeSyncStore) FailStaleRuns(context.Context, domain.Source, time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.staleFail++
	return nil
}

func (s *fakeSyncStore) LatestRun(_ context.Context, source domain.Source, dry bool) (domain.SyncRun, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range slices.Backward(s.finished) {
		if r.Source == source && r.DryRun == dry {
			return r, true, nil
		}
	}
	return domain.SyncRun{}, false, nil
}

func (s *fakeSyncStore) LinkChecks(_ context.Context, urls []string) (map[string]domain.LinkCheck, error) {
	out := map[string]domain.LinkCheck{}
	for _, u := range urls {
		if c, ok := s.links[u]; ok {
			out[u] = c
		}
	}
	return out, nil
}

func (s *fakeSyncStore) SaveLinkChecks(_ context.Context, checks map[string]domain.LinkCheck) error {
	s.saved = checks
	return nil
}

// fakeRepoFeed answers every fetch with fetch (or err) and parses any files into editions.
type fakeRepoFeed struct {
	fetch    domain.RepoFetch
	err      error
	editions []domain.Edition
	fileErrs []domain.FileError
	prev     []domain.RepoState
}

func (f *fakeRepoFeed) Fetch(_ context.Context, prev domain.RepoState) (domain.RepoFetch, error) {
	f.prev = append(f.prev, prev)
	return f.fetch, f.err
}

func (f *fakeRepoFeed) Parse([]domain.RepoFile) ([]domain.Edition, []domain.FileError) {
	return slices.Clone(f.editions), f.fileErrs
}

// fakeJournalFeed answers journals, or err.
type fakeJournalFeed struct {
	journals []domain.Journal
	err      error
}

func (f *fakeJournalFeed) Journals(context.Context) ([]domain.Journal, error) {
	return f.journals, f.err
}
