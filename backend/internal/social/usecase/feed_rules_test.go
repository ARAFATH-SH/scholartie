package usecase

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ARAFATH-SH/researchsphere/backend/internal/social/domain"
)

// Unit tests of the feed's rules (FR-8.1 to FR-8.6, FR-9.3, FR-9.7, FR-15.2, AI-5.3) over
// in-memory fakes. The visibility SQL itself is tested by cmd/api/feed_integration_test.go.

const (
	ada = "user-ada"
	bob = "user-bob"
	cy  = "user-cy"
)

func wantField(t *testing.T, err error, field string) {
	t.Helper()
	var fe *domain.InvalidFieldError
	if !errors.As(err, &fe) || fe.Field != field {
		t.Errorf("err = %v, want an invalid %s", err, field)
	}
}

func wantSuspended(t *testing.T, err error) {
	t.Helper()
	var se *domain.SuspendedError
	if !errors.As(err, &se) {
		t.Errorf("err = %v, want *SuspendedError", err)
	}
}

func wantRateLimited(t *testing.T, err error) {
	t.Helper()
	var re *domain.RateLimitedError
	if !errors.As(err, &re) {
		t.Errorf("err = %v, want *RateLimitedError", err)
	}
}

func uuidN(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }

// FR-8.1: who may post what.
func TestCreatePostRules(t *testing.T) {
	pub := &domain.LinkRef{Kind: domain.LinkPublication, ID: "pub1"}
	proj := &domain.LinkRef{Kind: domain.LinkProject, ID: "proj1"}

	t.Run("a plain post is stored, counted and returned", func(t *testing.T) {
		r := newFeedRig()
		p, err := r.svc.CreatePost(ctx, ada, "  First result  ", nil, nil)
		if err != nil || p.Body != "First result" || p.Author.UserID != ada {
			t.Fatalf("post = %+v, %v", p, err)
		}
		if l := r.limits["posts"]; l.used[ada] != 1 || l.recorded[0] != FeedWindow {
			t.Errorf("limit = %v %v", l.used, l.recorded)
		}
		if len(r.previews.queued) != 0 {
			t.Errorf("queued %v for a post without a link", r.previews.queued)
		}
	})

	t.Run("the first web address is queued for its preview, once committed", func(t *testing.T) {
		r := newFeedRig()
		if _, err := r.svc.CreatePost(ctx, ada, "Read https://Example.org/a. And https://b.example/", nil, nil); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(r.previews.queued, []string{"https://example.org/a"}) {
			t.Errorf("queued = %v", r.previews.queued)
		}
		select {
		case <-r.svc.wake:
		default:
			t.Error("the preview worker was not woken")
		}
	})

	t.Run("links to the author's own works", func(t *testing.T) {
		r := newFeedRig()
		r.store.publications[ada+"|pub1"] = true
		r.store.members[ada+"|proj1"] = true
		for _, l := range []*domain.LinkRef{pub, proj} {
			p, err := r.svc.CreatePost(ctx, ada, "See this", l, nil)
			if err != nil || p.Link == nil || p.Link.ID != l.ID {
				t.Errorf("%s: %+v, %v", l.Kind, p.Link, err)
			}
		}
		if _, err := r.svc.CreatePost(ctx, bob, "Not mine", pub, nil); err == nil {
			t.Error("another's publication was linked")
		} else {
			wantField(t, err, "link.id")
		}
		_, err := r.svc.CreatePost(ctx, bob, "Not mine", proj, nil)
		wantField(t, err, "link.id")
		_, err = r.svc.CreatePost(ctx, ada, "Odd", &domain.LinkRef{Kind: "dataset", ID: "x"}, nil)
		wantField(t, err, "link.type")
	})

	t.Run("the body is plain text within its length", func(t *testing.T) {
		r := newFeedRig()
		for _, body := range []string{"", "   ", "bell\a", strings.Repeat("a", MaxPostLength+1)} {
			_, err := r.svc.CreatePost(ctx, ada, body, nil, nil)
			wantField(t, err, "body")
		}
		if _, err := r.svc.CreatePost(ctx, ada, strings.Repeat("a", MaxPostLength), nil, nil); err != nil {
			t.Errorf("5,000 characters: %v", err)
		}
		if r.tx.calls != 1 {
			t.Errorf("%d transactions; refusals must not open one", r.tx.calls)
		}
	})

	t.Run("a suspended author is refused before anything else", func(t *testing.T) {
		r := newFeedRig()
		r.actors.suspended[ada] = true
		_, err := r.svc.CreatePost(ctx, ada, "", nil, nil)
		wantSuspended(t, err)
		if len(r.store.posts) != 0 {
			t.Error("a post was stored")
		}
	})

	t.Run("a standing that cannot be read refuses", func(t *testing.T) {
		r := newFeedRig()
		r.actors.err = errors.New("db down")
		if _, err := r.svc.CreatePost(ctx, ada, "hi", nil, nil); err == nil {
			t.Error("posted without a standing")
		}
	})

	t.Run("20 posts a day", func(t *testing.T) {
		r := newFeedRig()
		r.limits["posts"].used[ada] = PostsPerDay - 1
		if _, err := r.svc.CreatePost(ctx, ada, "the 20th", nil, nil); err != nil {
			t.Fatalf("20th: %v", err)
		}
		r.limits["posts"].left = time.Hour
		_, err := r.svc.CreatePost(ctx, ada, "the 21st", nil, nil)
		wantRateLimited(t, err)
	})

	t.Run("an unreadable limit lets the post through", func(t *testing.T) {
		r := newFeedRig()
		r.limits["posts"].err = errors.New("redis down")
		if _, err := r.svc.CreatePost(ctx, ada, "hello", nil, nil); err != nil {
			t.Errorf("fail open: %v", err)
		}
	})

	t.Run("a store failure is returned and nothing is counted", func(t *testing.T) {
		r := newFeedRig()
		r.store.err = errors.New("boom")
		if _, err := r.svc.CreatePost(ctx, ada, "hello", nil, nil); err == nil {
			t.Error("no error")
		}
		if r.limits["posts"].used[ada] != 0 {
			t.Error("a failed post was counted")
		}
	})
}

