package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ARAFATH-SH/researchsphere/backend/internal/platform/config"
	"github.com/ARAFATH-SH/researchsphere/backend/internal/platform/llm"
)

// The optional AI judge of the judgement sheet (make eval-judge-ai): the writing assistant's
// configured model (ASSISTANT_*, an OpenAI-compatible chat API such as Groq) fills the
// ai_relevant column, one call per list, at temperature 0, with the sheet's own rubric. It
// never reads or writes the relevant column a person fills. Its valid answers are capped per
// UTC day by EVAL_JUDGE_DAILY_LIMIT, counted in the sheet; the users' assistant limit (AI-8.5)
// is not touched and nothing is written to a database. Calls are paced to
// EVAL_JUDGE_TOKENS_PER_MINUTE (a free tier's limit) and a 429 waits as the provider asks.
// What it sends is the committed sheet's text: fictional accounts and the fictional projects
// of judge_projects.json only.

const (
	// defaultJudgeDailyLimit is EVAL_JUDGE_DAILY_LIMIT's default: one run over the 30 lists.
	defaultJudgeDailyLimit = 30
	maxJudgeDailyLimit     = 1000
	// defaultJudgeTPM is EVAL_JUDGE_TOKENS_PER_MINUTE's default: Groq's free tier for
	// openai/gpt-oss-120b.
	defaultJudgeTPM = 8000
	// judgeMaxTokens bounds the answer. A reasoning model spends part of it on reasoning
	// before the JSON, so it is well above the JSON's few dozen tokens.
	judgeMaxTokens = 2000
	// judgeTimeout is each attempt's limit: a developer's command, not a user waiting.
	judgeTimeout = 60 * time.Second
	// judgeRetries is how many times a 429 is tried again.
	judgeRetries = 3
	// judgeDefaultWait is the wait after a 429 that names none.
	judgeDefaultWait = 15 * time.Second
	// judgeMaxWait bounds any one wait.
	judgeMaxWait = 2 * time.Minute
	// judgeFailStreak stops a run after this many lists in a row failed.
	judgeFailStreak = 3
	// judgeOutputGuess is the answer's tokens assumed before the first answer says.
	judgeOutputGuess = 600
)

// judgeList is one list of the sheet: the indexes of its rows, in rank order.
type judgeList struct {
	kind, item string
	rows       []int
}

// listsOf groups the sheet's rows into lists, in the order they first appear.
func listsOf(sh sheet) []judgeList {
	var out []judgeList
	at := map[string]int{}
	for i, r := range sh.rows {
		key := r.kind + "\x00" + r.item
		k, ok := at[key]
		if !ok {
			k = len(out)
			at[key] = k
			out = append(out, judgeList{kind: r.kind, item: r.item})
		}
		out[k].rows = append(out[k].rows, i)
	}
	return out
}

// markSample marks about n rows for a person to judge, as whole lists: the search lists and
// the venue lists are shuffled apart with seed, and each kind gives lists until it covers its
// share of n (in proportion to its rows, at least one list). It refuses a sheet already
// marked unless force, which clears the old marks first. It returns the chosen lists.
func markSample(sh *sheet, n int, seed uint64, force bool) ([]string, error) {
	if n < 1 || n > len(sh.rows) {
		return nil, fmt.Errorf("sample must be 1 to %d (the sheet's rows)", len(sh.rows))
	}
	for _, r := range sh.rows {
		if r.sample && !force {
			return nil, errors.New("the sheet already marks a sample (human_sample): pass force=1 to draw a new one")
		}
	}
	for i := range sh.rows {
		sh.rows[i].sample = false
	}
	byKind := map[string][]judgeList{}
	rowsOf := map[string]int{}
	for _, l := range listsOf(*sh) {
		byKind[l.kind] = append(byKind[l.kind], l)
		rowsOf[l.kind] += len(l.rows)
	}
	var chosen []string
	for stream, kind := range []string{kindSearch, kindVenue} {
		lists := byKind[kind]
		if len(lists) == 0 {
			continue
		}
		quota := int(math.Round(float64(n) * float64(rowsOf[kind]) / float64(len(sh.rows))))
		r := rand.New(rand.NewPCG(seed, uint64(20+stream))) //nolint:gosec // a reproducible draw, not a secret
		r.Shuffle(len(lists), func(i, j int) { lists[i], lists[j] = lists[j], lists[i] })
		covered := 0
		for i, l := range lists {
			if i > 0 && covered >= quota {
				break
			}
			for _, k := range l.rows {
				sh.rows[k].sample = true
			}
			covered += len(l.rows)
			chosen = append(chosen, l.kind+" "+l.item)
		}
	}
	return chosen, nil
}

