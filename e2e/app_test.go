//go:build testing

package e2e_test

import (
	"testing"

	pw "github.com/mxschmitt/playwright-go"
)

func TestPageLoads(t *testing.T) {
	env := newTestEnv(t)
	page := env.authenticatedPage(t)

	if _, err := page.Goto(env.URL); err != nil {
		t.Fatalf("navigate: %v", err)
	}
	title, err := page.Title()
	if err != nil {
		t.Fatalf("title: %v", err)
	}
	if title != "spola" {
		t.Errorf("title = %q, want %q", title, "spola")
	}

	heading := page.Locator("h1")
	text, err := heading.TextContent()
	if err != nil {
		t.Fatalf("heading text: %v", err)
	}
	if text != "spola" {
		t.Errorf("heading = %q, want %q", text, "spola")
	}
}

func TestShowsAuthenticatedUser(t *testing.T) {
	env := newTestEnv(t)
	page := env.authenticatedPage(t)

	if _, err := page.Goto(env.URL); err != nil {
		t.Fatalf("navigate: %v", err)
	}

	err := page.Locator("text=test-admin").WaitFor(pw.LocatorWaitForOptions{
		Timeout: pw.Float(5000),
	})
	if err != nil {
		t.Fatal("authenticated user name not visible")
	}
}

func TestCreateLink(t *testing.T) {
	env := newTestEnv(t)
	page := env.authenticatedPage(t)

	if _, err := page.Goto(env.URL); err != nil {
		t.Fatalf("navigate: %v", err)
	}

	createBtn := page.Locator("button", pw.PageLocatorOptions{
		HasText: "Create",
	}).First()
	if err := createBtn.Click(); err != nil {
		t.Fatalf("click Create: %v", err)
	}

	targetInput := page.Locator("#lf-target")
	if err := targetInput.WaitFor(pw.LocatorWaitForOptions{
		Timeout: pw.Float(3000),
	}); err != nil {
		t.Fatal("target input not found")
	}
	if err := targetInput.Fill("https://example.com/test-page"); err != nil {
		t.Fatalf("fill target: %v", err)
	}

	slugInput := page.Locator("#lf-slug")
	if err := slugInput.Fill("test-link"); err != nil {
		t.Fatalf("fill slug: %v", err)
	}

	submitBtn := page.Locator("button[type=submit]", pw.PageLocatorOptions{
		HasText: "Create",
	})
	if err := submitBtn.Click(); err != nil {
		t.Fatalf("click submit: %v", err)
	}

	shortURL := page.Locator(".short-url")
	if err := shortURL.WaitFor(pw.LocatorWaitForOptions{
		Timeout: pw.Float(5000),
	}); err != nil {
		t.Fatal("short URL not shown after create")
	}

	text, _ := shortURL.TextContent()
	if text != "https://ohto.nl/test-link" {
		t.Errorf("short URL = %q, want %q", text, "https://ohto.nl/test-link")
	}

	tableSlug := page.Locator("td >> text=test-link")
	if err := tableSlug.WaitFor(pw.LocatorWaitForOptions{
		Timeout: pw.Float(5000),
	}); err != nil {
		t.Fatal("link not shown in table")
	}
}

func TestCreateLinkAutoSlug(t *testing.T) {
	env := newTestEnv(t)
	page := env.authenticatedPage(t)

	if _, err := page.Goto(env.URL); err != nil {
		t.Fatalf("navigate: %v", err)
	}

	createBtn := page.Locator("button", pw.PageLocatorOptions{
		HasText: "Create",
	}).First()
	if err := createBtn.Click(); err != nil {
		t.Fatalf("click Create: %v", err)
	}

	targetInput := page.Locator("#lf-target")
	if err := targetInput.WaitFor(pw.LocatorWaitForOptions{
		Timeout: pw.Float(3000),
	}); err != nil {
		t.Fatal("target input not found")
	}
	if err := targetInput.Fill("https://example.com/auto-slug-test"); err != nil {
		t.Fatalf("fill target: %v", err)
	}

	submitBtn := page.Locator("button[type=submit]", pw.PageLocatorOptions{
		HasText: "Create",
	})
	if err := submitBtn.Click(); err != nil {
		t.Fatalf("click submit: %v", err)
	}

	shortURL := page.Locator(".short-url")
	if err := shortURL.WaitFor(pw.LocatorWaitForOptions{
		Timeout: pw.Float(5000),
	}); err != nil {
		t.Fatal("short URL not shown after create with auto slug")
	}

	text, _ := shortURL.TextContent()
	if text == "" || text == "https://ohto.nl/" {
		t.Error("short URL should contain a generated slug")
	}
}

