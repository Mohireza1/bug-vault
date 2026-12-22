package git

import "testing"

func TestSuggestCommitMessage(t *testing.T) {
	tests := []struct {
		name  string
		st    Status
		scope string
		want  string
	}{
		{
			name: "single new bug file",
			st: Status{
				VaultPath:   "/tmp/checkout",
				RepoName:    "checkout",
				HasUpstream: true,
				Changes: []Change{
					{Path: "login.bugs.md", VaultPath: "login.bugs.md", Status: "??", InVault: true},
				},
			},
			scope: ScopeVault,
			want:  "Add login.bugs.md",
		},
		{
			name: "bugs updated and screenshots added",
			st: Status{
				VaultPath:   "/tmp/checkout",
				RepoName:    "checkout",
				HasUpstream: true,
				Changes: []Change{
					{Path: "bugs.bugs.md", VaultPath: "bugs.bugs.md", Status: "M", InVault: true},
					{Path: "assets/a.png", VaultPath: "assets/a.png", Status: "??", InVault: true},
					{Path: "assets/b.png", VaultPath: "assets/b.png", Status: "??", InVault: true},
				},
			},
			scope: ScopeVault,
			want:  "Update bugs & add 2 screenshots",
		},
		{
			name: "test cases and test runs updated",
			st: Status{
				VaultPath:   "/tmp/checkout",
				RepoName:    "checkout",
				HasUpstream: true,
				Changes: []Change{
					{Path: "auth.cases.json", VaultPath: "auth.cases.json", Status: "M", InVault: true},
					{Path: ".bugvault/test-runs.json", VaultPath: ".bugvault/test-runs.json", Status: "M", InVault: true},
				},
			},
			scope: ScopeVault,
			want:  "Update test cases & test runs",
		},
		{
			name: "release standards updated",
			st: Status{
				VaultPath:   "/tmp/checkout",
				RepoName:    "checkout",
				HasUpstream: true,
				Changes: []Change{
					{Path: ".bugvault/standards.json", VaultPath: ".bugvault/standards.json", Status: "M", InVault: true},
				},
			},
			scope: ScopeVault,
			want:  "Update release standards",
		},
		{
			name: "shared repo single vault scope",
			st: Status{
				VaultPath:    "/tmp/backups/web-app",
				RepoName:     "backups",
				IsSharedRepo: true,
				HasUpstream:  true,
				Changes: []Change{
					{Path: "web-app/checkout.bugs.md", VaultPath: "checkout.bugs.md", Status: "M", InVault: true},
					{Path: "mobile-app/login.bugs.md", VaultPath: "", Status: "M", InVault: false},
				},
			},
			scope: ScopeVault,
			want:  "web-app: Update checkout.bugs.md",
		},
		{
			name: "shared repo multi-vault scope",
			st: Status{
				VaultPath:    "/tmp/backups/web-app",
				RepoName:     "backups",
				IsSharedRepo: true,
				HasUpstream:  true,
				Changes: []Change{
					{Path: "web-app/checkout.bugs.md", VaultPath: "checkout.bugs.md", Status: "M", InVault: true},
					{Path: "mobile-app/.bugvault/test-runs.json", VaultPath: "", Status: "M", InVault: false},
				},
			},
			scope: ScopeRepo,
			want:  "web-app, mobile-app: Update bugs & test runs",
		},
		{
			name: "initial backup detection",
			st: Status{
				VaultPath:   "/tmp/my-qa",
				RepoName:    "my-qa",
				HasUpstream: false,
				Changes: []Change{
					{Path: "bugs.bugs.md", Status: "??", InVault: true},
					{Path: "suite.cases.json", Status: "??", InVault: true},
					{Path: ".bugvault/standards.json", Status: "??", InVault: true},
				},
			},
			scope: ScopeVault,
			want:  "Initial backup of my-qa",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := SuggestCommitMessage(tc.st, tc.scope)
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
