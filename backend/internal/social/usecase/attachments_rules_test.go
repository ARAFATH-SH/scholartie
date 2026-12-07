package usecase

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/ARAFATH-SH/researchsphere/backend/internal/social/domain"
)

// Unit tests of post attachments (FR-8.7) and link previews (FR-8.8) over in-memory fakes.
// The rig's limits: images 100 bytes, files 200, 1,000 bytes a day, 500 stored, 3 uploads an
// hour.

func wantTooLarge(t *testing.T, err error, limit int64) {
	t.Helper()
	var e *domain.FileTooLargeError
	if !errors.As(err, &e) || e.LimitBytes != limit {
		t.Errorf("err = %v, want *FileTooLargeError of %d", err, limit)
	}
}

// FR-8.7: starting an upload checks the user, the file and every limit, in that order.
func TestStartUpload(t *testing.T) {
	img := domain.UploadStart{Kind: domain.AttachImage, Name: "photo.jpg", Size: 50}

	t.Run("a ticket for a key of the user's", func(t *testing.T) {
		r := newFeedRig()
		tk, err := r.svc.StartUpload(ctx, ada, domain.UploadStart{Kind: domain.AttachFile, Name: `C:\tmp\paper.pdf`, Size: 200})
		if err != nil || tk.ID == "" || tk.URL == nil {
			t.Fatalf("%+v, %v", tk, err)
		}
		up := r.attach.insertedUps[0]
		if !strings.HasPrefix(up.ObjectKey, "posts/uploads/"+ada+"/") || r.objects.presignedKey != up.ObjectKey {
			t.Errorf("key %q, presigned %q", up.ObjectKey, r.objects.presignedKey)
		}
		if up.Name != "paper.pdf" || !up.ExpiresAt.Equal(r.now.Add(AttachmentUploadExpiry)) {
			t.Errorf("upload = %+v", up)
		}
		if r.bytes.recorded != 200 {
			t.Errorf("recorded %d bytes", r.bytes.recorded)
		}
	})

	t.Run("off", func(t *testing.T) {
		r := newFeedRig(func(d *FeedDeps) { d.Attachments.Files = nil })
		if _, err := r.svc.StartUpload(ctx, ada, img); !errors.Is(err, domain.ErrAttachmentsOff) {
			t.Errorf("err = %v", err)
		}
	})

	t.Run("suspended", func(t *testing.T) {
		r := newFeedRig()
		r.actors.suspended[ada] = true
		_, err := r.svc.StartUpload(ctx, ada, img)
		wantSuspended(t, err)
	})

	t.Run("fields", func(t *testing.T) {
		r := newFeedRig()
		_, err := r.svc.StartUpload(ctx, ada, domain.UploadStart{Kind: "video", Name: "a.mp4", Size: 1})
		wantField(t, err, "kind")
		_, err = r.svc.StartUpload(ctx, ada, domain.UploadStart{Kind: domain.AttachImage, Name: " / ", Size: 1})
		wantField(t, err, "name")
		_, err = r.svc.StartUpload(ctx, ada, domain.UploadStart{Kind: domain.AttachImage, Name: "a.png", Size: 0})
		wantField(t, err, "size")
	})

	t.Run("3 confirmed uploads an hour", func(t *testing.T) {
		r := newFeedRig()
		r.limits["uploads"].used[ada] = 3
		_, err := r.svc.StartUpload(ctx, ada, img)
		wantRateLimited(t, err)
	})

	t.Run("1,000 bytes a day, counted with this one", func(t *testing.T) {
		r := newFeedRig()
		r.bytes.used = 951
		_, err := r.svc.StartUpload(ctx, ada, img)
		wantRateLimited(t, err)
		r.bytes.used = 950
		if _, err := r.svc.StartUpload(ctx, ada, img); err != nil {
			t.Errorf("exactly 1,000: %v", err)
		}
	})

	t.Run("an unreadable byte count lets the upload start", func(t *testing.T) {
		r := newFeedRig()
		r.bytes.err = errors.New("redis down")
		if _, err := r.svc.StartUpload(ctx, ada, img); err != nil {
			t.Errorf("fail open: %v", err)
		}
	})

	t.Run("largest image and file", func(t *testing.T) {
		r := newFeedRig()
		_, err := r.svc.StartUpload(ctx, ada, domain.UploadStart{Kind: domain.AttachImage, Name: "a.png", Size: 101})
		wantTooLarge(t, err, 100)
		_, err = r.svc.StartUpload(ctx, ada, domain.UploadStart{Kind: domain.AttachFile, Name: "a.pdf", Size: 201})
		wantTooLarge(t, err, 200)
	})

	t.Run("storage counts uploads started meanwhile", func(t *testing.T) {
		r := newFeedRig()
		r.attach.used, r.attach.pending = 400, 51
		_, err := r.svc.StartUpload(ctx, ada, img)
		var se *domain.StorageLimitError
		if !errors.As(err, &se) || se.UsedBytes != 451 || se.LimitBytes != 500 {
			t.Errorf("err = %v", err)
		}
		r.attach.pending = 50
		if _, err := r.svc.StartUpload(ctx, ada, img); err != nil {
			t.Errorf("exactly 500: %v", err)
		}
	})

	t.Run("storage or the store failing", func(t *testing.T) {
		r := newFeedRig()
		r.objects.putErr = errors.New("minio down")
		if _, err := r.svc.StartUpload(ctx, ada, img); err == nil {
			t.Error("presign failure: no error")
		}
		r = newFeedRig()
		r.attach.err = errors.New("db down")
		if _, err := r.svc.StartUpload(ctx, ada, img); err == nil {
			t.Error("store failure: no error")
		}
	})
}

