package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	. "github.com/smartystreets/goconvey/convey"
)

func TestNoStore(t *testing.T) {
	Convey("Subject: Disabling caching for a router group", t, func() {
		gin.SetMode(gin.TestMode)

		router := gin.New()
		group := router.Group("/v1")
		group.Use(NoStore())
		group.GET("/ok", func(ctx *gin.Context) {
			ctx.Status(http.StatusOK)
		})
		group.GET("/unauthorized", func(ctx *gin.Context) {
			ctx.AbortWithStatus(http.StatusUnauthorized)
		})
		router.GET("/other", func(ctx *gin.Context) {
			ctx.Status(http.StatusOK)
		})

		get := func(path string) *httptest.ResponseRecorder {
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
			return w
		}

		Convey("When a route in the group succeeds", func() {
			w := get("/v1/ok")

			Convey("Then the response is marked as no-store", func() {
				So(w.Code, ShouldEqual, http.StatusOK)
				So(w.Header().Get("Cache-Control"), ShouldEqual, "no-store")
			})
		})

		Convey("When a route in the group returns an error", func() {
			w := get("/v1/unauthorized")

			Convey("Then the response is marked as no-store", func() {
				So(w.Code, ShouldEqual, http.StatusUnauthorized)
				So(w.Header().Get("Cache-Control"), ShouldEqual, "no-store")
			})
		})

		Convey("When a route outside the group is requested", func() {
			w := get("/other")

			Convey("Then no Cache-Control header is set", func() {
				So(w.Header().Get("Cache-Control"), ShouldBeEmpty)
			})
		})
	})
}
