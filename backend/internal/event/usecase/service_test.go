package usecase

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ARAFATH-SH/researchsphere/backend/internal/event/domain"
)

// Unit tests of the venue service (FR-14.1 to FR-14.4, FR-15.1) over in-memory fakes.

var svcNow = time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)

func newVenueService() (*Service, *fakeVenueStore, *venueTx, *fakeWatcher) {
	store := newFakeVenueStore()
	tx := &venueTx{store: store}
	w := &fakeWatcher{}
	s := New(store, tx, func() time.Time { return svcNow })
	s.Watch(w)
	return s, store, tx, w
}

func wantProblem(t *testing.T, err error, field, code string) {
	t.Helper()
	var ie *domain.InvalidError
	if !errors.As(err, &ie) || !slices.Contains(ie.Problems, domain.Problem{Field: field, Code: code}) {
		t.Errorf("err = %v, want %s %s", err, field, code)
	}
}

// FR-14.1 to FR-14.3: the list's parameters become one query, or name the one that is wrong.
func TestListQuery(t *testing.T) {
	ctx := context.Background()
	s, store, _, _ := newVenueService()

	_, page, size, err := s.List(ctx, ListInput{})
	q := store.queries[0]
	if err != nil || page != 1 || size != DefaultPageSize || q.Limit != DefaultPageSize || q.Offset != 0 || !q.Now.Equal(svcNow) {
		t.Fatalf("defaults: %d %d %+v %v", page, size, q, err)
	}
	_, page, size, err = s.List(ctx, ListInput{Page: 3, PageSize: 500, Types: []string{" journal", "journal", "workshop"},
		Fields: []string{"robotics", "robotics "}, Q: "  graph  ", TZ: "Europe/Berlin", DeadlineFrom: "2027-01-01", DeadlineTo: "2027-01-31"})
	q = store.queries[1]
	if err != nil || page != 3 || size != MaxPageSize || q.Offset != 2*MaxPageSize ||
		!slices.Equal(q.Types, []domain.VenueType{domain.TypeJournal, domain.TypeWorkshop}) ||
		!slices.Equal(q.Fields, []string{"robotics"}) || q.Q != "graph" ||
		!q.From.Equal(time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC)) {
		t.Fatalf("all set: %d %d %+v %v", page, size, q, err)
	}
	if _, _, _, err := s.List(ctx, ListInput{Rolling: true, Types: []string{"journal"}}); err != nil {
		t.Errorf("rolling: %v", err)
	}

	refused := []struct {
		in          ListInput
		field, code string
	}{
		{ListInput{Rolling: true, IncludePast: true}, "includePast", domain.CodeNotAllowed},
		{ListInput{Rolling: true, DeadlineFrom: "2027-01-01"}, "deadlineFrom", domain.CodeNotAllowed},
		{ListInput{Rolling: true, DeadlineTo: "2027-01-01"}, "deadlineTo", domain.CodeNotAllowed},
		{ListInput{Page: -1}, "page", domain.CodeInvalid},
		{ListInput{PageSize: -5}, "pageSize", domain.CodeInvalid},
		{ListInput{Types: []string{"seminar"}}, "type", domain.CodeInvalid},
		{ListInput{Fields: []string{"astrology"}}, "field", domain.CodeUnknownField},
		{ListInput{TZ: "Mars/Olympus"}, "tz", domain.CodeInvalidTimeZone},
		{ListInput{DeadlineFrom: "1 Jan"}, "deadlineFrom", domain.CodeInvalidDate},
		{ListInput{Q: "x"}, "q", domain.CodeInvalid},
		{ListInput{Q: strings.Repeat("x", MaxQueryChars+1)}, "q", domain.CodeInvalid},
		{ListInput{Q: "a\nb"}, "q", domain.CodeInvalid},
	}
	for _, tc := range refused {
		_, _, _, err := s.List(ctx, tc.in)
		wantProblem(t, err, tc.field, tc.code)
	}

	store.fieldsErr = errors.New("db down")
	if _, _, _, err := s.List(ctx, ListInput{Fields: []string{"robotics"}}); err == nil {
		t.Error("fields unreadable: no error")
	}
	if f, err := s.Fields(ctx); err == nil || len(f) == 0 {
		t.Errorf("Fields passes the store's answer through: %d, %v", len(f), err)
	}
}

