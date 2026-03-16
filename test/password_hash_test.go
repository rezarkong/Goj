package test

import (
	"gin_gorm_oj/internal/platform/helper"
	"testing"
)

func TestPasswordHashAndCompare(t *testing.T) {
	raw := "P@ssw0rd123"
	hash, err := helper.HashPassword(raw)
	if err != nil {
		t.Fatalf("hash password failed: %v", err)
	}
	if !helper.ComparePassword(hash, raw) {
		t.Fatal("compare password should pass for bcrypt hash")
	}
	if helper.ComparePassword(hash, "wrong") {
		t.Fatal("compare password should fail for wrong password")
	}
}

func TestComparePasswordWithLegacyMD5(t *testing.T) {
	raw := "legacy-pass"
	md5 := helper.GetMd5(raw)
	if !helper.ComparePassword(md5, raw) {
		t.Fatal("legacy md5 compare should pass")
	}
}
