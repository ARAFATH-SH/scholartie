package usecase

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ARAFATH-SH/researchsphere/backend/internal/event/domain"
)

// Unit tests of the automatic import's runs (FR-14.5; docs/venues-sync.md): claiming, the
// 24.1 rules on write, upserts by key, locked and removed venues, dry runs and the schedule.

type syncRig struct {
	y       *Syncer
	store   *fakeVenueStore
	sync    *fakeSyncStore
	ccf     *fakeRepoFeed
	hci     *fakeRepoFeed
	journal *fakeJournalFeed
	checker *fakeChecker
	watcher *fakeWatcher
	clock   *testClock
}

// testClock is a clock tests move by hand.
type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *testClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *testClock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func newSyncRig(cfg SyncConfig) *syncRig {
	r := &syncRig{
		store: newFakeVenueStore(), sync: newFakeSyncStore(),
		ccf: &fakeRepoFeed{fetch: domain.RepoFetch{State: domain.RepoState{CommitSHA: "c1"}, Changed: true, Full: true,
			Files: []domain.RepoFile{{Path: "conf/acl.yml", Content: "x"}}}, editions: []domain.Edition{acl27()}},
		hci:     &fakeRepoFeed{fetch: domain.RepoFetch{State: domain.RepoState{CommitSHA: "h1"}}},
		journal: &fakeJournalFeed{journals: []domain.Journal{journal()}},
		checker: &fakeChecker{ok: map[string]bool{"https://www.nature.com/srep/index.html": true}},
		watcher: &fakeWatcher{}, clock: &testClock{t: syncNow},
	}
	r.y = NewSyncer(context.Background(), SyncDeps{
		Store: r.store, Sync: r.sync, Tx: &venueTx{store: r.store},
		Repos:    map[domain.Source]domain.RepoFeed{domain.SourceCCF: r.ccf, domain.SourceHCIDeadlines: r.hci},
		Journals: r.journal, Links: r.checker, Now: r.clock.now, Watcher: r.watcher,
		Info: map[domain.Source]SourceInfo{domain.SourceCCF: {Label: "ccf-deadlines"}},
	}, cfg)
	return r
}

func (r *syncRig) venue(t *testing.T, key string) domain.Venue {
	t.Helper()
	for _, v := range r.store.venues {
		if v.SourceKey == key {
			return v
		}
	}
	t.Fatalf("no venue %s", key)
	return domain.Venue{}
}

func runCounts(r domain.SyncRun) [5]int {
	return [5]int{r.Created, r.Updated, r.Unchanged, r.Skipped, r.Rejected}
}

