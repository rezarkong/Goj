//go:build integration

package test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"gin_gorm_oj/internal/domain/models"
	"gin_gorm_oj/internal/http/router"
	"gin_gorm_oj/internal/platform/helper"
)

type integrationEnvelope struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data"`
}

var integrationInitOnce sync.Once

func ensureIntegrationReady(t *testing.T) {
	t.Helper()
	integrationInitOnce.Do(func() {
		if err := models.InitFromEnv(); err != nil {
			t.Fatalf("init dependencies failed: %v", err)
		}
		if err := models.DB.AutoMigrate(
			&models.UserBasic{},
			&models.CategoryBasic{},
			&models.ProblemBasic{},
			&models.ProblemCategory{},
			&models.TestCase{},
			&models.SubmitBasic{},
			&models.OutboxEvent{},
		); err != nil {
			t.Fatalf("auto migrate failed: %v", err)
		}
	})
}

func performIntegrationRequest(r http.Handler, method, target, formBody string) (*httptest.ResponseRecorder, integrationEnvelope) {
	req := httptest.NewRequest(method, target, strings.NewReader(formBody))
	if formBody != "" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	resp := integrationEnvelope{}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	return w, resp
}

func mustDataMap(t *testing.T, data interface{}) map[string]interface{} {
	t.Helper()
	b, err := json.Marshal(data)
	if err != nil {
		t.Fatalf("marshal data failed: %v", err)
	}
	m := map[string]interface{}{}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("unmarshal data map failed: %v", err)
	}
	return m
}

