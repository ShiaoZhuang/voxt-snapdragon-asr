package settings

import (
	"crypto/sha256"
	"fmt"
	"net/url"
	"os"
	"path"
	"strings"
)

const QGenieID = "qgenie"

// QGenieEndpoint is the exact HTTPS API root. Empty or invalid provisioning disables the service.
func QGenieEndpoint() string {
	raw := strings.TrimRight(strings.TrimSpace(os.Getenv("SNAP_VOXT_QGENIE_URL")), "/")
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
		strings.ContainsAny(raw, "?#%\\") || (u.Path != "" && path.Clean(u.Path) != u.Path) {
		return ""
	}
	return u.String()
}

// QGenieAccount scopes credentials to the complete endpoint, including port and deployment path.
func QGenieAccount() string {
	return fmt.Sprintf("llm.qgenie.%x", sha256.Sum256([]byte(QGenieEndpoint())))
}
