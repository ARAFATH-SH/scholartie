package usecase

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ARAFATH-SH/researchsphere/backend/internal/social/domain"
)

// In-memory fakes of the feed's ports (FR-8, FR-15.2, AI-5.3), its attachments (FR-8.7) and
// its link previews (FR-8.8). They keep only what the usecase's rules depend on; the SQL
// itself (visibility, locks, constraints) is tested by the integration tests.

type fakePost struct {
	id, author, body string
	link             *domain.LinkRef
	hasAttachments   bool
	preview          *string
	deleted, removed bool
	removalReason    string
	createdAt        time.Time
}

type fakeComment struct {
	id, post, author, body string
	deleted, removed       bool
	removalReason          string
	createdAt              time.Time
}

// fakeFeedStore is a domain.FeedStore. A viewer sees a live post when they wrote it or
// sees[viewer|author] is true. A test sets err to make every call fail.
type fakeFeedStore struct {
	posts        map[string]*fakePost
	comments     map[string]*fakeComment
	likes        map[string]map[string]bool
	reports      map[string]*domain.PostReport
	sees         map[string]bool
	publications map[string]bool // user|publication
	members      map[string]bool // user|project
	updates      []domain.PostUpdate
	resolved     []string // reportID|adminID|outcome
	keyword      []domain.Post
	kwTotal      int
	kwCands      []string
	meanCands    []string
	searches     []domain.PostSearchQuery
	reasons      map[string]string
	next         int
	clock        time.Time
	err          error
}

var _ domain.FeedStore = (*fakeFeedStore)(nil)

func newFakeFeedStore() *fakeFeedStore {
	return &fakeFeedStore{
		posts: map[string]*fakePost{}, comments: map[string]*fakeComment{}, likes: map[string]map[string]bool{},
		reports: map[string]*domain.PostReport{}, sees: map[string]bool{}, publications: map[string]bool{},
		members: map[string]bool{}, reasons: map[string]string{},
		clock: time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC),
	}
}

func (s *fakeFeedStore) id(prefix string) string {
	s.next++
	s.clock = s.clock.Add(time.Second)
	return fmt.Sprintf("%s%03d", prefix, s.next)
}

// connect lets a and b see each other's posts.
func (s *fakeFeedStore) connect(a, b string) {
	s.sees[a+"|"+b], s.sees[b+"|"+a] = true, true
}

func (s *fakeFeedStore) visible(viewer string, p *fakePost) bool {
	return p != nil && !p.deleted && !p.removed && (p.author == viewer || s.sees[viewer+"|"+p.author])
}

func (s *fakeFeedStore) view(viewer string, p *fakePost) domain.Post {
	out := domain.Post{ID: p.id, Author: domain.Person{UserID: p.author}, Body: p.body, CreatedAt: p.createdAt,
		LikeCount: len(s.likes[p.id]), LikedByMe: s.likes[p.id][viewer]}
	if p.link != nil {
		out.Link = &domain.PostLink{Kind: p.link.Kind, ID: p.link.ID}
	}
	for _, c := range s.comments {
		if c.post == p.id && !c.deleted && !c.removed {
			out.CommentCount++
		}
	}
	return out
}

// addPost stores a live post directly, for the read paths.
func (s *fakeFeedStore) addPost(author, body string) string {
	id := s.id("post")
	s.posts[id] = &fakePost{id: id, author: author, body: body, createdAt: s.clock}
	return id
}

func (s *fakeFeedStore) OwnsPublication(_ context.Context, userID, publicationID string) (bool, error) {
	return s.publications[userID+"|"+publicationID], s.err
}

func (s *fakeFeedStore) MemberOf(_ context.Context, userID, projectID string) (bool, error) {
	return s.members[userID+"|"+projectID], s.err
}

func (s *fakeFeedStore) CreatePost(_ context.Context, p domain.NewPost) (string, error) {
	if s.err != nil {
		return "", s.err
	}
	id := s.id("post")
	s.posts[id] = &fakePost{id: id, author: p.AuthorID, body: p.Body, link: p.Link, hasAttachments: p.HasAttachments,
		preview: p.PreviewURL, createdAt: s.clock}
	return id, nil
}

