//go:build optional && !experimental

package engine

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestOptionalActorProviderRegistration 驗證 optional build tag 的 actor provider 集合。
func TestOptionalActorProviderRegistration(t *testing.T) {
	assert.Equal(t, []string{"AV-LEAGUE", "Gfriends", "MinnanoAV"}, actorProviderNames())
}

// TestOptionalMovieProviderRegistration 驗證此 build tag 組合包含 KnightsVisual movie provider。
func TestOptionalMovieProviderRegistration(t *testing.T) {
	assert.Contains(t, movieProviderNames(), "KnightsVisual")
}