func TestIntegrationProblemAndUserAPIs(t *testing.T) {
	if os.Getenv("RUN_INTEGRATION") != "1" {
		t.Skip("set RUN_INTEGRATION=1 to run integration tests")
	}
	ensureIntegrationReady(t)

	r := router.Router()

	now := time.Now().UnixNano()
	username := fmt.Sprintf("it_user_%d", now)
	email := fmt.Sprintf("it_%d@example.com", now)
	password := "P@ssw0rd123"
	verifyCode := "123456"
	problemID := helper.GenerateUUID()
	problemTitle := fmt.Sprintf("it-problem-%d", now)
	submitID := helper.GenerateUUID()

	t.Cleanup(func() {
		_ = os.RemoveAll(filepath.Join("code", submitID))
		_ = models.DB.Where("problem_id = ?", problemID).Delete(&models.ProblemCategory{}).Error
		_ = models.DB.Where("problem_id = ?", problemID).Delete(&models.TestCase{}).Error
		_ = models.DB.Where("identity = ?", submitID).Delete(&models.SubmitBasic{}).Error
		_ = models.DB.Where("identity = ?", problemID).Delete(&models.ProblemBasic{}).Error
		_ = models.DB.Where("username = ?", username).Delete(&models.UserBasic{}).Error
		_ = models.RDB.Del(context.Background(), "verify:email:"+email).Err()
	})

	if err := models.RDB.Set(context.Background(), "verify:email:"+email, verifyCode, time.Minute).Err(); err != nil {
		t.Fatalf("prepare verify code failed: %v", err)
	}

	registerBody := url.Values{
		"username": {username},
		"password": {password},
		"email":    {email},
		"code":     {verifyCode},
	}.Encode()
	w, registerResp := performIntegrationRequest(r, http.MethodPost, "/user/register", registerBody)
	if w.Code != http.StatusOK || registerResp.Code != 0 {
		t.Fatalf("register failed: status=%d body=%s", w.Code, w.Body.String())
	}
	registerData := mustDataMap(t, registerResp.Data)
	if strings.TrimSpace(fmt.Sprintf("%v", registerData["token"])) == "" {
		t.Fatalf("register token is empty: body=%s", w.Body.String())
	}

	loginBody := url.Values{
		"username": {username},
		"password": {password},
	}.Encode()
	w, loginResp := performIntegrationRequest(r, http.MethodPost, "/user/login", loginBody)
	if w.Code != http.StatusOK || loginResp.Code != 0 {
		t.Fatalf("login failed: status=%d body=%s", w.Code, w.Body.String())
	}
	loginData := mustDataMap(t, loginResp.Data)
	if strings.TrimSpace(fmt.Sprintf("%v", loginData["token"])) == "" {
		t.Fatalf("login token is empty: body=%s", w.Body.String())
	}

	userDetailsURL := "/user/details?username=" + url.QueryEscape(username)
	w, userDetailsResp := performIntegrationRequest(r, http.MethodGet, userDetailsURL, "")
	if w.Code != http.StatusOK || userDetailsResp.Code != 0 {
		t.Fatalf("user details failed: status=%d body=%s", w.Code, w.Body.String())
	}
	userDetailsData := mustDataMap(t, userDetailsResp.Data)
	if _, exists := userDetailsData["email"]; exists {
		t.Fatalf("user details should not expose email: body=%s", w.Body.String())
	}
	if _, exists := userDetailsData["phone"]; exists {
		t.Fatalf("user details should not expose phone: body=%s", w.Body.String())
	}
	if _, exists := userDetailsData["admin"]; exists {
		t.Fatalf("user details should not expose admin: body=%s", w.Body.String())
	}

	problem := &models.ProblemBasic{
		Identity:   problemID,
		Title:      problemTitle,
		Content:    "integration problem content",
		Author:     "integration",
		MaxRuntime: 1000,
		MaxMemory:  65536,
	}
	if err := models.DB.Create(problem).Error; err != nil {
		t.Fatalf("insert problem failed: %v", err)
	}
	testCase := &models.TestCase{
		Identity:        helper.GenerateUUID(),
		ProblemIdentity: problemID,
		Input:           "1 2",
		Output:          "3",
	}
	if err := models.DB.Create(testCase).Error; err != nil {
		t.Fatalf("insert test case failed: %v", err)
	}
	submit := &models.SubmitBasic{
		Identity:        submitID,
		ProblemIdentity: problemID,
		UserIdentity:    fmt.Sprintf("%v", userDetailsData["identity"]),
		Path:            filepath.Join("code", submitID, "main.go"),
		Type:            6,
		Status:          1,
		Time:            12,
		Memory:          1024,
	}
	if err := os.MkdirAll(filepath.Dir(submit.Path), 0o755); err != nil {
		t.Fatalf("create code dir failed: %v", err)
	}
	if err := os.WriteFile(submit.Path, []byte("package main\nfunc main(){}\n"), 0o600); err != nil {
		t.Fatalf("write code file failed: %v", err)
	}
	if err := models.DB.Create(submit).Error; err != nil {
		t.Fatalf("insert submit failed: %v", err)
	}

	listURL := "/problem/list?page=1&size=10&keyword=" + url.QueryEscape(problemTitle)
	w, listResp := performIntegrationRequest(r, http.MethodGet, listURL, "")
	if w.Code != http.StatusOK || listResp.Code != 0 {
		t.Fatalf("problem list failed: status=%d body=%s", w.Code, w.Body.String())
	}
	listData := mustDataMap(t, listResp.Data)
	if fmt.Sprintf("%v", listData["count"]) == "0" {
		t.Fatalf("problem list count should not be zero: body=%s", w.Body.String())
	}

	detailsURL := "/problem/details?identity=" + url.QueryEscape(problemID)
	w, detailsResp := performIntegrationRequest(r, http.MethodGet, detailsURL, "")
	if w.Code != http.StatusOK || detailsResp.Code != 0 {
		t.Fatalf("problem details failed: status=%d body=%s", w.Code, w.Body.String())
	}
	detailsData := mustDataMap(t, detailsResp.Data)
	if fmt.Sprintf("%v", detailsData["identity"]) != problemID {
		t.Fatalf("unexpected problem identity: got=%v want=%s", detailsData["identity"], problemID)
	}
	if _, exists := detailsData["test_cases"]; exists {
		t.Fatalf("problem details should not expose test_cases: body=%s", w.Body.String())
	}

	submitListURL := "/submit/list?user_identity=" + url.QueryEscape(fmt.Sprintf("%v", userDetailsData["identity"]))
	w, submitListResp := performIntegrationRequest(r, http.MethodGet, submitListURL, "")
	if w.Code != http.StatusOK || submitListResp.Code != 0 {
		t.Fatalf("submit list failed: status=%d body=%s", w.Code, w.Body.String())
	}
	submitListData := mustDataMap(t, submitListResp.Data)
	listAny, ok := submitListData["list"].([]interface{})
	if !ok || len(listAny) == 0 {
		t.Fatalf("submit list is empty: body=%s", w.Body.String())
	}
	firstItem, ok := listAny[0].(map[string]interface{})
	if !ok {
		t.Fatalf("submit list item has unexpected type: body=%s", w.Body.String())
	}
	if _, exists := firstItem["path"]; exists {
		t.Fatalf("submit list should not expose path: body=%s", w.Body.String())
	}
	userAny, ok := firstItem["user"].(map[string]interface{})
	if !ok {
		t.Fatalf("submit list user has unexpected type: body=%s", w.Body.String())
	}
	if _, exists := userAny["email"]; exists {
		t.Fatalf("submit list should not expose user email: body=%s", w.Body.String())
	}
	if _, exists := userAny["phone"]; exists {
		t.Fatalf("submit list should not expose user phone: body=%s", w.Body.String())
	}
	if _, exists := userAny["admin"]; exists {
		t.Fatalf("submit list should not expose user admin: body=%s", w.Body.String())
	}

	submitDetailsReq := httptest.NewRequest(http.MethodGet, "/submit/details?identity="+url.QueryEscape(submitID), nil)
	submitDetailsReq.Header.Set("Authorization", "Bearer "+fmt.Sprintf("%v", loginData["token"]))
	w = httptest.NewRecorder()
	r.ServeHTTP(w, submitDetailsReq)
	submitDetailsResp := integrationEnvelope{}
	_ = json.Unmarshal(w.Body.Bytes(), &submitDetailsResp)
	if w.Code != http.StatusOK || submitDetailsResp.Code != 0 {
		t.Fatalf("submit details failed: status=%d body=%s", w.Code, w.Body.String())
	}
	submitDetailsData := mustDataMap(t, submitDetailsResp.Data)
	if _, exists := submitDetailsData["path"]; exists {
		t.Fatalf("submit details should not expose path: body=%s", w.Body.String())
	}

	submitCodeReq := httptest.NewRequest(http.MethodGet, "/submit/code?identity="+url.QueryEscape(submitID), nil)
	submitCodeReq.Header.Set("Authorization", "Bearer "+fmt.Sprintf("%v", loginData["token"]))
	w = httptest.NewRecorder()
	r.ServeHTTP(w, submitCodeReq)
	submitCodeResp := integrationEnvelope{}
	_ = json.Unmarshal(w.Body.Bytes(), &submitCodeResp)
	if w.Code != http.StatusOK || submitCodeResp.Code != 0 {
		t.Fatalf("submit code failed: status=%d body=%s", w.Code, w.Body.String())
	}
	submitCodeData := mustDataMap(t, submitCodeResp.Data)
	if strings.TrimSpace(fmt.Sprintf("%v", submitCodeData["code"])) == "" {
		t.Fatalf("submit code should not be empty: body=%s", w.Body.String())
	}

	if err := models.DB.Model(&models.SubmitBasic{}).Where("identity = ?", submitID).Update("path", "./README.md").Error; err != nil {
		t.Fatalf("update submit path failed: %v", err)
	}
	submitCodeReq = httptest.NewRequest(http.MethodGet, "/submit/code?identity="+url.QueryEscape(submitID), nil)
	submitCodeReq.Header.Set("Authorization", "Bearer "+fmt.Sprintf("%v", loginData["token"]))
	w = httptest.NewRecorder()
	r.ServeHTTP(w, submitCodeReq)
	submitCodeResp = integrationEnvelope{}
	_ = json.Unmarshal(w.Body.Bytes(), &submitCodeResp)
	if w.Code != http.StatusForbidden || submitCodeResp.Code != 10003 {
		t.Fatalf("submit code should reject invalid path: status=%d body=%s", w.Code, w.Body.String())
	}
}