// completeRig has ada's started upload of kind with data in the bucket.
func completeRig(t *testing.T, kind domain.AttachmentKind, name string, declared int64, data []byte) (*feedRig, string) {
	t.Helper()
	r := newFeedRig()
	key := "posts/uploads/" + ada + "/x"
	r.attach.uploads["up1"] = domain.PostUpload{ID: "up1", UserID: ada, ObjectKey: key, Kind: kind, Name: name, Size: declared}
	if data != nil {
		r.objects.data[key] = data
	}
	return r, key
}

// FR-8.7: confirming an upload checks what arrived and stores it, pending its scan.
func TestCompleteUpload(t *testing.T) {
	t.Run("an image with its display copy", func(t *testing.T) {
		r, key := completeRig(t, domain.AttachImage, "photo", 60, []byte("raw image"))
		r.intake.prepared = domain.PreparedFile{Data: []byte("clean"), ContentType: "image/jpeg", Extensions: []string{".jpg"},
			Width: 4, Height: 3, Display: &domain.EncodedImage{Data: []byte("disp"), ContentType: "image/jpeg", Width: 2, Height: 1}}
		a, err := r.svc.CompleteUpload(ctx, ada, "up1")
		if err != nil {
			t.Fatal(err)
		}
		if a.Name != "photo.jpg" || a.Status != domain.StatusPending || a.Size != 5 || *a.Width != 4 || *a.Height != 3 {
			t.Errorf("attachment = %+v", a)
		}
		n := r.attach.inserted[0]
		if n.Display == nil || n.Display.Size != 4 || !n.ExpiresAt.Equal(r.now.Add(AttachmentExpiry)) || n.FileID != a.ID {
			t.Errorf("stored = %+v", n)
		}
		if len(r.objects.puts) != 2 || !strings.HasPrefix(n.ObjectKey, "posts/"+ada+"/attachments/") {
			t.Errorf("puts = %v", r.objects.puts)
		}
		if !slices.Equal(r.remover.keys, []string{key}) || r.limits["uploads"].used[ada] != 1 {
			t.Errorf("removed %v, counted %d", r.remover.keys, r.limits["uploads"].used[ada])
		}
		if _, ok := r.attach.uploads["up1"]; ok {
			t.Error("the upload was not claimed")
		}
	})

	t.Run("a file keeps its name and has no size", func(t *testing.T) {
		r, _ := completeRig(t, domain.AttachFile, "paper.pdf", 100, []byte("%PDF"))
		r.intake.prepared = domain.PreparedFile{ContentType: "application/pdf", Extensions: []string{".pdf"}}
		a, err := r.svc.CompleteUpload(ctx, ada, "up1")
		if err != nil || a.Name != "paper.pdf" || a.Width != nil || len(r.objects.puts) != 1 {
			t.Errorf("%+v, %v, puts %v", a, err, r.objects.puts)
		}
	})

	t.Run("refusals before anything is stored", func(t *testing.T) {
		cases := []struct {
			name  string
			setup func(*feedRig)
			user  string
			want  error
		}{
			{"another user's upload", nil, bob, domain.ErrNotFound},
			{"nothing arrived", func(r *feedRig) { r.objects.data = map[string][]byte{} }, ada, domain.ErrUploadIncomplete},
			{"the object changed while read", func(r *feedRig) { r.objects.openErr = domain.ErrObjectChanged }, ada, domain.ErrUploadIncomplete},
			{"not an allowed type", func(r *feedRig) { r.intake.err = domain.ErrUnsupportedType }, ada, domain.ErrUnsupportedType},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				r, _ := completeRig(t, domain.AttachImage, "a.png", 50, []byte("12345"))
				if tc.setup != nil {
					tc.setup(r)
				}
				if _, err := r.svc.CompleteUpload(ctx, tc.user, "up1"); !errors.Is(err, tc.want) {
					t.Errorf("err = %v, want %v", err, tc.want)
				}
				if len(r.attach.inserted)+len(r.objects.puts) != 0 {
					t.Error("something was stored")
				}
			})
		}
	})

	t.Run("more than declared or than the largest image", func(t *testing.T) {
		r, _ := completeRig(t, domain.AttachImage, "a.png", 3, []byte("12345"))
		_, err := r.svc.CompleteUpload(ctx, ada, "up1")
		wantTooLarge(t, err, 100)
		r, _ = completeRig(t, domain.AttachImage, "a.png", 500, make([]byte, 101))
		_, err = r.svc.CompleteUpload(ctx, ada, "up1")
		wantTooLarge(t, err, 100)
	})

	t.Run("off, suspended, storage failing", func(t *testing.T) {
		r := newFeedRig(func(d *FeedDeps) { d.Attachments.Objects = nil })
		if _, err := r.svc.CompleteUpload(ctx, ada, "up1"); !errors.Is(err, domain.ErrAttachmentsOff) {
			t.Errorf("off: %v", err)
		}
		r, _ = completeRig(t, domain.AttachImage, "a.png", 50, []byte("1"))
		r.actors.suspended[ada] = true
		_, err := r.svc.CompleteUpload(ctx, ada, "up1")
		wantSuspended(t, err)
		r, _ = completeRig(t, domain.AttachImage, "a.png", 50, []byte("1"))
		r.objects.statErr = errors.New("minio down")
		if _, err := r.svc.CompleteUpload(ctx, ada, "up1"); err == nil || errors.Is(err, domain.ErrUploadIncomplete) {
			t.Errorf("stat failure: %v", err)
		}
		r, _ = completeRig(t, domain.AttachImage, "a.png", 50, []byte("1"))
		r.objects.openErr = errors.New("minio down")
		if _, err := r.svc.CompleteUpload(ctx, ada, "up1"); err == nil || errors.Is(err, domain.ErrUploadIncomplete) {
			t.Errorf("read failure: %v", err)
		}
	})

	t.Run("the original cannot be stored: the display copy goes", func(t *testing.T) {
		r, _ := completeRig(t, domain.AttachImage, "a.png", 50, []byte("12345"))
		r.intake.prepared = domain.PreparedFile{ContentType: "image/png", Display: &domain.EncodedImage{Data: []byte("d"), ContentType: "image/jpeg"}}
		r.objects.putErr = errors.New("minio down")
		if _, err := r.svc.CompleteUpload(ctx, ada, "up1"); err == nil {
			t.Error("no error")
		}
		if len(r.attach.inserted) != 0 {
			t.Error("recorded without its object")
		}
	})

	t.Run("completed meanwhile, or over the storage limit: both objects go", func(t *testing.T) {
		for name, setup := range map[string]func(*feedRig){
			"claimed meanwhile": func(r *feedRig) { r.attach.claimMiss = true },
			"storage full":      func(r *feedRig) { r.attach.used = 499 },
		} {
			t.Run(name, func(t *testing.T) {
				r, _ := completeRig(t, domain.AttachImage, "a.png", 50, []byte("12345"))
				r.intake.prepared = domain.PreparedFile{ContentType: "image/png", Width: 1, Height: 1,
					Display: &domain.EncodedImage{Data: []byte("d"), ContentType: "image/jpeg"}}
				setup(r)
				if _, err := r.svc.CompleteUpload(ctx, ada, "up1"); err == nil {
					t.Fatal("no error")
				}
				if len(r.objects.deletes) != 2 || len(r.attach.inserted) != 0 || r.limits["uploads"].used[ada] != 0 {
					t.Errorf("deleted %v, inserted %d", r.objects.deletes, len(r.attach.inserted))
				}
			})
		}
	})
}

