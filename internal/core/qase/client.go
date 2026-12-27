// Package qase provides a minimal REST client, configuration, and sync diffing for Qase.
package qase

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	pageLimit     = 100
	maxPages      = 100
	bulkChunkSize = 200
	fetchWorkers  = 4
)

// ErrUnauthorized is returned when Qase rejects the API token (401/403).
var ErrUnauthorized = errors.New("invalid or unauthorized Qase API token")

// ErrNotFound is returned when the requested project, suite, or run is missing.
var ErrNotFound = errors.New("qase resource not found")

// ErrRateLimited is returned when Qase responds with HTTP 429.
var ErrRateLimited = errors.New("qase API rate limit exceeded")

// ErrMissingToken is returned when calling the API without a configured token.
var ErrMissingToken = errors.New("qase API token is not configured")

// Client is a minimal stdlib HTTP client for the Qase REST API v1.
type Client struct {
	baseURL      string
	token        string
	httpClient   *http.Client
	uploadClient *http.Client
}

// sharedTransport allows parallel Qase fetches/syncs/uploads to reuse TLS connections.
var sharedTransport = &http.Transport{
	Proxy:                 http.ProxyFromEnvironment,
	MaxIdleConns:          32,
	MaxIdleConnsPerHost:   8,
	IdleConnTimeout:       90 * time.Second,
	TLSHandshakeTimeout:   10 * time.Second,
	ResponseHeaderTimeout: 20 * time.Second,
}

// NewClient constructs a Qase API client from a Config.
func NewClient(cfg Config) (*Client, error) {
	token := strings.TrimSpace(cfg.Token)
	if token == "" {
		return nil, ErrMissingToken
	}
	baseURL, err := ValidateBaseURL(cfg.BaseURL)
	if err != nil {
		return nil, err
	}
	noRedirect := func(_ *http.Request, _ []*http.Request) error {
		// Never forward the custom Token header across redirects.
		return http.ErrUseLastResponse
	}
	return &Client{
		baseURL: baseURL,
		token:   token,
		httpClient: &http.Client{
			Timeout:       20 * time.Second,
			Transport:     sharedTransport,
			CheckRedirect: noRedirect,
		},
		// Dedicated client for large multipart uploads (up to 32 MB); relies on caller ctx timeout.
		uploadClient: &http.Client{
			Transport:     sharedTransport,
			CheckRedirect: noRedirect,
		},
	}, nil
}

// Project summarizes a Qase project returned by GET /project.
type Project struct {
	Title string `json:"title"`
	Code  string `json:"code"`
}

// SuiteSummary is a lightweight suite entry for UI selection.
type SuiteSummary struct {
	ID         int64  `json:"id"`
	Title      string `json:"title"`
	ParentID   *int64 `json:"parentId"`
	CasesCount int    `json:"casesCount"`
}

// RunSummary summarizes a Qase test run returned by GET /run/{code}.
type RunSummary struct {
	ID     int64  `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"`
}

// StepResultInput is a single step execution status pushed to Qase.
type StepResultInput struct {
	Position    int      `json:"position"`
	Status      string   `json:"status"`
	Comment     string   `json:"comment,omitempty"`
	Attachments []string `json:"attachments,omitempty"`
}

// ResultInput is a single case execution result pushed via POST /result/{code}/{id}/bulk.
type ResultInput struct {
	CaseID      int64             `json:"case_id"`
	Status      string            `json:"status"`
	Comment     string            `json:"comment,omitempty"`
	Attachments []string          `json:"attachments,omitempty"`
	Steps       []StepResultInput `json:"steps,omitempty"`
}

// PushRunSummary reports what was created/updated in Qase.
type PushRunSummary struct {
	RunID   int64 `json:"runId"`
	Pushed  int   `json:"pushed"`
	Created bool  `json:"created"`
}

// ExportDocument represents a lossless *.cases.json document exported from Qase.
type ExportDocument struct {
	Suites []ExportSuite `json:"suites"`
}

// ExportSuite represents a test suite node in an ExportDocument.
type ExportSuite struct {
	ID            int64         `json:"id"`
	Title         string        `json:"title"`
	Description   string        `json:"description"`
	Preconditions string        `json:"preconditions"`
	Suites        []ExportSuite `json:"suites"`
	Cases         []ExportCase  `json:"cases"`
}

