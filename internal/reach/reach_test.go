package reach

import (
	"context"
	"errors"
	"sync"
	"testing"
)

func refused(err error) bool { return errors.Is(err, ErrOutside) }

func TestAContextWithoutAReachIsRefusedNothing(t *testing.T) {
	ctx := context.Background()
	AddRepo(ctx, "acme/api")
	AddTenant(ctx, "acme")
	AddAll(ctx)
	for name, err := range map[string]error{"repo": Repo(ctx, "acme/api"), "tenant": Tenant(ctx, "acme"), "part": Part(ctx, "acme"), "all": All(ctx)} {
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAReachStartsEmptyAndGrowsByOneRepository(t *testing.T) {
	ctx, held := Bind(context.Background())
	if !refused(Repo(ctx, "acme/api")) || !refused(Tenant(ctx, "acme")) || !refused(Part(ctx, "acme")) || !refused(All(ctx)) {
		t.Fatal("an empty reach allowed something")
	}
	if held.Refused() != 4 {
		t.Fatalf("refused %d, want 4", held.Refused())
	}
	AddRepo(ctx, " Acme/API ")
	if err := errors.Join(Repo(ctx, "acme/api"), Repo(ctx, "ACME/Api"), Part(ctx, "acme")); err != nil {
		t.Fatal(err)
	}
	if !refused(Repo(ctx, "acme/web")) || !refused(Repo(ctx, "acme")) || !refused(Tenant(ctx, "acme")) || !refused(Part(ctx, "beta")) {
		t.Fatal("one repository opened more than itself")
	}
}

func TestATenantDoesNotOpenItsRepositories(t *testing.T) {
	ctx, _ := Bind(context.Background())
	AddTenant(ctx, "acme")
	if err := errors.Join(Tenant(ctx, "Acme"), Part(ctx, "acme")); err != nil {
		t.Fatal(err)
	}
	if !refused(Repo(ctx, "acme/api")) || !refused(Tenant(ctx, "beta")) || !refused(All(ctx)) {
		t.Fatal("a tenant opened more than its own rows")
	}
}

func TestEverythingIsOneNamedStep(t *testing.T) {
	ctx, held := Bind(context.Background())
	AddAll(ctx)
	if err := errors.Join(Repo(ctx, "acme/api"), Tenant(ctx, "beta"), Part(ctx, "beta"), All(ctx)); err != nil || held.Refused() != 0 {
		t.Fatal(err, held.Refused())
	}
}

func TestADetachedContextKeepsItsReach(t *testing.T) {
	ctx, _ := Bind(context.Background())
	late := context.WithoutCancel(ctx)
	if !refused(Repo(late, "acme/api")) {
		t.Fatal("a detached context lost its reach")
	}
	AddRepo(ctx, "acme/api")
	if err := Repo(late, "acme/api"); err != nil {
		t.Fatal(err)
	}
}

func TestAReachIsSafeForConcurrentUse(t *testing.T) {
	ctx, _ := Bind(context.Background())
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 200 {
				AddRepo(ctx, "acme/api")
				_ = Repo(ctx, "acme/api")
				_ = Part(ctx, "beta")
			}
		})
	}
	wg.Wait()
}
