package test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gin_gorm_oj/internal/platform/helper"
	"gin_gorm_oj/internal/http/response"
	"gin_gorm_oj/internal/http/router"
	"gin_gorm_oj/internal/http/service"
)

func TestCategoryAPIValidation(t *testing.T) {
	t.Run("GetCategoryList invalid page", func(t *testing.T) {
		w, resp := performRequest(http.MethodGet, "?page=0", "", "", service.GetCategoryList)
		if w.Code != http.StatusBadRequest || resp.Code != response.CodeInvalidParam || resp.Message != "invalid page" {
			t.Fatalf("unexpected response: status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("GetCategoryList invalid size", func(t *testing.T) {
		w, resp := performRequest(http.MethodGet, "?size=0", "", "", service.GetCategoryList)
		if w.Code != http.StatusBadRequest || resp.Code != response.CodeInvalidParam || resp.Message != "invalid size" {
			t.Fatalf("unexpected response: status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("CategoryCreate missing name", func(t *testing.T) {
		w, resp := performRequest(http.MethodPost, "", "", "application/x-www-form-urlencoded", service.CategoryCreate)
		if w.Code != http.StatusBadRequest || resp.Code != response.CodeInvalidParam || resp.Message != "name required" {
			t.Fatalf("unexpected response: status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("CategoryUpdate missing required", func(t *testing.T) {
		w, resp := performRequest(http.MethodPut, "", "name=n1", "application/x-www-form-urlencoded", service.CategoryUpdate)
		if w.Code != http.StatusBadRequest || resp.Code != response.CodeInvalidParam || resp.Message != "identity and name are required" {
			t.Fatalf("unexpected response: status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("CategoryDelete missing identity", func(t *testing.T) {
		w, resp := performRequest(http.MethodDelete, "", "", "", service.CategoryDelete)
		if w.Code != http.StatusBadRequest || resp.Code != response.CodeInvalidParam || resp.Message != "identity is required" {
			t.Fatalf("unexpected response: status=%d body=%s", w.Code, w.Body.String())
		}
	})
}

func TestSubmitAPIValidation(t *testing.T) {
	t.Run("GetSubmitList invalid page", func(t *testing.T) {
		w, resp := performRequest(http.MethodGet, "?page=0", "", "", service.GetSubmitList)
		if w.Code != http.StatusBadRequest || resp.Code != response.CodeInvalidParam || resp.Message != "invalid page" {
			t.Fatalf("unexpected response: status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("GetSubmitList invalid size", func(t *testing.T) {
		w, resp := performRequest(http.MethodGet, "?size=0", "", "", service.GetSubmitList)
		if w.Code != http.StatusBadRequest || resp.Code != response.CodeInvalidParam || resp.Message != "invalid size" {
			t.Fatalf("unexpected response: status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("GetSubmitList invalid status", func(t *testing.T) {
		w, resp := performRequest(http.MethodGet, "?status=-1", "", "", service.GetSubmitList)
		if w.Code != http.StatusBadRequest || resp.Code != response.CodeInvalidParam || resp.Message != "invalid status" {
			t.Fatalf("unexpected response: status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("GetSubmitDetails missing identity", func(t *testing.T) {
		w, resp := performRequest(http.MethodGet, "", "", "", service.GetSubmitDetails)
		if w.Code != http.StatusBadRequest || resp.Code != response.CodeInvalidParam || resp.Message != "identity is required" {
			t.Fatalf("unexpected response: status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("GetSubmitDetails missing claim", func(t *testing.T) {
		w, resp := performRequest(http.MethodGet, "?identity=s1", "", "", service.GetSubmitDetails)
		if w.Code != http.StatusUnauthorized || resp.Code != response.CodeUnauthorized || resp.Message != "invalid user claim" {
			t.Fatalf("unexpected response: status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("GetSubmitCode missing identity", func(t *testing.T) {
		claim := &helper.UserClaims{Identity: "u1", Name: "u1", Admin: 0}
		w, resp := performRequest(http.MethodGet, "", "", "", withUserClaim(claim), service.GetSubmitCode)
		if w.Code != http.StatusBadRequest || resp.Code != response.CodeInvalidParam || resp.Message != "identity is required" {
			t.Fatalf("unexpected response: status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("SubmitProblem missing problem_identity", func(t *testing.T) {
		claim := &helper.UserClaims{Identity: "u1", Name: "u1", Admin: 0}
		w, resp := performRequest(
			http.MethodPost,
			"",
			"package main",
			"text/plain; charset=utf-8",
			withUserClaim(claim),
			service.SubmitProblem,
		)
		if w.Code != http.StatusBadRequest || resp.Code != response.CodeInvalidParam || resp.Message != "problem_identity不能为空" {
			t.Fatalf("unexpected response: status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("SubmitProblem empty code", func(t *testing.T) {
		claim := &helper.UserClaims{Identity: "u1", Name: "u1", Admin: 0}
		w, resp := performRequest(
			http.MethodPost,
			"?problem_identity=p1",
			"",
			"text/plain; charset=utf-8",
			withUserClaim(claim),
			service.SubmitProblem,
		)
		if w.Code != http.StatusBadRequest || resp.Code != response.CodeInvalidParam || resp.Message != "读取代码失败" {
			t.Fatalf("unexpected response: status=%d body=%s", w.Code, w.Body.String())
		}
	})
}

func TestSystemAPIValidation(t *testing.T) {
	t.Run("Healthz without dependencies", func(t *testing.T) {
		w, resp := performRequest(http.MethodGet, "", "", "", service.Healthz)
		if w.Code != http.StatusServiceUnavailable || resp.Code != response.CodeInternalError {
			t.Fatalf("unexpected response: status=%d body=%s", w.Code, w.Body.String())
		}
	})
}

func TestRouterProtectedRoutesRequireToken(t *testing.T) {
	r := router.Router()
	cases := []struct {
		method string
		path   string
		body   string
		ct     string
	}{
		{method: http.MethodPost, path: "/submit", body: "package main", ct: "text/plain; charset=utf-8"},
		{method: http.MethodGet, path: "/submit/details?identity=s1"},
		{method: http.MethodGet, path: "/submit/code?identity=s1"},
		{method: http.MethodPut, path: "/user/update?identity=u1", body: "nickname=n1", ct: "application/x-www-form-urlencoded"},
		{method: http.MethodPost, path: "/problem/create", body: "title=t", ct: "application/x-www-form-urlencoded"},
		{method: http.MethodPut, path: "/problem/update", body: "identity=i", ct: "application/x-www-form-urlencoded"},
		{method: http.MethodPost, path: "/category/create", body: "name=n1", ct: "application/x-www-form-urlencoded"},
		{method: http.MethodPut, path: "/category/update?identity=c1", body: "name=n1", ct: "application/x-www-form-urlencoded"},
		{method: http.MethodDelete, path: "/category/delete?identity=c1"},
		{method: http.MethodGet, path: "/metrics/queue"},
		{method: http.MethodGet, path: "/metrics/app"},
		{method: http.MethodGet, path: "/metrics/prometheus"},
	}

	for _, tc := range cases {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		if tc.ct != "" {
			req.Header.Set("Content-Type", tc.ct)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		resp := apiResp{}
		_ = json.Unmarshal(w.Body.Bytes(), &resp)
		if w.Code != http.StatusUnauthorized || resp.Code != response.CodeUnauthorized {
			t.Fatalf("%s %s expected unauthorized, got status=%d body=%s", tc.method, tc.path, w.Code, w.Body.String())
		}
	}
}
