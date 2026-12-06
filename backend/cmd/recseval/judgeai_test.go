package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ARAFATH-SH/researchsphere/backend/internal/platform/llm"
)

// fakeChat is an OpenAI-compatible chat API that records each request and answers with
// answer(user message, the ranks listed in it).
type fakeChat struct {
	mu       sync.Mutex
	requests []map[string]any
	status   int
	// fail, when set, answers request n (from 0) with a status, headers and an error body
	// instead; status 0 means answer normally.
	fail   func(n int) (status int, header map[string]string, body string)
	answer func(user string, ranks []string) string
}

var rankLine = regexp.MustCompile(`(?m)^(\d+): `)

func (f *fakeChat) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	f.mu.Lock()
	n := len(f.requests)
	f.requests = append(f.requests, body)
	f.mu.Unlock()
	if f.status != 0 {
		w.WriteHeader(f.status)
		return
	}
	if f.fail != nil {
		if status, header, b := f.fail(n); status != 0 {
			for k, v := range header {
				w.Header().Set(k, v)
			}
			w.WriteHeader(status)
			_, _ = io.WriteString(w, b)
			return
		}
	}
	msgs, _ := body["messages"].([]any)
	user, _ := msgs[len(msgs)-1].(map[string]any)["content"].(string)
	var ranks []string
	for _, m := range rankLine.FindAllStringSubmatch(user, -1) {
		ranks = append(ranks, m[1])
	}
	content := f.answer(user, ranks)
	_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": content}}},
		"usage": map[string]any{"prompt_tokens": 400, "completion_tokens": 200, "total_tokens": 600}})
}

func (f *fakeChat) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

// oddRelevant answers 1 for odd ranks and 0 for even ones.
func oddRelevant(_ string, ranks []string) string {
	m := map[string]int{}
	for _, r := range ranks {
		var n int
		_, _ = fmt.Sscan(r, &n)
		m[r] = n % 2
	}
	b, _ := json.Marshal(map[string]any{"ranks": m})
	return "```json\n" + string(b) + "\n```"
}

// judgeEnv is the settings of a run against the fake at url.
func judgeEnv(url string, extra ...string) func(string) string {
	m := map[string]string{"APP_ENV": "development", "ASSISTANT_BASE_URL": url + "/v1", "ASSISTANT_MODEL": "llama-test",
		"ASSISTANT_PROVIDER_NAME": "Groq", "ASSISTANT_API_KEY": "gsk-test-0123456789", "ASSISTANT_TEMPERATURE": "0.7"}
	for i := 0; i+1 < len(extra); i += 2 {
		m[extra[i]] = extra[i+1]
	}
	return func(k string) string { return m[k] }
}

// writeTestSheet writes body to a sheet file in a fresh folder and returns its path.
func writeTestSheet(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "judgements.csv")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// testClock is a run's clock on day at noon that never sleeps; it moves on by each wait and
// records the waits.
type testClock struct {
	mu     sync.Mutex
	at     time.Time
	sleeps []time.Duration
}

func fixedDay(day string) clock {
	t, _ := time.Parse("2006-01-02 15:04", day+" 12:00")
	return (&testClock{at: t}).clock()
}

func (c *testClock) clock() clock {
	return clock{
		now: func() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.at },
		sleep: func(_ context.Context, d time.Duration) error {
			c.mu.Lock()
			defer c.mu.Unlock()
			c.sleeps = append(c.sleeps, d)
			c.at = c.at.Add(d)
			return nil
		},
	}
}

// humanQ01 is a sheet where a person judged q01 (ranks 1 to 3 relevant) and nothing else.
func humanQ01(kind, item string, rank int) (string, string, string) {
	if item == "q01" {
		return map[bool]string{true: "1", false: "0"}[rank <= 3], "", ""
	}
	return "", "", ""
}