func TestDeleteLink(t *testing.T) {
	env := newTestEnv(t)
	page := env.authenticatedPage(t)

	if _, err := page.Goto(env.URL); err != nil {
		t.Fatalf("navigate: %v", err)
	}

	createBtn := page.Locator("button", pw.PageLocatorOptions{
		HasText: "Create",
	}).First()
	if err := createBtn.Click(); err != nil {
		t.Fatalf("click Create: %v", err)
	}

	targetInput := page.Locator("#lf-target")
	if err := targetInput.WaitFor(pw.LocatorWaitForOptions{
		Timeout: pw.Float(3000),
	}); err != nil {
		t.Fatal("target input not found")
	}
	if err := targetInput.Fill("https://example.com/to-delete"); err != nil {
		t.Fatalf("fill target: %v", err)
	}

	slugInput := page.Locator("#lf-slug")
	if err := slugInput.Fill("delete-me"); err != nil {
		t.Fatalf("fill slug: %v", err)
	}

	submitBtn := page.Locator("button[type=submit]", pw.PageLocatorOptions{
		HasText: "Create",
	})
	if err := submitBtn.Click(); err != nil {
		t.Fatalf("click submit: %v", err)
	}

	// Close the create form so the table is accessible
	cancelBtn := page.Locator("button", pw.PageLocatorOptions{
		HasText: "Cancel",
	}).First()
	if err := cancelBtn.Click(); err != nil {
		t.Fatalf("click Cancel: %v", err)
	}

	tableSlug := page.Locator("td >> text=delete-me")
	if err := tableSlug.WaitFor(pw.LocatorWaitForOptions{
		Timeout: pw.Float(5000),
	}); err != nil {
		t.Fatal("link not shown in table")
	}

	deleteBtn := page.Locator("tr", pw.PageLocatorOptions{
		HasText: "delete-me",
	}).Locator("button.btn", pw.LocatorLocatorOptions{
		HasText: "Delete",
	})
	if err := deleteBtn.Click(); err != nil {
		t.Fatalf("click delete: %v", err)
	}

	confirmBtn := page.Locator("tr", pw.PageLocatorOptions{
		HasText: "delete-me",
	}).Locator("button", pw.LocatorLocatorOptions{
		HasText: "Confirm",
	})
	if err := confirmBtn.WaitFor(pw.LocatorWaitForOptions{
		Timeout: pw.Float(3000),
	}); err != nil {
		t.Fatal("confirm button not shown")
	}
	if err := confirmBtn.Click(); err != nil {
		t.Fatalf("click confirm: %v", err)
	}

	err := page.Locator("td >> text=delete-me").WaitFor(pw.LocatorWaitForOptions{
		State:   pw.WaitForSelectorStateDetached,
		Timeout: pw.Float(5000),
	})
	if err != nil {
		t.Fatal("link was not removed from table after deletion")
	}
}

func TestNavigateToSettings(t *testing.T) {
	env := newTestEnv(t)
	page := env.authenticatedPage(t)

	if _, err := page.Goto(env.URL); err != nil {
		t.Fatalf("navigate: %v", err)
	}

	settingsBtn := page.Locator("nav button", pw.PageLocatorOptions{
		HasText: "Settings",
	})
	if err := settingsBtn.Click(); err != nil {
		t.Fatalf("click Settings: %v", err)
	}

	version := page.Locator("text=test")
	if err := version.First().WaitFor(pw.LocatorWaitForOptions{
		Timeout: pw.Float(3000),
	}); err != nil {
		t.Fatal("version not shown on settings page")
	}
}

