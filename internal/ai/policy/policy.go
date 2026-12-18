package policy

import (
	"context"
	"slices"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ai/provider"
)

// Code names why Decide allowed or denied a turn.
type Code string

// Decision codes.
const (
	CodeOK               Code = "ok"
	CodeForbidden        Code = "forbidden"
	CodeOperatorDisabled Code = "operator_disabled"
	CodeTenantDisabled   Code = "tenant_disabled"
	CodeProvider         Code = "provider_not_allowed"
	CodeModel            Code = "model_not_allowed"
	CodeMeter            Code = "meter_unavailable"
	CodeBudgetUser       Code = "budget_user"
	CodeBudgetTenant     Code = "budget_tenant"
)

// Spend is what a person and their tenant already used on the current UTC day, in micro-USD.
type Spend struct {
	UserMicroUSD   int64
	TenantMicroUSD int64
}

// UsageMeter reads spending; the usage store implements it.
type UsageMeter interface {
	Spent(ctx context.Context, tenant, user string, day time.Time) (Spend, error)
}

// Caller is the verified person a turn runs for; UseAI is the outcome of the `use_ai` RBAC decision for the tenant.
type Caller struct {
	Tenant string
	User   string
	UseAI  bool
}

// Input is everything Decide reads.
type Input struct {
	Operator Operator
	Setting  Setting
	Caller   Caller
	Meter    UsageMeter
	Now      time.Time
}

// Decision says whether a turn may start and under which limits; a zero Decision denies.
type Decision struct {
	Allow         bool
	Code          Code
	Provider      provider.Entry
	Model         string
	Classes       []Class
	Limits        Limits
	Budgets       Budgets
	Spend         Spend
	RetentionDays int
	AuditContent  string
}

// Decide is pure over its input and the meter: it denies on any doubt, and the first failing check names the code.
func Decide(ctx context.Context, in Input) Decision {
	deny := func(c Code) Decision { return Decision{Code: c} }
	op, set := in.Operator, in.Setting.Normalized()
	switch {
	case !in.Caller.UseAI:
		return deny(CodeForbidden)
	case !op.Enabled:
		return deny(CodeOperatorDisabled)
	case !set.Enabled:
		return deny(CodeTenantDisabled)
	}
	prov, ok := op.Provider(set.Provider)
	if !ok {
		return deny(CodeProvider)
	}
	if !slices.Contains(prov.Models, set.Model) {
		return deny(CodeModel)
	}
	budgets := Budgets{
		UserDayMicroUSD:   lower(set.Budgets.UserDayMicroUSD, op.Budgets.UserDayMicroUSD),
		TenantDayMicroUSD: lower(set.Budgets.TenantDayMicroUSD, op.Budgets.TenantDayMicroUSD),
	}
	if in.Meter == nil {
		return deny(CodeMeter)
	}
	spend, err := in.Meter.Spent(ctx, in.Caller.Tenant, in.Caller.User, in.Now.UTC().Truncate(24*time.Hour))
	if err != nil || spend.UserMicroUSD < 0 || spend.TenantMicroUSD < 0 {
		return deny(CodeMeter)
	}
	switch {
	case spend.UserMicroUSD >= budgets.UserDayMicroUSD:
		return deny(CodeBudgetUser)
	case spend.TenantMicroUSD >= budgets.TenantDayMicroUSD:
		return deny(CodeBudgetTenant)
	}
	return Decision{
		Allow: true, Code: CodeOK, Provider: prov, Model: set.Model, Classes: grantedClasses(prov, set),
		Limits: op.Limits, Budgets: budgets, Spend: spend, RetentionDays: set.RetentionDays, AuditContent: set.AuditContent,
	}
}

func lower(tenant, operator int64) int64 {
	if tenant <= 0 || tenant > operator {
		return operator
	}
	return tenant
}

func grantedClasses(p provider.Entry, s Setting) []Class {
	if p.Locality == provider.Private {
		return slices.Clone(AllClasses)
	}
	out := []Class{}
	for _, c := range AllClasses {
		if slices.Contains(s.Classes, c) {
			out = append(out, c)
		}
	}
	return out
}

// Offers reports whether a tool of the given class may be offered to the model; an unknown class never is.
func (d Decision) Offers(c Class) bool {
	return d.Allow && slices.Contains(d.Classes, c)
}

// Offered keeps the tools whose data class the decision allows, in order.
func Offered[T any](d Decision, tools []T, class func(T) Class) []T {
	out := make([]T, 0, len(tools))
	for _, t := range tools {
		if d.Offers(class(t)) {
			out = append(out, t)
		}
	}
	return out
}
