package rbac

import (
	"errors"
	"fmt"
	"slices"

	"terralist/pkg/auth"

	"github.com/gobwas/glob"
	"github.com/samber/lo"
)

var ErrPolicyNotGrantable = errors.New("policies exceed the permissions of the grantor")

// CheckGrant verifies that a set of inline policies gives no more access than
// the grantor has. It returns an error if any object exists on which the
// policies allow an action the grantor is not authorized to perform.
func (e *Enforcer) CheckGrant(grantor auth.User, policies []auth.Policy) error {
	held, err := e.policiesOf(grantor)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrPolicyNotGrantable, err)
	}

	for _, resource := range Resources {
		for _, action := range Actions {
			exceeds, err := exceedsHeld(
				lo.Map(held, func(subject []auth.Policy, _ int) []auth.Policy {
					return policiesFor(subject, resource, action)
				}),
				boundaryOf(grantor, resource),
				policiesFor(policies, resource, action),
			)
			if err != nil {
				return fmt.Errorf("%w: %s on %s: %w", ErrPolicyNotGrantable, action, resource, err)
			}

			if exceeds {
				return fmt.Errorf("%w: %s on %s", ErrPolicyNotGrantable, action, resource)
			}
		}
	}

	return nil
}

// policiesOf returns the policies a request of the user is evaluated against,
// grouped by subject. Access through any of the subjects is enough.
func (e *Enforcer) policiesOf(user auth.User) ([][]auth.Policy, error) {
	if len(user.InlinePolicies) > 0 {
		return [][]auth.Policy{user.InlinePolicies}, nil
	}

	rules, err := e.enforcer.GetPolicy()
	if err != nil {
		return nil, err
	}

	roles := e.enforcer.GetRoleManager()

	var policies [][]auth.Policy
	for _, subject := range e.withRoles(identitySubjects(user)) {
		var held []auth.Policy
		for _, rule := range rules {
			if len(rule) != 5 {
				return nil, fmt.Errorf("malformed policy %v", rule)
			}

			if linked, err := roles.HasLink(subject, rule[0]); err != nil || !linked {
				continue
			}

			held = append(held, auth.Policy{
				Resource: rule[1],
				Action:   rule[2],
				Object:   rule[3],
				Effect:   rule[4],
			})
		}

		policies = append(policies, held)
	}

	return policies, nil
}

// boundaryOf returns the patterns of the only objects the user can access, or
// nothing if the user is not limited. Users authenticated with an
// authority-linked API key only access the artifacts of that authority.
func boundaryOf(user auth.User, resource string) []string {
	if user.AuthorityID == "" || !slices.Contains([]string{ResourceModules, ResourceProviders}, resource) {
		return nil
	}

	authority := glob.QuoteMeta(user.Authority)

	return []string{authority, authority + "/*"}
}

// policiesFor returns the policies that decide on an action on a resource.
func policiesFor(policies []auth.Policy, resource, action string) []auth.Policy {
	return lo.Filter(policies, func(p auth.Policy, _ int) bool {
		resMatch, _ := globMatch(resource, p.Resource)
		actMatch, _ := globMatch(action, p.Action)

		return resMatch == true && actMatch == true
	})
}

// exceedsHeld reports whether an object exists that is allowed by the requested
// policies, but not by the policies held by any subject within the boundary.
func exceedsHeld(held [][]auth.Policy, boundary []string, requested []auth.Policy) (bool, error) {
	objects := newAutomaton()

	// An invalid pattern matches no object, so it neither allows nor denies
	// anything.
	add := func(policies []auth.Policy, subject int, allow, deny patternSet) {
		for _, p := range policies {
			switch p.Effect {
			case EffectAllow:
				_ = objects.add(p.Object, origin{set: allow, subject: subject})
			case EffectDeny:
				_ = objects.add(p.Object, origin{set: deny, subject: subject})
			}
		}
	}

	add(requested, 0, requestedAllow, requestedDeny)
	for subject, policies := range held {
		add(policies, subject, heldAllow, heldDeny)
	}

	for _, pattern := range boundary {
		if err := objects.add(pattern, origin{set: heldBoundary}); err != nil {
			return false, err
		}
	}

	return objects.search(func(matched []origin) bool {
		if slices.Contains(matched, origin{set: requestedDeny}) {
			return false
		}

		if len(boundary) > 0 && !slices.Contains(matched, origin{set: heldBoundary}) {
			return true
		}

		return !lo.SomeBy(matched, func(o origin) bool {
			return o.set == heldAllow && !slices.Contains(matched, origin{set: heldDeny, subject: o.subject})
		})
	})
}