// judgeAnswer is what the model must reply: every rank of the list, 0 or 1.
type judgeAnswer struct {
	Ranks map[string]json.RawMessage `json:"ranks"`
}

// parseJudgeAnswer reads the model's reply for a list with these ranks. It accepts the JSON
// object alone or inside surrounding text (a code fence), and refuses a missing or extra rank
// or a value other than the numbers 0 and 1.
func parseJudgeAnswer(reply string, ranks []int) (map[int]int, error) {
	start, end := strings.Index(reply, "{"), strings.LastIndex(reply, "}")
	if start < 0 || end < start {
		return nil, errors.New("no JSON object in the answer")
	}
	var a judgeAnswer
	if err := json.Unmarshal([]byte(reply[start:end+1]), &a); err != nil {
		return nil, errors.New("the answer is not the JSON asked for")
	}
	if len(a.Ranks) != len(ranks) {
		return nil, fmt.Errorf("the answer judges %d results, want %d", len(a.Ranks), len(ranks))
	}
	out := map[int]int{}
	for _, rank := range ranks {
		v, ok := a.Ranks[strconv.Itoa(rank)]
		if !ok {
			return nil, fmt.Errorf("the answer leaves out rank %d", rank)
		}
		switch strings.TrimSpace(string(v)) {
		case "0":
			out[rank] = 0
		case "1":
			out[rank] = 1
		default:
			return nil, fmt.Errorf("rank %d: %s, want 0 or 1", rank, v)
		}
	}
	return out, nil
}

// judgePrompt is the system and user message for one list. The rubric is the sheet's question
// for the list's kind; projects bring their abstract from judge_projects.json.

// judgePrompt is the system and user message for one list. The rubric is the sheet's question
// for the list's kind; projects bring their abstract from judge_projects.json.
func judgePrompt(sh sheet, l judgeList, projects map[string]judgeProject) llm.Request {
	question := sh.rubric[l.kind]
	what := "researcher"
	if l.kind == kindVenue {
		what = "venue"
	}
	// The word "json" must appear in the messages for a provider's JSON mode (OpenAI, Groq).
	system := "You judge the results of a research platform for an evaluation. For every result answer this question: " +
		question + "\nJudge each result on its own, only from the text given. Be strict: answer 1 only when the answer is clearly yes; " +
		"answer 0 when it is no, unclear, or the text says too little.\n" +
		`Reply with a json object only, no other text: {"ranks": {"1": 0 or 1, "2": 0 or 1, ...}}, with exactly one entry for each rank listed.`
	var u strings.Builder
	first := sh.rows[l.rows[0]]
	if l.kind == kindVenue {
		fmt.Fprintf(&u, "Project title: %s\n", first.text)
		if p, ok := projects[l.item]; ok && p.Abstract != "" {
			fmt.Fprintf(&u, "Abstract: %s\n", p.Abstract)
		}
	} else {
		fmt.Fprintf(&u, "Query: %s\n", first.text)
	}
	fmt.Fprintf(&u, "\nResults (rank: %s):\n", what)
	for _, k := range l.rows {
		if r := sh.rows[k]; r.rank > 0 {
			fmt.Fprintf(&u, "%d: %s\n", r.rank, r.result)
		}
	}
	return llm.Request{System: system, User: u.String(), MaxTokens: judgeMaxTokens, JSON: true}
}