func (s *fakeFeedStore) LockOwnPost(_ context.Context, postID, authorID string) (domain.OwnPost, error) {
	if s.err != nil {
		return domain.OwnPost{}, s.err
	}
	p := s.posts[postID]
	if p == nil || p.author != authorID || p.deleted || p.removed {
		return domain.OwnPost{}, domain.ErrNotFound
	}
	return domain.OwnPost{ID: p.id, AuthorID: p.author, Body: p.body, Link: p.link, HasAttachments: p.hasAttachments}, nil
}

func (s *fakeFeedStore) UpdatePost(_ context.Context, postID string, u domain.PostUpdate) error {
	if s.err != nil {
		return s.err
	}
	p := s.posts[postID]
	p.body, p.link, p.hasAttachments, p.preview = u.Body, u.Link, u.HasAttachments, u.PreviewURL
	s.updates = append(s.updates, u)
	return nil
}

func (s *fakeFeedStore) DeletePost(_ context.Context, postID string) error {
	if s.err != nil {
		return s.err
	}
	s.posts[postID].deleted = true
	return nil
}

func (s *fakeFeedStore) Posts(_ context.Context, viewerID string, ids []string) ([]domain.Post, error) {
	if s.err != nil {
		return nil, s.err
	}
	var out []domain.Post
	for _, id := range ids {
		if p := s.posts[id]; s.visible(viewerID, p) {
			out = append(out, s.view(viewerID, p))
		}
	}
	return out, nil
}

// list returns the visible posts by author (any when empty), newest first, after the cursor.
func (s *fakeFeedStore) list(viewerID, author string, after *domain.Cursor, limit int) []domain.Post {
	var all []*fakePost
	for _, p := range s.posts {
		if s.visible(viewerID, p) && (author == "" || p.author == author) {
			all = append(all, p)
		}
	}
	slices.SortFunc(all, func(a, b *fakePost) int { return strings.Compare(b.id, a.id) })
	var out []domain.Post
	for _, p := range all {
		if after != nil && p.id >= after.ID {
			continue
		}
		if len(out) == limit {
			break
		}
		out = append(out, s.view(viewerID, p))
	}
	return out
}

func (s *fakeFeedStore) Feed(_ context.Context, viewerID string, after *domain.Cursor, limit int) ([]domain.Post, error) {
	return s.list(viewerID, "", after, limit), s.err
}

func (s *fakeFeedStore) UserPosts(_ context.Context, viewerID, authorID string, after *domain.Cursor, limit int) ([]domain.Post, error) {
	return s.list(viewerID, authorID, after, limit), s.err
}

func (s *fakeFeedStore) AuthorOf(_ context.Context, viewerID, postID string) (string, error) {
	if s.err != nil {
		return "", s.err
	}
	p := s.posts[postID]
	if !s.visible(viewerID, p) {
		return "", domain.ErrNotFound
	}
	return p.author, nil
}

func (s *fakeFeedStore) Like(_ context.Context, postID, userID string) (bool, error) {
	if s.err != nil {
		return false, s.err
	}
	if s.likes[postID] == nil {
		s.likes[postID] = map[string]bool{}
	}
	if s.likes[postID][userID] {
		return false, nil
	}
	s.likes[postID][userID] = true
	return true, nil
}

func (s *fakeFeedStore) Unlike(_ context.Context, postID, userID string) (bool, error) {
	if s.err != nil {
		return false, s.err
	}
	if !s.likes[postID][userID] {
		return false, nil
	}
	delete(s.likes[postID], userID)
	return true, nil
}

func (s *fakeFeedStore) Likes(_ context.Context, postID, viewerID string) (domain.Likes, error) {
	return domain.Likes{Count: len(s.likes[postID]), LikedByMe: s.likes[postID][viewerID]}, s.err
}

func (s *fakeFeedStore) CreateComment(_ context.Context, postID, authorID, body string) (string, error) {
	if s.err != nil {
		return "", s.err
	}
	id := s.id("comment")
	s.comments[id] = &fakeComment{id: id, post: postID, author: authorID, body: body, createdAt: s.clock}
	return id, nil
}

func (s *fakeFeedStore) comment(viewerID string, c *fakeComment) domain.Comment {
	return domain.Comment{ID: c.id, PostID: c.post, Author: domain.Person{UserID: c.author}, Body: c.body,
		CreatedAt: c.createdAt, CanDelete: c.author == viewerID || s.posts[c.post].author == viewerID}
}

