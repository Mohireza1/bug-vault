package qase

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const maxAttachmentBytes = 32 << 20 // 32 MB per-file Qase API limit

func suitePayload(s ExportSuite, parentID int64) map[string]any {
	p := map[string]any{
		"title":         strings.TrimSpace(s.Title),
		"description":   s.Description,
		"preconditions": s.Preconditions,
	}
	// parentID < 0 signals "leave parent_id unchanged" (e.g. updating a pulled root sub-suite).
	if parentID > 0 {
		p["parent_id"] = parentID
	} else if parentID == 0 {
		p["parent_id"] = nil
	}
	return p
}

func casePayload(c ExportCase, suiteID int64) map[string]any {
	strVal := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	stepsType := c.StepsType
	if stepsType == "" {
		stepsType = "classic"
	}
	steps := make([]map[string]any, 0, len(c.Steps))
	for _, st := range c.Steps {
		steps = append(steps, map[string]any{
			"action":          st.Action,
			"expected_result": st.ExpectedResult,
			"data":            st.Data,
		})
	}
	tags := c.Tags
	if tags == nil {
		tags = []string{}
	}
	p := map[string]any{
		"title":          strings.TrimSpace(c.Title),
		"description":    strVal(c.Description),
		"preconditions":  strVal(c.Preconditions),
		"postconditions": strVal(c.Postconditions),
		"priority":       unmapPriority(c.Priority),
		"severity":       unmapSeverity(c.Severity),
		"type":           unmapType(c.Type),
		"behavior":       unmapBehavior(c.Behavior),
		"automation":     unmapAutomation(c.Automation),
		"status":         unmapStatus(c.Status),
		"is_flaky":       unmapYesNo(c.IsFlaky),
		"layer":          unmapLayer(c.Layer),
		"steps_type":     stepsType,
		"steps":          steps,
		"tags":           tags,
		"is_muted":       unmapYesNo(c.IsMuted),
	}
	if suiteID > 0 {
		p["suite_id"] = suiteID
	}
	return p
}

// CreateSuite creates a new suite in Qase and returns its assigned numeric ID.
func (c *Client) CreateSuite(ctx context.Context, projectCode string, s ExportSuite, parentID int64) (int64, error) {
	code := url.PathEscape(strings.ToUpper(strings.TrimSpace(projectCode)))
	var env apiEnvelope[struct {
		ID int64 `json:"id"`
	}]
	if err := c.doJSON(ctx, http.MethodPost, "/suite/"+code, suitePayload(s, parentID), &env); err != nil {
		return 0, err
	}
	if env.Result.ID <= 0 {
		return 0, fmt.Errorf("qase returned invalid suite ID (%d) for %q", env.Result.ID, s.Title)
	}
	return env.Result.ID, nil
}

// UpdateSuite updates an existing suite in Qase.
func (c *Client) UpdateSuite(ctx context.Context, projectCode string, suiteID int64, s ExportSuite, parentID int64) error {
	code := url.PathEscape(strings.ToUpper(strings.TrimSpace(projectCode)))
	path := fmt.Sprintf("/suite/%s/%s", code, strconv.FormatInt(suiteID, 10))
	return c.doJSON(ctx, http.MethodPatch, path, suitePayload(s, parentID), nil)
}

// DeleteSuite deletes a suite in Qase.
func (c *Client) DeleteSuite(ctx context.Context, projectCode string, suiteID int64) error {
	code := url.PathEscape(strings.ToUpper(strings.TrimSpace(projectCode)))
	path := fmt.Sprintf("/suite/%s/%s", code, strconv.FormatInt(suiteID, 10))
	return c.doJSON(ctx, http.MethodDelete, path, nil, nil)
}

// BulkCaseInput pairs an ExportCase with its target Qase suite ID for bulk creation.
type BulkCaseInput struct {
	Case    ExportCase
	SuiteID int64
}

// BulkCreateCases creates multiple test cases in Qase via POST /case/{code}/bulk
// in a single request and returns their assigned numeric IDs in input order.
func (c *Client) BulkCreateCases(ctx context.Context, projectCode string, items []BulkCaseInput) ([]int64, error) {
	if len(items) == 0 {
		return nil, nil
	}
	code := url.PathEscape(strings.ToUpper(strings.TrimSpace(projectCode)))
	payloads := make([]map[string]any, 0, len(items))
	for _, it := range items {
		payloads = append(payloads, casePayload(it.Case, it.SuiteID))
	}
	var env apiEnvelope[struct {
		IDs []int64 `json:"ids"`
	}]
	if err := c.doJSON(ctx, http.MethodPost, "/case/"+code+"/bulk", map[string]any{"cases": payloads}, &env); err != nil {
		return nil, err
	}
	if len(env.Result.IDs) != len(items) {
		return nil, fmt.Errorf("qase bulk create returned %d IDs for %d cases", len(env.Result.IDs), len(items))
	}
	for i, id := range env.Result.IDs {
		if id <= 0 {
			return nil, fmt.Errorf("qase bulk create returned invalid case ID (%d) for %q", id, items[i].Case.Title)
		}
	}
	return env.Result.IDs, nil
}

// CreateCase creates a new test case in Qase and returns its assigned numeric ID.
func (c *Client) CreateCase(ctx context.Context, projectCode string, tc ExportCase, suiteID int64) (int64, error) {
	code := url.PathEscape(strings.ToUpper(strings.TrimSpace(projectCode)))
	var env apiEnvelope[struct {
		ID int64 `json:"id"`
	}]
	if err := c.doJSON(ctx, http.MethodPost, "/case/"+code, casePayload(tc, suiteID), &env); err != nil {
		return 0, err
	}
	if env.Result.ID <= 0 {
		return 0, fmt.Errorf("qase returned invalid case ID (%d) for %q", env.Result.ID, tc.Title)
	}
	return env.Result.ID, nil
}