// ExportStep represents a single step (with optional nested steps) in an ExportCase.
type ExportStep struct {
	Position       int          `json:"position"`
	Action         string       `json:"action"`
	ExpectedResult string       `json:"expected_result"`
	Data           string       `json:"data"`
	Steps          []ExportStep `json:"steps"`
}

// ExportCase represents a test case entry in an ExportSuite.
type ExportCase struct {
	ID             int64        `json:"id"`
	Title          string       `json:"title"`
	Description    *string      `json:"description"`
	Preconditions  *string      `json:"preconditions"`
	Postconditions *string      `json:"postconditions"`
	Priority       string       `json:"priority"`
	Severity       string       `json:"severity"`
	Type           string       `json:"type"`
	Behavior       string       `json:"behavior"`
	Automation     string       `json:"automation"`
	Status         string       `json:"status"`
	IsFlaky        string       `json:"is_flaky"`
	Layer          string       `json:"layer"`
	Milestone      *string      `json:"milestone"`
	CustomFields   []any        `json:"custom_fields"`
	StepsType      string       `json:"steps_type"`
	Steps          []ExportStep `json:"steps"`
	Tags           []string     `json:"tags"`
	Params         []any        `json:"params"`
	IsMuted        string       `json:"is_muted"`
}

type apiEnvelope[T any] struct {
	Status       bool   `json:"status"`
	ErrorMessage string `json:"errorMessage,omitempty"`
	Result       T      `json:"result"`
}

type pagedResult[T any] struct {
	Total    int `json:"total"`
	Filtered int `json:"filtered"`
	Count    int `json:"count"`
	Entities []T `json:"entities"`
}

type rawSuite struct {
	ID            int64  `json:"id"`
	Title         string `json:"title"`
	Description   string `json:"description"`
	Preconditions string `json:"preconditions"`
	ParentID      *int64 `json:"parent_id"`
	CasesCount    int    `json:"cases_count"`
}

type rawStep struct {
	Position       int       `json:"position"`
	Action         string    `json:"action"`
	ExpectedResult string    `json:"expected_result"`
	Data           string    `json:"data"`
	Steps          []rawStep `json:"steps"`
}

type rawTag struct {
	Title string `json:"title"`
}

// flexBool decodes Qase boolean flags returned as bool, int (0/1), or string ("yes"/"no").
type flexBool bool

func (f *flexBool) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "" || s == "null" {
		*f = false
		return nil
	}
	var b bool
	if err := json.Unmarshal(data, &b); err == nil {
		*f = flexBool(b)
		return nil
	}
	var n int
	if err := json.Unmarshal(data, &n); err == nil {
		*f = flexBool(n != 0)
		return nil
	}
	var str string
	if err := json.Unmarshal(data, &str); err == nil {
		lower := strings.ToLower(strings.TrimSpace(str))
		*f = flexBool(lower == "yes" || lower == "true" || lower == "1")
		return nil
	}
	return fmt.Errorf("cannot unmarshal %s into flexBool", s)
}

type rawCase struct {
	ID             int64     `json:"id"`
	Title          string    `json:"title"`
	Description    *string   `json:"description"`
	Preconditions  *string   `json:"preconditions"`
	Postconditions *string   `json:"postconditions"`
	SuiteID        *int64    `json:"suite_id"`
	Priority       int       `json:"priority"`
	Severity       int       `json:"severity"`
	Type           int       `json:"type"`
	Behavior       int       `json:"behavior"`
	Automation     int       `json:"automation"`
	Status         int       `json:"status"`
	IsFlaky        flexBool  `json:"is_flaky"`
	Layer          int       `json:"layer"`
	StepsType      string    `json:"steps_type"`
	Steps          []rawStep `json:"steps"`
	Tags           []rawTag  `json:"tags"`
	IsMuted        flexBool  `json:"is_muted"`
}