func (s *fakeFeedStore) Comments(_ context.Context, viewerID, postID string, after *domain.Cursor, limit int) ([]domain.Comment, error) {
	var all []*fakeComment
	for _, c := range s.comments {
		if c.post == postID && !c.deleted && !c.removed && (after == nil || c.id > after.ID) {
			all = append(all, c)
		}
	}
	slices.SortFunc(all, func(a, b *fakeComment) int { return strings.Compare(a.id, b.id) })
	var out []domain.Comment
	for _, c := range all[:min(len(all), limit)] {
		out = append(out, s.comment(viewerID, c))
	}
	return out, s.err
}

func (s *fakeFeedStore) Comment(_ context.Context, viewerID, postID, commentID string) (domain.Comment, error) {
	if s.err != nil {
		return domain.Comment{}, s.err
	}
	c := s.comments[commentID]
	if c == nil || c.post != postID || c.deleted || c.removed || !s.visible(viewerID, s.posts[postID]) {
		return domain.Comment{}, domain.ErrNotFound
	}
	return s.comment(viewerID, c), nil
}

func (s *fakeFeedStore) LockComment(_ context.Context, postID, commentID string) (domain.CommentTarget, error) {
	if s.err != nil {
		return domain.CommentTarget{}, s.err
	}
	c := s.comments[commentID]
	p := s.posts[postID]
	if c == nil || c.post != postID || c.deleted || c.removed || p == nil || p.deleted || p.removed {
		return domain.CommentTarget{}, domain.ErrNotFound
	}
	return domain.CommentTarget{ID: c.id, PostID: postID, AuthorID: c.author, PostAuthorID: p.author}, nil
}

func (s *fakeFeedStore) DeleteComment(_ context.Context, commentID string) error {
	if s.err != nil {
		return s.err
	}
	s.comments[commentID].deleted = true
	return nil
}

func (s *fakeFeedStore) CreateReport(_ context.Context, r domain.NewPostReport) (domain.ReportReceipt, error) {
	if s.err != nil {
		return domain.ReportReceipt{}, s.err
	}
	for _, o := range s.reports {
		if !o.Resolved && o.Reporter.UserID == r.ReporterID && o.PostID == r.PostID &&
			(o.CommentID == nil) == (r.CommentID == nil) && (o.CommentID == nil || *o.CommentID == *r.CommentID) {
			return domain.ReportReceipt{}, domain.ErrAlreadyReported
		}
	}
	id := s.id("report")
	s.reports[id] = &domain.PostReport{ID: id, PostID: r.PostID, CommentID: r.CommentID, Reason: r.Reason, Details: r.Details,
		Reporter: domain.ReportPerson{Person: domain.Person{UserID: r.ReporterID}}, CreatedAt: s.clock}
	return domain.ReportReceipt{ID: id, CreatedAt: s.clock}, nil
}

func (s *fakeFeedStore) ListReports(_ context.Context, resolved bool, limit, offset int) ([]domain.PostReport, int, error) {
	var all []domain.PostReport
	for _, r := range s.reports {
		if r.Resolved == resolved {
			all = append(all, *r)
		}
	}
	return page(all, limit, offset), len(all), s.err
}

func (s *fakeFeedStore) Report(_ context.Context, reportID string) (domain.PostReportDetail, error) {
	if s.err != nil {
		return domain.PostReportDetail{}, s.err
	}
	r := s.reports[reportID]
	if r == nil {
		return domain.PostReportDetail{}, domain.ErrNotFound
	}
	return domain.PostReportDetail{Report: *r}, nil
}

func (s *fakeFeedStore) LockReport(_ context.Context, reportID string) (domain.PostReport, error) {
	if s.err != nil {
		return domain.PostReport{}, s.err
	}
	r := s.reports[reportID]
	if r == nil {
		return domain.PostReport{}, domain.ErrNotFound
	}
	return *r, nil
}

func (s *fakeFeedStore) ResolveReport(_ context.Context, reportID, adminID, outcome string, note *string) error {
	if s.err != nil {
		return s.err
	}
	r := s.reports[reportID]
	r.Resolved, r.Outcome, r.Note = true, &outcome, note
	s.resolved = append(s.resolved, reportID+"|"+adminID+"|"+outcome)
	return nil
}

