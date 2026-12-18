//go:build !optional && !experimental

package engine

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestDefaultActorProviderRegistration 驗證無 build tag 時的 actor provider 集合。
func TestDefaultActorProviderRegistration(t *testing.T) {
	assert.Equal(t, []string{"Gfriends"}, actorProviderNames())
}

// TestDefaultMovieProviderRegistration 驗證此 build tag 組合不包含 KnightsVisual movie provider。
func TestDefaultMovieProviderRegistration(t *testing.T) {
	assert.NotContains(t, movieProviderNames(), "KnightsVisual")
}
