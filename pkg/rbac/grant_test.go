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
			policy:    "g, role:team-a, role:lead\ng, role:lead, role:publisher\np, role:publisher, modules, *, acme/*, allow",
			requested: []auth.Policy{allow("modules", "*", "acme/vpc/*")},
			granted:   true,
		},
		{
			name:      "everything through a role restricted by a deny policy",
			policy:    "g, manager, role:lead\np, role:lead, modules, *, *, allow\np, role:lead, modules, *, acme/*, deny",
			requested: []auth.Policy{allow("modules", "get", "*")},
		},
		{
			name:      "everything but what a role is restricted from",
			policy:    "g, manager, role:lead\np, role:lead, modules, *, *, allow\np, role:lead, modules, *, acme/*, deny",
			requested: []auth.Policy{allow("modules", "*", "*"), deny("modules", "*", "acme/*")},
			granted:   true,
		},
		{
			name:      "everything as an admin with a deny policy on another subject",
			policy:    "g, manager, role:admin\np, role:team-a, modules, *, acme/*, deny",
			requested: []auth.Policy{allow("*", "*", "*")},
			granted:   true,
		},
		{
			name:      "permissions held through several subjects",
			policy:    "p, manager, modules, *, acme/*, allow\np, role:team-a, modules, *, beta/*, allow",
			requested: []auth.Policy{allow("modules", "*", "{acme,beta}/*")},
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
		{"same pattern in another case", []string{"acme/*"}, "ACME/*", false},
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

func TestCheckGrant_AuthorityLinkedKeys(t *testing.T) {
	enforcer, err := NewEnforcerFromString("g, owner@example.com, role:admin", "")
	require.NoError(t, err)

	key := auth.User{Email: "owner@example.com", Authority: "acme", AuthorityID: "some-id"}

	tests := []struct {
		name      string
		requested auth.Policy
		granted   bool
	}{
		{"modules of the authority", allow("modules", "*", "acme/*/*"), true},
		{"providers of the authority", allow("providers", "*", "acme/aws"), true},
		{"modules of another authority", allow("modules", "get", "beta/*/*"), false},
		{"modules of an authority with the same prefix", allow("modules", "get", "acme-prod/*"), false},
		{"modules of every authority", allow("modules", "*", "*"), false},
		{"other permissions of the owner", allow("api-keys", "*", "team-a"), true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := enforcer.CheckGrant(key, []auth.Policy{tt.requested})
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
	for current := []string{""}; len(current[0]) <= 4; {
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
				policies = append(policies, deny("modules", "create", object))
			} else {
				policies = append(policies, allow("modules", "create", object))
			}
		}

		return policies
	}

	check := func(enforcer *Enforcer, grantor auth.User) bool {
		requested := randomPolicies()
		if enforcer.CheckGrant(grantor, requested) != nil {
			return false
		}

		for _, object := range objects {
			if EvaluateInline(requested, "modules", "create", object) {
				require.NoError(t, enforcer.Protect(grantor, "modules", "create", object),
					"object %q is allowed by %v, but not to the grantor", object, requested)
			}
		}

		return true
	}

	granted := 0
	for range 300 {
		enforcer, err := NewEnforcerFromString("g, manager, role:lead", "")
		require.NoError(t, err)

		if check(enforcer, auth.User{Name: "apikey:id", InlinePolicies: randomPolicies()}) {
			granted++
		}

		for _, subject := range []string{"manager", "manager@example.com", "role:team-a", "role:lead"} {
			for _, p := range randomPolicies()[:1] {
				_, err := enforcer.enforcer.AddPolicy(subject, p.Resource, p.Action, p.Object, p.Effect)
				require.NoError(t, err)
			}
		}

		if check(enforcer, auth.User{Name: "manager", Email: "manager@example.com", Groups: []string{"team-a"}}) {
			granted++
		}
	}

	assert.NotZero(t, granted)
}