func TestJudgeAIFillsOnlyItsColumn(t *testing.T) {
	fake := &fakeChat{answer: oddRelevant}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	path := writeTestSheet(t, newSheet(humanQ01))
	before, err := readSheetFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runJudgeAI(context.Background(), options{judgements: path, seed: defaultSeed}, judgeEnv(srv.URL), &out, fixedDay("2026-12-06")); err != nil {
		t.Fatal(err)
	}
	if fake.calls() != 3 {
		t.Fatalf("calls = %d, want one per list (3)", fake.calls())
	}
	for i, req := range fake.requests {
		msgs := req["messages"].([]any)
		system := msgs[0].(map[string]any)["content"].(string)
		user := msgs[1].(map[string]any)["content"].(string)
		if req["temperature"] != 0.0 || req["max_tokens"] != float64(judgeMaxTokens) || req["response_format"] == nil || req["reasoning_effort"] != nil {
			t.Errorf("request %d: temperature %v, max_tokens %v, response_format %v", i, req["temperature"], req["max_tokens"], req["response_format"])
		}
		want := rubricSearchDef
		if i == 2 {
			want = rubricVenueDef
			if !strings.Contains(user, "Abstract: ") || !strings.Contains(user, "Project title: text, p01") {
				t.Errorf("venue prompt lacks the project:\n%s", user)
			}
		}
		if !strings.Contains(system, want) || !strings.Contains(system, "answer 1 only when the answer is clearly yes") || !strings.Contains(system, "json object") {
			t.Errorf("request %d system prompt:\n%s", i, system)
		}
	}
	after, err := readSheetFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for i, r := range after.rows {
		if r.raw[8] != before.rows[i].raw[8] || r.relevant != before.rows[i].relevant {
			t.Errorf("row %d: relevant %q, was %q", i, r.raw[8], before.rows[i].raw[8])
		}
		if r.ai != r.rank%2 {
			t.Errorf("row %d (rank %d): ai %d", i, r.rank, r.ai)
		}
	}
	if after.callsDay != "2026-12-06" || after.calls != 3 || after.aiBy != "2026-12-06 by Groq, model llama-test, temperature 0, one call per list" {
		t.Errorf("AI lines: %q %d %q", after.callsDay, after.calls, after.aiBy)
	}
	if !strings.Contains(out.String(), "3 lists judged, 0 failed (not counted), 3 calls; 3 of 30 judged lists counted today") {
		t.Errorf("output:\n%s", out.String())
	}

	// A second run finds nothing left to judge and makes no call.
	out.Reset()
	if err := runJudgeAI(context.Background(), options{judgements: path}, judgeEnv(srv.URL), &out, fixedDay("2026-12-06")); err != nil || fake.calls() != 3 {
		t.Errorf("second run: %d calls, %v", fake.calls(), err)
	}
}

func TestJudgeAIDailyLimit(t *testing.T) {
	fake := &fakeChat{answer: oddRelevant}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	path := writeTestSheet(t, newSheet(humanQ01))
	env := judgeEnv(srv.URL, "EVAL_JUDGE_DAILY_LIMIT", "2")
	var out bytes.Buffer
	if err := runJudgeAI(context.Background(), options{judgements: path}, env, &out, fixedDay("2026-12-06")); err != nil {
		t.Fatal(err)
	}
	if fake.calls() != 2 || !strings.Contains(out.String(), "1 lists are left for another run: the daily limit is reached") {
		t.Errorf("first day: %d calls\n%s", fake.calls(), out.String())
	}
	// The same day: the limit is used up.
	if err := runJudgeAI(context.Background(), options{judgements: path}, env, &out, fixedDay("2026-12-06")); err != nil || fake.calls() != 2 {
		t.Errorf("same day: %d calls, %v", fake.calls(), err)
	}
	// The next day the counter starts again and the last list is judged.
	if err := runJudgeAI(context.Background(), options{judgements: path}, env, &out, fixedDay("2026-12-07")); err != nil || fake.calls() != 3 {
		t.Errorf("next day: %d calls, %v", fake.calls(), err)
	}
	sh, _ := readSheetFile(path)
	if sh.callsDay != "2026-12-07" || sh.calls != 1 {
		t.Errorf("counter = %s %d", sh.callsDay, sh.calls)
	}
	for _, bad := range []string{"0", "x", "1001"} {
		if _, err := judgeDailyLimit(judgeEnv("", "EVAL_JUDGE_DAILY_LIMIT", bad)); err == nil {
			t.Errorf("EVAL_JUDGE_DAILY_LIMIT=%s accepted", bad)
		}
	}
}

