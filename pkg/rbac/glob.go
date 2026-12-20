package rbac

import (
	"github.com/rs/zerolog/log"
)

// globMatch is a custom function for Casbin to support glob pattern matching.
func globMatch(args ...any) (any, error) {
	if len(args) < 2 {
		return false, nil
	}

	val, ok := args[0].(string)
	if !ok {
		return false, nil
	}

	pattern, ok := args[1].(string)
	if !ok {
		return false, nil
	}

	// Requests are matched by the same automaton that CheckGrant compares
	// policies with, so that both agree on what a pattern matches.
	matcher := newAutomaton()
	if err := matcher.add(pattern, origin{}); err != nil {
		log.Warn().Err(err).Str("pattern", pattern).Msg("failed to compile glob pattern")
		return false, nil
	}

	return matcher.matches(val), nil
}
