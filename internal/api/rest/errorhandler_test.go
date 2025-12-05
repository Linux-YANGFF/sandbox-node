package rest

import (
    "net/http"
    "net/http/httptest"
    "testing"

    "github.com/gin-gonic/gin"
    perr "github.com/privcalc/sandbox-node/pkg/errors"
)

func TestErrorHandler_InvalidArgument(t *testing.T) {
    gin.SetMode(gin.TestMode)
    r := gin.New()
    r.Use(ErrorHandler())
    r.GET("/invalid", func(c *gin.Context) {
        c.Error(perr.InvalidArgument("bad request"))
    })

    w := httptest.NewRecorder()
    req, _ := http.NewRequest(http.MethodGet, "/invalid", nil)
    r.ServeHTTP(w, req)

    if w.Code != http.StatusBadRequest {
        t.Fatalf("expected status 400, got %d", w.Code)
    }
}

func TestErrorHandler_NotFound(t *testing.T) {
    gin.SetMode(gin.TestMode)
    r := gin.New()
    r.Use(ErrorHandler())
    r.GET("/notfound", func(c *gin.Context) {
        c.Error(perr.NotFound("resource not found"))
    })

    w := httptest.NewRecorder()
    req, _ := http.NewRequest(http.MethodGet, "/notfound", nil)
    r.ServeHTTP(w, req)

    if w.Code != http.StatusNotFound {
        t.Fatalf("expected status 404, got %d", w.Code)
    }
}

func TestErrorHandler_InternalWrap(t *testing.T) {
    gin.SetMode(gin.TestMode)
    r := gin.New()
    r.Use(ErrorHandler())
    r.GET("/internal", func(c *gin.Context) {
        c.Error(perr.Wrap(assertionFailed(), perr.CodeInternal, "internal server error"))
    })

    w := httptest.NewRecorder()
    req, _ := http.NewRequest(http.MethodGet, "/internal", nil)
    r.ServeHTTP(w, req)

    if w.Code != http.StatusInternalServerError {
        t.Fatalf("expected status 500, got %d", w.Code)
    }
}

func assertionFailed() error { return assertErr{}
}

type assertErr struct{}

func (assertErr) Error() string { return "assertion failed" }
