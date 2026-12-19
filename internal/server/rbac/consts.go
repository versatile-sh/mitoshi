package rbac

import (
	"regexp"
	"time"
)

// TenantPattern is the shape every tenant id must match.
var TenantPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}$`)

// SystemTenant is the tenant that owns records not tied to a customer.
const SystemTenant = "_system"

// ProviderID is the shape every identity provider id must match.
var ProviderID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// SettingsCheckEvery is how often a settings-backed store polls for a newer version.
const SettingsCheckEvery = 30 * time.Second

// SettingsKeyTimeout bounds one settings-store key read or write.
const SettingsKeyTimeout = 10 * time.Second