// FR-8.7: the attachments a new post may take.
func TestCreatePostAttachments(t *testing.T) {
	img := func(r *feedRig, n int) string {
		id := uuidN(n)
		r.attach.attachable[id] = domain.Attachable{ID: id, Kind: domain.AttachImage}
		return id
	}
	file := func(r *feedRig, n int) string {
		id := uuidN(n)
		r.attach.attachable[id] = domain.Attachable{ID: id, Kind: domain.AttachFile}
		return id
	}

	t.Run("up to 4 images, and no text needed", func(t *testing.T) {
		r := newFeedRig()
		ids := []string{img(r, 1), img(r, 2), img(r, 3), img(r, 4)}
		r.attach.setKeys = []string{"old-key"}
		p, err := r.svc.CreatePost(ctx, ada, "  ", nil, ids)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(r.attach.set[p.ID], ids) || !r.store.posts[p.ID].hasAttachments {
			t.Errorf("attached = %v", r.attach.set)
		}
		if !slices.Equal(r.remover.keys, []string{"old-key"}) {
			t.Errorf("removed after commit = %v", r.remover.keys)
		}
	})

	t.Run("one file", func(t *testing.T) {
		r := newFeedRig()
		if _, err := r.svc.CreatePost(ctx, ada, "paper", nil, []string{file(r, 1)}); err != nil {
			t.Error(err)
		}
	})

	refused := []struct {
		name string
		ids  func(*feedRig) []string
	}{
		{"5 IDs", func(r *feedRig) []string { return []string{img(r, 1), img(r, 2), img(r, 3), img(r, 4), img(r, 5)} }},
		{"not a UUID", func(*feedRig) []string { return []string{"photo.jpg"} }},
		{"a repeat, in any case", func(r *feedRig) []string {
			id := img(r, 1)
			return []string{id, strings.ToUpper(id)}
		}},
		{"not attachable (another's, used or expired)", func(*feedRig) []string { return []string{uuidN(9)} }},
		{"two files", func(r *feedRig) []string { return []string{file(r, 1), file(r, 2)} }},
		{"an image and a file", func(r *feedRig) []string { return []string{img(r, 1), file(r, 2)} }},
	}
	for _, tc := range refused {
		t.Run(tc.name, func(t *testing.T) {
			r := newFeedRig()
			if _, err := r.svc.CreatePost(ctx, ada, "x", nil, tc.ids(r)); !errors.Is(err, domain.ErrInvalidAttachment) {
				t.Errorf("err = %v", err)
			}
		})
	}

	t.Run("attachments off", func(t *testing.T) {
		r := newFeedRig(func(d *FeedDeps) { d.Attachments.Store = nil })
		if _, err := r.svc.CreatePost(ctx, ada, "x", nil, []string{uuidN(1)}); !errors.Is(err, domain.ErrInvalidAttachment) {
			t.Errorf("err = %v", err)
		}
	})
}

