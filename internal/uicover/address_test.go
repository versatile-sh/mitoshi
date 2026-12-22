package uicover

import (
	"strings"
	"testing"
)

func TestAddressFoldsWhatChangesAndKeepsNoSecret(t *testing.T) {
	t.Parallel()
	for raw, want := range map[string]string{
		"https://shop.example/":                                                   "/",
		"https://shop.example/orders/1042":                                        "/orders/:id",
		"https://shop.example/orders/1042/items/7?page=2":                         "/orders/:id/items/:id",
		"https://shop.example/users/3f2b8a10-6c1e-4b52-9d1c-0a1b2c3d4e5f/edit":    "/users/:id/edit",
		"https://shop.example/commit/5d41402abc4b2a76b9719d911017c592ae1f3c08":    "/commit/:id",
		"https://shop.example/d/kB3xV9aQz1LmN0pQ":                                 "/d/:id",
		"https://shop.example/a/ana@example.com":                                  "/a/:id",
		"https://shop.example/report/2026-12-22":                                  "/report/:id",
		"https://shop.example/v2/pricing":                                         "/v2/pricing",
		"https://shop.example/page-12345-old":                                     "/page-:id-old",
		"https://shop.example/facade/decade":                                      "/facade/decade",
		"https://shop.example/search?tab=orders&q=ana%20silva&token=a1b2c3":       "/search?tab=orders",
		"https://shop.example/reset?code=Zm9vYmFy123":                             "/reset",
		"http://127.0.0.1:7906/?demo#/run/versatile-sh/vtc/50322554217?tab=tests": "#/run/versatile-sh/vtc/:id?tab=tests",
		"http://127.0.0.1:7906/app/#!/settings":                                   "/app/#!/settings",
		"https://shop.example/docs#install":                                       "/docs",
		"file:///home/me/project/page.html":                                       "/page.html",
		"/cart":                                                                   "/cart",
		"about:blank":                                                             "",
		"http://[::1":                                                             "",
	} {
		if got := Address(raw); got != want {
			t.Errorf("%s: %q, want %q", raw, got, want)
		}
	}
	if got := Address("https://shop.example/" + strings.Repeat("a/", 5000)); len(got) > maxView+4 {
		t.Errorf("an address of %d bytes was kept", len(got))
	}
}

func TestNearestFindsTheRoutesThatAPersonNamed(t *testing.T) {
	t.Parallel()
	views := []string{"/shop/:product", "/shop/new", "/reports", "/reports?tab=cost", "#/run/:owner/:repo/:run", "#/run/:owner/:repo/:run?tab=tests"}
	for address, want := range map[string]string{
		"/shop/blue-shirt":                     "/shop/:product",
		"/shop/new":                            "/shop/new",
		"/reports?tab=cost":                    "/reports?tab=cost",
		"/reports?tab=time":                    "/reports",
		"#/run/versatile-sh/vtc/:id?tab=tests": "#/run/:owner/:repo/:run?tab=tests",
		"#/run/versatile-sh/vtc/:id?tab=cost":  "#/run/:owner/:repo/:run",
		"/nowhere?tab=x":                       "/nowhere",
	} {
		if got := Nearest(views, address); got != want {
			t.Errorf("%s: %q, want %q", address, got, want)
		}
	}
}

func TestAResultOfOneOfSeveralHostsFindsItsView(t *testing.T) {
	t.Parallel()
	both := []string{"shop.example/cart", "admin.example:8443/cart", "admin.example:8443/users/:user"}
	for _, c := range []struct {
		views     []string
		raw, want string
	}{
		{both, "https://shop.example/cart", "shop.example/cart"},
		{both, "https://admin.example:8443/cart", "admin.example:8443/cart"},
		{both, "https://admin.example:8443/users/ana", "admin.example:8443/users/:user"},
		{both, "https://admin.example:8443/users", "admin.example:8443/users"},
		{both, "https://other.example/cart", "/cart"},
		{[]string{"/cart"}, "https://shop.example/cart", "/cart"},
	} {
		if got := viewAt(c.views, hostOf(c.raw), Address(c.raw)); got != c.want {
			t.Errorf("%s: %q, want %q", c.raw, got, c.want)
		}
	}
}
