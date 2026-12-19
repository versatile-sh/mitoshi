package server

import (
	"regexp"
	"time"
)

var tenantPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}$`)

const systemTenant = "_system"

var providerID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

const settingsCheckEvery = 30 * time.Second

const settingsKeyTimeout = 10 * time.Second