func (s *fakeFeedStore) ContentAuthor(_ context.Context, kind domain.ContentKind, id string) (string, bool, error) {
	if s.err != nil {
		return "", false, s.err
	}
	if kind == domain.ContentPost {
		if p := s.posts[id]; p != nil && !p.deleted {
			return p.author, p.removed, nil
		}
	} else if c := s.comments[id]; c != nil && !c.deleted {
		return c.author, c.removed, nil
	}
	return "", false, domain.ErrNotFound
}

func (s *fakeFeedStore) RemoveContent(_ context.Context, kind domain.ContentKind, id, _, reason string) (bool, error) {
	if s.err != nil {
		return false, s.err
	}
	if kind == domain.ContentPost {
		p := s.posts[id]
		if p == nil || p.deleted || p.removed {
			return false, nil
		}
		p.removed, p.removalReason = true, reason
		return true, nil
	}
	c := s.comments[id]
	if c == nil || c.deleted || c.removed {
		return false, nil
	}
	c.removed, c.removalReason = true, reason
	return true, nil
}

func (s *fakeFeedStore) RemovalReasons(_ context.Context, _ string, ids []string) (map[string]string, error) {
	out := map[string]string{}
	for _, id := range ids {
		if r, ok := s.reasons[id]; ok {
			out[id] = r
		}
	}
	return out, s.err
}

func (s *fakeFeedStore) SearchKeyword(_ context.Context, q domain.PostSearchQuery) ([]domain.Post, int, error) {
	s.searches = append(s.searches, q)
	return slices.Clone(s.keyword), s.kwTotal, s.err
}

func (s *fakeFeedStore) KeywordCandidates(context.Context, string, string, int) ([]string, error) {
	return s.kwCands, s.err
}

func (s *fakeFeedStore) MeaningCandidates(context.Context, string, domain.QueryVector, int) ([]string, error) {
	return s.meanCands, s.err
}

// feedActors suspends the users in suspended.
type feedActors struct {
	suspended map[string]bool
	err       error
}

func (a *feedActors) Standing(_ context.Context, userID string) (domain.Standing, error) {
	if a.err != nil {
		return domain.Standing{}, a.err
	}
	if a.suspended[userID] {
		reason := "spam"
		return domain.Standing{Suspended: true, SuspensionReason: &reason}, nil
	}
	return domain.Standing{}, nil
}

// plainTx runs fn and counts the transactions and their failures.
type plainTx struct {
	calls, failed int
	inTx          bool
}

func (x *plainTx) InTx(ctx context.Context, fn func(context.Context) error) error {
	x.calls++
	x.inTx = true
	err := fn(ctx)
	x.inTx = false
	if err != nil {
		x.failed++
	}
	return err
}

// fakeFeedNotifier records what it heard as "event:post:author:actor".
type fakeFeedNotifier struct {
	heard []string
	err   error
}

func (n *fakeFeedNotifier) add(s string) error {
	n.heard = append(n.heard, s)
	return n.err
}

func (n *fakeFeedNotifier) Liked(_ context.Context, postID, authorID, likerID string) error {
	return n.add("liked:" + postID + ":" + authorID + ":" + likerID)
}

func (n *fakeFeedNotifier) Unliked(_ context.Context, postID, authorID, likerID string) error {
	return n.add("unliked:" + postID + ":" + authorID + ":" + likerID)
}

func (n *fakeFeedNotifier) Commented(_ context.Context, postID, authorID, commenterID string) error {
	return n.add("commented:" + postID + ":" + authorID + ":" + commenterID)
}

func (n *fakeFeedNotifier) PostGone(_ context.Context, postID string) error {
	return n.add("gone:" + postID)
}

func (n *fakeFeedNotifier) ContentRemoved(_ context.Context, kind domain.ContentKind, contentID, userID string) error {
	return n.add("removed:" + string(kind) + ":" + contentID + ":" + userID)
}

// fakeEmbedder answers v, or err; calls counts the calls.
type fakeEmbedder struct {
	v     domain.QueryVector
	err   error
	calls int
	texts []string
}

func (e *fakeEmbedder) EmbedQuery(_ context.Context, text string) (domain.QueryVector, error) {
	e.calls++
	e.texts = append(e.texts, text)
	return e.v, e.err
}

// fakeVectorCache keeps vectors by model|text.
type fakeVectorCache struct {
	kept           map[string][]float32
	getErr, setErr error
	sets           int
}

