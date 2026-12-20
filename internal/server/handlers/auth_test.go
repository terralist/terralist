package handlers

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"terralist/internal/server/models/authority"
	"terralist/internal/server/services"
	"terralist/pkg/auth"
	"terralist/pkg/rbac"

	. "github.com/smartystreets/goconvey/convey"
)

func TestCanPerform_AuthorityIsolation(t *testing.T) {
	Convey("Subject: Authority isolation for API key authenticated users", t, func() {
		mockAuthorityService := services.NewMockAuthorityService(t)

		// Create an enforcer with empty policy - users will be denied by default
		enforcer, err := rbac.NewEnforcer("", "readonly")
		So(err, ShouldBeNil)

		authorization := &Authorization{
			Enforcer:         enforcer,
			AuthorityService: mockAuthorityService,
		}

		Convey("Given an API key authenticated user (has AuthorityID)", func() {
			apiKeyUser := auth.User{
				Name:        "api-key-user",
				Email:       "user@example.com",
				Authority:   "my-authority",
				AuthorityID: "some-uuid-value",
			}

			Convey("When accessing modules in their own authority", func() {
				object := "my-authority/my-module/aws"

				Convey("And the authority is public", func() {
					mockAuthorityService.On("GetByName", "my-authority").
						Return(&authority.Authority{Name: "my-authority", Public: true}, nil)

					result := authorization.CanPerform(apiKeyUser, rbac.ResourceModules, rbac.ActionGet, object)

					Convey("Then access should be allowed", func() {
						So(result, ShouldBeTrue)
					})
				})
			})

			Convey("When accessing modules in a different authority", func() {
				object := "other-authority/some-module/aws"

				result := authorization.CanPerform(apiKeyUser, rbac.ResourceModules, rbac.ActionGet, object)

				Convey("Then access should be denied", func() {
					So(result, ShouldBeFalse)
				})
			})

			Convey("When accessing modules in a different authority (case insensitive)", func() {
				object := "MY-AUTHORITY/some-module/aws"

				Convey("And the authority is public", func() {
					mockAuthorityService.On("GetByName", "MY-AUTHORITY").
						Return(&authority.Authority{Name: "MY-AUTHORITY", Public: true}, nil)

					result := authorization.CanPerform(apiKeyUser, rbac.ResourceModules, rbac.ActionGet, object)

					Convey("Then access should be allowed (case insensitive match)", func() {
						So(result, ShouldBeTrue)
					})
				})
			})

			Convey("When accessing providers in their own authority", func() {
				object := "my-authority/my-provider"

				Convey("And the authority is public", func() {
					mockAuthorityService.On("GetByName", "my-authority").
						Return(&authority.Authority{Name: "my-authority", Public: true}, nil)

					result := authorization.CanPerform(apiKeyUser, rbac.ResourceProviders, rbac.ActionGet, object)

					Convey("Then access should be allowed", func() {
						So(result, ShouldBeTrue)
					})
				})
			})

			Convey("When accessing providers in a different authority", func() {
				object := "other-authority/some-provider"

				result := authorization.CanPerform(apiKeyUser, rbac.ResourceProviders, rbac.ActionGet, object)

				Convey("Then access should be denied", func() {
					So(result, ShouldBeFalse)
				})
			})

			Convey("When accessing their own authority", func() {
				result := authorization.CanPerform(apiKeyUser, rbac.ResourceAuthorities, rbac.ActionGet, "My-Authority")

				Convey("Then access should be decided by the enforcer (readonly role)", func() {
					So(result, ShouldBeTrue)
				})
			})

			Convey("When accessing a different authority", func() {
				result := authorization.CanPerform(apiKeyUser, rbac.ResourceAuthorities, rbac.ActionGet, "other-authority")

				Convey("Then access should be denied", func() {
					So(result, ShouldBeFalse)
				})
			})
		})

		Convey("Given an API key of an authority owned by an admin", func() {
			adminEnforcer, err := rbac.NewEnforcerFromString("g, admin@example.com, role:admin", "readonly")
			So(err, ShouldBeNil)

			authorization := &Authorization{
				Enforcer:         adminEnforcer,
				AuthorityService: mockAuthorityService,
			}
			apiKeyUser := auth.User{
				Email:       "admin@example.com",
				Authority:   "my-authority",
				AuthorityID: "some-uuid-value",
			}

			Convey("Then the key can manage the authority and its artifacts", func() {
				So(authorization.CanPerform(apiKeyUser, rbac.ResourceAuthorities, rbac.ActionUpdate, "my-authority"), ShouldBeTrue)
				So(authorization.CanPerform(apiKeyUser, rbac.ResourceModules, rbac.ActionCreate, "my-authority/my-module/aws"), ShouldBeTrue)
				So(authorization.CanPerform(apiKeyUser, rbac.ResourceProviders, rbac.ActionCreate, "my-authority/my-provider"), ShouldBeTrue)
			})

			Convey("Then the key has no access to anything else", func() {
				So(authorization.CanPerform(apiKeyUser, rbac.ResourceAuthorities, rbac.ActionCreate, "other-authority"), ShouldBeFalse)
				So(authorization.CanPerform(apiKeyUser, rbac.ResourceModules, rbac.ActionCreate, "other-authority/my-module/aws"), ShouldBeFalse)
				So(authorization.CanPerform(apiKeyUser, rbac.ResourceApiKeys, rbac.ActionCreate, "my-authority"), ShouldBeFalse)
				So(authorization.CanPerform(apiKeyUser, rbac.ResourceSettings, rbac.ActionGet, "page"), ShouldBeFalse)
			})
		})

		Convey("Given a session authenticated user (no AuthorityID)", func() {
			sessionUser := auth.User{
				Name:        "session-user",
				Email:       "session@example.com",
				Authority:   "",
				AuthorityID: "",
			}

			Convey("When accessing modules in any authority", func() {
				object := "any-authority/any-module/aws"

				Convey("And the authority is public", func() {
					mockAuthorityService.On("GetByName", "any-authority").
						Return(&authority.Authority{Name: "any-authority", Public: true}, nil)

					result := authorization.CanPerform(sessionUser, rbac.ResourceModules, rbac.ActionGet, object)

					Convey("Then access should be allowed (no isolation for session users)", func() {
						So(result, ShouldBeTrue)
					})
				})

				Convey("And the authority is private", func() {
					mockAuthorityService.On("GetByName", "any-authority").
						Return(&authority.Authority{Name: "any-authority", Public: false}, nil)

					result := authorization.CanPerform(sessionUser, rbac.ResourceModules, rbac.ActionGet, object)

					Convey("Then access should be allowed by enforcer (readonly role for get)", func() {
						So(result, ShouldBeTrue)
					})
				})
			})
		})

		Convey("Given an anonymous user", func() {
			anonymousUser := auth.User{
				Name: rbac.SubjectAnonymous,
			}

			Convey("When accessing modules in a public authority", func() {
				object := "public-authority/some-module/aws"

				mockAuthorityService.On("GetByName", "public-authority").
					Return(&authority.Authority{Name: "public-authority", Public: true}, nil)

				result := authorization.CanPerform(anonymousUser, rbac.ResourceModules, rbac.ActionGet, object)

				Convey("Then access should be allowed", func() {
					So(result, ShouldBeTrue)
				})
			})

			Convey("When accessing modules in a private authority", func() {
				object := "private-authority/some-module/aws"

				mockAuthorityService.On("GetByName", "private-authority").
					Return(&authority.Authority{Name: "private-authority", Public: false}, nil)

				result := authorization.CanPerform(anonymousUser, rbac.ResourceModules, rbac.ActionGet, object)

				Convey("Then access should be denied (anonymous can't access private)", func() {
					So(result, ShouldBeFalse)
				})
			})
		})
	})
}

