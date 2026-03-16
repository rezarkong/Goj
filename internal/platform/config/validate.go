package config

import (
	"fmt"
	"os"
	"strings"
)

func Validate() error {
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("GIN_MODE")))
	if mode != "release" {
		return nil
	}
	if strings.TrimSpace(os.Getenv("JWT_SECRET")) == "" || strings.TrimSpace(os.Getenv("JWT_SECRET")) == "gin-gorm-oj-key" {
		return fmt.Errorf("JWT_SECRET must be explicitly configured in release mode")
	}
	if strings.TrimSpace(os.Getenv("MYSQL_DSN")) == "" {
		return fmt.Errorf("MYSQL_DSN must be set in release mode")
	}
	if strings.TrimSpace(os.Getenv("REDIS_ADDR")) == "" {
		return fmt.Errorf("REDIS_ADDR must be set in release mode")
	}
	return nil
}
