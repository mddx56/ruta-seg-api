package utils

import "testing"

func TestLikePatternProtectsWildcards(t *testing.T) {
	if got := LikePattern(` 50%_a\b `); got != `%50\%\_a\b%` {
		t.Errorf("patrón incorrecto: %q", got)
	}
}