func TestCanPerform_InlinePolicies(t *testing.T) {
	Convey("Subject: CanPerform with standalone API key (inline policies)", t, func() {
		mockAuthorityService := services.NewMockAuthorityService(t)

		enforcer, err := rbac.NewEnforcer("", "readonly")
		So(err, ShouldBeNil)

		authorization := &Authorization{
			Enforcer:         enforcer,
			AuthorityService: mockAuthorityService,
		}

		Convey("Given a standalone API key user with module read access", func() {
			user := auth.User{
				Name:  "apikey:some-uuid",
				Email: "creator@example.com",
				InlinePolicies: []auth.Policy{
					{Resource: "modules", Action: "get", Object: "my-authority/*", Effect: "allow"},
				},
			}

			Convey("When accessing modules in the allowed authority", func() {
				mockAuthorityService.On("GetByName", "my-authority").
					Return(&authority.Authority{Name: "my-authority", Public: false}, nil)

				result := authorization.CanPerform(user, rbac.ResourceModules, rbac.ActionGet, "my-authority/my-module/aws")

				Convey("Then access should be allowed", func() {
					So(result, ShouldBeTrue)
				})
			})

			Convey("When accessing modules in a different authority", func() {
				mockAuthorityService.On("GetByName", "other-authority").
					Return(&authority.Authority{Name: "other-authority", Public: false}, nil)

				result := authorization.CanPerform(user, rbac.ResourceModules, rbac.ActionGet, "other-authority/my-module/aws")

				Convey("Then access should be denied by inline policies", func() {
					So(result, ShouldBeFalse)
				})
			})

			Convey("When trying to create a module", func() {
				result := authorization.CanPerform(user, rbac.ResourceModules, rbac.ActionCreate, "my-authority/my-module/aws")

				Convey("Then access should be denied (only get is allowed)", func() {
					So(result, ShouldBeFalse)
				})
			})

			Convey("When accessing api-keys resource", func() {
				result := authorization.CanPerform(user, rbac.ResourceApiKeys, rbac.ActionGet, "*")

				Convey("Then access should be denied (not in inline policies)", func() {
					So(result, ShouldBeFalse)
				})
			})
		})

		Convey("Given a standalone API key user accessing a public authority", func() {
			user := auth.User{
				Name:  "apikey:some-uuid",
				Email: "creator@example.com",
				InlinePolicies: []auth.Policy{
					{Resource: "modules", Action: "get", Object: "my-authority/*", Effect: "allow"},
				},
			}

			Convey("When accessing a public authority not in their policies", func() {
				mockAuthorityService.On("GetByName", "public-authority").
					Return(&authority.Authority{Name: "public-authority", Public: true}, nil)

				result := authorization.CanPerform(user, rbac.ResourceModules, rbac.ActionGet, "public-authority/some-module/aws")

				Convey("Then access should be allowed (public authority bypass)", func() {
					So(result, ShouldBeTrue)
				})
			})
		})
	})
}