// FR-14.5: an edition is created once, then left unchanged, updated when the source changes
// it, and never touched again once an administrator edited or removed it.
func TestSyncUpsertsByKey(t *testing.T) {
	ctx := context.Background()
	r := newSyncRig(SyncConfig{Contact: true})

	runs, err := r.y.RunNow(ctx, []string{"ccfddl"}, false)
	if err != nil || len(runs) != 1 {
		t.Fatalf("%v, %v", runs, err)
	}
	run := runs[0]
	if run.Status != domain.SyncSucceeded || runCounts(run) != [5]int{1, 0, 0, 0, 0} || run.CommitSHA != "c1" || run.Trigger != domain.TriggerCommand {
		t.Fatalf("first run = %+v", run)
	}
	v := r.venue(t, "ccfddl:acl27")
	if v.Source != domain.SourceCCF || v.Name == "" {
		t.Errorf("venue = %+v", v)
	}
	if a := r.store.actions[0]; a.Kind != domain.ActImportCreate || a.Actor != domain.ActorImport || a.ImportID != run.ID {
		t.Errorf("audit = %+v", a)
	}
	if st := r.sync.states[domain.SourceCCF]; st.Repo.CommitSHA != "c1" || !st.LeaseUntil.IsZero() || !st.LastRunAt.Equal(syncNow) {
		t.Errorf("source state = %+v", st)
	}
	if len(r.sync.files[domain.SourceCCF]) != 1 || r.watcher.count() != 1 || r.store.lowPrio != 1 {
		t.Errorf("files %v, told %d, low priority %d", r.sync.files, r.watcher.count(), r.store.lowPrio)
	}

	// Same source, same data: unchanged, and the commit is read again from the stored state.
	r.ccf.fetch = domain.RepoFetch{State: domain.RepoState{CommitSHA: "c1"}}
	runs, _ = r.y.RunNow(ctx, []string{"ccfddl"}, false)
	if got := runCounts(runs[0]); got != [5]int{0, 0, 1, 0, 0} {
		t.Errorf("second run = %v", got)
	}
	if prev := r.ccf.prev[len(r.ccf.prev)-1]; prev.CommitSHA != "c1" {
		t.Errorf("fetched since %+v", prev)
	}
	if r.watcher.count() != 1 {
		t.Error("an unchanged run told the watcher")
	}

	// The source moves the deadline: updated, with the changed fields.
	e := acl27()
	e.Rounds = []domain.Round{{Deadline: "2027-01-11 23:59:59"}}
	r.ccf.editions = []domain.Edition{e}
	runs, _ = r.y.RunNow(ctx, []string{"ccfddl"}, false)
	if got := runCounts(runs[0]); got != [5]int{0, 1, 0, 0, 0} {
		t.Errorf("update run = %v", got)
	}
	if a := r.store.actions[len(r.store.actions)-1]; a.Kind != domain.ActImportUpdate || !slices.Equal(a.ChangedFields, []string{"submissionDeadline"}) {
		t.Errorf("audit = %+v", a)
	}

	// An administrator's edit locks it; a removal too. The import skips both.
	v = r.venue(t, "ccfddl:acl27")
	_ = r.store.Lock(ctx, v.ID, syncNow)
	e.Rounds = []domain.Round{{Deadline: "2027-01-18 23:59:59"}}
	r.ccf.editions = []domain.Edition{e}
	runs, _ = r.y.RunNow(ctx, []string{"ccfddl"}, false)
	if got := runCounts(runs[0]); got != [5]int{0, 0, 0, 1, 0} {
		t.Errorf("locked = %v", got)
	}
	locked := r.store.venues[v.ID]
	locked.LockedAt = time.Time{}
	r.store.venues[v.ID] = locked
	r.store.removed[v.ID] = true
	runs, _ = r.y.RunNow(ctx, []string{"ccfddl"}, false)
	if got := runCounts(runs[0]); got != [5]int{0, 0, 0, 1, 0} {
		t.Errorf("removed = %v", got)
	}
	if !r.venue(t, "ccfddl:acl27").SubmissionDeadline.Equal(time.Date(2027, 1, 12, 11, 59, 59, 0, time.UTC)) {
		t.Error("a locked or removed venue was changed")
	}
}

// The 24.1 rules reject an entry with every reason; a key twice in one read is refused too;
// file errors are kept on the run.
func TestSyncRejects(t *testing.T) {
	ctx := context.Background()
	r := newSyncRig(SyncConfig{Contact: true})
	bad := acl27()
	bad.ID, bad.Link = "bad27", "http://insecure.example/"
	r.ccf.editions = []domain.Edition{acl27(), acl27(), bad}
	r.ccf.fileErrs = []domain.FileError{{Path: "conf/x.yml", Message: "not YAML"}}

	runs, err := r.y.RunNow(ctx, []string{"ccfddl"}, false)
	if err != nil {
		t.Fatal(err)
	}
	run := runs[0]
	if got := runCounts(run); got != [5]int{1, 0, 0, 0, 2} {
		t.Fatalf("counts = %v", got)
	}
	var codes []string
	for _, rej := range run.Rejects {
		for _, p := range rej.Problems {
			codes = append(codes, rej.SourceKey+" "+p.Field+" "+p.Code)
		}
	}
	for _, want := range []string{"ccfddl:acl27 sourceKey duplicate_in_file", "ccfddl:bad27 officialUrl not_https"} {
		if !slices.Contains(codes, want) {
			t.Errorf("rejects %v lack %q", codes, want)
		}
	}
	if !slices.Equal(run.Errors, []string{"conf/x.yml: not YAML"}) || run.Status != domain.SyncSucceeded {
		t.Errorf("errors %v, status %s", run.Errors, run.Status)
	}
}

// A dry run reads and counts but writes no venue, stores nothing it read and moves no
// real-run time.
func TestSyncDryRun(t *testing.T) {
	ctx := context.Background()
	r := newSyncRig(SyncConfig{Contact: true})
	runs, err := r.y.RunNow(ctx, []string{"ccfddl"}, true)
	if err != nil || runCounts(runs[0]) != [5]int{1, 0, 0, 0, 0} || !runs[0].DryRun {
		t.Fatalf("%+v, %v", runs, err)
	}
	st := r.sync.states[domain.SourceCCF]
	if len(r.store.venues)+len(r.store.actions) != 0 || len(r.sync.files) != 0 || st.Repo.CommitSHA != "" || !st.LastRunAt.IsZero() {
		t.Errorf("a dry run wrote: %d venues, files %v, state %+v", len(r.store.venues), r.sync.files, st)
	}
	if r.watcher.count() != 0 {
		t.Error("a dry run told the watcher")
	}
}

