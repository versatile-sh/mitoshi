// Package builtin registers the provider kinds that ship with Mitoshi.
package builtin

import (
	"sync"

	"github.com/versatile-sh/mitoshi/internal/ai/provider/anthropic"
	"github.com/versatile-sh/mitoshi/internal/ai/provider/fake"
	"github.com/versatile-sh/mitoshi/internal/ai/provider/openaicompat"
)

var once sync.Once

// Register adds anthropic, openai_compat and fake to the registry; it is safe to call more than once.
func Register() {
	once.Do(func() {
		anthropic.Register()
		openaicompat.Register()
		fake.Register()
	})
}