// UpdateCase updates an existing test case in Qase.
func (c *Client) UpdateCase(ctx context.Context, projectCode string, caseID int64, tc ExportCase, suiteID int64) error {
	code := url.PathEscape(strings.ToUpper(strings.TrimSpace(projectCode)))
	path := fmt.Sprintf("/case/%s/%s", code, strconv.FormatInt(caseID, 10))
	return c.doJSON(ctx, http.MethodPatch, path, casePayload(tc, suiteID), nil)
}

// UploadAttachment uploads a single file via POST /attachment/{code} and
// returns its Qase attachment hash.
func (c *Client) UploadAttachment(ctx context.Context, projectCode, fileName string, data []byte) (string, error) {
	if len(data) == 0 {
		return "", fmt.Errorf("attachment %q is empty", fileName)
	}
	if len(data) > maxAttachmentBytes {
		return "", fmt.Errorf("attachment %q exceeds Qase 32 MB limit", fileName)
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("file[]", fileName)
	if err != nil {
		return "", fmt.Errorf("build multipart form: %w", err)
	}
	if _, err := part.Write(data); err != nil {
		return "", fmt.Errorf("write attachment bytes: %w", err)
	}
	if err := mw.Close(); err != nil {
		return "", fmt.Errorf("close multipart form: %w", err)
	}

	code := url.PathEscape(strings.ToUpper(strings.TrimSpace(projectCode)))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/attachment/"+code, &buf)
	if err != nil {
		return "", err
	}
	req.Header.Set("Token", c.token)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Accept", "application/json")

	uploadHTTP := c.uploadClient
	if uploadHTTP == nil {
		uploadHTTP = c.httpClient
	}
	resp, err := uploadHTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("upload qase attachment: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck // read-only response body
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", fmt.Errorf("read qase upload response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet := strings.TrimSpace(string(raw))
		if len(snippet) > 512 {
			snippet = snippet[:512] + "…"
		}
		switch resp.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			return "", fmt.Errorf("%w (HTTP %d): %s", ErrUnauthorized, resp.StatusCode, snippet)
		case http.StatusNotFound:
			return "", fmt.Errorf("%w (HTTP %d): %s", ErrNotFound, resp.StatusCode, snippet)
		case http.StatusTooManyRequests:
			return "", fmt.Errorf("%w (HTTP %d): %s", ErrRateLimited, resp.StatusCode, snippet)
		default:
			return "", fmt.Errorf("qase upload failed (HTTP %d): %s", resp.StatusCode, snippet)
		}
	}
	var env apiEnvelope[[]struct {
		Hash string `json:"hash"`
	}]
	if err := json.Unmarshal(raw, &env); err != nil {
		return "", fmt.Errorf("decode qase upload response: %w", err)
	}
	if !env.Status {
		if env.ErrorMessage != "" {
			return "", fmt.Errorf("qase upload error: %s", env.ErrorMessage)
		}
		return "", fmt.Errorf("qase upload returned status=false")
	}
	if len(env.Result) == 0 || env.Result[0].Hash == "" {
		return "", fmt.Errorf("qase upload returned no attachment hash for %q", fileName)
	}
	return env.Result[0].Hash, nil
}

// DeleteCase deletes a test case in Qase.
func (c *Client) DeleteCase(ctx context.Context, projectCode string, caseID int64) error {
	code := url.PathEscape(strings.ToUpper(strings.TrimSpace(projectCode)))
	path := fmt.Sprintf("/case/%s/%s", code, strconv.FormatInt(caseID, 10))
	return c.doJSON(ctx, http.MethodDelete, path, nil, nil)
}

func unmapPriority(s string) int {
	switch strings.ToLower(s) {
	case "high":
		return 1
	case "medium":
		return 2
	case "low":
		return 3
	default:
		return 0
	}
}

func unmapSeverity(s string) int {
	switch strings.ToLower(s) {
	case "blocker":
		return 1
	case "critical":
		return 2
	case "major":
		return 3
	case "normal":
		return 4
	case "minor":
		return 5
	case "trivial":
		return 6
	default:
		return 0
	}
}

func unmapType(s string) int {
	switch strings.ToLower(s) {
	case "functional":
		return 2
	case "smoke":
		return 3
	case "regression":
		return 4
	case "security":
		return 5
	case "usability":
		return 6
	case "performance":
		return 7
	case "acceptance":
		return 8
	case "compatibility":
		return 9
	case "integration":
		return 10
	case "exploratory":
		return 11
	default:
		return 1
	}
}

func unmapBehavior(s string) int {
	switch strings.ToLower(s) {
	case "positive":
		return 2
	case "negative":
		return 3
	case "destructive":
		return 4
	default:
		return 1
	}
}

func unmapAutomation(s string) int {
	switch strings.ToLower(s) {
	case "to-be-automated":
		return 1
	case "automated":
		return 2
	default:
		return 0
	}
}

func unmapStatus(s string) int {
	switch strings.ToLower(s) {
	case "draft":
		return 1
	case "deprecated":
		return 2
	default:
		return 0
	}
}

func unmapLayer(s string) int {
	switch strings.ToLower(s) {
	case "e2e":
		return 1
	case "api":
		return 2
	case "unit":
		return 3
	default:
		return 0
	}
}

func unmapYesNo(s string) int {
	if strings.EqualFold(s, "yes") || strings.EqualFold(s, "true") || s == "1" {
		return 1
	}
	return 0
}