// FR-8.5: the author edits their own post.
func TestUpdatePostRules(t *testing.T) {
	text := func(s string) *string { return &s }
	setup := func() (*feedRig, string) {
		r := newFeedRig()
		r.store.publications[ada+"|pub1"] = true
		p, err := r.svc.CreatePost(ctx, ada, "Draft", &domain.LinkRef{Kind: domain.LinkPublication, ID: "pub1"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return r, p.ID
	}

	t.Run("new text keeps the link", func(t *testing.T) {
		r, id := setup()
		p, err := r.svc.UpdatePost(ctx, ada, id, domain.PostEdit{Body: text(" Final https://x.example/ ")})
		if err != nil || p.Body != "Final https://x.example/" || p.Link == nil {
			t.Fatalf("%+v, %v", p, err)
		}
		if r.limits["edits"].used[ada] != 1 || !slices.Contains(r.previews.queued, "https://x.example/") {
			t.Errorf("edits %v, queued %v", r.limits["edits"].used, r.previews.queued)
		}
	})

	t.Run("the link is removed or replaced", func(t *testing.T) {
		r, id := setup()
		if p, err := r.svc.UpdatePost(ctx, ada, id, domain.PostEdit{SetLink: true}); err != nil || p.Link != nil {
			t.Errorf("removed: %+v, %v", p.Link, err)
		}
		_, err := r.svc.UpdatePost(ctx, ada, id, domain.PostEdit{SetLink: true, Link: &domain.LinkRef{Kind: domain.LinkProject, ID: "nope"}})
		wantField(t, err, "link.id")
		_, err = r.svc.UpdatePost(ctx, ada, id, domain.PostEdit{SetLink: true, Link: &domain.LinkRef{Kind: "x", ID: "1"}})
		wantField(t, err, "link.type")
	})

	t.Run("a post never ends up empty", func(t *testing.T) {
		r, id := setup()
		_, err := r.svc.UpdatePost(ctx, ada, id, domain.PostEdit{Body: text("  ")})
		wantField(t, err, "body")
		_, err = r.svc.UpdatePost(ctx, ada, id, domain.PostEdit{Body: text("bad\a")})
		wantField(t, err, "body")
		if r.store.posts[id].body != "Draft" {
			t.Error("a refused edit changed the post")
		}
	})

	t.Run("text may go when attachments stay; not when they go too", func(t *testing.T) {
		r, id := setup()
		img := uuidN(1)
		r.attach.attachable[img] = domain.Attachable{ID: img, Kind: domain.AttachImage}
		if _, err := r.svc.UpdatePost(ctx, ada, id, domain.PostEdit{Body: text(""), SetAttachments: true, AttachmentIDs: []string{img}}); err != nil {
			t.Fatalf("image only: %v", err)
		}
		_, err := r.svc.UpdatePost(ctx, ada, id, domain.PostEdit{SetAttachments: true})
		wantField(t, err, "body")
		if _, err := r.svc.UpdatePost(ctx, ada, id, domain.PostEdit{SetAttachments: true, AttachmentIDs: []string{"bad"}}); !errors.Is(err, domain.ErrInvalidAttachment) {
			t.Errorf("bad ID: %v", err)
		}
	})

	t.Run("anyone else's, a deleted or a removed post is not found", func(t *testing.T) {
		r, id := setup()
		if _, err := r.svc.UpdatePost(ctx, bob, id, domain.PostEdit{Body: text("mine now")}); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("another's: %v", err)
		}
		r.store.posts[id].removed = true
		if _, err := r.svc.UpdatePost(ctx, ada, id, domain.PostEdit{Body: text("back")}); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("removed: %v", err)
		}
		if r.limits["edits"].used[ada]+r.limits["edits"].used[bob] != 0 {
			t.Error("a refused edit was counted")
		}
	})

	t.Run("suspended, and 50 edits a day", func(t *testing.T) {
		r, id := setup()
		r.limits["edits"].used[ada] = EditsPerDay
		_, err := r.svc.UpdatePost(ctx, ada, id, domain.PostEdit{Body: text("again")})
		wantRateLimited(t, err)
		r.actors.suspended[ada] = true
		_, err = r.svc.UpdatePost(ctx, ada, id, domain.PostEdit{Body: text("again")})
		wantSuspended(t, err)
	})
}

// FR-8.5: deleting a post takes back its notifications and its attachments.
func TestDeletePostRules(t *testing.T) {
	r := newFeedRig()
	id := r.store.addPost(ada, "bye")
	r.store.posts[id].hasAttachments = true
	r.attach.setKeys = []string{"posts/ada/attachments/1"}

	if err := r.svc.DeletePost(ctx, bob, id); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("another's: %v", err)
	}
	if r.store.posts[id].deleted {
		t.Fatal("deleted by another user")
	}
	if err := r.svc.DeletePost(ctx, ada, id); err != nil {
		t.Fatal(err)
	}
	if !r.store.posts[id].deleted || r.attach.set[id] != nil || !slices.Equal(r.remover.keys, r.attach.setKeys) {
		t.Errorf("deleted %v, attachments %v, removed %v", r.store.posts[id].deleted, r.attach.set[id], r.remover.keys)
	}
	if !slices.Equal(r.notifier.heard, []string{"gone:" + id}) {
		t.Errorf("heard %v", r.notifier.heard)
	}
	if err := r.svc.DeletePost(ctx, ada, id); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("second delete: %v", err)
	}

	r.actors.suspended[ada] = true
	wantSuspended(t, r.svc.DeletePost(ctx, ada, r.store.addPost(ada, "x")))

	t.Run("the notifier's failure fails the delete", func(t *testing.T) {
		r := newFeedRig()
		id := r.store.addPost(ada, "bye")
		r.notifier.err = errors.New("boom")
		if err := r.svc.DeletePost(ctx, ada, id); err == nil || r.tx.failed != 1 {
			t.Errorf("err = %v, failed transactions %d", err, r.tx.failed)
		}
	})
}

