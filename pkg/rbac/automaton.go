package rbac

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gobwas/glob/syntax"
	"github.com/gobwas/glob/syntax/ast"
)

var errSearchTooComplex = errors.New("object patterns are too complex to be verified")

// maxSearchSteps bounds the work of a single automaton search, as combining
// patterns can take exponential time.
const maxSearchSteps = 2_000_000

// patternSet tells which side of a comparison a pattern belongs to.
type patternSet int

const (
	heldAllow patternSet = iota
	heldDeny
	requestedAllow
	requestedDeny

	// heldBoundary patterns limit the objects that the held side can access at
	// all.
	heldBoundary
)

// origin tells where a pattern comes from. The subject sets apart the patterns
// of the held side that are evaluated independently.
type origin struct {
	set     patternSet
	subject int
}

// state is a node of an automaton. It is left either for free, or by consuming
// a rune accepted by match.
type state struct {
	origin origin
	accept bool
	match  func(r rune) bool
	next   int
	free   []int
}

// automaton is a non-deterministic finite automaton that runs any number of
// glob patterns side by side, over the same value.
type automaton struct {
	states  []state
	initial []int

	// bounds are the runes at which the outcome of any match may change. All
	// runes from a bound up to the next one are interchangeable, so trying the
	// bounds alone is equivalent to trying every rune.
	bounds []rune

	// marks holds, for each state, the last expansion that visited it.
	marks []int
	mark  int
}

func newAutomaton() *automaton {
	return &automaton{bounds: []rune{0}}
}

// add registers a glob pattern.
func (a *automaton) add(pattern string, from origin) error {
	tree, err := syntax.Parse(pattern)
	if err != nil {
		return err
	}

	end := a.push(state{origin: from, accept: true})

	start, err := a.insert(tree, from, end)
	if err != nil {
		return err
	}

	a.initial = append(a.initial, start)

	return nil
}

func (a *automaton) push(s state) int {
	a.states = append(a.states, s)

	return len(a.states) - 1
}

// insert adds the states that match node and then continue to next, and returns
// the first of them.
func (a *automaton) insert(node *ast.Node, from origin, next int) (int, error) {
	switch value := node.Value.(type) {
	case ast.Text:
		for _, want := range slices.Backward([]rune(value.Text)) {
			a.bounds = append(a.bounds, want, want+1)
			next = a.push(state{origin: from, next: next, match: func(r rune) bool { return r == want }})
		}

		return next, nil

	case ast.List:
		for _, r := range value.Chars {
			a.bounds = append(a.bounds, r, r+1)
		}

		return a.push(state{origin: from, next: next, match: func(r rune) bool {
			return strings.ContainsRune(value.Chars, r) != value.Not
		}}), nil

	case ast.Range:
		a.bounds = append(a.bounds, value.Lo, value.Hi+1)

		return a.push(state{origin: from, next: next, match: func(r rune) bool {
			return (value.Lo <= r && r <= value.Hi) != value.Not
		}}), nil
	}

	switch node.Kind {
	case ast.KindNothing:
		return next, nil

	case ast.KindPattern:
		for _, child := range slices.Backward(node.Children) {
			var err error
			if next, err = a.insert(child, from, next); err != nil {
				return 0, err
			}
		}

		return next, nil

	case ast.KindAnyOf:
		var branches []int
		for _, child := range node.Children {
			branch, err := a.insert(child, from, next)
			if err != nil {
				return 0, err
			}

			branches = append(branches, branch)
		}

		return a.push(state{origin: from, free: branches}), nil

	case ast.KindAny, ast.KindSuper:
		loop := len(a.states)

		return a.push(state{origin: from, next: loop, free: []int{next}, match: matchAny}), nil

	case ast.KindSingle:
		return a.push(state{origin: from, next: next, match: matchAny}), nil

	default:
		return 0, fmt.Errorf("%w: glob element %v", ErrUnsupported, node.Kind)
	}
}

func matchAny(rune) bool {
	return true
}

// matches reports whether any of the patterns matches value.
func (a *automaton) matches(value string) bool {
	current := a.expand(a.initial)
	for _, r := range value {
		current = a.expand(a.step(current, r))
	}

	return slices.ContainsFunc(current, func(id int) bool { return a.states[id].accept })
}

// search reports whether a value exists that matches a requestedAllow pattern,
// and for which the origins of all patterns matching it satisfy found.
func (a *automaton) search(found func(matched []origin) bool) (bool, error) {
	slices.Sort(a.bounds)
	alphabet := slices.DeleteFunc(slices.Compact(a.bounds), func(r rune) bool { return r > utf8.MaxRune })

	steps := 0
	visited := map[string]struct{}{}
	queue := [][]int{a.expand(a.initial)}

	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]

		alive, allowed := false, false
		var matched []origin
		for _, id := range current {
			s := a.states[id]
			requested := s.origin.set == requestedAllow
			alive = alive || requested

			if s.accept {
				allowed = allowed || requested
				matched = append(matched, s.origin)
			}
		}

		if !alive {
			continue
		}

		if allowed && found(matched) {
			return true, nil
		}

		for _, r := range alphabet {
			if steps += len(current); steps > maxSearchSteps {
				return false, errSearchTooComplex
			}

			reached := a.expand(a.step(current, r))
			key := stateKey(reached)
			if _, ok := visited[key]; !ok {
				visited[key] = struct{}{}
				queue = append(queue, reached)
			}
		}
	}

	return false, nil
}

// step returns the states reached from the given ones by consuming r.
func (a *automaton) step(ids []int, r rune) []int {
	reached := make([]int, 0, len(ids))
	for _, id := range ids {
		if s := a.states[id]; s.match != nil && s.match(r) {
			reached = append(reached, s.next)
		}
	}

	return reached
}

// expand returns the given states together with all states reachable from them
// for free, without duplicates.
func (a *automaton) expand(ids []int) []int {
	a.marks = append(a.marks, make([]int, len(a.states)-len(a.marks))...)
	a.mark++

	expanded := make([]int, 0, len(ids)+1)
	visit := func(ids []int) {
		for _, id := range ids {
			if a.marks[id] != a.mark {
				a.marks[id] = a.mark
				expanded = append(expanded, id)
			}
		}
	}

	visit(ids)
	for i := 0; i < len(expanded); i++ {
		visit(a.states[expanded[i]].free)
	}

	return expanded
}

// stateKey returns a string that identifies a set of states.
func stateKey(ids []int) string {
	var key []byte
	for _, id := range slices.Sorted(slices.Values(ids)) {
		key = strconv.AppendInt(key, int64(id), 36)
		key = append(key, ' ')
	}

	return string(key)
}
