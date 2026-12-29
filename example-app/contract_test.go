package main

// Conformance with the Poli Page API contract (https://github.com/poli-page/api-contract).
//
// CI copies the pinned contract.json with the poli-page/api-contract action and sets
// POLI_CONTRACT to its path. Every `kind: "impl"` case runs against this example app: a local
// HTTP server answers the case's responses in order and records each request, the app's SDK
// client points at it through polipagegin.Config (BaseURL), the case's request goes through the
// app's Gin router, and the test compares the app's answer (status, Location, Content-Type and
// its JSON, text or base64 body) and the recorded SDK requests with the case's `expect`.
// `kind: "sdk"` cases belong to the SDK and are ignored here.
//
// The SDK keeps its default retry settings: the cases expect the default number of attempts.
// No policy.normalizations entry applies: the app's JSON body is compared as is (its unknown
// status and requestId are already null).
//
// Every case must pass: the run fails unless the ids that passed are all the contract's impl ids.
//
// The demo manifest is checked with the contract repository's check-consumer.py, downloaded
// with curl at the commit api-contract.pin names (curl and python3 must be installed).
//
// Locally: `POLI_CONTRACT=/path/to/contract.json go test -run TestContract .` from
// example-app/. Without it the test fails.

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	polipagegin "github.com/poli-page/gin"
)

// contractFormatVersion is the contract.json layout this file reads (README of
// poli-page/api-contract). Format 6 lets an expected request carry headers; no impl case does,
// and one that did would fail prepareCase as an unknown field.
const contractFormatVersion = 6

// contractTestAPIKey is the API key the app's SDK client sends to the local server.
const contractTestAPIKey = "pp_sandbox_0123456789abcdef0123456789abcdef"

// contractCaseTimeout bounds one case; the slowest (three attempts with the default backoff)
// takes about 2 s.
const contractCaseTimeout = 30 * time.Second

var (
	placeholderPattern = regexp.MustCompile(`\{\{([^}]*)\}\}`)
	httpDatePattern    = regexp.MustCompile(`^httpDate\+(\d+)$`)
	uuidV4Pattern      = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
)

// ---------------------------------------------------------------------------
// Contract file
// ---------------------------------------------------------------------------

type contractFile struct {
	Cases []json.RawMessage `json:"cases"`
}

type caseHeader struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

type implCase struct {
	Kind    string `json:"kind"`
	ID      string `json:"id"`
	Title   string `json:"title"`
	Request struct {
		Method string `json:"method"`
		Path   string `json:"path"`
	} `json:"request"`
	Responses []mockStep `json:"responses"`
	Expect    struct {
		Status      int                `json:"status"`
		Location    *string            `json:"location"`
		ContentType *string            `json:"contentType"`
		Requests    *[]expectedRequest `json:"requests"`
		expectedBody
	} `json:"expect"`
}

// expectedBody is the body an impl case expects: at most one of the three, and with none the
// body is not compared.
type expectedBody struct {
	JSON   json.RawMessage `json:"json"`
	Text   *string         `json:"text"`
	Base64 *string         `json:"base64"`
}

type expectedRequest struct {
	Method         string `json:"method"`
	Path           string `json:"path"`
	Auth           string `json:"auth"`
	IdempotencyKey string `json:"idempotencyKey"`
	// JSON is the request's JSON body; absent when the case does not check one.
	JSON any `json:"json,omitempty"`
}

type mockStep struct {
	Status  int               `json:"status"`
	Headers map[string]string `json:"headers"`
	JSON    json.RawMessage   `json:"json"`
	Text    *string           `json:"text"`
	Base64  *string           `json:"base64"`
	Fault   string            `json:"fault"`
}