func (c *fakeVectorCache) Get(_ context.Context, model, text string) ([]float32, bool, error) {
	v, ok := c.kept[model+"|"+text]
	return v, ok, c.getErr
}

func (c *fakeVectorCache) Set(_ context.Context, text string, v domain.QueryVector, _ time.Duration) error {
	c.sets++
	if c.setErr != nil {
		return c.setErr
	}
	c.kept[v.Model+"|"+text] = v.Values
	return nil
}

// fakeAttachStore is a domain.AttachmentStore.
type fakeAttachStore struct {
	uploads     map[string]domain.PostUpload
	attachable  map[string]domain.Attachable // by ID, for any author and post
	set         map[string][]string          // post -> IDs
	setKeys     []string                     // what SetAttachments returns
	files       map[string]domain.AttachmentFile
	inserted    []domain.NewAttachment
	used        int64
	pending     int64
	claimMiss   bool
	infected    map[string]domain.InfectedAttachment
	expiredUps  int
	expiredKeys []string
	reportFile  domain.AttachmentFile
	reportErr   error
	insertedUps []domain.PostUpload
	err         error
}

func newFakeAttachStore() *fakeAttachStore {
	return &fakeAttachStore{uploads: map[string]domain.PostUpload{}, attachable: map[string]domain.Attachable{},
		set: map[string][]string{}, files: map[string]domain.AttachmentFile{}, infected: map[string]domain.InfectedAttachment{}}
}

func (a *fakeAttachStore) InsertUpload(_ context.Context, u domain.PostUpload) (string, error) {
	if a.err != nil {
		return "", a.err
	}
	u.ID = fmt.Sprintf("upload%d", len(a.insertedUps)+1)
	a.insertedUps = append(a.insertedUps, u)
	a.uploads[u.ID] = u
	return u.ID, nil
}

func (a *fakeAttachStore) Upload(_ context.Context, uploadID, userID string) (domain.PostUpload, error) {
	u, ok := a.uploads[uploadID]
	if !ok || u.UserID != userID {
		return domain.PostUpload{}, domain.ErrNotFound
	}
	return u, a.err
}

func (a *fakeAttachStore) ClaimUpload(_ context.Context, uploadID string) (bool, error) {
	if a.claimMiss {
		return false, a.err
	}
	delete(a.uploads, uploadID)
	return true, a.err
}

func (a *fakeAttachStore) StorageUsed(context.Context, string) (int64, error) { return a.used, a.err }

func (a *fakeAttachStore) PendingUploadBytes(context.Context, string, time.Time) (int64, error) {
	return a.pending, a.err
}

func (a *fakeAttachStore) InsertAttachment(_ context.Context, n domain.NewAttachment) error {
	a.inserted = append(a.inserted, n)
	return a.err
}

func (a *fakeAttachStore) Attachable(_ context.Context, _, _ string, ids []string) ([]domain.Attachable, error) {
	var out []domain.Attachable
	for _, id := range ids {
		if r, ok := a.attachable[id]; ok {
			out = append(out, r)
		}
	}
	return out, a.err
}

func (a *fakeAttachStore) SetAttachments(_ context.Context, postID string, ids []string) ([]string, error) {
	a.set[postID] = ids
	return a.setKeys, a.err
}

func (a *fakeAttachStore) Attachments(context.Context, string) ([]domain.PostAttachment, error) {
	return nil, a.err
}

func (a *fakeAttachStore) AttachmentFile(_ context.Context, postID, fileID string) (domain.AttachmentFile, error) {
	f, ok := a.files[postID+"|"+fileID]
	if !ok {
		return domain.AttachmentFile{}, domain.ErrNotFound
	}
	return f, a.err
}

func (a *fakeAttachStore) ReportAttachmentFile(context.Context, string, string, string) (domain.AttachmentFile, error) {
	return a.reportFile, a.reportErr
}

func (a *fakeAttachStore) InfectedAttachment(_ context.Context, fileID string) (domain.InfectedAttachment, bool, error) {
	inf, ok := a.infected[fileID]
	return inf, ok, a.err
}

func (a *fakeAttachStore) ExpireUploads(context.Context, int) (int, error) {
	return a.expiredUps, a.err
}

func (a *fakeAttachStore) ExpireAttachments(context.Context, int) ([]string, error) {
	return a.expiredKeys, a.err
}

