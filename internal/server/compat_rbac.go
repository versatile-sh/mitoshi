package server

import (
	"context"
	"io"

	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/settings"
)

type (
	Action        = rbac.Action
	Subject       = rbac.Subject
	Resource      = rbac.Resource
	Decision      = rbac.Decision
	SubjectMatch  = rbac.SubjectMatch
	ResourceMatch = rbac.ResourceMatch
	Rule          = rbac.Rule
	Policy        = rbac.Policy
	GlobList      = rbac.GlobList
	Binding       = rbac.Binding
	Principal     = rbac.Principal
	Grant         = rbac.Grant
	BindingStore  = rbac.BindingStore
)

const (
	ActionReadRuns      = rbac.ActionReadRuns
	ActionReadSamples   = rbac.ActionReadSamples
	ActionReadAnalysis  = rbac.ActionReadAnalysis
	ActionExport        = rbac.ActionExport
	ActionAdminAudit    = rbac.ActionAdminAudit
	ActionAdminAccess   = rbac.ActionAdminAccess
	ActionAdminSettings = rbac.ActionAdminSettings
	ActionUseAI         = rbac.ActionUseAI
	ActionAdminAI       = rbac.ActionAdminAI

	systemTenant       = rbac.SystemTenant
	settingsCheckEvery = rbac.SettingsCheckEvery
	settingsKeyTimeout = rbac.SettingsKeyTimeout
)

var (
	tenantPattern = rbac.TenantPattern
	providerID    = rbac.ProviderID
)

func LoadPolicy(file string) (*Policy, error)          { return rbac.LoadPolicy(file) }
func ParsePolicy(r io.Reader) (*Policy, error)         { return rbac.ParsePolicy(r) }
func ResolveBindings(b []Binding, p Principal) []Grant { return rbac.ResolveBindings(b, p) }
func RoleSummary(g []Grant) []string                   { return rbac.RoleSummary(g) }
func BindingsPolicy() *Policy                          { return rbac.BindingsPolicy() }
func ValidateBindingsDocument(name string, body []byte) error {
	return rbac.ValidateBindingsDocument(name, body)
}
func NewBindingStore(initial []Binding, filePath string) (*BindingStore, error) {
	return rbac.NewBindingStore(initial, filePath)
}
func NewBindingStoreOn(ctx context.Context, initial []Binding, backend settings.Store) (*BindingStore, error) {
	return rbac.NewBindingStoreOn(ctx, initial, backend)
}

var (
	roleActions = rbac.RoleActions
	validAction = rbac.ValidAction
	lowerAll    = rbac.LowerAll
)

func validateBindings(list []Binding) error { return rbac.ValidateBindings(list) }
