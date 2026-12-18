package knightsvisual

import (
	"testing"

	"github.com/metatube-community/metatube-sdk-go/provider/internal/testkit"
)

func TestKnightsVisual_GetMovieInfoByID(t *testing.T) {
	testkit.Test(t, New, []string{"21542", "11308"})
}

func TestKnightsVisual_GetMovieInfoByURL(t *testing.T) {
	testkit.Test(t, New, []string{
		"https://www.knights-visual.com/works/furasupi/nonstop/kv-105/",
		"https://www.knights-visual.com/?p=21542",
	})
}

func TestKnightsVisual_SearchMovie(t *testing.T) {
	testkit.Test(t, New, []string{"kv105", "pwdl013"})
}