// fakeObjects is the bucket: objects by key, each with an ETag.
type fakeObjects struct {
	data          map[string][]byte
	statErr       error
	openErr       error
	putErr        error
	getErr        error
	puts, deletes []string
	presignedKey  string
	presignedName string
	presignedType string
}

func newFakeObjects() *fakeObjects { return &fakeObjects{data: map[string][]byte{}} }

func (o *fakeObjects) PresignPost(_ context.Context, key string, _ int64, expiry time.Duration) (domain.PresignedPost, error) {
	o.presignedKey = key
	return domain.PresignedPost{URL: &url.URL{Scheme: "https", Host: "bucket.example", Path: "/"},
		Fields: map[string]string{"key": key}, ExpiresAt: time.Unix(0, 0).Add(expiry)}, o.putErr
}

func (o *fakeObjects) Stat(_ context.Context, key string) (domain.ObjectVersion, error) {
	if o.statErr != nil {
		return domain.ObjectVersion{}, o.statErr
	}
	d, ok := o.data[key]
	if !ok {
		return domain.ObjectVersion{}, domain.ErrObjectMissing
	}
	return domain.ObjectVersion{Size: int64(len(d)), ETag: "etag"}, nil
}

func (o *fakeObjects) Open(_ context.Context, key, _ string) (io.ReadCloser, error) {
	if o.openErr != nil {
		return nil, o.openErr
	}
	return io.NopCloser(bytes.NewReader(o.data[key])), nil
}

func (o *fakeObjects) Put(_ context.Context, key string, data []byte, _ string) error {
	if o.putErr != nil {
		return o.putErr
	}
	o.puts = append(o.puts, key)
	o.data[key] = data
	return nil
}

func (o *fakeObjects) Delete(_ context.Context, key string) error {
	o.deletes = append(o.deletes, key)
	delete(o.data, key)
	return nil
}

func (o *fakeObjects) Get(_ context.Context, key string) (io.ReadCloser, error) {
	if o.getErr != nil {
		return nil, o.getErr
	}
	d, ok := o.data[key]
	if !ok {
		return nil, domain.ErrObjectMissing
	}
	return io.NopCloser(bytes.NewReader(d)), nil
}

func (o *fakeObjects) PresignDownload(_ context.Context, key string, _ time.Duration, filename, contentType string) (*url.URL, error) {
	o.presignedKey, o.presignedName, o.presignedType = key, filename, contentType
	return &url.URL{Scheme: "https", Host: "bucket.example", Path: "/" + key}, nil
}

// fakeIntake prepares every file as prepared, or fails with err.
type fakeIntake struct {
	prepared   domain.PreparedFile
	err        error
	preview    domain.EncodedImage
	previewErr error
}

func (f *fakeIntake) Prepare(_ context.Context, data []byte, _ domain.AttachmentKind) (domain.PreparedFile, error) {
	if f.err != nil {
		return domain.PreparedFile{}, f.err
	}
	p := f.prepared
	if p.Data == nil {
		p.Data = data
	}
	return p, nil
}

func (f *fakeIntake) PreviewImage(context.Context, []byte) (domain.EncodedImage, error) {
	return f.preview, f.previewErr
}

// fakeRemover records the keys it would delete after the commit.
type fakeRemover struct {
	mu   sync.Mutex
	keys []string
}

func (r *fakeRemover) RemoveAfterCommit(_ context.Context, keys []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.keys = append(r.keys, keys...)
}

// fakeByteLimiter counts bytes per user.
type fakeByteLimiter struct {
	used     int
	err      error
	recorded int64
}

func (b *fakeByteLimiter) Used(context.Context, string) (int, time.Duration, error) {
	return b.used, time.Hour, b.err
}

func (b *fakeByteLimiter) RecordN(_ context.Context, _ string, n int64, _ time.Duration) error {
	b.recorded += n
	return b.err
}

// fakePreviewStore is a domain.PreviewStore.
type fakePreviewStore struct {
	mu         sync.Mutex
	queued     []string
	jobs       []domain.PreviewJob
	claimErr   error
	finished   []domain.PreviewResult
	finishOK   bool
	finishKeys []string
	finishErr  error
	images     []domain.StoredImage
	insertErr  error
	deleted    []string
	purgeKeys  []string
	imageKey   string
	imageType  string
	err        error
}

func (p *fakePreviewStore) EnsurePreview(_ context.Context, u string) error {
	p.queued = append(p.queued, u)
	return p.err
}

