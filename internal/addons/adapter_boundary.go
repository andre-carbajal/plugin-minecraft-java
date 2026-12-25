package addons

import (
	"github.com/andre-carbajal/plugin-minecraft-java/internal/domain"
	"net/http"
)

// NewAdapterManager creates an addon manager bound to an explicit server and root directory.
func NewAdapterManager(srv *domain.Server, root, curseForgeKey string, client *http.Client) *Manager {
	m := NewManager()
	m.adapterServer = srv
	m.adapterRoot = root
	m.adapterCurseForgeKey = curseForgeKey
	if client != nil {
		m.httpClient = client
	}
	return m
}
