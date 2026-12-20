package rbac

import (
	"math/rand"
	"strings"
	"testing"

	"terralist/pkg/auth"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func allow(resource, action, object string) auth.Policy {
	return auth.Policy{Resource: resource, Action: action, Object: object, Effect: EffectAllow}
}

func deny(resource, action, object string) auth.Policy {
	return auth.Policy{Resource: resource, Action: action, Object: object, Effect: EffectDeny}
}

func TestCheckGrant_ServerPolicies(t *testing.T) {
	manager := auth.User{Name: "manager", Email: "manager@example.com", Groups: []string{"team-a"}}

	tests := []struct {
		name      string
		policy    string
		requested []auth.Policy
		granted   bool
	}{
		{
			name:      "wildcard policy from a scoped key manager",
			policy:    "p, manager, api-keys, *, team-a, allow",
			requested: []auth.Policy{allow("*", "*", "*")},
		},
		{
			name:      "key management in another scope",
			policy:    "p, manager, api-keys, *, team-a, allow",
			requested: []auth.Policy{allow("api-keys", "*", "team-b")},
		},
		{
			name:      "key management in the managed scope",
			policy:    "p, manager, api-keys, *, team-a, allow",
			requested: []auth.Policy{allow("api-keys", "*", "team-a")},
			granted:   true,
		},
		{
			name:      "all actions when only some are held",
			policy:    "p, manager, modules, create, acme/*, allow",
			requested: []auth.Policy{allow("modules", "*", "acme/vpc/aws")},
		},
		{
			name:      "permissions of the default role",
			requested: []auth.Policy{allow("modules", "get", "*"), allow("providers", "get", "acme/*")},
			granted:   true,
		},
		{
			name:      "permissions of the default role when another role is assigned",
			policy:    "g, manager, role:publisher\np, role:publisher, modules, create, acme/*, allow",
			requested: []auth.Policy{allow("modules", "get", "*")},
		},
		{
			name:      "everything as an admin",
			policy:    "g, manager@example.com, role:admin",
			requested: []auth.Policy{allow("*", "*", "*")},
			granted:   true,
		},
		{
			name:      "permissions of an inherited role",
			policy:    "g, group:team-a, role:lead\ng, role:lead, role:publisher\np, role:publisher, modules, *, acme/*, allow",
			requested: []auth.Policy{allow("modules", "*", "acme/vpc/*")},
			granted:   true,
		},
		{
			name:      "everything as an admin restricted through a group",
			policy:    "g, manager, role:admin\np, group:team-a, modules, *, acme/*, deny",
			requested: []auth.Policy{allow("modules", "get", "*")},
		},
		{
			name:      "everything but what an admin is restricted from",
			policy:    "g, manager, role:admin\np, group:team-a, modules, *, acme/*, deny",
			requested: []auth.Policy{allow("*", "*", "*"), deny("modules", "*", "acme/*")},
			granted:   true,
		},
		{
			name:      "permissions of another user",
			policy:    "p, someone, modules, *, *, allow",
			requested: []auth.Policy{allow("modules", "create", "acme/vpc/aws")},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			enforcer, err := NewEnforcerFromString(tt.policy+"\n# end", "readonly")
			require.NoError(t, err)

			err = enforcer.CheckGrant(manager, tt.requested)
			if tt.granted {
				assert.NoError(t, err)
			} else {
				assert.ErrorIs(t, err, ErrPolicyNotGrantable)
			}
		})
	}
}

