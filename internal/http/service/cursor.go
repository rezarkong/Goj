package service

import (
	"errors"
	"strconv"
	"strings"
	"time"
)

type listCursor struct {
	CreatedAt time.Time
	Identity  string
}

func parseListCursor(raw string) (*listCursor, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	parts := strings.SplitN(raw, "|", 2)
	if len(parts) != 2 {
		return nil, errors.New("invalid cursor format")
	}
	ms, err := strconv.ParseInt(strings.TrimSpace(parts[0]), 10, 64)
	if err != nil || ms <= 0 {
		return nil, errors.New("invalid cursor timestamp")
	}
	identity := strings.TrimSpace(parts[1])
	if identity == "" {
		return nil, errors.New("invalid cursor identity")
	}
	return &listCursor{
		CreatedAt: time.UnixMilli(ms),
		Identity:  identity,
	}, nil
}

func buildListCursor(createdAt time.Time, identity string) string {
	if createdAt.IsZero() || strings.TrimSpace(identity) == "" {
		return ""
	}
	return strconv.FormatInt(createdAt.UnixMilli(), 10) + "|" + strings.TrimSpace(identity)
}