func (c *Client) doJSON(ctx context.Context, method, path string, body, out any) error {
	var bodyReader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("marshal request: %w", err)
		}
		bodyReader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Token", c.token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("qase request failed: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return fmt.Errorf("read qase response: %w", err)
	}

	switch resp.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return ErrUnauthorized
	case http.StatusNotFound:
		return ErrNotFound
	case http.StatusTooManyRequests:
		return ErrRateLimited
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet := strings.TrimSpace(string(raw))
		if len(snippet) > 512 {
			snippet = snippet[:512] + "…"
		}
		return fmt.Errorf("qase API error (%d): %s", resp.StatusCode, snippet)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("decode qase response: %w", err)
		}
		if sc, ok := out.(statusReporter); ok {
			if st, msg := sc.apiStatus(); st != nil && !*st {
				trimmed := strings.TrimSpace(msg)
				if trimmed == "" {
					trimmed = "Qase API returned status=false"
				}
				return errors.New(trimmed)
			}
		}
		return nil
	}
	if len(raw) > 0 {
		var statusCheck struct {
			Status       *bool  `json:"status"`
			ErrorMessage string `json:"errorMessage"`
		}
		if err := json.Unmarshal(raw, &statusCheck); err == nil && statusCheck.Status != nil && !*statusCheck.Status {
			msg := strings.TrimSpace(statusCheck.ErrorMessage)
			if msg == "" {
				msg = "Qase API returned status=false"
			}
			return errors.New(msg)
		}
	}
	return nil
}

type statusReporter interface {
	apiStatus() (*bool, string)
}

func (e *apiEnvelope[T]) apiStatus() (*bool, string) {
	return &e.Status, e.ErrorMessage
}

func pageTarget(filtered, total int) int {
	if filtered > 0 {
		return filtered
	}
	return total
}

// ListProjects fetches all accessible Qase projects.
func (c *Client) ListProjects(ctx context.Context) ([]Project, error) {
	all, err := fetchAllPaged[Project](ctx, c, "/project")
	if err != nil {
		return nil, err
	}
	if all == nil {
		return []Project{}, nil
	}
	return all, nil
}

// ListSuites fetches all suites for a project code.
func (c *Client) ListSuites(ctx context.Context, projectCode string) ([]SuiteSummary, error) {
	raw, err := c.fetchAllSuites(ctx, projectCode)
	if err != nil {
		return nil, err
	}
	out := make([]SuiteSummary, 0, len(raw))
	for _, s := range raw {
		out = append(out, SuiteSummary{
			ID:         s.ID,
			Title:      s.Title,
			ParentID:   s.ParentID,
			CasesCount: s.CasesCount,
		})
	}
	return out, nil
}

func fetchAllPaged[T any](ctx context.Context, c *Client, basePath string) ([]T, error) {
	sep := "?"
	if strings.Contains(basePath, "?") {
		sep = "&"
	}
	var first apiEnvelope[pagedResult[T]]
	if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s%slimit=%d&offset=0", basePath, sep, pageLimit), nil, &first); err != nil {
		return nil, err
	}
	all := first.Result.Entities
	target := pageTarget(first.Result.Filtered, first.Result.Total)
	if len(all) < pageLimit || (target > 0 && len(all) >= target) {
		return all, nil
	}

	// When total is known, fetch all remaining pages concurrently in a bounded pool.
	if target > len(all) {
		var offsets []int
		for off := pageLimit; off < target && len(offsets)+1 < maxPages; off += pageLimit {
			offsets = append(offsets, off)
		}
		if len(offsets) == 0 {
			return all, nil
		}
		pages := make([][]T, len(offsets))
		var (
			wg        sync.WaitGroup
			errMu     sync.Mutex
			firstErr  error
			sem       = make(chan struct{}, fetchWorkers)
			pCtx, can = context.WithCancel(ctx)
		)
		for idx, off := range offsets {
			if pCtx.Err() != nil {
				break
			}
			sem <- struct{}{}
			wg.Add(1)
			go func(i, o int) {
				defer wg.Done()
				defer func() { <-sem }()
				var env apiEnvelope[pagedResult[T]]
				q := fmt.Sprintf("%s%slimit=%d&offset=%d", basePath, sep, pageLimit, o)
				if err := c.doJSON(pCtx, http.MethodGet, q, nil, &env); err != nil {
					errMu.Lock()
					if firstErr == nil {
						firstErr = err
						can()
					}
					errMu.Unlock()
					return
				}
				pages[i] = env.Result.Entities
			}(idx, off)
		}
		wg.Wait()
		can()
		if firstErr == nil && ctx.Err() != nil {
			firstErr = ctx.Err()
		}
		if firstErr != nil {
			return nil, firstErr
		}
		for _, p := range pages {
			all = append(all, p...)
		}
		return all, nil
	}

	// Fallback sequential loop if the server omitted total/filtered counts.
	for page, offset := 1, pageLimit; page < maxPages; page, offset = page+1, offset+pageLimit {
		var env apiEnvelope[pagedResult[T]]
		q := fmt.Sprintf("%s%slimit=%d&offset=%d", basePath, sep, pageLimit, offset)
		if err := c.doJSON(ctx, http.MethodGet, q, nil, &env); err != nil {
			return nil, err
		}
		all = append(all, env.Result.Entities...)
		if len(env.Result.Entities) < pageLimit {
			break
		}
	}
	return all, nil
}