// FR-8.7: downloads follow the post's visibility, and only clean files are served.
func TestAttachmentDownloads(t *testing.T) {
	setup := func() (*feedRig, string) {
		r := newFeedRig()
		r.store.connect(ada, bob)
		post := r.store.addPost(ada, "files")
		r.attach.files[post+"|clean"] = domain.AttachmentFile{ID: "clean", Name: "fig.png", ContentType: "image/png",
			ObjectKey: "k/clean", Status: domain.StatusClean, DisplayKey: "k/disp", DisplayContentType: "image/jpeg"}
		r.attach.files[post+"|file"] = domain.AttachmentFile{ID: "file", Name: "notes.docx", ObjectKey: "k/file", Status: domain.StatusClean}
		r.attach.files[post+"|pending"] = domain.AttachmentFile{ID: "pending", Status: domain.StatusPending}
		r.attach.files[post+"|infected"] = domain.AttachmentFile{ID: "infected", Status: domain.StatusInfected}
		r.attach.files[post+"|failed"] = domain.AttachmentFile{ID: "failed", Status: domain.StatusFailed}
		return r, post
	}

	r, post := setup()
	u, err := r.svc.AttachmentURL(ctx, bob, post, "clean", VariantOriginal)
	if err != nil || u == nil || r.objects.presignedKey != "k/clean" || r.objects.presignedName != "fig.png" {
		t.Fatalf("original: %v, %v, %s %s", u, err, r.objects.presignedKey, r.objects.presignedName)
	}
	if _, err := r.svc.AttachmentURL(ctx, bob, post, "clean", VariantDisplay); err != nil ||
		r.objects.presignedKey != "k/disp" || r.objects.presignedName != "fig.jpg" || r.objects.presignedType != "image/jpeg" {
		t.Errorf("display: %v, %s %s", err, r.objects.presignedKey, r.objects.presignedName)
	}
	if _, err := r.svc.AttachmentURL(ctx, bob, post, "file", VariantDisplay); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a file's display copy: %v", err)
	}

	cases := []struct {
		viewer, file string
		want         error
	}{
		{cy, "clean", domain.ErrNotFound}, // cannot see the post
		{bob, "unknown", domain.ErrNotFound},
		{bob, "pending", domain.ErrNotFound}, // not on the post for anyone but its author
		{bob, "infected", domain.ErrNotFound},
		{ada, "pending", domain.ErrScanPending},
		{ada, "infected", domain.ErrFileRemoved},
		{ada, "failed", domain.ErrScanFailed},
	}
	for _, tc := range cases {
		if _, err := r.svc.AttachmentURL(ctx, tc.viewer, post, tc.file, VariantOriginal); !errors.Is(err, tc.want) {
			t.Errorf("%s downloads %s: %v, want %v", tc.viewer, tc.file, err, tc.want)
		}
	}

	t.Run("the PDF viewer streams clean PDFs only", func(t *testing.T) {
		r, post := setup()
		r.attach.files[post+"|pdf"] = domain.AttachmentFile{ID: "pdf", Name: "p.pdf", ContentType: "application/pdf",
			ObjectKey: "k/pdf", Status: domain.StatusClean, Size: 4}
		r.objects.data["k/pdf"] = []byte("%PDF")
		s, err := r.svc.AttachmentPDF(ctx, bob, post, "pdf")
		if err != nil || s.Name != "p.pdf" || s.Size != 4 {
			t.Fatalf("%+v, %v", s, err)
		}
		if b, _ := io.ReadAll(s.Body); string(b) != "%PDF" {
			t.Errorf("body %q", b)
		}
		if _, err := r.svc.AttachmentPDF(ctx, bob, post, "clean"); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("an image: %v", err)
		}
		r.attach.files[post+"|pendingpdf"] = domain.AttachmentFile{ID: "pendingpdf", ContentType: "application/pdf", Status: domain.StatusPending}
		if _, err := r.svc.AttachmentPDF(ctx, ada, post, "pendingpdf"); !errors.Is(err, domain.ErrScanPending) {
			t.Errorf("pending: %v", err)
		}
		delete(r.objects.data, "k/pdf")
		if _, err := r.svc.AttachmentPDF(ctx, bob, post, "pdf"); !errors.Is(err, domain.ErrFileRemoved) {
			t.Errorf("object gone: %v", err)
		}
		r.objects.getErr = errors.New("minio down")
		if _, err := r.svc.AttachmentPDF(ctx, bob, post, "pdf"); err == nil {
			t.Error("storage failure: no error")
		}
		if _, err := r.svc.AttachmentPDF(ctx, cy, post, "pdf"); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("a stranger: %v", err)
		}
	})

	t.Run("an administrator downloads a reported post's clean file", func(t *testing.T) {
		r, _ := setup()
		r.attach.reportFile = domain.AttachmentFile{Name: "x.pdf", ObjectKey: "k/rep", Status: domain.StatusClean}
		if _, err := r.svc.ReportAttachmentURL(ctx, "admin", "rep1", "x"); err != nil || r.objects.presignedKey != "k/rep" {
			t.Errorf("%v, %s", err, r.objects.presignedKey)
		}
		r.attach.reportFile.Status = domain.StatusPending
		if _, err := r.svc.ReportAttachmentURL(ctx, "admin", "rep1", "x"); !errors.Is(err, domain.ErrScanPending) || r.tx.failed != 1 {
			t.Errorf("pending: %v, failed transactions %d", err, r.tx.failed)
		}
		r.attach.reportErr = domain.ErrNotFound
		if _, err := r.svc.ReportAttachmentURL(ctx, "admin", "rep1", "x"); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("unknown: %v", err)
		}
		r = newFeedRig(func(d *FeedDeps) { d.Attachments.Store = nil })
		if _, err := r.svc.ReportAttachmentURL(ctx, "admin", "rep1", "x"); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("off: %v", err)
		}
		if _, err := r.svc.AttachmentURL(ctx, ada, "p", "f", VariantOriginal); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("off: %v", err)
		}
	})
}