// chatter is the one call the AI judge makes; *llm.Client implements it.
type chatter interface {
	CompleteUsage(ctx context.Context, r llm.Request) (string, llm.Usage, error)
}

// judgeSettings are the AI judge's settings besides the model.
type judgeSettings struct {
	provider, model string
	limit           int    // EVAL_JUDGE_DAILY_LIMIT: valid answers a UTC day
	tpm             int    // EVAL_JUDGE_TOKENS_PER_MINUTE
	effort          string // reasoning_effort sent, "" for none
}

// loadJudgeSettings reads EVAL_JUDGE_*. EVAL_JUDGE_REASONING_EFFORT is low, medium or high,
// none to send nothing; empty means low for a reasoning model (a name with gpt-oss) and
// nothing for any other, which would refuse the parameter.
func loadJudgeSettings(getenv func(string) string, provider, model string) (judgeSettings, error) {
	s := judgeSettings{provider: provider, model: model}
	var err error
	if s.limit, err = judgeDailyLimit(getenv); err != nil {
		return s, err
	}
	s.tpm = defaultJudgeTPM
	if v := strings.TrimSpace(getenv("EVAL_JUDGE_TOKENS_PER_MINUTE")); v != "" {
		if s.tpm, err = strconv.Atoi(v); err != nil || s.tpm < 500 || s.tpm > 10_000_000 {
			return s, errors.New("EVAL_JUDGE_TOKENS_PER_MINUTE must be a whole number from 500 to 10000000")
		}
	}
	switch v := strings.ToLower(strings.TrimSpace(getenv("EVAL_JUDGE_REASONING_EFFORT"))); v {
	case "":
		if strings.Contains(strings.ToLower(model), "gpt-oss") {
			s.effort = "low"
		}
	case "none":
	case "low", "medium", "high":
		s.effort = v
	default:
		return s, fmt.Errorf("EVAL_JUDGE_REASONING_EFFORT must be low, medium, high or none, got %q", v)
	}
	return s, nil
}