func (c *Client) fetchAllSuites(ctx context.Context, projectCode string) ([]rawSuite, error) {
	code := url.PathEscape(strings.ToUpper(strings.TrimSpace(projectCode)))
	return fetchAllPaged[rawSuite](ctx, c, "/suite/"+code)
}

func (c *Client) fetchAllCases(ctx context.Context, projectCode string) ([]rawCase, error) {
	code := url.PathEscape(strings.ToUpper(strings.TrimSpace(projectCode)))
	return fetchAllPaged[rawCase](ctx, c, "/case/"+code)
}

func (c *Client) fetchCasesForSuite(ctx context.Context, projectCode string, suiteID int64) ([]rawCase, error) {
	code := url.PathEscape(strings.ToUpper(strings.TrimSpace(projectCode)))
	return fetchAllPaged[rawCase](ctx, c, fmt.Sprintf("/case/%s?suite_id=%d", code, suiteID))
}

// PullDocument fetches suites and cases from Qase and builds a lossless
// ExportDocument matching Bug Vault's *.cases.json format. If rootSuiteID > 0,
// only that suite and its descendants are included.
func (c *Client) PullDocument(ctx context.Context, projectCode string, rootSuiteID int64) (ExportDocument, error) {
	suites, err := c.fetchAllSuites(ctx, projectCode)
	if err != nil {
		return ExportDocument{}, err
	}

	byID := make(map[int64]*ExportSuite, len(suites))
	casesCountByID := make(map[int64]int, len(suites))
	childrenOf := make(map[int64][]int64)
	var rootIDs []int64

	for _, s := range suites {
		casesCountByID[s.ID] = s.CasesCount
		byID[s.ID] = &ExportSuite{
			ID:            s.ID,
			Title:         s.Title,
			Description:   s.Description,
			Preconditions: s.Preconditions,
			Suites:        []ExportSuite{},
			Cases:         []ExportCase{},
		}
	}
	for _, s := range suites {
		if s.ParentID != nil && byID[*s.ParentID] != nil {
			childrenOf[*s.ParentID] = append(childrenOf[*s.ParentID], s.ID)
		} else {
			rootIDs = append(rootIDs, s.ID)
		}
	}

	var cases []rawCase
	if rootSuiteID > 0 {
		if byID[rootSuiteID] == nil {
			return ExportDocument{}, fmt.Errorf("suite %d: %w", rootSuiteID, ErrNotFound)
		}
		// Collect only non-empty suites inside the requested subtree so pulling
		// an empty or small subsuite skips scanning the entire project.
		seenSub := map[int64]bool{}
		var nonEmptySuites []int64
		var collectSub func(id int64)
		collectSub = func(id int64) {
			if seenSub[id] {
				return
			}
			seenSub[id] = true
			if casesCountByID[id] > 0 {
				nonEmptySuites = append(nonEmptySuites, id)
			}
			for _, cid := range childrenOf[id] {
				collectSub(cid)
			}
		}
		collectSub(rootSuiteID)

		const maxTargetedSuiteFetches = 15
		switch {
		case len(nonEmptySuites) == 0:
			// Subtree has 0 cases — skip case API calls entirely.
		case len(nonEmptySuites) <= maxTargetedSuiteFetches:
			if len(nonEmptySuites) == 1 {
				suiteCases, cErr := c.fetchCasesForSuite(ctx, projectCode, nonEmptySuites[0])
				if cErr != nil {
					return ExportDocument{}, cErr
				}
				cases = suiteCases
			} else {
				buckets := make([][]rawCase, len(nonEmptySuites))
				var (
					wg        sync.WaitGroup
					errMu     sync.Mutex
					firstErr  error
					sem       = make(chan struct{}, fetchWorkers)
					sCtx, can = context.WithCancel(ctx)
				)
				for idx, sid := range nonEmptySuites {
					if sCtx.Err() != nil {
						break
					}
					sem <- struct{}{}
					wg.Add(1)
					go func(i int, suiteID int64) {
						defer wg.Done()
						defer func() { <-sem }()
						sc, cErr := c.fetchCasesForSuite(sCtx, projectCode, suiteID)
						if cErr != nil {
							errMu.Lock()
							if firstErr == nil {
								firstErr = cErr
								can()
							}
							errMu.Unlock()
							return
						}
						buckets[i] = sc
					}(idx, sid)
				}
				wg.Wait()
				can()
				if firstErr == nil && ctx.Err() != nil {
					firstErr = ctx.Err()
				}
				if firstErr != nil {
					return ExportDocument{}, firstErr
				}
				for _, b := range buckets {
					cases = append(cases, b...)
				}
			}
		default:
			cases, err = c.fetchAllCases(ctx, projectCode)
			if err != nil {
				return ExportDocument{}, err
			}
		}
	} else {
		cases, err = c.fetchAllCases(ctx, projectCode)
		if err != nil {
			return ExportDocument{}, err
		}
	}

	var ungrouped []ExportCase
	for _, rc := range cases {
		ec := convertRawCase(rc)
		if rc.SuiteID != nil && byID[*rc.SuiteID] != nil {
			byID[*rc.SuiteID].Cases = append(byID[*rc.SuiteID].Cases, ec)
		} else {
			ungrouped = append(ungrouped, ec)
		}
	}

	visited := make(map[int64]bool, len(suites))
	var build func(id int64) ExportSuite
	build = func(id int64) ExportSuite {
		visited[id] = true
		node := *byID[id]
		for _, cid := range childrenOf[id] {
			if visited[cid] {
				continue
			}
			node.Suites = append(node.Suites, build(cid))
		}
		return node
	}

	doc := ExportDocument{Suites: []ExportSuite{}}
	if rootSuiteID > 0 {
		if byID[rootSuiteID] == nil {
			return ExportDocument{}, fmt.Errorf("suite %d: %w", rootSuiteID, ErrNotFound)
		}
		doc.Suites = append(doc.Suites, build(rootSuiteID))
		return doc, nil
	}

	for _, rid := range rootIDs {
		if !visited[rid] {
			doc.Suites = append(doc.Suites, build(rid))
		}
	}
	// Promote any cyclic suites so none of their cases are silently dropped.
	for _, s := range suites {
		if !visited[s.ID] {
			doc.Suites = append(doc.Suites, build(s.ID))
		}
	}
	if len(ungrouped) > 0 {
		doc.Suites = append(doc.Suites, ExportSuite{
			ID:     0,
			Title:  "Unassigned",
			Suites: []ExportSuite{},
			Cases:  ungrouped,
		})
	}
	return doc, nil
}

