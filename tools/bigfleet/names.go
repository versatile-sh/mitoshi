package main

type teamSpec struct {
	name     string
	weight   int
	subjects []string
}

type orgSpec struct {
	name   string
	weight int
	teams  []teamSpec
}

var orgs = []orgSpec{
	{"acme", 60, []teamSpec{
		{"payments", 5, []string{"payments", "card-payments", "payment-methods", "settlement"}},
		{"checkout", 5, []string{"checkout", "cart", "order-summary", "express-checkout"}},
		{"ledger", 2, []string{"ledger", "double-entry", "reconciliation", "statements"}},
		{"identity", 4, []string{"identity", "sign-in", "sessions", "account-recovery"}},
		{"risk", 2, []string{"risk", "risk-rules", "device-signals", "chargebacks"}},
		{"catalog", 4, []string{"catalog", "product-images", "attributes", "bundles"}},
		{"search", 3, []string{"search", "search-ranking", "autocomplete", "query-understanding"}},
		{"pricing", 2, []string{"pricing", "promotions", "price-lists", "coupons"}},
		{"notifications", 3, []string{"notifications", "email-templates", "push-messages", "digest"}},
		{"data-platform", 6, []string{"data-platform", "event-stream", "warehouse-loads", "schema-registry"}},
		{"machine-learning", 3, []string{"feature-store", "model-serving", "recommendations", "training-pipelines"}},
		{"web-platform", 6, []string{"web-shop", "storefront", "account-pages", "landing-pages"}},
		{"mobile-ios", 2, []string{"ios-app", "ios-components", "ios-networking", "ios-widgets"}},
		{"mobile-android", 2, []string{"android-app", "android-components", "android-networking", "android-widgets"}},
		{"design-system", 2, []string{"design-tokens", "icons", "react-components", "illustrations"}},
		{"developer-experience", 5, []string{"dev-environment", "code-generators", "preview-environments", "repository-templates"}},
		{"build-and-release", 4, []string{"build-images", "release-train", "artifact-registry", "shared-workflows"}},
		{"site-reliability", 5, []string{"runbooks", "alert-rules", "capacity-planner", "incident-bot"}},
		{"networking", 2, []string{"edge-proxy", "service-mesh", "dns-records", "certificates"}},
		{"observability", 3, []string{"metrics-pipeline", "log-shipping", "tracing", "dashboards"}},
		{"security", 3, []string{"secret-rotation", "policy-checks", "vulnerability-feed", "access-reviews"}},
		{"internal-tools", 6, []string{"back-office", "people-directory", "expense-reports", "meeting-rooms"}},
	}},
	{"globex", 30, []teamSpec{
		{"logistics", 5, []string{"logistics", "route-planner", "carrier-rates", "customs-forms"}},
		{"warehouse", 4, []string{"warehouse", "picking", "stock-levels", "label-printer"}},
		{"shipping", 4, []string{"shipping", "parcel-tracking", "delivery-slots", "pickup-points"}},
		{"returns", 2, []string{"returns", "refunds", "inspection", "return-labels"}},
		{"fleet-telemetry", 3, []string{"vehicle-telemetry", "sensor-gateway", "firmware-updates", "battery-health"}},
		{"partner-integrations", 5, []string{"partner-portal", "edi-bridge", "webhook-relay", "partner-sandbox"}},
		{"billing", 3, []string{"billing", "invoices", "tax-rules", "dunning"}},
		{"analytics", 3, []string{"analytics", "reporting", "metric-definitions", "forecasting"}},
		{"cloud-infrastructure", 5, []string{"cluster-bootstrap", "network-modules", "database-modules", "cost-reports"}},
		{"customer-support", 2, []string{"support-desk", "macros", "call-routing", "help-center"}},
		{"quality-engineering", 2, []string{"end-to-end-tests", "load-tests", "test-data", "contract-tests"}},
		{"compliance", 1, []string{"compliance-evidence", "data-retention", "consent-records", "audit-exports"}},
	}},
	{"initech", 10, []teamSpec{
		{"reports", 3, []string{"tps-reports", "report-builder", "cover-sheets", "report-archive"}},
		{"mainframe-bridge", 2, []string{"mainframe-bridge", "batch-jobs", "copybooks", "record-layouts"}},
		{"accounts", 3, []string{"accounts", "interest-rounding", "account-migration", "statements-archive"}},
		{"facilities", 1, []string{"printer-queue", "badge-access", "floor-plans", "parking"}},
		{"desktop", 2, []string{"desktop-client", "installer", "desktop-plugins", "update-service"}},
		{"documentation", 1, []string{"handbook", "api-reference", "style-guide", "release-notes"}},
	}},
}

type shape struct {
	suffix   string
	language string
}

var shapes = []shape{
	{"-service", "go"},
	{"-web", "node"},
	{"-worker", "go"},
	{"-api", "jvm"},
	{"-gateway", "go"},
	{"-sdk-typescript", "node"},
	{"-pipelines", "python"},
	{"-terraform", "terraform"},
	{"-charts", "terraform"},
	{"-sdk-go", "go"},
	{"-simulator", "python"},
	{"-admin-web", "node"},
	{"-schemas", "node"},
	{"-integration-tests", "node"},
	{"-importer", "python"},
	{"-exporter", "go"},
	{"-migrations", "jvm"},
	{"-command-line", "go"},
	{"-dashboards", "terraform"},
	{"-notifications-consumer", "jvm"},
}

var people = []string{
	"alma-r", "bento", "carla-m", "dmitri", "elin-s", "farid", "greta-k", "hugo-p", "ines", "jonas-w",
	"kemal", "lucia-v", "marek", "nadia-o", "oskar", "paula-t", "quentin", "rosa-l", "stefan-b", "tuva",
	"ulrich", "vera-n", "wanda", "xenia", "yusuf-a", "zoe-d", "amir-h", "birgit", "cesar", "dalia-f",
	"emil-j", "fiona-g", "gustav", "hana-c", "ivan-z", "jana", "karim-e", "lena-q", "mateo", "nils-x",
}

var verbs = []string{"add", "remove", "rename", "speed up", "retry", "validate", "cache", "document", "split", "simplify", "log", "limit", "batch", "round", "migrate"}

var objects = []string{
	"the refund endpoint", "the health check", "the import of large files", "the session cookie", "the price of a bundle",
	"the queue consumer", "the retry policy", "the search index", "the address form", "the audit entries",
	"the connection pool", "the export of a report", "the feature flag", "the error message of an empty cart", "the nightly clean-up",
	"the request timeout", "the invoice number", "the partner token", "the image upload", "the schema of an event",
}

var packages = []string{
	"actions/checkout from 6 to 7", "golang.org/x/net from 0.52.0 to 0.53.0", "typescript from 6.0.2 to 6.1.0", "vite from 8.0.1 to 8.1.0",
	"org.springframework.boot from 4.0.1 to 4.0.2", "ruff from 0.15.2 to 0.15.4", "hashicorp/aws from 6.40.0 to 6.42.0", "react from 19.2.4 to 19.2.5",
}