func (p *fakePreviewStore) ClaimPreviews(context.Context, int, time.Duration) ([]domain.PreviewJob, error) {
	jobs := p.jobs
	p.jobs = nil
	return jobs, p.claimErr
}

func (p *fakePreviewStore) FinishPreview(_ context.Context, _ domain.PreviewJob, r domain.PreviewResult) (bool, []string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.finished = append(p.finished, r)
	return p.finishOK, p.finishKeys, p.finishErr
}

func (p *fakePreviewStore) InsertPreviewImage(_ context.Context, img domain.StoredImage) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.images = append(p.images, img)
	return p.insertErr
}

func (p *fakePreviewStore) DeletePreviewImage(_ context.Context, fileID string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.deleted = append(p.deleted, fileID)
	return nil
}

func (p *fakePreviewStore) PreviewImageKey(context.Context, string) (string, string, error) {
	if p.imageKey == "" {
		return "", "", domain.ErrNotFound
	}
	return p.imageKey, p.imageType, nil
}

func (p *fakePreviewStore) PurgePreviews(context.Context, int) ([]string, error) {
	return p.purgeKeys, p.err
}

// fakeFetcher answers every page with card, or pageErr.
type fakeFetcher struct {
	card     domain.PreviewCard
	pageErr  error
	image    []byte
	imageErr error
}

func (f *fakeFetcher) Page(context.Context, string) (domain.PreviewCard, error) {
	return f.card, f.pageErr
}

func (f *fakeFetcher) Image(context.Context, string) ([]byte, error) { return f.image, f.imageErr }

// feedRig is a FeedService over the fakes, attachments and previews on.
type feedRig struct {
	svc      *FeedService
	store    *fakeFeedStore
	tx       *plainTx
	actors   *feedActors
	notifier *fakeFeedNotifier
	limits   map[string]*fakeLimiter
	embedder *fakeEmbedder
	cache    *fakeVectorCache
	attach   *fakeAttachStore
	objects  *fakeObjects
	intake   *fakeIntake
	remover  *fakeRemover
	bytes    *fakeByteLimiter
	previews *fakePreviewStore
	fetcher  *fakeFetcher
	now      time.Time
}

type rigOption func(*FeedDeps)

func newFeedRig(opts ...rigOption) *feedRig {
	r := &feedRig{
		store: newFakeFeedStore(), tx: &plainTx{}, actors: &feedActors{suspended: map[string]bool{}},
		notifier: &fakeFeedNotifier{},
		limits: map[string]*fakeLimiter{"posts": newFakeLimiter(), "edits": newFakeLimiter(), "comments": newFakeLimiter(),
			"reports": newFakeLimiter(), "searches": newFakeLimiter(), "uploads": newFakeLimiter()},
		embedder: &fakeEmbedder{v: domain.QueryVector{Model: "e5", Values: []float32{1, 0}}},
		cache:    &fakeVectorCache{kept: map[string][]float32{}},
		attach:   newFakeAttachStore(), objects: newFakeObjects(), intake: &fakeIntake{}, remover: &fakeRemover{},
		bytes: &fakeByteLimiter{}, previews: &fakePreviewStore{finishOK: true}, fetcher: &fakeFetcher{},
		now: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC),
	}
	d := FeedDeps{
		Store: r.store, Tx: r.tx, Actors: r.actors, Notifier: r.notifier,
		Limits: domain.FeedLimits{Posts: r.limits["posts"], Edits: r.limits["edits"], Comments: r.limits["comments"],
			Reports: r.limits["reports"], Searches: r.limits["searches"]},
		Embedder: r.embedder, VectorCache: r.cache, Logger: slog.New(slog.DiscardHandler),
		Attachments: domain.AttachmentDeps{Store: r.attach, Files: r.intake, Objects: r.objects, Remover: r.remover,
			Uploads: r.limits["uploads"], UploadBytes: r.bytes,
			Limits: domain.AttachmentLimits{ImageMaxBytes: 100, FileMaxBytes: 200, BytesPerDay: 1000, StoragePerUser: 500, UploadsPerHour: 3}},
		Previews: PreviewDeps{Store: r.previews, Fetcher: r.fetcher},
		Now:      func() time.Time { return r.now },
	}
	for _, o := range opts {
		o(&d)
	}
	r.svc = NewFeed(d)
	return r
}