// loadContract reads the contract.json at path, the value of POLI_CONTRACT.
func loadContract(path string) (*contractFile, error) {
	if path == "" {
		return nil, errors.New(`POLI_CONTRACT is not set: give it the path of the contract.json pinned in api-contract.pin (in CI, the output "path" of the "API contract" step)`)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var probe struct {
		FormatVersion *int `json:"formatVersion"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return nil, fmt.Errorf("%s is not JSON: %w", path, err)
	}
	if probe.FormatVersion == nil {
		return nil, fmt.Errorf("%s is not a contract.json: it has no formatVersion", path)
	}
	if *probe.FormatVersion != contractFormatVersion {
		return nil, fmt.Errorf("contract.json formatVersion %d is not supported (this test reads format %d): update contract_test.go",
			*probe.FormatVersion, contractFormatVersion)
	}
	var c contractFile
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &c, nil
}

// prepareCase replaces the placeholders of every string in the case, then decodes it strictly:
// a field this file does not know fails the case instead of being ignored.
func prepareCase(raw json.RawMessage, origin string) (*implCase, error) {
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil, err
	}
	substituted, err := substitute(decoded, origin)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(substituted)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(encoded))
	dec.DisallowUnknownFields()
	var c implCase
	if err := dec.Decode(&c); err != nil {
		return nil, err
	}
	if c.Request.Method == "" || !strings.HasPrefix(c.Request.Path, "/") {
		return nil, fmt.Errorf("request needs a method and an absolute path, got %q %q", c.Request.Method, c.Request.Path)
	}
	if c.Expect.Status == 0 {
		return nil, fmt.Errorf("expect has no status")
	}
	if err := c.Expect.validate(); err != nil {
		return nil, fmt.Errorf("expect: %w", err)
	}
	if c.Expect.Requests != nil {
		for i, r := range *c.Expect.Requests {
			if r.Auth != "bearer" && r.Auth != "none" {
				return nil, fmt.Errorf("expect.requests[%d]: unknown auth %q", i, r.Auth)
			}
			if r.IdempotencyKey != "stable" && r.IdempotencyKey != "absent" {
				return nil, fmt.Errorf("expect.requests[%d]: unknown idempotencyKey %q", i, r.IdempotencyKey)
			}
		}
	}
	for i, step := range c.Responses {
		bodies := 0
		if step.JSON != nil {
			bodies++
		}
		if step.Text != nil {
			bodies++
		}
		if step.Base64 != nil {
			bodies++
		}
		switch {
		case step.Fault != "" && step.Fault != "drop" && step.Fault != "hang":
			return nil, fmt.Errorf("responses[%d]: unknown fault %q", i, step.Fault)
		case step.Fault != "" && (bodies > 0 || step.Status != 0 || step.Headers != nil):
			return nil, fmt.Errorf("responses[%d]: a fault has no status, headers or body", i)
		case step.Fault == "" && step.Status == 0:
			return nil, fmt.Errorf("responses[%d]: no status", i)
		case bodies > 1:
			return nil, fmt.Errorf("responses[%d]: more than one of json, text, base64", i)
		}
		if step.Base64 != nil {
			if _, err := base64.StdEncoding.DecodeString(*step.Base64); err != nil {
				return nil, fmt.Errorf("responses[%d].base64: %w", i, err)
			}
		}
	}
	return &c, nil
}

// validate refuses a body with more than one form, and a base64 that does not decode.
func (b expectedBody) validate() error {
	forms := 0
	if b.JSON != nil {
		forms++
	}
	if b.Text != nil {
		forms++
	}
	if b.Base64 != nil {
		forms++
		if _, err := base64.StdEncoding.DecodeString(*b.Base64); err != nil {
			return fmt.Errorf("base64: %w", err)
		}
	}
	if forms > 1 {
		return errors.New("more than one of json, text, base64")
	}
	return nil
}

// ---------------------------------------------------------------------------
// Placeholders: {{mock}}, {{httpDate+N}}
// ---------------------------------------------------------------------------

func substituteString(s, mock string) (string, error) {
	var bad error
	out := placeholderPattern.ReplaceAllStringFunc(s, func(match string) string {
		name := match[2 : len(match)-2]
		if name == "mock" {
			return mock
		}
		if m := httpDatePattern.FindStringSubmatch(name); m != nil {
			secs, err := strconv.Atoi(m[1])
			if err != nil {
				bad = fmt.Errorf("placeholder %s: %w", match, err)
				return match
			}
			// An HTTP-date has whole seconds: round to the nearest one.
			at := time.Now().Add(time.Duration(secs) * time.Second).Round(time.Second)
			return at.UTC().Format(http.TimeFormat)
		}
		bad = fmt.Errorf("unknown contract placeholder %s", match)
		return match
	})
	return out, bad
}

// substitute replaces the placeholders of every string in a decoded JSON value.
func substitute(v any, mock string) (any, error) {
	switch x := v.(type) {
	case string:
		return substituteString(x, mock)
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			s, err := substitute(item, mock)
			if err != nil {
				return nil, err
			}
			out[i] = s
		}
		return out, nil
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, item := range x {
			s, err := substitute(item, mock)
			if err != nil {
				return nil, err
			}
			out[k] = s
		}
		return out, nil
	default:
		return v, nil
	}
}

// ---------------------------------------------------------------------------
// Mock server
// ---------------------------------------------------------------------------

type recordedRequest struct {
	method string
	path   string
	header http.Header
	body   []byte
}

type mockServer struct {
	srv   *httptest.Server
	steps []mockStep
	done  chan struct{}

	mu       sync.Mutex
	requests []recordedRequest
	problems []string
}

// newMockServer listens on 127.0.0.1:0 without serving yet, so the case's placeholders can be
// replaced with its origin before its responses are set.
func newMockServer() *mockServer {
	m := &mockServer{done: make(chan struct{})}
	m.srv = httptest.NewUnstartedServer(http.HandlerFunc(m.serve))
	// One connection per request, because this mock serves the API and the presigned download
	// on one origin, where production storage is another host. With keep-alive the download
	// would reuse the render's connection, and net/http's Transport resends a bodyless GET once
	// when a reused connection dies before any answer, which would record a request the SDK
	// never made.
	m.srv.Config.SetKeepAlivesEnabled(false)
	return m
}

func (m *mockServer) origin() string { return "http://" + m.srv.Listener.Addr().String() }

func (m *mockServer) start(steps []mockStep) {
	m.steps = steps
	m.srv.Start()
}

func (m *mockServer) recorded() []recordedRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.requests)
}

func (m *mockServer) serverProblems() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.problems)
}

func (m *mockServer) close() {
	close(m.done)
	m.srv.CloseClientConnections()
	m.srv.Close()
}

func (m *mockServer) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	m.mu.Lock()
	m.requests = append(m.requests, recordedRequest{
		method: r.Method,
		path:   r.RequestURI,
		header: r.Header.Clone(),
		body:   body,
	})
	index := len(m.requests) - 1
	m.mu.Unlock()

	if index >= len(m.steps) {
		// More requests than the case has answers: the request list shows it.
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(599)
		_, _ = w.Write([]byte(`{"error":"MOCK_EXHAUSTED"}`))
		return
	}
	step := m.steps[index]
	switch step.Fault {
	case "drop":
		if hj, ok := w.(http.Hijacker); ok {
			if conn, _, err := hj.Hijack(); err == nil {
				_ = conn.Close()
				return
			}
		}
		m.problem("cannot drop the connection of request %d", index+1)
	case "hang":
		select {
		case <-r.Context().Done():
		case <-m.done:
		}
	default:
		if err := m.answer(w, step); err != nil {
			m.problem("answer %d: %v", index+1, err)
		}
	}
}

func (m *mockServer) problem(format string, args ...any) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.problems = append(m.problems, fmt.Sprintf(format, args...))
}

// answer writes one step; its placeholders were replaced when the case was prepared.
func (m *mockServer) answer(w http.ResponseWriter, step mockStep) error {
	for name, value := range step.Headers {
		w.Header().Set(name, value)
	}
	var body []byte
	switch {
	case step.JSON != nil:
		body = step.JSON
		if w.Header().Get("Content-Type") == "" {
			w.Header().Set("Content-Type", "application/json")
		}
	case step.Text != nil:
		body = []byte(*step.Text)
	case step.Base64 != nil:
		body, _ = base64.StdEncoding.DecodeString(*step.Base64)
	}
	w.WriteHeader(step.Status)
	_, err := w.Write(body)
	return err
}

// ---------------------------------------------------------------------------
// Comparing
// ---------------------------------------------------------------------------

// describeRequests turns the recorded requests into the contract's terms: auth is "bearer"
// for exactly `Authorization: Bearer <key>` and "none" without the header; idempotencyKey is
// "stable" for a lowercase UUID v4 identical across the attempts of the one call that sends
// it, "absent" without the header. The JSON body is described only for a request whose
// expectation in want carries one: it is the decoded body, or the raw text when it is not JSON.
func describeRequests(recorded []recordedRequest, apiKey string, want []expectedRequest) []expectedRequest {
	out := make([]expectedRequest, 0, len(recorded))
	firstKey := ""
	for i, req := range recorded {
		auth := "none"
		if values, ok := req.header["Authorization"]; ok {
			auth = "unexpected Authorization: " + strings.Join(values, ", ")
			if len(values) == 1 && values[0] == "Bearer "+apiKey {
				auth = "bearer"
			}
		}
		idempotencyKey := "absent"
		if values, ok := req.header["Idempotency-Key"]; ok {
			key := strings.Join(values, ", ")
			switch {
			case !uuidV4Pattern.MatchString(key):
				idempotencyKey = "not a lowercase UUID v4: " + key
			case firstKey == "" || key == firstKey:
				firstKey = key
				idempotencyKey = "stable"
			default:
				idempotencyKey = "changed: " + firstKey + " then " + key
			}
		}
		var body any
		if i < len(want) && want[i].JSON != nil {
			if err := json.Unmarshal(req.body, &body); err != nil {
				body = string(req.body)
			}
		}
		out = append(out, expectedRequest{
			Method:         req.method,
			Path:           req.path,
			Auth:           auth,
			IdempotencyKey: idempotencyKey,
			JSON:           body,
		})
	}
	return out
}

func compare(label string, got, want any) string {
	if reflect.DeepEqual(got, want) {
		return ""
	}
	gotJSON, _ := json.MarshalIndent(got, "  ", "  ")
	wantJSON, _ := json.MarshalIndent(want, "  ", "  ")
	return fmt.Sprintf("%s differ\n  want: %s\n  got:  %s", label, wantJSON, gotJSON)
}

// compareBody returns what differs between the app's body and the expected one: JSON is parsed
// and compared field for field, text exactly and base64 byte for byte.
func compareBody(want expectedBody, body []byte) string {
	switch {
	case want.JSON != nil:
		var wantValue, gotValue any
		if err := json.Unmarshal(want.JSON, &wantValue); err != nil {
			return "expect.json: " + err.Error()
		}
		if err := json.Unmarshal(body, &gotValue); err != nil {
			return "body is not JSON: " + string(body)
		}
		return compare("json", gotValue, wantValue)
	case want.Text != nil:
		return compare("text", string(body), *want.Text)
	case want.Base64 != nil:
		return compare("base64", base64.StdEncoding.EncodeToString(body), *want.Base64)
	}
	return ""
}

// runCase runs one impl case against the example app and returns what differs from the case.
func runCase(raw json.RawMessage) []string {
	server := newMockServer()
	origin := server.origin()
	c, err := prepareCase(raw, origin)
	if err != nil {
		server.srv.Close()
		return []string{"cannot read the case: " + err.Error()}
	}
	server.start(c.Responses)

	router, err := newRouter(polipagegin.Config{APIKey: contractTestAPIKey, BaseURL: origin})
	if err != nil {
		server.close()
		return []string{"cannot build the example app: " + err.Error()}
	}

	w := httptest.NewRecorder()
	req := httptest.NewRequest(c.Request.Method, c.Request.Path, http.NoBody)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		router.ServeHTTP(w, req)
	}()
	select {
	case <-finished:
	case <-time.After(contractCaseTimeout):
		server.close()
		return []string{fmt.Sprintf("the app did not answer within %v", contractCaseTimeout)}
	}
	server.close()

	problems := server.serverProblems()
	if w.Code != c.Expect.Status {
		problems = append(problems, fmt.Sprintf("status: want %d, got %d (body %s)", c.Expect.Status, w.Code, w.Body.String()))
	}
	if c.Expect.Location != nil {
		if got := w.Header().Get("Location"); got != *c.Expect.Location {
			problems = append(problems, fmt.Sprintf("location: want %q, got %q", *c.Expect.Location, got))
		}
	}
	if c.Expect.ContentType != nil {
		got, _, err := mime.ParseMediaType(w.Header().Get("Content-Type"))
		if err != nil {
			got = "unparsable Content-Type: " + w.Header().Get("Content-Type")
		}
		if got != *c.Expect.ContentType {
			problems = append(problems, fmt.Sprintf("contentType: want %q, got %q", *c.Expect.ContentType, got))
		}
	}
	if diff := compareBody(c.Expect.expectedBody, w.Body.Bytes()); diff != "" {
		problems = append(problems, diff)
	}
	if c.Expect.Requests != nil {
		if diff := compare("requests", describeRequests(server.recorded(), contractTestAPIKey, *c.Expect.Requests), *c.Expect.Requests); diff != "" {
			problems = append(problems, diff)
		}
	}
	return problems
}

func TestContract(t *testing.T) {
	contract, err := loadContract(os.Getenv("POLI_CONTRACT"))
	if err != nil {
		t.Fatal(err)
	}

	type namedCase struct {
		id, title string
		raw       json.RawMessage
	}
	var cases []namedCase
	var ids []string
	for i, raw := range contract.Cases {
		var head struct {
			caseHeader
			Title string `json:"title"`
		}
		if err := json.Unmarshal(raw, &head); err != nil {
			t.Fatalf("cases[%d]: %v", i, err)
		}
		switch head.Kind {
		case "impl":
			if slices.Contains(ids, head.ID) {
				t.Errorf("cases[%d]: duplicate impl case id %q", i, head.ID)
				continue
			}
			ids = append(ids, head.ID)
			cases = append(cases, namedCase{head.ID, head.Title, raw})
		case "sdk":
			// The SDK's own cases: its repository runs them.
		default:
			t.Errorf("cases[%d] (%s) has kind %q: this test knows only \"sdk\" and \"impl\"", i, head.ID, head.Kind)
		}
	}
	if len(cases) == 0 {
		t.Fatal(`the contract has no "impl" case`)
	}

	var mu sync.Mutex
	passed := map[string]bool{}
	// Cleanup runs once every parallel case has returned.
	t.Cleanup(func() {
		if filtersSubtests("test.run") || filtersSubtests("test.skip") {
			t.Log("a -run or -skip filter is set: not checking that every case passed")
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if missing := unpassedCases(ids, passed); len(missing) > 0 {
			t.Errorf("%d contract cases did not pass: %s", len(missing), strings.Join(missing, ", "))
		}
	})

	for _, c := range cases {
		t.Run(c.id, func(t *testing.T) {
			t.Parallel()
			if problems := runCase(c.raw); len(problems) > 0 {
				t.Errorf("%s\n%s", c.title, strings.Join(problems, "\n"))
				return
			}
			mu.Lock()
			defer mu.Unlock()
			passed[c.id] = true
		})
	}
}

// filtersSubtests reports whether the go test flag name selects subtests: only a pattern with a
// "/" can leave some cases of TestContract out.
func filtersSubtests(name string) bool {
	return strings.Contains(flag.Lookup(name).Value.String(), "/")
}

// unpassedCases returns the impl ids that did not pass.
func unpassedCases(ids []string, passed map[string]bool) []string {
	var missing []string
	for _, id := range ids {
		if !passed[id] {
			missing = append(missing, id)
		}
	}
	return missing
}

func TestContractUnpassedCases(t *testing.T) {
	for name, tc := range map[string]struct {
		passed map[string]bool
		want   []string
	}{
		"all passed":     {map[string]bool{"a": true, "b": true}, nil},
		"one not passed": {map[string]bool{"a": true}, []string{"b"}},
		"nothing ran":    {nil, []string{"a", "b"}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := unpassedCases([]string{"a", "b"}, tc.passed); !slices.Equal(got, tc.want) {
				t.Errorf("unpassedCases = %v, want %v", got, tc.want)
			}
		})
	}
}

// downloadCheckConsumer returns the path of the contract repository's check-consumer.py at the
// commit api-contract.pin names.
func downloadCheckConsumer(t *testing.T) string {
	t.Helper()
	pin, err := os.ReadFile("../api-contract.pin")
	if err != nil {
		t.Fatal(err)
	}
	commit, _, _ := strings.Cut(string(pin), " ")
	url := "https://raw.githubusercontent.com/poli-page/api-contract/" + commit + "/check-consumer.py"
	script := filepath.Join(t.TempDir(), "check-consumer.py")
	if output, err := exec.Command("curl", "-fsSL", "--retry", "12", "--retry-delay", "5", "--retry-max-time", "90", "--max-time", "60", "-o", script, url).CombinedOutput(); err != nil {
		t.Fatalf("cannot download %s: %v\n%s", url, err, output)
	}
	return script
}

// The demo manifest's calls must be the contract's demo routes (implDemo, plus
// polipage.RenderToFile and the error one), both ways.
func TestContractDemoManifest(t *testing.T) {
	const manifest = "static/demo-manifest.json"
	raw, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	leftBehind := filepath.Join(t.TempDir(), "demo-manifest.json")
	extended := bytes.Replace(raw, []byte(`"calls": [`),
		[]byte(`"calls": [{"call": "Documents.Get", "method": "GET", "route": "/left/behind"},`), 1)
	if err := os.WriteFile(leftBehind, extended, 0o600); err != nil {
		t.Fatal(err)
	}
	script := downloadCheckConsumer(t)

	for name, tc := range map[string]struct {
		manifest string
		code     int
		output   string
	}{
		"the app's manifest":  {manifest, 0, ""},
		"an extra demo route": {leftBehind, 1, leftBehind + ": not in the contract: Documents.Get GET /left/behind\n"},
	} {
		t.Run(name, func(t *testing.T) {
			cmd := exec.Command("python3", script, "manifest", tc.manifest)
			output, err := cmd.CombinedOutput()
			if cmd.ProcessState == nil {
				t.Fatalf("cannot run python3: %v", err)
			}
			// A non-zero exit is expected in one case: the code is compared below.
			if code := cmd.ProcessState.ExitCode(); code != tc.code || string(output) != tc.output {
				t.Errorf("check-consumer.py manifest: exit %d, want %d\n got:  %s\n want: %s", code, tc.code, output, tc.output)
			}
		})
	}
}

// runGit runs git in dir and returns its output.
func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, output)
	}
	return string(output)
}

// unshallow gives a shallow clone, such as CI's checkout, its history and tags:
// check-consumer.py reads the last release from them.
func unshallow(t *testing.T, dir string) {
	t.Helper()
	if strings.TrimSpace(runGit(t, dir, "rev-parse", "--is-shallow-repository")) == "true" {
		runGit(t, dir, "fetch", "--quiet", "--unshallow", "--tags", "origin")
	}
}

// Every route of the contract's implDemo is documented in README.md and on the docs site, and
// a moved contract pin has its CHANGELOG entry.
func TestContractDocs(t *testing.T) {
	if _, err := loadContract(os.Getenv("POLI_CONTRACT")); err != nil {
		t.Fatal(err)
	}
	// The script runs at the repository root.
	contract, err := filepath.Abs(os.Getenv("POLI_CONTRACT"))
	if err != nil {
		t.Fatal(err)
	}
	script := downloadCheckConsumer(t)
	// Only in CI: a test does not rewrite a developer's clone.
	if os.Getenv("CI") != "" {
		unshallow(t, "..")
	}

	cmd := exec.Command("python3", script, "docs")
	cmd.Dir = ".."
	cmd.Env = append(os.Environ(), "POLI_CONTRACT="+contract)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("check-consumer.py docs: %v\n%s", err, output)
	}
}

// The SDK commit that sdk.pin names tests the contract that api-contract.pin names.
func TestContractPins(t *testing.T) {
	cmd := exec.Command("python3", downloadCheckConsumer(t), "pins", "--sdk", "poli-page/sdk-go")
	cmd.Dir = ".."
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("check-consumer.py pins: %v\n%s", err, output)
	}
}

func TestContractUnshallow(t *testing.T) {
	origin := t.TempDir()
	runGit(t, origin, "init", "--quiet")
	for _, message := range []string{"released", "next"} {
		runGit(t, origin, "-c", "user.name=t", "-c", "user.email=t@t.invalid", "-c", "commit.gpgsign=false",
			"commit", "--quiet", "--allow-empty", "--message", message)
	}
	runGit(t, origin, "tag", "v1.0.0", "HEAD~1")
	clone := filepath.Join(t.TempDir(), "clone")
	runGit(t, origin, "clone", "--quiet", "--depth", "1", "file://"+origin, clone)

	unshallow(t, clone)

	if tags := runGit(t, clone, "tag", "--merged", "HEAD"); tags != "v1.0.0\n" {
		t.Errorf("tags of the clone = %q, want v1.0.0", tags)
	}
	// A full clone is left as it is.
	unshallow(t, clone)
}

func TestContractMissingFails(t *testing.T) {
	if _, err := loadContract(""); err == nil || !strings.Contains(err.Error(), "POLI_CONTRACT is not set") {
		t.Errorf("loadContract without a path = %v, want an error naming POLI_CONTRACT", err)
	}
}

func TestContractCompareBody(t *testing.T) {
	text := "<p>a</p>"
	encoded := base64.StdEncoding.EncodeToString([]byte("%PDF"))
	for name, tc := range map[string]struct {
		want expectedBody
		body string
		same bool
	}{
		"same JSON":       {expectedBody{JSON: json.RawMessage(`{"a":1}`)}, `{ "a": 1 }`, true},
		"other JSON":      {expectedBody{JSON: json.RawMessage(`{"a":1}`)}, `{"a":2}`, false},
		"not JSON":        {expectedBody{JSON: json.RawMessage(`{"a":1}`)}, `a`, false},
		"same text":       {expectedBody{Text: &text}, text, true},
		"other text":      {expectedBody{Text: &text}, text + "\n", false},
		"same bytes":      {expectedBody{Base64: &encoded}, "%PDF", true},
		"other bytes":     {expectedBody{Base64: &encoded}, "%PDG", false},
		"nothing to read": {expectedBody{}, "anything", true},
	} {
		t.Run(name, func(t *testing.T) {
			if diff := compareBody(tc.want, []byte(tc.body)); (diff == "") != tc.same {
				t.Errorf("compareBody = %q, want same = %v", diff, tc.same)
			}
		})
	}
}