// FR-8.2, FR-8.6: pages of 20, newest first, with a cursor while more remain.
func TestFeedPages(t *testing.T) {
	r := newFeedRig()
	r.store.connect(ada, bob)
	for i := range FeedPageSize + 1 {
		author := ada
		if i%2 == 0 {
			author = bob
		}
		r.store.addPost(author, fmt.Sprintf("post %d", i))
	}
	r.store.addPost(cy, "a stranger's")

	first, err := r.svc.Feed(ctx, ada, nil)
	if err != nil || len(first.Items) != FeedPageSize || first.NextCursor == nil {
		t.Fatalf("first page: %d items, cursor %v, %v", len(first.Items), first.NextCursor, err)
	}
	second, err := r.svc.Feed(ctx, ada, first.NextCursor)
	if err != nil || len(second.Items) != 1 || second.NextCursor != nil || second.Items[0].Body != "post 0" {
		t.Fatalf("second page: %+v, %v", second, err)
	}
	for _, p := range append(first.Items, second.Items...) {
		if p.Author.UserID == cy {
			t.Error("a stranger's post is in the feed")
		}
	}
	bad := "not-a-cursor!"
	if _, err := r.svc.Feed(ctx, ada, &bad); !errors.Is(err, domain.ErrInvalidCursor) {
		t.Errorf("bad cursor: %v", err)
	}

	mine, err := r.svc.UserPosts(ctx, cy, ada, nil)
	if err != nil || len(mine.Items) != 0 {
		t.Errorf("a stranger sees %d of ada's posts, %v", len(mine.Items), err)
	}
	mine, err = r.svc.UserPosts(ctx, bob, ada, nil)
	if err != nil || len(mine.Items) != FeedPageSize/2 || mine.NextCursor != nil {
		t.Errorf("bob sees %d of ada's posts, %v", len(mine.Items), err)
	}
	if _, err := r.svc.UserPosts(ctx, bob, ada, &bad); !errors.Is(err, domain.ErrInvalidCursor) {
		t.Errorf("bad cursor: %v", err)
	}
	if _, err := r.svc.Post(ctx, cy, r.store.addPost(ada, "hidden")); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a hidden post: %v", err)
	}
}

// FR-8.3, FR-9.7: a like counts once, and the author hears only of a change by someone else.
func TestLikes(t *testing.T) {
	r := newFeedRig()
	r.store.connect(ada, bob)
	id := r.store.addPost(ada, "like me")

	for range 2 {
		l, err := r.svc.Like(ctx, bob, id)
		if err != nil || l.Count != 1 || !l.LikedByMe {
			t.Fatalf("like: %+v, %v", l, err)
		}
	}
	if l, err := r.svc.Like(ctx, ada, id); err != nil || l.Count != 2 {
		t.Fatalf("own like: %+v, %v", l, err)
	}
	if l, err := r.svc.Unlike(ctx, bob, id); err != nil || l.Count != 1 || l.LikedByMe {
		t.Fatalf("unlike: %+v, %v", l, err)
	}
	if _, err := r.svc.Unlike(ctx, bob, id); err != nil {
		t.Fatalf("second unlike: %v", err)
	}
	want := []string{"liked:" + id + ":" + ada + ":" + bob, "unliked:" + id + ":" + ada + ":" + bob}
	if !slices.Equal(r.notifier.heard, want) {
		t.Errorf("heard %v, want %v", r.notifier.heard, want)
	}

	if _, err := r.svc.Like(ctx, cy, id); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a stranger likes: %v", err)
	}
	r.actors.suspended[bob] = true
	_, err := r.svc.Like(ctx, bob, id)
	wantSuspended(t, err)

	t.Run("a notification failure fails the like", func(t *testing.T) {
		r := newFeedRig()
		r.store.connect(ada, bob)
		id := r.store.addPost(ada, "x")
		r.notifier.err = errors.New("boom")
		if _, err := r.svc.Like(ctx, bob, id); err == nil {
			t.Error("no error")
		}
	})
}