// FR-15.1: an administrator adds a venue; the audit row keeps who.
func TestCreateVenue(t *testing.T) {
	ctx := context.Background()
	s, store, _, w := newVenueService()

	bad := validInput()
	bad.Name, bad.OfficialURL = "", "http://insecure.example"
	_, err := s.Create(ctx, "admin1", bad)
	wantProblem(t, err, "name", domain.CodeRequired)
	wantProblem(t, err, "officialUrl", domain.CodeNotHTTPS)
	if len(store.venues) != 0 || w.count() != 0 {
		t.Fatal("an invalid venue was stored")
	}

	v, err := s.Create(ctx, "admin1", validInput())
	if err != nil || v.Name != "Conference on Graphs" || v.Source != domain.SourceManual {
		t.Fatalf("%+v, %v", v, err)
	}
	if a := store.actions[0]; a.Kind != domain.ActCreate || a.AdminID != "admin1" || a.AdminName != "Name of admin1" || a.VenueID != v.ID {
		t.Errorf("audit = %+v", a)
	}
	if w.count() != 1 {
		t.Errorf("watcher told %d times", w.count())
	}
	if got, err := s.Get(ctx, v.ID); err != nil || got.ID != v.ID {
		t.Errorf("Get: %v", err)
	}

	store.adminErr = errors.New("db down")
	if _, err := s.Create(ctx, "admin1", validInput()); err == nil || len(store.venues) != 1 || w.count() != 1 {
		t.Errorf("a failed audit kept the venue: %v, %d venues", err, len(store.venues))
	}
	store.adminErr, store.fieldsErr = nil, errors.New("db down")
	if _, err := s.Create(ctx, "admin1", validInput()); err == nil {
		t.Error("fields unreadable: no error")
	}
}