// judgeDailyLimit reads EVAL_JUDGE_DAILY_LIMIT.
func judgeDailyLimit(getenv func(string) string) (int, error) {
	v := strings.TrimSpace(getenv("EVAL_JUDGE_DAILY_LIMIT"))
	if v == "" {
		return defaultJudgeDailyLimit, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || n > maxJudgeDailyLimit {
		return 0, fmt.Errorf("EVAL_JUDGE_DAILY_LIMIT must be a whole number from 1 to %d", maxJudgeDailyLimit)
	}
	return n, nil
}

// clock is the time and the waits of a run; tests replace it.
type clock struct {
	now   func() time.Time
	sleep func(ctx context.Context, d time.Duration) error
}

func realSleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// pacer keeps the tokens sent in any minute under the limit: before a call it waits until
// the tokens of the last 60 seconds plus the call's estimate fit.
type pacer struct {
	tpm    int
	clock  clock
	spent  []spend
	output int // the answer's tokens expected: the last answer's, or judgeOutputGuess
	waited time.Duration
}

type spend struct {
	at     time.Time
	tokens int
}

// estimate is a call's tokens: its text at about 3 bytes a token (a little high for English,
// about right for Bangla) plus the answer expected.
func (p *pacer) estimate(r llm.Request) int {
	return (len(r.System)+len(r.User))/3 + p.output
}

func (p *pacer) wait(ctx context.Context, tokens int) error {
	for {
		now := p.clock.now()
		used := 0
		kept := p.spent[:0]
		for _, s := range p.spent {
			if now.Sub(s.at) < time.Minute {
				kept = append(kept, s)
				used += s.tokens
			}
		}
		p.spent = kept
		if len(p.spent) == 0 || used+tokens <= p.tpm {
			return nil
		}
		d := p.spent[0].at.Add(time.Minute).Sub(now) + 100*time.Millisecond
		p.waited += d
		if err := p.clock.sleep(ctx, d); err != nil {
			return err
		}
	}
}

// record notes a call's tokens: the provider's count when it gave one, else the estimate.
func (p *pacer) record(estimate int, u llm.Usage) {
	t := estimate
	if u.TotalTokens > 0 {
		t = u.TotalTokens
	}
	if u.CompletionTokens > 0 {
		p.output = u.CompletionTokens
	}
	p.spent = append(p.spent, spend{at: p.clock.now(), tokens: t})
}

// judgeOne asks the model about one list, paced, trying a 429 again up to judgeRetries times
// after the wait the provider asks for (judgeDefaultWait when it names none, at most
// judgeMaxWait). It returns each rank's 0 or 1 and the provider's token count.
func judgeOne(ctx context.Context, model chatter, p *pacer, req llm.Request, ranks []int, out io.Writer, label string) (map[int]int, llm.Usage, error) {
	est := p.estimate(req)
	for attempt := 0; ; attempt++ {
		if err := p.wait(ctx, est); err != nil {
			return nil, llm.Usage{}, err
		}
		reply, usage, err := model.CompleteUsage(ctx, req)
		p.record(est, usage)
		var le *llm.Error
		if errors.As(err, &le) && le.Status == http.StatusTooManyRequests && attempt < judgeRetries {
			d := le.RetryAfter
			if d <= 0 {
				d = judgeDefaultWait
			}
			d = min(d+250*time.Millisecond, judgeMaxWait)
			fmt.Fprintf(out, "%s: rate limited (429), waiting %s, then try %d of %d.\n", label, d.Round(100*time.Millisecond), attempt+2, judgeRetries+1)
			p.waited += d
			if err := p.clock.sleep(ctx, d); err != nil {
				return nil, usage, err
			}
			continue
		}
		if err != nil {
			return nil, usage, describeLLMError(err)
		}
		got, err := parseJudgeAnswer(reply, ranks)
		return got, usage, err
	}
}

// describeLLMError adds the provider's own error code and message (never the prompt or the
// key) to a failed call, for the developer to read.
func describeLLMError(err error) error {
	var le *llm.Error
	if !errors.As(err, &le) || (le.Code == "" && le.Message == "") {
		return err
	}
	detail := le.Message
	if le.Code != "" {
		detail = le.Code + ": " + detail
	}
	return fmt.Errorf("%w; provider says %s", err, detail)
}

// runJudgeAI is make eval-judge-ai: with -sample it first marks whole lists for a person to
// judge; then, when the assistant is configured, it judges every list whose ai_relevant cells
// are blank, until EVAL_JUDGE_DAILY_LIMIT valid answers were counted today (UTC). The sheet is
// written after every list. With -dry-one it judges only the first search list, prints the
// result and writes nothing.
func runJudgeAI(ctx context.Context, o options, getenv func(string) string, out io.Writer, c clock) error {
	if strings.EqualFold(strings.TrimSpace(getenv("APP_ENV")), "production") {
		return errors.New("refusing to run with APP_ENV=production")
	}
	sh, err := readSheetFile(o.judgements)
	if err != nil {
		return err
	}
	if o.sample > 0 {
		chosen, err := markSample(&sh, o.sample, o.seed, o.force)
		if err != nil {
			return err
		}
		if err := writeSheetFile(o.judgements, sh); err != nil {
			return err
		}
		marked := 0
		for _, r := range sh.rows {
			if r.sample {
				marked++
			}
		}
		fmt.Fprintf(out, "Marked %d rows in %d whole lists for a person to judge (human_sample, seed %d): %s.\n",
			marked, len(chosen), o.seed, strings.Join(chosen, ", "))
	}
	a, err := config.LoadAssistant(getenv)
	if err != nil {
		return err
	}
	if !a.Enabled {
		if o.sample > 0 {
			fmt.Fprintln(out, "AI judge skipped: ASSISTANT_BASE_URL is not set.")
			return nil
		}
		return errors.New("the AI judge needs the assistant's model: set ASSISTANT_BASE_URL, ASSISTANT_MODEL, ASSISTANT_PROVIDER_NAME and ASSISTANT_API_KEY (docs/evaluation.md)")
	}
	s, err := loadJudgeSettings(getenv, a.ProviderName, a.Model)
	if err != nil {
		return err
	}
	// One attempt per call: judgeOne paces and retries itself.
	model := llm.New(llm.Config{BaseURL: a.BaseURL, Model: a.Model, APIKey: a.APIKey, Timeout: judgeTimeout,
		MaxTokens: judgeMaxTokens, Temperature: 0, JSONMode: a.JSONMode, MaxAttempts: 1})
	if o.dryOne {
		return judgeDryOne(ctx, sh, o, model, s, out, c)
	}
	return judgeWithAI(ctx, &sh, o, model, s, out, c)
}

// request is the call for one list under these settings.
func (s judgeSettings) request(sh sheet, l judgeList, projects map[string]judgeProject) llm.Request {
	r := judgePrompt(sh, l, projects)
	r.ReasoningEffort = s.effort
	return r
}

func projectsByID() (map[string]judgeProject, error) {
	_, projects, err := loadJudgeInputs()
	if err != nil {
		return nil, err
	}
	byID := map[string]judgeProject{}
	for _, p := range projects {
		byID[p.ID] = p
	}
	return byID, nil
}

func listRanks(sh sheet, l judgeList) []int {
	var ranks []int
	for _, k := range l.rows {
		if r := sh.rows[k]; r.rank > 0 {
			ranks = append(ranks, r.rank)
		}
	}
	return ranks
}

// judgeDryOne judges the first search list (q01) once and prints what came back. It writes
// nothing and counts nothing.
func judgeDryOne(ctx context.Context, sh sheet, o options, model chatter, s judgeSettings, out io.Writer, c clock) error {
	if sh.rubric[kindSearch] == "" {
		return fmt.Errorf("%s has no rubric line: export it again with make eval-judge", o.judgements)
	}
	var l judgeList
	for _, x := range listsOf(sh) {
		if x.kind == kindSearch && len(listRanks(sh, x)) > 0 {
			l = x
			break
		}
	}
	if l.item == "" {
		return errors.New("the sheet has no search list with results")
	}
	projects, err := projectsByID()
	if err != nil {
		return err
	}
	p := &pacer{tpm: s.tpm, clock: c, output: judgeOutputGuess}
	req := s.request(sh, l, projects)
	effort := s.effort
	if effort == "" {
		effort = "not sent"
	}
	fmt.Fprintf(out, "Dry run: %s %s with %s, model %s, temperature 0, reasoning effort %s, max %d tokens, about %d tokens estimated. Nothing is written or counted.\n",
		l.kind, l.item, s.provider, s.model, effort, judgeMaxTokens, p.estimate(req))
	got, usage, err := judgeOne(ctx, model, p, req, listRanks(sh, l), out, l.kind+" "+l.item)
	if err != nil {
		return fmt.Errorf("%s %s: not judged: %w", l.kind, l.item, err)
	}
	for _, k := range l.rows {
		if r := sh.rows[k]; r.rank > 0 {
			fmt.Fprintf(out, "  %2d  ai_relevant %d  %s\n", r.rank, got[r.rank], r.result)
		}
	}
	fmt.Fprintf(out, "Tokens: %d prompt, %d completion, %d in all.\n", usage.PromptTokens, usage.CompletionTokens, usage.TotalTokens)
	return nil
}

// judgeWithAI fills ai_relevant with model, as runJudgeAI describes. Only a valid answer
// counts toward the daily limit; a run stops after judgeFailStreak lists in a row failed.
func judgeWithAI(ctx context.Context, sh *sheet, o options, model chatter, s judgeSettings, out io.Writer, c clock) error {
	if sh.rubric[kindSearch] == "" || sh.rubric[kindVenue] == "" {
		return fmt.Errorf("%s has no rubric line (%s… %s…): export it again with make eval-judge", o.judgements, rubricPrefix, strings.TrimSpace(rubricVenueSep))
	}
	by := fmt.Sprintf("by %s, model %s, temperature 0, one call per list", s.provider, s.model)
	if sh.aiBy != "" && !strings.Contains(sh.aiBy, by) {
		judged := false
		for _, r := range sh.rows {
			judged = judged || (r.rank > 0 && r.ai >= 0)
		}
		if judged && !o.force {
			return fmt.Errorf("ai_relevant was filled %q, not %s: pass force=1 to clear it and judge again with this model", sh.aiBy, by)
		}
		if judged {
			for i := range sh.rows {
				sh.rows[i].ai = -1
			}
			fmt.Fprintln(out, "Cleared ai_relevant: it was filled by another model.")
		}
	}
	projects, err := projectsByID()
	if err != nil {
		return err
	}
	today := c.now().UTC().Format("2006-01-02")
	if sh.callsDay != today {
		sh.callsDay, sh.calls = today, 0
	}
	p := &pacer{tpm: s.tpm, clock: c, output: judgeOutputGuess}
	made, judged, failed, left, streak := 0, 0, 0, 0, 0
	stopped := ""
	for _, l := range listsOf(*sh) {
		blank := false
		for _, k := range l.rows {
			r := &sh.rows[k]
			if r.rank == 0 {
				if r.ai < 0 {
					r.ai = 0 // an empty list has no result to judge
				}
				continue
			}
			blank = blank || r.ai < 0
		}
		if !blank {
			continue
		}
		if sh.calls >= s.limit || stopped != "" {
			left++
			continue
		}
		label := l.kind + " " + l.item
		got, _, callErr := judgeOne(ctx, model, p, s.request(*sh, l, projects), listRanks(*sh, l), out, label)
		made++
		if ctx.Err() != nil {
			left++
			stopped = "interrupted"
			break
		}
		if callErr == nil {
			for _, k := range l.rows {
				if r := &sh.rows[k]; r.rank > 0 && r.ai < 0 {
					r.ai = got[r.rank]
				}
			}
			sh.calls++
			sh.aiBy = today + " " + by
			judged++
			streak = 0
			fmt.Fprintf(out, "%s: judged (%d of %d today).\n", label, sh.calls, s.limit)
			if err := writeSheetFile(o.judgements, *sh); err != nil {
				return err
			}
			continue
		}
		failed++
		streak++
		fmt.Fprintf(out, "%s: not judged (%v); it stays blank and is not counted.\n", label, callErr)
		var le *llm.Error
		switch {
		case errors.As(callErr, &le) && (le.Status == http.StatusUnauthorized || le.Status == http.StatusForbidden || le.Status == http.StatusNotFound):
			stopped = fmt.Sprintf("the provider refused the AI judge (status %d): check ASSISTANT_API_KEY, ASSISTANT_BASE_URL and ASSISTANT_MODEL", le.Status)
		case streak >= judgeFailStreak:
			stopped = fmt.Sprintf("%d lists in a row failed; fix the cause (try make eval-judge-ai dry_one=1) and run again", streak)
		}
	}
	if err := writeSheetFile(o.judgements, *sh); err != nil {
		return err
	}
	fmt.Fprintf(out, "AI judge (%s): %d lists judged, %d failed (not counted), %d calls; %d of %d judged lists counted today (EVAL_JUDGE_DAILY_LIMIT); waited %s for the rate limit.\n",
		by, judged, failed, made, sh.calls, s.limit, p.waited.Round(time.Second))
	if left > 0 {
		why := "the daily limit is reached"
		if stopped != "" {
			why = "the run stopped"
		}
		fmt.Fprintf(out, "%d lists are left for another run: %s.\n", left, why)
	}
	switch {
	case stopped == "interrupted":
		return ctx.Err()
	case stopped != "":
		return errors.New(stopped)
	}
	return nil
}