// docs/venues-sync.md: hci-deadlines leaves out an edition ccfddl already lists.
func TestSyncHCISkipsCCFEditions(t *testing.T) {
	ctx := context.Background()
	r := newSyncRig(SyncConfig{Contact: true})
	if _, err := r.y.RunNow(ctx, []string{"ccfddl"}, false); err != nil {
		t.Fatal(err)
	}
	other := acl27()
	other.ID, other.Title = "chi27", "CHI"
	same := acl27()
	same.ID = "acl-2027"
	r.hci.fetch = domain.RepoFetch{State: domain.RepoState{CommitSHA: "h2"}, Changed: true, Full: true, Files: []domain.RepoFile{{Path: "a"}}}
	r.hci.editions = []domain.Edition{same, other}
	runs, err := r.y.RunNow(ctx, []string{"hci_deadlines"}, false)
	if err != nil || runCounts(runs[0]) != [5]int{1, 0, 0, 1, 0} {
		t.Fatalf("%v, %v", runCounts(runs[0]), err)
	}
	r.venue(t, "hci_deadlines:chi27")
}

// FR-14.5 journals: mapped, given a checked https homepage, and the checks are kept.
func TestSyncJournals(t *testing.T) {
	ctx := context.Background()
	r := newSyncRig(SyncConfig{Contact: true})
	runs, err := r.y.RunNow(ctx, []string{"openalex"}, false)
	if err != nil || runCounts(runs[0]) != [5]int{1, 0, 0, 0, 0} {
		t.Fatalf("%+v, %v", runs, err)
	}
	v := r.venue(t, "openalex:S196734849")
	if !v.Rolling || v.OfficialURL != "https://www.nature.com/srep/index.html" || v.Link() != domain.LinkOfficial {
		t.Errorf("venue = %+v", v)
	}
	if c, ok := r.sync.saved["https://www.nature.com/srep/index.html"]; !ok || !c.OK {
		t.Errorf("saved checks = %v", r.sync.saved)
	}
}

// A source that cannot be read fails its run with the reason; the lease is still released.
func TestSyncFailures(t *testing.T) {
	ctx := context.Background()
	cases := map[string]func(*syncRig) string{
		"repository unreachable": func(r *syncRig) string {
			r.ccf.err = errors.New("403 rate limited")
			return "ccfddl"
		},
		"OpenAlex unreachable": func(r *syncRig) string {
			r.journal.err = errors.New("timeout")
			return "openalex"
		},
		"fields unreadable": func(r *syncRig) string {
			r.store.fieldsErr = errors.New("db down")
			return "ccfddl"
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			r := newSyncRig(SyncConfig{Contact: true})
			src := setup(r)
			runs, err := r.y.RunNow(ctx, []string{src}, false)
			if err != nil {
				t.Fatal(err)
			}
			if runs[0].Status != domain.SyncFailed || len(runs[0].Errors) != 1 || len(r.store.venues) != 0 {
				t.Errorf("run = %+v", runs[0])
			}
			if !r.sync.states[domain.Source(src)].LeaseUntil.IsZero() || len(r.sync.finished) != 1 {
				t.Errorf("lease not released: %+v", r.sync.states)
			}
		})
	}

	t.Run("no feed configured", func(t *testing.T) {
		r := newSyncRig(SyncConfig{Contact: true})
		r.y.repos = nil
		r.y.journals = nil
		runs, _ := r.y.RunNow(ctx, nil, false)
		for _, run := range runs {
			if run.Status != domain.SyncFailed {
				t.Errorf("%s: %s", run.Source, run.Status)
			}
		}
	})

	t.Run("errors are capped and long ones cut", func(t *testing.T) {
		var errs []string
		for range maxSyncErrors + 5 {
			errs = appendError(errs, strings.Repeat("é", 600))
		}
		if len(errs) != maxSyncErrors || len([]rune(errs[0])) != 500 {
			t.Errorf("%d errors, first %d characters", len(errs), len([]rune(errs[0])))
		}
	})
}

