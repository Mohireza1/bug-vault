package tests

import "testing"

func TestParseTypeScript(t *testing.T) {
	src := `
import { test, expect } from '@playwright/test';

test.describe('Checkout', () => {
  test.describe('Guest user', () => {
    // Verifies adding an item updates the cart counter.
    test('adds item to cart @smoke', async ({ page }) => {
      await test.step('Open product page', async () => {
        await page.goto('/p/1');
      });
      await test.step('Click add to cart', async () => {
        await page.click('#add');
      });
    });

    test.skip('pays with saved card', { tag: ['@regression'] }, async () => {});
  });
});
`
	r := Parse("tests/checkout.spec.ts", src)
	if r.Language != "ts" || r.Total != 2 || r.Skipped != 1 {
		t.Fatalf("unexpected stats: lang=%s total=%d skipped=%d", r.Language, r.Total, r.Skipped)
	}
	if len(r.Suites) != 1 || r.Suites[0].Name != "Checkout" {
		t.Fatalf("expected outer Checkout suite, got %+v", r.Suites)
	}
	inner := r.Suites[0].Suites
	if len(inner) != 1 || inner[0].Name != "Guest user" || len(inner[0].Tests) != 2 {
		t.Fatalf("unexpected nested suite: %+v", inner)
	}
	tc := inner[0].Tests[0]
	if tc.Title != "adds item to cart" {
		t.Fatalf("unexpected title: %q", tc.Title)
	}
	if tc.Description != "Verifies adding an item updates the cart counter." {
		t.Fatalf("unexpected description: %q", tc.Description)
	}
	if len(tc.Tags) != 1 || tc.Tags[0] != "@smoke" {
		t.Fatalf("unexpected tags: %+v", tc.Tags)
	}
	if len(tc.Steps) != 2 || tc.Steps[0] != "Open product page" {
		t.Fatalf("unexpected steps: %+v", tc.Steps)
	}
	skipped := inner[0].Tests[1]
	if skipped.State != StateSkipped || len(skipped.Tags) != 1 || skipped.Tags[0] != "@regression" {
		t.Fatalf("unexpected skipped test: %+v", skipped)
	}
}

func TestParsePython(t *testing.T) {
	src := `
import pytest
from playwright.sync_api import Page, expect

# Top-level smoke test
@pytest.mark.smoke
def test_opens_home_page(page: Page) -> None:
    """Verify the home page loads with the expected title."""
    page.goto("https://example.com")

class TestCheckout:
    @pytest.mark.skip(reason="needs staging card")
    def test_pays_with_card(self, page: Page) -> None:
        pass

    @pytest.mark.regression
    def test_applies_coupon(self, page: Page) -> None:
        """
        Applies a valid coupon code
        and checks the discounted total.
        """
        pass
`
	r := Parse("tests/test_checkout.py", src)
	if r.Language != "py" || r.Total != 3 || r.Skipped != 1 {
		t.Fatalf("unexpected stats: lang=%s total=%d skipped=%d", r.Language, r.Total, r.Skipped)
	}
	if len(r.Tests) != 1 || r.Tests[0].Title != "Opens home page" {
		t.Fatalf("unexpected top-level tests: %+v", r.Tests)
	}
	if r.Tests[0].Description != "Verify the home page loads with the expected title." {
		t.Fatalf("unexpected docstring: %q", r.Tests[0].Description)
	}
	if len(r.Suites) != 1 || r.Suites[0].Name != "Checkout" || len(r.Suites[0].Tests) != 2 {
		t.Fatalf("unexpected suites: %+v", r.Suites)
	}
	if r.Suites[0].Tests[0].SkipReason != "needs staging card" {
		t.Fatalf("unexpected skip reason: %+v", r.Suites[0].Tests[0])
	}
}
