package controllers

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"terralist/internal/server/handlers"
	"terralist/internal/server/models/authority"
	"terralist/internal/server/services"
	"terralist/pkg/auth"
	"terralist/pkg/auth/jwt"
	"terralist/pkg/rbac"
	"terralist/pkg/session/cookie"

	"github.com/gin-gonic/gin"
	. "github.com/smartystreets/goconvey/convey"
)

func TestAuthorityController_CreateOwner(t *testing.T) {
	Convey("Subject: Choosing the owner of a new authority", t, func() {
		gin.SetMode(gin.TestMode)

		mockService := services.NewMockAuthorityService(t)

		enforcer, err := rbac.NewEnforcerFromString("p, test@example.com, authorities, *, acme, allow", "readonly")
		So(err, ShouldBeNil)

		jwtManager, err := jwt.New("test-signing-secret")
		So(err, ShouldBeNil)

		store, err := (&cookie.Creator{}).New(&cookie.Config{Name: "test-session", Secret: "test-secret"})
		So(err, ShouldBeNil)

		controller := &DefaultAuthorityController{
			AuthorityService: mockService,
			ApiKeyService:    services.NewMockApiKeyService(t),
			Authentication:   &handlers.Authentication{JWT: jwtManager, Store: store},
			Authorization:    &handlers.Authorization{Enforcer: enforcer, AuthorityService: mockService},
		}

		router := gin.New()
		api := router.Group("/v1").Group(controller.Paths()[0])
		api.Use(func(ctx *gin.Context) {
			ctx.Set("user", &auth.User{Name: "test-user", Email: "test@example.com"})
		})
		controller.Subscribe(api)

		create := func(body string) *httptest.ResponseRecorder {
			req := httptest.NewRequest(http.MethodPost, "/v1"+controller.Paths()[0]+"/", bytes.NewBufferString(body))
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			return w
		}

		for body, owner := range map[string]string{
			`{"name":"acme"}`: "",
			`{"name":"acme","owner":"test@example.com"}`: "test@example.com",
		} {
			Convey("When the request is "+body, func() {
				mockService.
					On("Create", authority.AuthorityCreateDTO{Name: "acme", Owner: owner}).
					Return(&authority.AuthorityDTO{Name: "acme"}, nil)

				Convey("Then the authority is created", func() {
					So(create(body).Code, ShouldEqual, http.StatusCreated)
				})
			})
		}

		for _, owner := range []string{"admin@example.com", "role:admin"} {
			Convey("When the owner is "+owner, func() {
				w := create(`{"name":"acme","owner":"` + owner + `"}`)

				Convey("Then it should return 403 and create no authority", func() {
					So(w.Code, ShouldEqual, http.StatusForbidden)
					mockService.AssertNotCalled(t, "Create")
				})
			})
		}
	})
}