// ListRuns fetches existing test runs for a project code.
func (c *Client) ListRuns(ctx context.Context, projectCode string) ([]RunSummary, error) {
	code := url.PathEscape(strings.ToUpper(strings.TrimSpace(projectCode)))
	type rawRun struct {
		ID         int64  `json:"id"`
		Title      string `json:"title"`
		StatusText string `json:"status_text"`
	}
	var env apiEnvelope[pagedResult[rawRun]]
	q := fmt.Sprintf("/run/%s?limit=%d&offset=0", code, pageLimit)
	if err := c.doJSON(ctx, http.MethodGet, q, nil, &env); err != nil {
		return nil, err
	}
	out := make([]RunSummary, 0, len(env.Result.Entities))
	for _, r := range env.Result.Entities {
		out = append(out, RunSummary{ID: r.ID, Title: r.Title, Status: r.StatusText})
	}
	return out, nil
}

// CreateRun creates a new Qase test run and returns its numeric ID.
func (c *Client) CreateRun(ctx context.Context, projectCode, title string, caseIDs []int64) (int64, error) {
	code := url.PathEscape(strings.ToUpper(strings.TrimSpace(projectCode)))
	payload := map[string]any{
		"title":             strings.TrimSpace(title),
		"include_all_cases": len(caseIDs) == 0,
	}
	if len(caseIDs) > 0 {
		payload["cases"] = caseIDs
	}
	var env apiEnvelope[struct {
		ID int64 `json:"id"`
	}]
	if err := c.doJSON(ctx, http.MethodPost, "/run/"+code, payload, &env); err != nil {
		return 0, err
	}
	return env.Result.ID, nil
}