func TestCanPerform_EdgeCases(t *testing.T) {
	Convey("Subject: Edge cases for CanPerform authority isolation", t, func() {
		mockAuthorityService := services.NewMockAuthorityService(t)

		enforcer, err := rbac.NewEnforcer("", "readonly")
		So(err, ShouldBeNil)

		authorization := &Authorization{
			Enforcer:         enforcer,
			AuthorityService: mockAuthorityService,
		}

		Convey("Given an API key user", func() {
			apiKeyUser := auth.User{
				Name:        "api-key-user",
				Email:       "user@example.com",
				Authority:   "my-authority",
				AuthorityID: "some-uuid-value",
			}

			Convey("When object is empty", func() {
				object := ""

				// Empty string split produces one empty part, which won't match "my-authority"
				result := authorization.CanPerform(apiKeyUser, rbac.ResourceModules, rbac.ActionGet, object)

				Convey("Then access should be denied (empty namespace doesn't match)", func() {
					So(result, ShouldBeFalse)
				})
			})

			Convey("When object has only namespace (no slash)", func() {
				object := "my-authority"

				mockAuthorityService.On("GetByName", "my-authority").
					Return(&authority.Authority{Name: "my-authority", Public: true}, nil)

				result := authorization.CanPerform(apiKeyUser, rbac.ResourceModules, rbac.ActionGet, object)

				Convey("Then access should be allowed if namespace matches", func() {
					So(result, ShouldBeTrue)
				})
			})

			Convey("When authority service returns an error for public check", func() {
				object := "my-authority/my-module/aws"

				mockAuthorityService.On("GetByName", "my-authority").
					Return(nil, errors.New("database error"))

				result := authorization.CanPerform(apiKeyUser, rbac.ResourceModules, rbac.ActionGet, object)

				Convey("Then it should fall through to enforcer (readonly allows get)", func() {
					So(result, ShouldBeTrue)
				})
			})
		})
	})
}

func TestCanPerform_ApiKeyAuthorityRbacPolicy(t *testing.T) {
	Convey("Subject: API key authority is validated with RBAC policy", t, func() {
		mockAuthorityService := services.NewMockAuthorityService(t)

		policy := `
p, owner@example.com, modules, create, my-authority/*/*, allow
`

		policyPath := filepath.Join(t.TempDir(), "policy.csv")
		err := os.WriteFile(policyPath, []byte(policy), 0600)
		So(err, ShouldBeNil)

		enforcer, err := rbac.NewEnforcer(policyPath, "readonly")
		So(err, ShouldBeNil)

		authorization := &Authorization{
			Enforcer:         enforcer,
			AuthorityService: mockAuthorityService,
		}

		apiKeyUser := auth.User{
			Email:       "owner@example.com",
			Authority:   "my-authority",
			AuthorityID: "authority-id-1",
		}

		Convey("When creating module under the key's authority", func() {
			object := "my-authority/network/aws"

			result := authorization.CanPerform(apiKeyUser, rbac.ResourceModules, rbac.ActionCreate, object)

			Convey("Then access should be allowed by policy", func() {
				So(result, ShouldBeTrue)
			})
		})

		Convey("When creating module under a different authority", func() {
			object := "other-authority/network/aws"

			result := authorization.CanPerform(apiKeyUser, rbac.ResourceModules, rbac.ActionCreate, object)

			Convey("Then access should be denied by authority isolation", func() {
				So(result, ShouldBeFalse)
			})
		})
	})
}