// An answer that is not exactly the JSON asked for leaves the list blank; the call still
// counts against the limit.
func TestJudgeAIBadAnswers(t *testing.T) {
	fake := &fakeChat{answer: func(user string, ranks []string) string {
		switch {
		case strings.Contains(user, "text, q01"):
			return `{"ranks": {"1": 1}}`
		case strings.Contains(user, "text, q02"):
			return strings.Replace(oddRelevant(user, ranks), `"1":1`, `"1":2`, 1)
		}
		return "Sure! Here are my judgements."
	}}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	path := writeTestSheet(t, newSheet(humanQ01))
	var out bytes.Buffer
	err := runJudgeAI(context.Background(), options{judgements: path}, judgeEnv(srv.URL), &out, fixedDay("2026-12-06"))
	if err == nil || !strings.Contains(err.Error(), "3 lists in a row failed") {
		t.Errorf("three failures in a row: %v", err)
	}
	sh, _ := readSheetFile(path)
	for _, r := range sh.rows {
		if r.ai != -1 {
			t.Errorf("%s rank %d judged %d after a bad answer", r.item, r.rank, r.ai)
		}
	}
	// Failed calls do not count toward the daily limit, and do not name a judge.
	if sh.calls != 0 || sh.aiBy != "" || !strings.Contains(out.String(), "0 lists judged, 3 failed (not counted)") {
		t.Errorf("calls %d, aiBy %q\n%s", sh.calls, sh.aiBy, out.String())
	}

	for name, c := range map[string]struct {
		reply string
		ok    bool
	}{
		"plain":      {`{"ranks":{"1":1,"2":0}}`, true},
		"fenced":     {"```json\n{\"ranks\":{\"1\":0,\"2\":0}}\n```", true},
		"missing":    {`{"ranks":{"1":1}}`, false},
		"extra":      {`{"ranks":{"1":1,"2":0,"3":1}}`, false},
		"wrong rank": {`{"ranks":{"1":1,"3":0}}`, false},
		"value 2":    {`{"ranks":{"1":2,"2":0}}`, false},
		"string":     {`{"ranks":{"1":"1","2":0}}`, false},
		"bool":       {`{"ranks":{"1":true,"2":0}}`, false},
		"not json":   {`yes, no`, false},
	} {
		_, err := parseJudgeAnswer(c.reply, []int{1, 2})
		if (err == nil) != c.ok {
			t.Errorf("%s: error %v", name, err)
		}
	}
}

func TestJudgeAIRefuses(t *testing.T) {
	fake := &fakeChat{answer: oddRelevant}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	ctx := context.Background()
	var out bytes.Buffer
	path := writeTestSheet(t, newSheet(humanQ01))
	for name, c := range map[string]struct {
		env  func(string) string
		path string
		want string
	}{
		"production":   {judgeEnv(srv.URL, "APP_ENV", "production"), path, "APP_ENV=production"},
		"no assistant": {judgeEnv(srv.URL, "ASSISTANT_BASE_URL", ""), path, "needs the assistant's model"},
		"no rubric":    {judgeEnv(srv.URL), writeTestSheet(t, sheetOf(0, true)), "has no rubric line"},
		"no sheet":     {judgeEnv(srv.URL), filepath.Join(t.TempDir(), "none.csv"), "no such file"},
	} {
		err := runJudgeAI(ctx, options{judgements: c.path}, c.env, &out, fixedDay("2026-12-06"))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %v, want %q", name, err, c.want)
		}
	}
	if fake.calls() != 0 {
		t.Errorf("%d calls made by refused runs", fake.calls())
	}

	// A refused key stops the run after the first call.
	denied := &fakeChat{status: http.StatusUnauthorized}
	dsrv := httptest.NewServer(denied)
	defer dsrv.Close()
	err := runJudgeAI(ctx, options{judgements: path}, judgeEnv(dsrv.URL), &out, fixedDay("2026-12-06"))
	if err == nil || !strings.Contains(err.Error(), "status 401") || denied.calls() != 1 {
		t.Errorf("401: %d calls, %v", denied.calls(), err)
	}

	// ai_relevant filled by another model is not mixed with this one's unless force=1 clears it.
	if err := runJudgeAI(ctx, options{judgements: path}, judgeEnv(srv.URL), &out, fixedDay("2026-12-06")); err != nil {
		t.Fatal(err)
	}
	other := judgeEnv(srv.URL, "ASSISTANT_MODEL", "other-model")
	if err := runJudgeAI(ctx, options{judgements: path}, other, &out, fixedDay("2026-12-06")); err == nil || !strings.Contains(err.Error(), "pass force=1") {
		t.Errorf("another model: %v", err)
	}
	n := fake.calls()
	if err := runJudgeAI(ctx, options{judgements: path, force: true}, other, &out, fixedDay("2026-12-06")); err != nil || fake.calls() != n+3 {
		t.Errorf("force: %d calls, %v", fake.calls()-n, err)
	}
	if sh, _ := readSheetFile(path); !strings.Contains(sh.aiBy, "model other-model") {
		t.Errorf("aiBy = %q", sh.aiBy)
	}
}