// FR-8.4, FR-9.3: comments on visible posts, deleted by their author or the post's.
func TestComments(t *testing.T) {
	r := newFeedRig()
	r.store.connect(ada, bob)
	r.store.connect(ada, cy)
	id := r.store.addPost(ada, "discuss")

	c, err := r.svc.CreateComment(ctx, bob, id, "  Nice  ")
	if err != nil || c.Body != "Nice" || !c.CanDelete {
		t.Fatalf("comment: %+v, %v", c, err)
	}
	if _, err := r.svc.CreateComment(ctx, ada, id, "Thanks"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"commented:" + id + ":" + ada + ":" + bob}; !slices.Equal(r.notifier.heard, want) {
		t.Errorf("heard %v, want %v (no notice of one's own comment)", r.notifier.heard, want)
	}
	if r.limits["comments"].used[bob] != 1 || r.limits["comments"].used[ada] != 1 {
		t.Errorf("counted %v", r.limits["comments"].used)
	}

	_, err = r.svc.CreateComment(ctx, bob, id, strings.Repeat("a", MaxCommentLength+1))
	wantField(t, err, "body")
	if _, err := r.svc.CreateComment(ctx, bob, "post-unknown", "x"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown post: %v", err)
	}
	r.limits["comments"].used[bob] = CommentsPerDay
	_, err = r.svc.CreateComment(ctx, bob, id, "one more")
	wantRateLimited(t, err)

	for i := range CommentPageSize {
		if _, err := r.svc.CreateComment(ctx, cy, id, fmt.Sprintf("c%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	page1, err := r.svc.Comments(ctx, bob, id, nil)
	if err != nil || len(page1.Items) != CommentPageSize || page1.NextCursor == nil || page1.Items[0].Body != "Nice" {
		t.Fatalf("page 1: %d, %v", len(page1.Items), err)
	}
	page2, err := r.svc.Comments(ctx, bob, id, page1.NextCursor)
	if err != nil || len(page2.Items) != 2 || page2.NextCursor != nil {
		t.Fatalf("page 2: %d, %v", len(page2.Items), err)
	}
	if _, err := r.svc.Comments(ctx, "user-stranger", id, nil); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a stranger reads comments: %v", err)
	}
	bad := "%%%"
	if _, err := r.svc.Comments(ctx, bob, id, &bad); !errors.Is(err, domain.ErrInvalidCursor) {
		t.Errorf("bad cursor: %v", err)
	}

	// Delete: the comment's author and the post's author may; a third member may not.
	if err := r.svc.DeleteComment(ctx, cy, id, c.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a third person deletes: %v", err)
	}
	if err := r.svc.DeleteComment(ctx, ada, id, c.ID); err != nil {
		t.Errorf("the post's author deletes: %v", err)
	}
	if err := r.svc.DeleteComment(ctx, bob, id, c.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a deleted comment: %v", err)
	}
	last := page2.Items[1]
	if err := r.svc.DeleteComment(ctx, cy, id, last.ID); err != nil {
		t.Errorf("its author deletes: %v", err)
	}
	r.actors.suspended[cy] = true
	wantSuspended(t, r.svc.DeleteComment(ctx, cy, id, page2.Items[0].ID))
	_, err = r.svc.CreateComment(ctx, cy, id, "x")
	wantSuspended(t, err)
}

// FR-15.2: reports of posts and comments, in the order the usecase documents.
func TestPostReports(t *testing.T) {
	details := func(s string) *string { return &s }
	r := newFeedRig()
	r.store.connect(ada, bob)
	id := r.store.addPost(ada, "spam")
	c, err := r.svc.CreateComment(ctx, ada, id, "more spam")
	if err != nil {
		t.Fatal(err)
	}

	_, err = r.svc.ReportPost(ctx, bob, id, domain.ReportInput{Reason: "rude"})
	wantField(t, err, "reason")
	_, err = r.svc.ReportPost(ctx, bob, id, domain.ReportInput{Reason: "spam", Details: details(strings.Repeat("x", MaxReportDetails+1))})
	wantField(t, err, "details")
	_, err = r.svc.ReportPost(ctx, bob, id, domain.ReportInput{Reason: "spam", Details: details("a\x00b")})
	wantField(t, err, "details")
	if _, err := r.svc.ReportPost(ctx, ada, id, domain.ReportInput{Reason: "spam"}); !errors.Is(err, domain.ErrCannotReportOwn) {
		t.Errorf("own post: %v", err)
	}
	if _, err := r.svc.ReportPost(ctx, cy, id, domain.ReportInput{Reason: "spam"}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a post cy cannot see: %v", err)
	}

	rec, err := r.svc.ReportPost(ctx, bob, id, domain.ReportInput{Reason: "spam", Details: details("   ")})
	if err != nil {
		t.Fatal(err)
	}
	if rep := r.store.reports[rec.ID]; rep.Details != nil || rep.CommentID != nil || rep.Reason != "spam" {
		t.Errorf("stored %+v; blank details are none", rep)
	}
	if _, err := r.svc.ReportPost(ctx, bob, id, domain.ReportInput{Reason: "spam"}); !errors.Is(err, domain.ErrAlreadyReported) {
		t.Errorf("twice: %v", err)
	}
	cr, err := r.svc.ReportComment(ctx, bob, id, c.ID, domain.ReportInput{Reason: "harassment", Details: details(" why ")})
	if err != nil || *r.store.reports[cr.ID].CommentID != c.ID || *r.store.reports[cr.ID].Details != "why" {
		t.Fatalf("comment report: %v", err)
	}
	if _, err := r.svc.ReportComment(ctx, bob, id, "comment-unknown", domain.ReportInput{Reason: "spam"}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown comment: %v", err)
	}
	if r.limits["reports"].used[bob] != 2 {
		t.Errorf("counted %d reports", r.limits["reports"].used[bob])
	}
	r.limits["reports"].used[bob] = ReportsPerDay
	_, err = r.svc.ReportPost(ctx, bob, r.store.addPost(ada, "another"), domain.ReportInput{Reason: "other"})
	wantRateLimited(t, err)
	r.actors.suspended[bob] = true
	_, err = r.svc.ReportPost(ctx, bob, id, domain.ReportInput{Reason: "spam"})
	wantSuspended(t, err)
}

// FR-15.2: the administrator's list, resolution and removal.
func TestPostReportResolution(t *testing.T) {
	note := func(s string) *string { return &s }
	r := newFeedRig()
	r.store.connect(ada, bob)
	id := r.store.addPost(ada, "spam")
	rec, err := r.svc.ReportPost(ctx, bob, id, domain.ReportInput{Reason: "spam"})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := r.svc.ListReports(ctx, "closed", 1); err == nil {
		t.Error("unknown status")
	} else {
		wantField(t, err, "status")
	}
	if _, err := r.svc.ListReports(ctx, "open", 0); !errors.Is(err, domain.ErrInvalidPage) {
		t.Errorf("page 0: %v", err)
	}
	open, err := r.svc.ListReports(ctx, "", 1)
	if err != nil || open.Total != 1 || open.PageSize != PageSize {
		t.Errorf("open: %+v, %v", open, err)
	}

	_, err = r.svc.ResolveReport(ctx, "admin", rec.ID, "ignored", nil)
	wantField(t, err, "outcome")
	_, err = r.svc.ResolveReport(ctx, "admin", rec.ID, "dismissed", note(strings.Repeat("n", MaxReportDetails+1)))
	wantField(t, err, "note")
	if _, err := r.svc.ResolveReport(ctx, "admin", "report-unknown", "dismissed", nil); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown report: %v", err)
	}
	got, err := r.svc.ResolveReport(ctx, "admin", rec.ID, "dismissed", note("  "))
	if err != nil || !got.Resolved || got.Note != nil || *got.Outcome != "dismissed" {
		t.Fatalf("resolve: %+v, %v", got, err)
	}
	if _, err := r.svc.ResolveReport(ctx, "admin", rec.ID, "action_taken", nil); !errors.Is(err, domain.ErrReportResolved) {
		t.Errorf("twice: %v", err)
	}
	if resolved, _ := r.svc.ListReports(ctx, "resolved", 1); resolved.Total != 1 {
		t.Errorf("resolved list: %+v", resolved)
	}
	if d, err := r.svc.Report(ctx, rec.ID); err != nil || d.Report.ID != rec.ID {
		t.Errorf("detail: %v", err)
	}

	// Removal resolves only a report about the removed item.
	rec2, _ := r.svc.ReportPost(ctx, bob, id, domain.ReportInput{Reason: "spam"})
	if err := r.svc.ResolveReportForRemoval(ctx, "admin", rec2.ID, domain.ContentComment, id, nil); !errors.Is(err, domain.ErrReportAboutOther) {
		t.Errorf("about another item: %v", err)
	}
	if err := r.svc.ResolveReportForRemoval(ctx, "admin", rec2.ID, domain.ContentPost, "post-other", nil); !errors.Is(err, domain.ErrReportAboutOther) {
		t.Errorf("another post: %v", err)
	}
	if err := r.svc.ResolveReportForRemoval(ctx, "admin", rec.ID, domain.ContentPost, id, nil); !errors.Is(err, domain.ErrReportResolved) {
		t.Errorf("resolved: %v", err)
	}
	if err := r.svc.ResolveReportForRemoval(ctx, "admin", "report-unknown", domain.ContentPost, id, nil); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown: %v", err)
	}
	if err := r.svc.ResolveReportForRemoval(ctx, "admin", rec2.ID, domain.ContentPost, id, nil); err != nil {
		t.Errorf("resolve for removal: %v", err)
	}
	if last := r.store.resolved[len(r.store.resolved)-1]; last != rec2.ID+"|admin|action_taken" {
		t.Errorf("resolved as %q", last)
	}

	t.Run("a comment report about that comment", func(t *testing.T) {
		c, _ := r.svc.CreateComment(ctx, ada, id, "rude")
		cr, err := r.svc.ReportComment(ctx, bob, id, c.ID, domain.ReportInput{Reason: "harassment"})
		if err != nil {
			t.Fatal(err)
		}
		if err := r.svc.ResolveReportForRemoval(ctx, "admin", cr.ID, domain.ContentPost, id, nil); !errors.Is(err, domain.ErrReportAboutOther) {
			t.Errorf("as a post: %v", err)
		}
		if err := r.svc.ResolveReportForRemoval(ctx, "admin", cr.ID, domain.ContentComment, c.ID, nil); err != nil {
			t.Errorf("as its comment: %v", err)
		}
	})
}

