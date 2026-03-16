package test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gin_gorm_oj/internal/platform/helper"
	"gin_gorm_oj/internal/http/response"
	"gin_gorm_oj/internal/http/service"

	"github.com/gin-gonic/gin"
)

type apiResp struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func performRequest(method, target, body, contentType string, handlers ...gin.HandlerFunc) (*httptest.ResponseRecorder, apiResp) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Handle(method, "/test", handlers...)

	req := httptest.NewRequest(method, "/test"+target, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	resp := apiResp{}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	return w, resp
}

func withUserClaim(claim *helper.UserClaims) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set("user", claim)
		c.Next()
	}
}

func TestProblemAPIValidation(t *testing.T) {
	tests := []struct {
		name        string
		method      string
		target      string
		body        string
		contentType string
		handler     gin.HandlerFunc
		httpStatus  int
		code        int
		message     string
	}{
		{
			name:       "GetProblemList invalid page",
			method:     http.MethodGet,
			target:     "?page=0",
			handler:    service.GetProblemList,
			httpStatus: http.StatusBadRequest,
			code:       response.CodeInvalidParam,
			message:    "invalid page",
		},
		{
			name:       "GetProblemList invalid size",
			method:     http.MethodGet,
			target:     "?size=0",
			handler:    service.GetProblemList,
			httpStatus: http.StatusBadRequest,
			code:       response.CodeInvalidParam,
			message:    "invalid size",
		},
		{
			name:       "GetProblemDetails missing identity",
			method:     http.MethodGet,
			target:     "",
			handler:    service.GetProblemDetails,
			httpStatus: http.StatusBadRequest,
			code:       response.CodeInvalidParam,
			message:    "问题id不能为空",
		},
		{
			name:        "ProblemCreate missing required",
			method:      http.MethodPost,
			target:      "",
			body:        "title=t1",
			contentType: "application/x-www-form-urlencoded",
			handler:     service.ProblemCreate,
			httpStatus:  http.StatusBadRequest,
			code:        response.CodeInvalidParam,
			message:     "参数不能为空",
		},
		{
			name:        "ProblemUpdate missing identity",
			method:      http.MethodPut,
			target:      "",
			body:        "title=t1&content=c1&author=a1",
			contentType: "application/x-www-form-urlencoded",
			handler:     service.ProblemUpdate,
			httpStatus:  http.StatusBadRequest,
			code:        response.CodeInvalidParam,
			message:     "identity不能为空",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, resp := performRequest(tt.method, tt.target, tt.body, tt.contentType, tt.handler)
			if w.Code != tt.httpStatus {
				t.Fatalf("http status got=%d want=%d body=%s", w.Code, tt.httpStatus, w.Body.String())
			}
			if resp.Code != tt.code {
				t.Fatalf("response code got=%d want=%d body=%s", resp.Code, tt.code, w.Body.String())
			}
			if resp.Message != tt.message {
				t.Fatalf("message got=%q want=%q", resp.Message, tt.message)
			}
		})
	}
}

func TestUserAPIValidation(t *testing.T) {
	t.Run("GetUserDetails missing username", func(t *testing.T) {
		w, resp := performRequest(http.MethodGet, "", "", "", service.GetUserDetails)
		if w.Code != http.StatusBadRequest || resp.Code != response.CodeInvalidParam || resp.Message != "username不能为空" {
			t.Fatalf("unexpected response: status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("UserLogin missing params", func(t *testing.T) {
		w, resp := performRequest(http.MethodPost, "", "username=u1", "application/x-www-form-urlencoded", service.UserLogin)
		if w.Code != http.StatusBadRequest || resp.Code != response.CodeInvalidParam || resp.Message != "缺失必要参数" {
			t.Fatalf("unexpected response: status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("SendCode missing email", func(t *testing.T) {
		w, resp := performRequest(http.MethodPost, "", "", "application/x-www-form-urlencoded", service.SendCode)
		if w.Code != http.StatusBadRequest || resp.Code != response.CodeInvalidParam || resp.Message != "未输入email" {
			t.Fatalf("unexpected response: status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("UserRegister missing required", func(t *testing.T) {
		w, resp := performRequest(http.MethodPost, "", "username=u1&password=p1", "application/x-www-form-urlencoded", service.UserRegister)
		if w.Code != http.StatusBadRequest || resp.Code != response.CodeInvalidParam || resp.Message != "未填写必填项" {
			t.Fatalf("unexpected response: status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("GetRankList invalid page", func(t *testing.T) {
		w, resp := performRequest(http.MethodGet, "?page=0", "", "", service.GetRankList)
		if w.Code != http.StatusBadRequest || resp.Code != response.CodeInvalidParam || resp.Message != "invalid page" {
			t.Fatalf("unexpected response: status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("GetRankList invalid size", func(t *testing.T) {
		w, resp := performRequest(http.MethodGet, "?size=0", "", "", service.GetRankList)
		if w.Code != http.StatusBadRequest || resp.Code != response.CodeInvalidParam || resp.Message != "invalid size" {
			t.Fatalf("unexpected response: status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("UserUpdate missing claim", func(t *testing.T) {
		w, resp := performRequest(http.MethodPut, "", "nickname=n1", "application/x-www-form-urlencoded", service.UserUpdate)
		if w.Code != http.StatusUnauthorized || resp.Code != response.CodeUnauthorized || resp.Message != "missing user claim" {
			t.Fatalf("unexpected response: status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("UserUpdate forbidden", func(t *testing.T) {
		claim := &helper.UserClaims{Identity: "user-a", Name: "u", Admin: 0}
		w, resp := performRequest(
			http.MethodPut,
			"?identity=user-b",
			"nickname=n1",
			"application/x-www-form-urlencoded",
			withUserClaim(claim),
			service.UserUpdate,
		)
		if w.Code != http.StatusForbidden || resp.Code != response.CodeForbidden || resp.Message != "forbidden" {
			t.Fatalf("unexpected response: status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("UserUpdate no fields", func(t *testing.T) {
		claim := &helper.UserClaims{Identity: "user-a", Name: "u", Admin: 0}
		w, resp := performRequest(
			http.MethodPut,
			"?identity=user-a",
			"",
			"application/x-www-form-urlencoded",
			withUserClaim(claim),
			service.UserUpdate,
		)
		if w.Code != http.StatusBadRequest || resp.Code != response.CodeInvalidParam || resp.Message != "no fields to update" {
			t.Fatalf("unexpected response: status=%d body=%s", w.Code, w.Body.String())
		}
	})
}