// A 400 shows the provider's code and message; a 429 waits as asked and tries again up to
// three times.
func TestJudgeAIProviderErrors(t *testing.T) {
	ctx := context.Background()
	body400 := `{"error":{"message":"Failed to generate JSON. Please adjust your prompt.","type":"invalid_request_error","code":"json_validate_failed","failed_generation":"secret answer"}}`
	fake := &fakeChat{answer: oddRelevant, fail: func(n int) (int, map[string]string, string) {
		switch n {
		case 0:
			return http.StatusBadRequest, nil, body400
		case 1:
			return http.StatusTooManyRequests, map[string]string{"Retry-After": "7"}, `{"error":{"message":"Rate limit reached","code":"rate_limit_exceeded"}}`
		case 2:
			return http.StatusTooManyRequests, map[string]string{"X-Ratelimit-Reset-Tokens": "2m59.5s", "X-Ratelimit-Reset-Requests": "1.5s"}, `{}`
		}
		return 0, nil, ""
	}}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	path := writeTestSheet(t, newSheet(humanQ01))
	tc := &testClock{at: time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)}
	var out bytes.Buffer
	if err := runJudgeAI(ctx, options{judgements: path}, judgeEnv(srv.URL), &out, tc.clock()); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	for _, want := range []string{
		"search q01: not judged (llm: provider refused the request (status 400); provider says json_validate_failed: Failed to generate JSON. Please adjust your prompt.)",
		"search q02: rate limited (429), waiting 7.3s, then try 2 of 4.",
		"search q02: rate limited (429), waiting 2m0s, then try 3 of 4.", // 2m59.5s capped at judgeMaxWait
		"search q02: judged (1 of 30 today).", "venue p01: judged (2 of 30 today).",
		"2 lists judged, 1 failed (not counted), 3 calls; 2 of 30 judged lists counted today",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("output lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "secret answer") || strings.Contains(text, "gsk-test") || strings.Contains(text, "text, q01") {
		t.Errorf("output repeats the answer, the key or the prompt:\n%s", text)
	}

	// After three retries a 429 gives up on the list, uncounted.
	always := &fakeChat{answer: oddRelevant, fail: func(int) (int, map[string]string, string) {
		return http.StatusTooManyRequests, map[string]string{"Retry-After": "1"}, `{}`
	}}
	asrv := httptest.NewServer(always)
	defer asrv.Close()
	path = writeTestSheet(t, newSheet(humanQ01))
	tc = &testClock{at: time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)}
	err := runJudgeAI(ctx, options{judgements: path}, judgeEnv(asrv.URL), &out, tc.clock())
	if err == nil || always.calls() != 3*(judgeRetries+1) {
		t.Errorf("always 429: %d calls, %v", always.calls(), err)
	}
	if sh, _ := readSheetFile(path); sh.calls != 0 {
		t.Errorf("counted %d", sh.calls)
	}
}

