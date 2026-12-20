package rbac

import (
	"errors"
	"fmt"

	"terralist/pkg/auth"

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
				policiesFor(held, resource, action),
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

// policiesOf returns all policies a request of the user is evaluated against.
func (e *Enforcer) policiesOf(user auth.User) ([]auth.Policy, error) {
	if len(user.InlinePolicies) > 0 {
		return user.InlinePolicies, nil
	}

	rules, err := e.enforcer.GetPolicy()
	if err != nil {
		return nil, err
	}

	subjects := e.withRoles(identitySubjects(user))
	roles := e.enforcer.GetRoleManager()

	var policies []auth.Policy
	for _, rule := range rules {
		if len(rule) != 5 {
			return nil, fmt.Errorf("malformed policy %v", rule)
		}

		applies := lo.SomeBy(subjects, func(subject string) bool {
			linked, err := roles.HasLink(subject, rule[0])

			return err == nil && linked
		})

		if applies {
			policies = append(policies, auth.Policy{
				Resource: rule[1],
				Action:   rule[2],
				Object:   rule[3],
				Effect:   rule[4],
			})
		}
	}

	return policies, nil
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
// policies, but not by the held ones.
func exceedsHeld(held, requested []auth.Policy) (bool, error) {
	objects := newAutomaton()

	for _, side := range []struct {
		policies    []auth.Policy
		allow, deny patternSet
	}{
		{held, heldAllow, heldDeny},
		{requested, requestedAllow, requestedDeny},
	} {
		for _, p := range side.policies {
			var set patternSet
			switch p.Effect {
			case EffectAllow:
				set = side.allow
			case EffectDeny:
				set = side.deny
			default:
				continue
			}

			// An invalid pattern matches no object, so it neither allows nor
			// denies anything.
			_ = objects.add(p.Object, set)
		}
	}

	return objects.search(func(matched patternSet) bool {
		heldAllows := matched&heldAllow != 0 && matched&heldDeny == 0

		return matched&requestedDeny == 0 && !heldAllows
	})
}