// FR-15.2: removal hides the item, takes back a post's notifications and tells the author.
func TestRemoveContent(t *testing.T) {
	r := newFeedRig()
	r.store.connect(ada, bob)
	id := r.store.addPost(ada, "spam")
	c, _ := r.svc.CreateComment(ctx, bob, id, "rude")
	r.notifier.heard = nil

	if author, err := r.svc.ContentAuthor(ctx, domain.ContentPost, id); err != nil || author != ada {
		t.Errorf("author = %q, %v", author, err)
	}
	if err := r.svc.RemoveContent(ctx, domain.ContentPost, id, ada, "admin", "Ads"); err != nil {
		t.Fatal(err)
	}
	if err := r.svc.RemoveContent(ctx, domain.ContentComment, c.ID, bob, "admin", "Insults"); err != nil {
		t.Fatal(err)
	}
	want := []string{"gone:" + id, "removed:post:" + id + ":" + ada, "removed:comment:" + c.ID + ":" + bob}
	if !slices.Equal(r.notifier.heard, want) {
		t.Errorf("heard %v, want %v", r.notifier.heard, want)
	}
	if err := r.svc.RemoveContent(ctx, domain.ContentPost, id, ada, "admin", "Ads"); !errors.Is(err, domain.ErrAlreadyRemoved) {
		t.Errorf("twice: %v", err)
	}
	if _, err := r.svc.ContentAuthor(ctx, domain.ContentComment, c.ID); !errors.Is(err, domain.ErrAlreadyRemoved) {
		t.Errorf("removed comment's author: %v", err)
	}
	if err := r.svc.RemoveContent(ctx, domain.ContentPost, "post-unknown", ada, "admin", "Ads"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown: %v", err)
	}
	deleted := r.store.addPost(ada, "gone")
	r.store.posts[deleted].deleted = true
	if err := r.svc.RemoveContent(ctx, domain.ContentPost, deleted, ada, "admin", "Ads"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a deleted post: %v", err)
	}

	r.store.reasons[id] = "Ads"
	if got, err := r.svc.RemovalReasons(ctx, ada, []string{id, "x"}); err != nil || len(got) != 1 || got[id] != "Ads" {
		t.Errorf("reasons = %v, %v", got, err)
	}
}

