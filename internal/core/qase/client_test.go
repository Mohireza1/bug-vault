package qase

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestConfigSaveLoadMaskAndClear(t *testing.T) {
	dir := t.TempDir()
	if err := SaveConfig(dir, Config{
		Token:          "qase_secret_token_999",
		DefaultProject: " s52 ",
		BaseURL:        "",
	}); err != nil {
		t.Fatal(err)
	}
	cfg := LoadConfig(dir)
	if cfg.Token != "qase_secret_token_999" || cfg.DefaultProject != "S52" || cfg.BaseURL != DefaultBaseURL {
		t.Fatalf("unexpected loaded config: %+v", cfg)
	}
	view := cfg.View()
	if !view.HasToken || strings.Contains(view.MaskedToken, "secret") {
		t.Fatalf("expected masked token without secret, got %+v", view)
	}
	if err := ClearConfig(dir); err != nil {
		t.Fatal(err)
	}
	if LoadConfig(dir).View().HasToken {
		t.Fatal("expected token cleared")
	}
}

func TestPullDocumentAndPushRun(t *testing.T) {
	var postedRun bool
	var postedBulkCount int

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Token") != "tok-123" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/project"):
			_, _ = w.Write([]byte(`{"status":true,"result":{"total":1,"filtered":1,"count":1,"entities":[{"title":"Sprint","code":"S52"}]}}`))
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/suite/S52"):
			_, _ = w.Write([]byte(`{"status":true,"result":{"total":2,"filtered":2,"count":2,"entities":[
				{"id":1,"title":"Auth","description":"","preconditions":"","parent_id":null},
				{"id":2,"title":"Login","description":"","preconditions":"","parent_id":1}
			]}}`))
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/case/S52"):
			_, _ = w.Write([]byte(`{"status":true,"result":{"total":1,"filtered":1,"count":1,"entities":[
				{"id":101,"title":"ورود موفق","suite_id":2,"priority":1,"severity":2,"type":2,"behavior":2,"automation":0,"status":0,"is_flaky":0,"layer":1,"steps_type":"classic","steps":[{"position":1,"action":"کلیک","expected_result":"ورود","data":"","steps":[]}],"tags":[{"title":"smoke"}],"is_muted":false}
			]}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/run/S52":
			postedRun = true
			_, _ = w.Write([]byte(`{"status":true,"result":{"id":77}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/result/S52/77/bulk":
			var body struct {
				Results []ResultInput `json:"results"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			postedBulkCount += len(body.Results)
			_, _ = w.Write([]byte(`{"status":true}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client, err := NewClient(Config{Token: "tok-123", BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	projects, err := client.ListProjects(ctx)
	if err != nil || len(projects) != 1 || projects[0].Code != "S52" {
		t.Fatalf("ListProjects got (%+v, %v)", projects, err)
	}

	doc, err := client.PullDocument(ctx, "S52", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Suites) != 1 || len(doc.Suites[0].Suites) != 1 || doc.Suites[0].Suites[0].Cases[0].Title != "ورود موفق" {
		t.Fatalf("unexpected nested pulled doc: %+v", doc)
	}

	runID, err := client.CreateRun(ctx, "S52", "Local Run", []int64{101})
	if err != nil || runID != 77 || !postedRun {
		t.Fatalf("CreateRun got (%d, %v)", runID, err)
	}
	pushed, err := client.PushResultsBulk(ctx, "S52", runID, []ResultInput{
		{CaseID: 101, Status: "passed", Steps: []StepResultInput{{Position: 1, Status: "passed"}}},
	})
	if err != nil || pushed != 1 || postedBulkCount != 1 {
		t.Fatalf("PushResultsBulk got (%d, %v)", pushed, err)
	}

	// Bad token maps to ErrUnauthorized.
	badClient, _ := NewClient(Config{Token: "wrong", BaseURL: srv.URL})
	if _, err := badClient.ListProjects(ctx); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized, got %v", err)
	}
}