// FR-8.7: the scan's verdict and the sweep of uploads and attachments never attached.
func TestAttachmentLifecycle(t *testing.T) {
	r := newFeedRig()
	post := "post1"
	r.attach.infected["f1"] = domain.InfectedAttachment{PostID: &post, DisplayKey: "k/disp"}
	r.attach.infected["f2"] = domain.InfectedAttachment{}
	if p, found, err := r.svc.AttachmentInfected(ctx, "f1"); err != nil || !found || *p != post || !slices.Equal(r.remover.keys, []string{"k/disp"}) {
		t.Errorf("attached: %v %v %v, removed %v", p, found, err, r.remover.keys)
	}
	if p, found, err := r.svc.AttachmentInfected(ctx, "f2"); err != nil || !found || p != nil || len(r.remover.keys) != 1 {
		t.Errorf("unattached, no display copy: %v %v %v", p, found, err)
	}
	if _, found, err := r.svc.AttachmentInfected(ctx, "message-file"); err != nil || found {
		t.Errorf("another module's file: %v %v", found, err)
	}

	r.attach.expiredUps, r.attach.expiredKeys = 3, []string{"a", "b"}
	if u, o, err := r.svc.SweepAttachments(ctx); err != nil || u != 3 || o != 2 || !slices.Contains(r.remover.keys, "b") {
		t.Errorf("sweep: %d %d %v", u, o, err)
	}
	r.attach.err = errors.New("db down")
	if _, _, err := r.svc.SweepAttachments(ctx); err == nil {
		t.Error("sweep failure: no error")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	r.svc.RunAttachmentSweep(cancelled, 1) // sweeps once, then stops with its context

	off := newFeedRig(func(d *FeedDeps) { d.Attachments.Store = nil })
	if _, found, err := off.svc.AttachmentInfected(ctx, "f1"); found || err != nil {
		t.Errorf("off: %v %v", found, err)
	}
	if u, o, err := off.svc.SweepAttachments(ctx); u+o != 0 || err != nil {
		t.Errorf("off: %d %d %v", u, o, err)
	}
}

// FR-8.8: the worker fetches each queued page, keeps its card and image, and never fails a post.
func TestPreviewRound(t *testing.T) {
	job := domain.PreviewJob{ID: "pv1", URL: "https://example.org/a", LeaseToken: "t"}
	card := domain.PreviewCard{Title: "A page", ImageURL: "https://example.org/og.png"}

	t.Run("card and image", func(t *testing.T) {
		r := newFeedRig()
		r.previews.jobs = []domain.PreviewJob{job}
		r.previews.finishKeys = []string{"old-image"}
		r.fetcher.card, r.fetcher.image = card, []byte("png")
		r.intake.preview = domain.EncodedImage{Data: []byte("jpeg"), ContentType: "image/jpeg", Width: 2, Height: 1}
		if n := r.svc.PreviewRound(ctx); n != 1 {
			t.Fatalf("claimed %d", n)
		}
		res := r.previews.finished[0]
		if res.Card == nil || res.Card.Title != "A page" || res.Image == nil || !strings.HasPrefix(res.Image.ObjectKey, "link-previews/pv1/") {
			t.Errorf("result = %+v", res)
		}
		if len(r.previews.images) != 1 || !slices.Equal(r.remover.keys, []string{"old-image"}) {
			t.Errorf("images %v, removed %v", r.previews.images, r.remover.keys)
		}
	})

	t.Run("any image failure keeps the card without its image", func(t *testing.T) {
		for name, setup := range map[string]func(*feedRig){
			"fetch":  func(r *feedRig) { r.fetcher.imageErr = errors.New("404") },
			"decode": func(r *feedRig) { r.intake.previewErr = errors.New("not an image") },
			"store":  func(r *feedRig) { r.objects.putErr = errors.New("minio down") },
			"record": func(r *feedRig) { r.previews.insertErr = errors.New("db down") },
		} {
			t.Run(name, func(t *testing.T) {
				r := newFeedRig()
				r.previews.jobs = []domain.PreviewJob{job}
				r.fetcher.card = card
				setup(r)
				r.svc.PreviewRound(ctx)
				if res := r.previews.finished[0]; res.Card == nil || res.Image != nil {
					t.Errorf("result = %+v", res)
				}
			})
		}
	})

	t.Run("no page, no card", func(t *testing.T) {
		r := newFeedRig()
		r.previews.jobs = []domain.PreviewJob{job}
		r.fetcher.pageErr = errors.New("refused")
		r.svc.PreviewRound(ctx)
		if res := r.previews.finished[0]; res.Card != nil {
			t.Errorf("result = %+v", res)
		}
	})

	t.Run("a lost lease or a failed store drops the new image", func(t *testing.T) {
		for name, setup := range map[string]func(*feedRig){
			"lease lost": func(r *feedRig) { r.previews.finishOK = false },
			"store":      func(r *feedRig) { r.previews.finishErr = errors.New("db down") },
		} {
			t.Run(name, func(t *testing.T) {
				r := newFeedRig()
				r.previews.jobs = []domain.PreviewJob{job}
				r.fetcher.card, r.fetcher.image = card, []byte("png")
				r.intake.preview = domain.EncodedImage{Data: []byte("jpeg"), ContentType: "image/jpeg"}
				setup(r)
				r.svc.PreviewRound(ctx)
				if len(r.previews.deleted) != 1 || len(r.objects.deletes) != 1 {
					t.Errorf("deleted rows %v, objects %v", r.previews.deleted, r.objects.deletes)
				}
			})
		}
	})

	t.Run("a failed claim fetches nothing", func(t *testing.T) {
		r := newFeedRig()
		r.previews.claimErr = errors.New("db down")
		if n := r.svc.PreviewRound(ctx); n != 0 {
			t.Errorf("claimed %d", n)
		}
	})
}

// FR-8.8: the purge, the card image's download and the worker's switches.
func TestPreviewStorage(t *testing.T) {
	r := newFeedRig()
	r.previews.purgeKeys = []string{"a", "b"}
	if n, err := r.svc.PurgePreviews(ctx); n != 2 || err != nil || len(r.remover.keys) != 2 {
		t.Errorf("purge: %d %v", n, err)
	}

	r.store.connect(ada, bob)
	post := r.store.addPost(ada, "https://example.org/")
	if _, err := r.svc.PreviewImageURL(ctx, bob, post); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("no image: %v", err)
	}
	r.previews.imageKey, r.previews.imageType = "link-previews/x", "image/png"
	if _, err := r.svc.PreviewImageURL(ctx, bob, post); err != nil || r.objects.presignedName != "preview.png" {
		t.Errorf("image: %v, %s", err, r.objects.presignedName)
	}
	if _, err := r.svc.PreviewImageURL(ctx, cy, post); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a stranger: %v", err)
	}

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	r.svc.RunPreviews(cancelled) // one pass: no job, the purge, then it stops with its context

	off := newFeedRig(func(d *FeedDeps) { d.Previews.Store = nil })
	off.svc.RunPreviews(ctx) // returns at once
	if _, err := off.svc.PreviewImageURL(ctx, ada, post); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("off: %v", err)
	}
	if _, err := off.svc.CreatePost(ctx, ada, "see https://example.org/", nil, nil); err != nil {
		t.Errorf("a post with previews off: %v", err)
	}
}