// AI-5.3, AI-5.4: post search checks its input, then searches by meaning and keywords, or by
// keywords alone when asked or when the AI service does not answer.
func TestSearchPostsInput(t *testing.T) {
	q := func(s string) *string { return &s }
	r := newFeedRig()
	cases := []struct {
		name string
		q    *string
		mode string
		page int
		want error
	}{
		{"unknown mode", q("graph"), "fuzzy", 1, domain.ErrInvalidSearchMode},
		{"no text", nil, "", 1, domain.ErrInvalidSearchQuery},
		{"one character", q(" a "), "", 1, domain.ErrInvalidSearchQuery},
		{"101 characters by keyword", q(strings.Repeat("a", MaxPostKeywordQuery+1)), "keyword", 1, domain.ErrInvalidSearchQuery},
		{"301 characters", q(strings.Repeat("a", MaxPostMeaningQuery+1)), "auto", 1, domain.ErrInvalidSearchQuery},
		{"a NUL", q("ab\x00c"), "", 1, domain.ErrInvalidSearchQuery},
		{"page 0", q("graph"), "", 0, domain.ErrInvalidPage},
		{"page 51", q("graph"), "", MaxPostSearchPage + 1, domain.ErrInvalidPage},
	}
	for _, tc := range cases {
		if _, err := r.svc.SearchPosts(ctx, ada, tc.q, tc.mode, tc.page); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
	if n := len(r.limits["searches"].recorded); n != 0 {
		t.Errorf("%d refused searches were counted", n)
	}
	if _, err := r.svc.SearchPosts(ctx, ada, q(strings.Repeat("a", MaxPostKeywordQuery+1)), "auto", 1); err != nil {
		t.Errorf("101 characters by meaning: %v", err)
	}

	r.limits["searches"].used[ada] = PostSearchesPerWindow
	_, err := r.svc.SearchPosts(ctx, ada, q("graph"), "", 1)
	wantRateLimited(t, err)
}

func TestSearchPostsModes(t *testing.T) {
	q := func(s string) *string { return &s }

	t.Run("keyword: normalized text, every hit a text match, paged", func(t *testing.T) {
		r := newFeedRig()
		r.store.keyword = []domain.Post{{ID: "p1"}, {ID: "p2"}}
		r.store.kwTotal = 42
		res, err := r.svc.SearchPosts(ctx, ada, q("  graph \t neural  "), "keyword", 3)
		if err != nil || res.Mode != domain.ResultKeyword || res.Total != 42 || res.Items[1].MatchedOn != domain.MatchText {
			t.Fatalf("%+v, %v", res, err)
		}
		if s := r.store.searches[0]; s.Q != "graph neural" || s.Offset != 2*PostSearchPageSize || s.Limit != PostSearchPageSize {
			t.Errorf("query = %+v", s)
		}
		if r.embedder.calls != 0 {
			t.Error("keyword mode embedded the text")
		}
	})

	t.Run("auto: fused candidates, cached vector reused", func(t *testing.T) {
		r := newFeedRig()
		r.store.connect(ada, bob)
		a, b, c := r.store.addPost(bob, "a"), r.store.addPost(bob, "b"), r.store.addPost(bob, "c")
		r.store.kwCands = []string{a, b}
		r.store.meanCands = []string{c, b}
		res, err := r.svc.SearchPosts(ctx, ada, q("Graph Learning"), "", 1)
		if err != nil || res.Mode != domain.ResultHybrid || res.Total != 3 {
			t.Fatalf("%+v, %v", res, err)
		}
		got := []string{}
		for _, p := range res.Items {
			got = append(got, p.ID+"="+p.MatchedOn)
		}
		if want := []string{b + "=text", a + "=text", c + "=meaning"}; !slices.Equal(got, want) {
			t.Errorf("results %v, want %v", got, want)
		}
		if _, err := r.svc.SearchPosts(ctx, ada, q("graph   learning"), "auto", 1); err != nil {
			t.Fatal(err)
		}
		if r.embedder.calls != 1 || r.cache.sets != 1 || r.embedder.texts[0] != "graph learning" {
			t.Errorf("embedded %d times %v, cached %d", r.embedder.calls, r.embedder.texts, r.cache.sets)
		}
		if res, _ := r.svc.SearchPosts(ctx, ada, q("graph learning"), "", 2); res.Total != 3 || len(res.Items) != 0 {
			t.Errorf("page 2 = %+v", res)
		}
	})

	t.Run("no AI service: keywords, said so", func(t *testing.T) {
		r := newFeedRig(func(d *FeedDeps) { d.Embedder = nil })
		res, err := r.svc.SearchPosts(ctx, ada, q("graph"), "", 1)
		if err != nil || res.Mode != domain.ResultKeywordFallback {
			t.Errorf("%+v, %v", res, err)
		}
	})

	t.Run("the AI service fails, answers empty, then recovers", func(t *testing.T) {
		r := newFeedRig()
		r.embedder.err = errors.New("timeout")
		if res, _ := r.svc.SearchPosts(ctx, ada, q("graph"), "", 1); res.Mode != domain.ResultKeywordFallback {
			t.Errorf("failure: %v", res.Mode)
		}
		r.embedder.err = nil
		r.embedder.v = domain.QueryVector{Model: "e5"}
		if res, _ := r.svc.SearchPosts(ctx, ada, q("graph"), "", 1); res.Mode != domain.ResultKeywordFallback {
			t.Errorf("empty vector: %v", res.Mode)
		}
		r.embedder.v = domain.QueryVector{Model: "e5", Values: []float32{1}}
		if res, _ := r.svc.SearchPosts(ctx, ada, q("graph"), "", 1); res.Mode != domain.ResultHybrid {
			t.Errorf("recovered: %v", res.Mode)
		}
		if r.svc.ai.down.Load() {
			t.Error("still marked down")
		}
	})

	t.Run("a broken cache neither fails nor skips the search", func(t *testing.T) {
		r := newFeedRig()
		r.cache.getErr, r.cache.setErr = errors.New("redis"), errors.New("redis")
		for range 2 {
			if res, err := r.svc.SearchPosts(ctx, ada, q("graph"), "", 1); err != nil || res.Mode != domain.ResultHybrid {
				t.Errorf("%+v, %v", res, err)
			}
		}
		if r.embedder.calls != 2 {
			t.Errorf("embedded %d times", r.embedder.calls)
		}
	})

	t.Run("a cancelled request falls back quietly", func(t *testing.T) {
		r := newFeedRig()
		r.embedder.err = context.Canceled
		cctx, cancel := context.WithCancel(ctx)
		cancel()
		if res, _ := r.svc.SearchPosts(cctx, ada, q("graph"), "", 1); res.Mode != domain.ResultKeywordFallback {
			t.Errorf("mode = %v", res.Mode)
		}
		if r.svc.ai.down.Load() {
			t.Error("a cancelled request marked the AI service down")
		}
	})

	t.Run("a store failure is returned", func(t *testing.T) {
		r := newFeedRig()
		r.store.err = errors.New("db")
		if _, err := r.svc.SearchPosts(ctx, ada, q("graph"), "", 1); err == nil {
			t.Error("hybrid: no error")
		}
		if _, err := r.svc.SearchPosts(ctx, ada, q("graph"), "keyword", 1); err == nil {
			t.Error("keyword: no error")
		}
	})
}