func TestCheckGrant_Objects(t *testing.T) {
	tests := []struct {
		name      string
		held      []string
		requested string
		granted   bool
	}{
		{"same pattern", []string{"acme/*/*"}, "acme/*/*", true},
		{"same pattern in another case", []string{"acme/*"}, "ACME/*", true},
		{"single object", []string{"acme/*/*"}, "acme/vpc/aws", true},
		{"narrower pattern", []string{"acme/*"}, "acme/*/aws", true},
		{"wider pattern", []string{"acme/*/aws"}, "acme/*", false},
		{"pattern matched as text only", []string{"acme/?"}, "acme/*", false},
		{"class matched as text only", []string{"*b*"}, "[a-b]x", false},
		{"overlapping pattern", []string{"acme/*"}, "*/aws", false},
		{"alternatives covered by several policies", []string{"acme/*", "beta/*"}, "{acme,beta}/*", true},
		{"alternative not covered", []string{"acme/*", "beta/*"}, "{acme,gamma}/*", false},
		{"alternatives held", []string{"{acme,beta-*}/*"}, "beta-1/aws", true},
		{"class within a wildcard", []string{"team-?"}, "team-[a-c]", true},
		{"negated class wider than a class", []string{"team-[a-c]"}, "team-[!d]", false},
		{"escaped wildcard", []string{"acme/*"}, `acme/\*`, true},
		{"unescaped wildcard", []string{`acme/\*`}, "acme/*", false},
		{"invalid pattern held", []string{"[*"}, "acme", false},
		{"nothing held", nil, "acme", false},
	}

	enforcer, err := NewEnforcer("", "")
	require.NoError(t, err)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Keys with no policies are evaluated as their creator, so an
			// unrelated policy stands for a key that holds nothing.
			grantor := auth.User{Name: "apikey:id", InlinePolicies: []auth.Policy{allow("settings", "get", "page")}}
			for _, object := range tt.held {
				grantor.InlinePolicies = append(grantor.InlinePolicies, allow("modules", "get", object))
			}

			err := enforcer.CheckGrant(grantor, []auth.Policy{allow("modules", "get", tt.requested)})
			if tt.granted {
				assert.NoError(t, err)
			} else {
				assert.ErrorIs(t, err, ErrPolicyNotGrantable)
			}
		})
	}
}

func TestCheckGrant_RejectsPatternsTooComplexToVerify(t *testing.T) {
	enforcer, err := NewEnforcer("", "")
	require.NoError(t, err)

	policies := []auth.Policy{allow("modules", "get", "*a"+strings.Repeat("?", 40))}

	err = enforcer.CheckGrant(auth.User{Name: "apikey:id", InlinePolicies: policies}, policies)
	assert.ErrorIs(t, err, ErrPolicyNotGrantable)
	assert.ErrorIs(t, err, errSearchTooComplex)
}

// Every set of policies that can be granted must allow no object that the
// grantor is not allowed, as decided when requests are evaluated.
func TestCheckGrant_AgreesWithEvaluation(t *testing.T) {
	var objects []string
	for current := []string{""}; len(current[0]) <= 5; {
		objects = append(objects, current...)

		var longer []string
		for _, object := range current {
			for _, r := range []string{"a", "b", "/"} {
				longer = append(longer, object+r)
			}
		}
		current = longer
	}

	random := rand.New(rand.NewSource(1))
	elements := []string{"a", "b", "/", "*", "*", "?", "[ab]", "[!a]", "[a-b]", "{a,b/}", "{a*,b}", "{*/,?}"}
	randomPolicies := func() []auth.Policy {
		var policies []auth.Policy
		for range 1 + random.Intn(3) {
			object := ""
			for range 1 + random.Intn(4) {
				object += elements[random.Intn(len(elements))]
			}

			if random.Intn(4) == 0 {
				policies = append(policies, deny("modules", "get", object))
			} else {
				policies = append(policies, allow("modules", "get", object))
			}
		}

		return policies
	}

	enforcer, err := NewEnforcer("", "")
	require.NoError(t, err)

	granted := 0
	for range 500 {
		held, requested := randomPolicies(), randomPolicies()
		if enforcer.CheckGrant(auth.User{Name: "apikey:id", InlinePolicies: held}, requested) != nil {
			continue
		}

		granted++
		for _, object := range objects {
			if EvaluateInline(requested, "modules", "get", object) {
				require.True(t, EvaluateInline(held, "modules", "get", object),
					"object %q is allowed by %v, but not by %v", object, requested, held)
			}
		}
	}

	assert.NotZero(t, granted)
}