// FR-15.1: a PATCH changes only what it names, audits the changed fields, and locks a
// synced venue against the import.
func TestUpdateVenue(t *testing.T) {
	ctx := context.Background()
	set := func(v string) Opt { return Opt{Set: true, Value: v} }
	null := Opt{Set: true, Null: true}

	s, store, _, w := newVenueService()
	v, err := s.Create(ctx, "admin1", validInput())
	if err != nil {
		t.Fatal(err)
	}
	store.actions, w.n = nil, 0

	got, err := s.Update(ctx, "admin2", v.ID, Patch{Name: set("Graph Conference"), ShortName: null, AbstractDeadline: null})
	if err != nil || got.Name != "Graph Conference" || got.ShortName != "" || !got.AbstractDeadline.IsZero() {
		t.Fatalf("%+v, %v", got, err)
	}
	if a := store.actions[0]; a.Kind != domain.ActUpdate || !slices.Equal(a.ChangedFields, []string{"name", "shortName", "abstractDeadline"}) {
		t.Errorf("audit = %+v", a)
	}
	if w.count() != 1 || got.Locked() {
		t.Errorf("watcher %d, locked %v (a manual venue is never locked)", w.count(), got.Locked())
	}

	// The same values: nothing written, nobody told.
	if _, err := s.Update(ctx, "admin2", v.ID, Patch{Name: set("Graph Conference")}); err != nil || len(store.actions) != 1 || w.count() != 1 {
		t.Errorf("no change: %v, %d actions, %d told", err, len(store.actions), w.count())
	}

	// A new zone keeps the deadline's local time.
	got, err = s.Update(ctx, "admin2", v.ID, Patch{TimeZone: set("UTC")})
	if err != nil || !got.SubmissionDeadline.Equal(time.Date(2027, 3, 1, 23, 59, 59, 0, time.UTC)) {
		t.Errorf("zone change: %v, %v", got.SubmissionDeadline, err)
	}

	refused := []struct {
		p           Patch
		field, code string
	}{
		{Patch{Name: null}, "name", domain.CodeRequired},
		{Patch{OfficialURL: null}, "officialUrl", domain.CodeRequired},
		{Patch{City: null}, "city", domain.CodeRequired}, // an in-person conference has a place
		{Patch{FieldsSet: true, FieldsNull: true}, "fields", domain.CodeRequired},
		{Patch{FieldsSet: true, Fields: []string{"astrology"}}, "fields", domain.CodeUnknownField},
		{Patch{EndsOn: set("2027-05-01")}, "endsOn", domain.CodeEndsBeforeStarts},
	}
	before := store.venues[v.ID]
	for _, tc := range refused {
		_, err := s.Update(ctx, "admin2", v.ID, tc.p)
		wantProblem(t, err, tc.field, tc.code)
	}
	if after := store.venues[v.ID]; after.Name != before.Name || !after.EndsOn.Equal(before.EndsOn) {
		t.Error("a refused patch changed the venue")
	}
	if _, err := s.Update(ctx, "admin2", "venue-unknown", Patch{Name: set("x")}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown venue: %v", err)
	}

	t.Run("a synced venue is locked, and a new link is its own", func(t *testing.T) {
		s, store, _, _ := newVenueService()
		in := Input{Name: "J", Type: "journal", Rolling: true, Fields: []string{"other"}, OfficialURL: "https://portal.issn.org/resource/ISSN/1234-5678", Scope: "S"}
		jv, problems := validate(in, newCatalog(venueFields))
		if len(problems) > 0 {
			t.Fatal(problems)
		}
		jv.Source, jv.SourceKey, jv.LinkKind = domain.SourceOpenAlex, "openalex:S1", domain.LinkISSNPortal
		id, _ := store.Create(ctx, jv, "")

		got, err := s.Update(ctx, "admin2", id, Patch{Scope: set("New scope")})
		if err != nil || !got.LockedAt.Equal(svcNow) || got.Link() != domain.LinkISSNPortal || got.Source != domain.SourceOpenAlex {
			t.Fatalf("scope edit: %+v, %v", got, err)
		}
		got, err = s.Update(ctx, "admin2", id, Patch{OfficialURL: set("https://journal.example.org")})
		if err != nil || got.Link() != domain.LinkOfficial || !slices.Contains(store.actions[len(store.actions)-1].ChangedFields, "linkKind") {
			t.Errorf("link edit: %+v, %v", got, err)
		}
	})

	t.Run("a failed write tells nobody", func(t *testing.T) {
		s, store, _, w := newVenueService()
		v, _ := s.Create(ctx, "admin1", validInput())
		store.updateErr = errors.New("db down")
		if _, err := s.Update(ctx, "admin2", v.ID, Patch{Name: set("Other")}); err == nil || w.count() != 1 {
			t.Errorf("err %v, told %d", err, w.count())
		}
		store.fieldsErr = errors.New("db down")
		if _, err := s.Update(ctx, "admin2", v.ID, Patch{Name: set("Other")}); err == nil {
			t.Error("fields unreadable: no error")
		}
	})
}

// FR-15.1: removal needs a reason of 10 to 1,000 characters and keeps it in the audit trail.
func TestRemoveVenue(t *testing.T) {
	ctx := context.Background()
	s, store, _, w := newVenueService()
	v, _ := s.Create(ctx, "admin1", validInput())

	for reason, code := range map[string]string{
		"   ":                       domain.CodeRequired,
		"too short":                 domain.CodeTooShort,
		strings.Repeat("r", 1001):   domain.CodeTooLong,
		"bad \x00 reason, long one": domain.CodeInvalid,
	} {
		wantProblem(t, s.Remove(ctx, "admin2", v.ID, reason), "reason", code)
	}
	if err := s.Remove(ctx, "admin2", v.ID, "  The call was withdrawn.\nSee mail.  "); err != nil {
		t.Fatal(err)
	}
	a := store.actions[len(store.actions)-1]
	if a.Kind != domain.ActRemove || a.Reason != "The call was withdrawn.\nSee mail." || a.AdminName != "Name of admin2" || w.count() != 2 {
		t.Errorf("audit = %+v, told %d", a, w.count())
	}
	if _, err := s.Get(ctx, v.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a removed venue is found: %v", err)
	}
	if err := s.Remove(ctx, "admin2", v.ID, "Removed a second time."); !errors.Is(err, domain.ErrNotFound) || w.count() != 2 {
		t.Errorf("twice: %v", err)
	}
}
