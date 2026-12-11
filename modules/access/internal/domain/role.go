package domain

import (
	"strings"
	"time"
)

const (
	RoleAdmin = "admin"
	RoleUser  = "user"
)

type RoleInfo struct {
	Name      string
	Version   int64
	UpdatedAt time.Time
}

func NormalizeRole(raw string) string {
	role := strings.ToLower(strings.TrimSpace(raw))
	switch role {
	case RoleAdmin, RoleUser:
		return role
	default:
		return ""
	}
}