// FR-14.5: an administrator's run is refused while one is in progress, too soon after a real
// run (not a dry one), for an unknown source, or with no contact address.
func TestSyncStart(t *testing.T) {
	ctx := context.Background()
	r := newSyncRig(SyncConfig{Contact: true})

	if _, err := r.y.Start(ctx, "admin1", []string{"arxiv"}, false); err == nil {
		t.Error("unknown source")
	} else {
		wantProblem(t, err, "sources", domain.CodeInvalid)
	}
	off := newSyncRig(SyncConfig{})
	if _, err := off.y.Start(ctx, "admin1", nil, false); !errors.Is(err, ErrSyncUnconfigured) {
		t.Errorf("no contact: %v", err)
	}
	if _, err := off.y.RunNow(ctx, nil, false); !errors.Is(err, ErrSyncUnconfigured) {
		t.Errorf("no contact, command: %v", err)
	}

	runs, err := r.y.Start(ctx, "admin1", []string{" openalex", "ccfddl", "ccfddl"}, false)
	if err != nil || len(runs) != 2 || runs[0].Source != domain.SourceCCF || runs[0].Status != domain.SyncRunning || runs[0].RequestedBy != "admin1" {
		t.Fatalf("%+v, %v", runs, err)
	}
	if _, err := r.y.Start(ctx, "admin1", []string{"ccfddl"}, true); !errors.Is(err, domain.ErrSyncRunning) {
		t.Errorf("while running: %v", err)
	}
	r.y.Wait()
	if len(r.sync.finished) != 2 || r.sync.finished[0].Status != domain.SyncSucceeded {
		t.Fatalf("finished = %+v", r.sync.finished)
	}
	if _, err := r.y.Start(ctx, "admin1", []string{"ccfddl"}, false); !errors.Is(err, domain.ErrSyncTooSoon) {
		t.Errorf("too soon: %v", err)
	}
	if _, err := r.y.Start(ctx, "admin1", []string{"ccfddl"}, true); err != nil {
		t.Errorf("a dry run is never too soon: %v", err)
	}
	r.y.Wait()
	r.clock.add(DefaultSyncMinInterval)
	if _, err := r.y.Start(ctx, "admin1", []string{"ccfddl"}, false); err != nil {
		t.Errorf("an hour later: %v", err)
	}
	r.y.Wait()

	r.sync.lockErr = errors.New("db down")
	if _, err := r.y.Start(ctx, "admin1", []string{"hci_deadlines"}, true); err == nil {
		t.Error("lock failure: no error")
	}
}

// The schedule runs each source at most once per ScheduleGap, only when daily runs are on,
// and the status says when the next is due.
func TestSyncSchedule(t *testing.T) {
	ctx := context.Background()
	off := newSyncRig(SyncConfig{Contact: true})
	off.y.RunDue(ctx)
	if len(off.sync.runs) != 0 || off.y.Daily() {
		t.Error("ran with the schedule off")
	}

	r := newSyncRig(SyncConfig{Contact: true, Daily: true})
	r.y.RunDue(ctx)
	if len(r.sync.finished) != 3 || r.sync.finished[0].Trigger != domain.TriggerSchedule {
		t.Fatalf("first round: %+v", r.sync.finished)
	}
	r.clock.add(time.Hour)
	r.y.RunDue(ctx)
	if len(r.sync.finished) != 3 {
		t.Errorf("ran again within the gap: %d runs", len(r.sync.finished))
	}

	status, err := r.y.Status(ctx)
	if err != nil || len(status) != 3 {
		t.Fatalf("%v, %v", status, err)
	}
	ccf := status[0]
	if ccf.Source != domain.SourceCCF || ccf.Info.Label != "ccf-deadlines" || ccf.CommitSHA != "c1" || ccf.LastRun == nil || ccf.LastDryRun != nil ||
		!ccf.NextRunAt.Equal(syncNow.Add(DefaultSyncScheduleGap)) {
		t.Errorf("status = %+v", ccf)
	}

	r.clock.add(DefaultSyncScheduleGap)
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	r.y.RunSchedule(cctx, time.Hour) // one check, then stops with its context
	if len(r.sync.finished) != 6 {
		t.Errorf("after the gap: %d runs", len(r.sync.finished))
	}
	if s, _ := off.y.Status(ctx); !s[0].NextRunAt.IsZero() {
		t.Error("a next run with the schedule off")
	}
}
