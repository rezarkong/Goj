package test

import (
	"gin_gorm_oj/internal/http/service"
	"testing"
)

func TestBuildSubmitIdempotencyKey(t *testing.T) {
	key := service.BuildSubmitIdempotencyKey("u1", "p1", "abc123")
	if key == "" {
		t.Fatal("expected non-empty key")
	}

	if got := service.BuildSubmitIdempotencyKey("", "p1", "abc123"); got != "" {
		t.Fatalf("expected empty key, got %s", got)
	}
	if got := service.BuildSubmitIdempotencyKey("u1", "", "abc123"); got != "" {
		t.Fatalf("expected empty key, got %s", got)
	}
	if got := service.BuildSubmitIdempotencyKey("u1", "p1", ""); got != "" {
		t.Fatalf("expected empty key, got %s", got)
	}
}