// PushResultsBulk posts test results in chunks of 200 (Qase API limit).
func (c *Client) PushResultsBulk(ctx context.Context, projectCode string, runID int64, results []ResultInput) (int, error) {
	if len(results) == 0 {
		return 0, nil
	}
	code := url.PathEscape(strings.ToUpper(strings.TrimSpace(projectCode)))
	path := fmt.Sprintf("/result/%s/%s/bulk", code, strconv.FormatInt(runID, 10))
	pushed := 0
	for start := 0; start < len(results); start += bulkChunkSize {
		end := start + bulkChunkSize
		if end > len(results) {
			end = len(results)
		}
		payload := map[string]any{"results": results[start:end]}
		if err := c.doJSON(ctx, http.MethodPost, path, payload, nil); err != nil {
			return pushed, err
		}
		pushed += end - start
	}
	return pushed, nil
}

func convertRawCase(rc rawCase) ExportCase {
	steps := convertRawSteps(rc.Steps)
	tags := make([]string, 0, len(rc.Tags))
	for _, t := range rc.Tags {
		if t.Title != "" {
			tags = append(tags, t.Title)
		}
	}
	stepsType := rc.StepsType
	if stepsType == "" {
		stepsType = "classic"
	}
	return ExportCase{
		ID:             rc.ID,
		Title:          rc.Title,
		Description:    rc.Description,
		Preconditions:  rc.Preconditions,
		Postconditions: rc.Postconditions,
		Priority:       mapPriority(rc.Priority),
		Severity:       mapSeverity(rc.Severity),
		Type:           mapType(rc.Type),
		Behavior:       mapBehavior(rc.Behavior),
		Automation:     mapAutomation(rc.Automation),
		Status:         mapStatus(rc.Status),
		IsFlaky:        mapFlexBool(rc.IsFlaky),
		Layer:          mapLayer(rc.Layer),
		Milestone:      nil,
		CustomFields:   []any{},
		StepsType:      stepsType,
		Steps:          steps,
		Tags:           tags,
		Params:         []any{},
		IsMuted:        mapFlexBool(rc.IsMuted),
	}
}

func convertRawSteps(raw []rawStep) []ExportStep {
	out := make([]ExportStep, 0, len(raw))
	for i, s := range raw {
		pos := s.Position
		if pos <= 0 {
			pos = i + 1
		}
		out = append(out, ExportStep{
			Position:       pos,
			Action:         s.Action,
			ExpectedResult: s.ExpectedResult,
			Data:           s.Data,
			Steps:          convertRawSteps(s.Steps),
		})
	}
	return out
}

func mapPriority(v int) string {
	switch v {
	case 1:
		return "high"
	case 2:
		return "medium"
	case 3:
		return "low"
	default:
		return "undefined"
	}
}

func mapSeverity(v int) string {
	switch v {
	case 1:
		return "blocker"
	case 2:
		return "critical"
	case 3:
		return "major"
	case 4:
		return "normal"
	case 5:
		return "minor"
	case 6:
		return "trivial"
	default:
		return "undefined"
	}
}

func mapType(v int) string {
	switch v {
	case 2:
		return "functional"
	case 3:
		return "smoke"
	case 4:
		return "regression"
	case 5:
		return "security"
	case 6:
		return "usability"
	case 7:
		return "performance"
	case 8:
		return "acceptance"
	case 9:
		return "compatibility"
	case 10:
		return "integration"
	case 11:
		return "exploratory"
	default:
		return "other"
	}
}

func mapBehavior(v int) string {
	switch v {
	case 2:
		return "positive"
	case 3:
		return "negative"
	case 4:
		return "destructive"
	default:
		return "undefined"
	}
}

func mapAutomation(v int) string {
	switch v {
	case 1:
		return "to-be-automated"
	case 2:
		return "automated"
	default:
		return "is-not-automated"
	}
}

func mapStatus(v int) string {
	switch v {
	case 1:
		return "draft"
	case 2:
		return "deprecated"
	default:
		return "actual"
	}
}

func mapLayer(v int) string {
	switch v {
	case 1:
		return "e2e"
	case 2:
		return "api"
	case 3:
		return "unit"
	default:
		return "unknown"
	}
}

func mapFlexBool(v flexBool) string {
	if v {
		return "yes"
	}
	return "no"
}