// The pacer keeps a minute's tokens under EVAL_JUDGE_TOKENS_PER_MINUTE.
func TestJudgePacing(t *testing.T) {
	fake := &fakeChat{answer: oddRelevant}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	path := writeTestSheet(t, newSheet(humanQ01))
	tc := &testClock{at: time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)}
	var out bytes.Buffer
	// Each call is about 600 tokens by the fake's count: two fit in 1,000 a minute only a
	// minute apart.
	env := judgeEnv(srv.URL, "EVAL_JUDGE_TOKENS_PER_MINUTE", "1000")
	if err := runJudgeAI(context.Background(), options{judgements: path}, env, &out, tc.clock()); err != nil {
		t.Fatal(err)
	}
	if len(tc.sleeps) != 2 || tc.sleeps[0] < 59*time.Second || tc.sleeps[0] > 61*time.Second {
		t.Errorf("sleeps = %v", tc.sleeps)
	}
	p := &pacer{tpm: 8000, clock: tc.clock(), output: judgeOutputGuess}
	if e := p.estimate(llm.Request{System: strings.Repeat("a", 300), User: strings.Repeat("b", 300)}); e != 200+judgeOutputGuess {
		t.Errorf("estimate = %d", e)
	}
	for name, v := range map[string]string{"low": "100", "word": "x"} {
		if _, err := loadJudgeSettings(judgeEnv("", "EVAL_JUDGE_TOKENS_PER_MINUTE", v), "G", "m"); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

// A reasoning model gets reasoning_effort low unless EVAL_JUDGE_REASONING_EFFORT says else.
func TestJudgeReasoningEffort(t *testing.T) {
	for _, c := range []struct{ model, setting, want string }{
		{"openai/gpt-oss-120b", "", "low"}, {"openai/gpt-oss-120b", "high", "high"}, {"openai/gpt-oss-120b", "none", ""},
		{"llama-3.3-70b-versatile", "", ""}, {"llama-3.3-70b-versatile", "medium", "medium"},
	} {
		s, err := loadJudgeSettings(judgeEnv("", "EVAL_JUDGE_REASONING_EFFORT", c.setting), "Groq", c.model)
		if err != nil || s.effort != c.want {
			t.Errorf("%s %q: effort %q, %v", c.model, c.setting, s.effort, err)
		}
	}
	if _, err := loadJudgeSettings(judgeEnv("", "EVAL_JUDGE_REASONING_EFFORT", "max"), "Groq", "m"); err == nil {
		t.Error("effort max accepted")
	}
	fake := &fakeChat{answer: oddRelevant}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	path := writeTestSheet(t, newSheet(humanQ01))
	var out bytes.Buffer
	env := judgeEnv(srv.URL, "ASSISTANT_MODEL", "openai/gpt-oss-120b")
	if err := runJudgeAI(context.Background(), options{judgements: path, dryOne: true}, env, &out, fixedDay("2026-12-06")); err != nil {
		t.Fatal(err)
	}
	if fake.calls() != 1 || fake.requests[0]["reasoning_effort"] != "low" {
		t.Errorf("dry run: %d calls, %v", fake.calls(), fake.requests)
	}
	// The dry run prints the parsed result and writes and counts nothing.
	if !strings.Contains(out.String(), "   1  ai_relevant 1  Result 1") || !strings.Contains(out.String(), "   2  ai_relevant 0  Result 2") ||
		!strings.Contains(out.String(), "Tokens: 400 prompt, 200 completion, 600 in all.") {
		t.Errorf("dry run output:\n%s", out.String())
	}
	if b, _ := os.ReadFile(path); string(b) != newSheet(humanQ01) { //nolint:gosec // a file the test wrote
		t.Error("the dry run changed the sheet")
	}
}

// An empty list (rank 0) needs no call: it has no result to judge.
func TestJudgeAIEmptyList(t *testing.T) {
	fake := &fakeChat{answer: oddRelevant}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	body := rubricPrefix + rubricSearchDef + rubricVenueSep + rubricVenueDef + "\n" + strings.Join(judgeColumns, ",") + "\n" +
		"search,q01,en,x,0,,(no results),,0,,\n"
	path := writeTestSheet(t, body)
	var out bytes.Buffer
	if err := runJudgeAI(context.Background(), options{judgements: path}, judgeEnv(srv.URL), &out, fixedDay("2026-12-06")); err != nil {
		t.Fatal(err)
	}
	sh, _ := readSheetFile(path)
	if fake.calls() != 0 || sh.rows[0].ai != 0 {
		t.Errorf("%d calls, ai %d", fake.calls(), sh.rows[0].ai)
	}
}

// fullSheet is a sheet shaped like the real one: 20 search lists of 10 and 10 venue lists of 5.
func fullSheet() string {
	var b strings.Builder
	b.WriteString(rubricPrefix + rubricSearchDef + rubricVenueSep + rubricVenueDef + "\n" + strings.Join(judgeColumns, ",") + "\n")
	for q := 1; q <= 20; q++ {
		for r := 1; r <= 10; r++ {
			fmt.Fprintf(&b, "search,q%02d,en,t,%d,id,r,,,,\n", q, r)
		}
	}
	for p := 1; p <= 10; p++ {
		for r := 1; r <= 5; r++ {
			fmt.Fprintf(&b, "venue,p%02d,,t,%d,id,r,,,,\n", p, r)
		}
	}
	return b.String()
}

func TestMarkSample(t *testing.T) {
	draw := func(seed uint64) (sheet, []string) {
		sh, err := readJudgements(strings.NewReader(fullSheet()))
		if err != nil {
			t.Fatal(err)
		}
		chosen, err := markSample(&sh, 50, seed, false)
		if err != nil {
			t.Fatal(err)
		}
		return sh, chosen
	}
	sh, chosen := draw(defaultSeed)
	marked, kinds := 0, map[string]int{}
	whole := map[string][2]int{} // marked, rows per list
	for _, r := range sh.rows {
		w := whole[r.kind+r.item]
		w[1]++
		if r.sample {
			marked++
			w[0]++
			if w[0] == 1 {
				kinds[r.kind]++
			}
		}
		whole[r.kind+r.item] = w
	}
	for key, w := range whole {
		if w[0] != 0 && w[0] != w[1] {
			t.Errorf("%s marked in part: %d of %d", key, w[0], w[1])
		}
	}
	// 200 search rows and 50 venue rows: 40 rows (4 lists) and 10 rows (2 lists).
	if marked != 50 || kinds[kindSearch] != 4 || kinds[kindVenue] != 2 || len(chosen) != 6 {
		t.Errorf("marked %d rows, lists %v, chosen %v", marked, kinds, chosen)
	}
	if _, again := draw(defaultSeed); strings.Join(again, ",") != strings.Join(chosen, ",") {
		t.Errorf("seed %d drew %v, then %v", defaultSeed, chosen, again)
	}
	if _, other := draw(99); strings.Join(other, ",") == strings.Join(chosen, ",") {
		t.Errorf("seed 99 drew the same lists %v", other)
	}
	if _, err := markSample(&sh, 50, defaultSeed, false); err == nil || !strings.Contains(err.Error(), "already marks a sample") {
		t.Errorf("re-marking: %v", err)
	}
	if _, err := markSample(&sh, 20, 99, true); err != nil {
		t.Errorf("force: %v", err)
	}
	for _, n := range []int{0, 251} {
		if _, err := markSample(&sh, n, defaultSeed, true); err == nil {
			t.Errorf("sample %d accepted", n)
		}
	}

	// make eval-judge-ai sample=50 without a configured model marks the sample and stops.
	path := writeTestSheet(t, fullSheet())
	var out bytes.Buffer
	err := runJudgeAI(context.Background(), options{judgements: path, sample: 50, seed: defaultSeed},
		judgeEnv("", "ASSISTANT_BASE_URL", ""), &out, fixedDay("2026-12-06"))
	if err != nil || !strings.Contains(out.String(), "Marked 50 rows in 6 whole lists") || !strings.Contains(out.String(), "AI judge skipped") {
		t.Errorf("sample only: %v\n%s", err, out.String())
	}
	written, _ := readSheetFile(path)
	n := 0
	for _, r := range written.rows {
		if r.sample {
			n++
		}
	}
	if n != 50 {
		t.Errorf("written sheet marks %d rows", n)
	}
}
