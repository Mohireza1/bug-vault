// Package vault holds pure vault management logic: templates, recent-vault
// registry, in-app file tree scanning, and safe file/folder operations.
//
// It must never import Wails.
package vault

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Template describes a pre-made starter layout for a new project vault.
type Template struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Folders     []string `json:"folders"`
}

type templateSpec struct {
	Template
	files map[string]string
}

var builtinTemplates = []templateSpec{
	{
		Template: Template{
			ID:          "qa-standard",
			Name:        "QA Standard",
			Description: "Bugs, attachments and notes ready for manual testing.",
			Folders:     []string{"bugs", "attachments", "notes"},
		},
		files: map[string]string{
			"README.md":            "# {{NAME}}\n\nQA bug vault for this project.\n\n- `bugs/` — bug reports\n- `attachments/` — screenshots and logs\n- `notes/` — exploratory notes and checklists\n",
			"bugs/TEMPLATE.md":     "---\ntitle: \nseverity: medium\npriority: medium\nstatus: open\napp_version: \ntags: []\n---\n\n## Steps to Reproduce\n1. \n\n## Expected\n\n## Actual\n\n## Environment\n- OS: \n- Browser/App: \n",
			"bugs/tracker.bugs.md": "# {{NAME}} — Bug Tracker\n",
			".gitignore":           ".bugvault/cache/\n*.tmp\n",
		},
	},
	{
		Template: Template{
			ID:          "playwright-ts",
			Name:        "Playwright (TS)",
			Description: "QA bug vault with a TypeScript Playwright tests folder.",
			Folders:     []string{"bugs", "tests", "attachments"},
		},
		files: map[string]string{
			"README.md":             "# {{NAME}}\n\nQA bug vault with Playwright (TypeScript) tests.\n\n- `bugs/` — bug reports\n- `tests/` — Playwright `.spec.ts` files\n- `attachments/` — screenshots and traces\n",
			"bugs/TEMPLATE.md":      "---\ntitle: \nseverity: medium\npriority: medium\nstatus: open\napp_version: \ntags: []\n---\n\n## Steps to Reproduce\n1. \n\n## Expected\n\n## Actual\n\n## Related Test\n",
			"tests/example.spec.ts": "import { test, expect } from '@playwright/test';\n\ntest.describe('Smoke', () => {\n  test('opens home page @smoke', async ({ page }) => {\n    await page.goto('https://example.com');\n    await expect(page).toHaveTitle(/Example/);\n  });\n});\n",
			".gitignore":            "node_modules/\ntest-results/\nplaywright-report/\n.bugvault/cache/\n",
		},
	},
	{
		Template: Template{
			ID:          "playwright-py",
			Name:        "Playwright (Python)",
			Description: "QA bug vault with a Python Playwright tests folder.",
			Folders:     []string{"bugs", "tests", "attachments"},
		},
		files: map[string]string{
			"README.md":             "# {{NAME}}\n\nQA bug vault with Playwright (Python) tests.\n\n- `bugs/` — bug reports\n- `tests/` — Playwright `test_*.py` files\n- `attachments/` — screenshots and traces\n",
			"bugs/TEMPLATE.md":      "---\ntitle: \nseverity: medium\npriority: medium\nstatus: open\napp_version: \ntags: []\n---\n\n## Steps to Reproduce\n1. \n\n## Expected\n\n## Actual\n\n## Related Test\n",
			"tests/test_example.py": "from playwright.sync_api import Page, expect\n\n\ndef test_opens_home_page(page: Page) -> None:\n    \"\"\"Verify the home page loads with the expected title.\"\"\"\n    page.goto(\"https://example.com\")\n    expect(page).to_have_title(\"Example Domain\")\n",
			".gitignore":            "__pycache__/\n.venv/\ntest-results/\n.bugvault/cache/\n",
		},
	},
	{
		Template: Template{
			ID:          "blank",
			Name:        "Blank",
			Description: "Minimal empty project vault with just a README.",
			Folders:     []string{},
		},
		files: map[string]string{
			"README.md": "# {{NAME}}\n",
		},
	},
}

// Templates returns the list of built-in vault templates.
func Templates() []Template {
	out := make([]Template, len(builtinTemplates))
	for i, t := range builtinTemplates {
		out[i] = t.Template
	}
	return out
}

func findTemplate(id string) (templateSpec, bool) {
	for _, t := range builtinTemplates {
		if t.ID == id {
			return t, true
		}
	}
	return templateSpec{}, false
}

func applyTemplate(root, name string, tpl templateSpec) error {
	for _, folder := range tpl.Folders {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(folder)), 0o755); err != nil {
			return fmt.Errorf("create template folder %q: %w", folder, err)
		}
	}
	for rel, content := range tpl.files {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return fmt.Errorf("create parent dir for %q: %w", rel, err)
		}
		rendered := strings.ReplaceAll(content, "{{NAME}}", name)
		if err := os.WriteFile(full, []byte(rendered), 0o644); err != nil {
			return fmt.Errorf("write template file %q: %w", rel, err)
		}
	}
	return nil
}