func TestUnauthenticatedShowsNotSignedIn(t *testing.T) {
	env := newTestEnv(t)

	ctx, err := env.browser.NewContext()
	if err != nil {
		t.Fatalf("new context: %v", err)
	}
	defer ctx.Close()

	page, err := ctx.NewPage()
	if err != nil {
		t.Fatalf("new page: %v", err)
	}

	if _, err := page.Goto(env.URL); err != nil {
		t.Fatalf("navigate: %v", err)
	}

	notSignedIn := page.Locator("text=Not signed in")
	if err := notSignedIn.WaitFor(pw.LocatorWaitForOptions{
		Timeout: pw.Float(5000),
	}); err != nil {
		t.Fatal("'Not signed in' text not visible for unauthenticated user")
	}
}

func TestHealthEndpoint(t *testing.T) {
	env := newTestEnv(t)
	page := env.authenticatedPage(t)

	if _, err := page.Goto(env.URL); err != nil {
		t.Fatalf("navigate: %v", err)
	}

	resp, err := page.Request().Get(env.URL + "/healthz")
	if err != nil {
		t.Fatalf("healthz request: %v", err)
	}
	if resp.Status() != 200 {
		t.Errorf("healthz status = %d, want 200", resp.Status())
	}
	body, _ := resp.Text()
	if body != "ok\n" {
		t.Errorf("healthz body = %q, want %q", body, "ok\n")
	}
}

func TestMetaEndpoint(t *testing.T) {
	env := newTestEnv(t)
	page := env.authenticatedPage(t)

	if _, err := page.Goto(env.URL); err != nil {
		t.Fatalf("navigate: %v", err)
	}

	resp, err := page.Request().Get(env.URL + "/api/v1/meta")
	if err != nil {
		t.Fatalf("meta request: %v", err)
	}
	if resp.Status() != 200 {
		t.Errorf("meta status = %d, want 200", resp.Status())
	}

	var meta map[string]any
	if err := resp.JSON(&meta); err != nil {
		t.Fatalf("parse meta: %v", err)
	}
	if meta["version"] != "test" {
		t.Errorf("version = %v, want %q", meta["version"], "test")
	}
	if meta["linkUrl"] != "https://ohto.nl" {
		t.Errorf("linkUrl = %v, want %q", meta["linkUrl"], "https://ohto.nl")
	}
}

func TestMobileViewport(t *testing.T) {
	env := newTestEnv(t)

	ctx, err := env.browser.NewContext(pw.BrowserNewContextOptions{
		Viewport: &pw.Size{Width: 375, Height: 812},
	})
	if err != nil {
		t.Fatalf("new context: %v", err)
	}
	defer ctx.Close()

	code := env.readSetupCode(t)
	page, err := ctx.NewPage()
	if err != nil {
		t.Fatalf("new page: %v", err)
	}

	resp, err := page.Request().Post(env.URL+"/api/v1/auth/test-login", pw.APIRequestContextPostOptions{
		Data: map[string]string{"setupCode": code},
	})
	if err != nil {
		t.Fatalf("test-login: %v", err)
	}
	if resp.Status() != 200 {
		t.Fatalf("test-login status: %d", resp.Status())
	}

	if _, err := page.Goto(env.URL); err != nil {
		t.Fatalf("navigate: %v", err)
	}

	heading := page.Locator("h1")
	if err := heading.WaitFor(pw.LocatorWaitForOptions{
		Timeout: pw.Float(5000),
	}); err != nil {
		t.Fatal("heading not visible at mobile width")
	}

	scrollWidth, err := page.Evaluate("document.documentElement.scrollWidth")
	if err != nil {
		t.Fatalf("evaluate scrollWidth: %v", err)
	}
	if sw, ok := scrollWidth.(float64); ok && sw > 375 {
		t.Errorf("page scrollWidth = %v at 375px viewport — horizontal overflow", sw)
	}
}
