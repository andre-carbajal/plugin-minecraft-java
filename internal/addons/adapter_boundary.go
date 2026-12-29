package addons

import (
	"github.com/andre-carbajal/plugin-minecraft-java/internal/domain"
	"net/http"
)

// NewAdapterManager creates an addon manager bound to an explicit server and root directory.
func NewAdapterManager(srv *domain.Server, root, curseForgeKey string, client *http.Client) *Manager {
	m := NewManager()
	m.UpdateAdapterContext(srv, root, curseForgeKey)
	if client != nil {
		m.httpClient = client
	}
	return m
}

// UpdateAdapterContext updates the bound server metadata, root directory, and CurseForge API key
// without discarding cached addon and category responses.
func (m *Manager) UpdateAdapterContext(srv *domain.Server, root, curseForgeKey string) {
	m.adapterMu.Lock()
	defer m.adapterMu.Unlock()
	if srv != nil {
		copySrv := *srv
		m.adapterServer = &copySrv
	} else {
		m.adapterServer = nil
	}
	m.adapterRoot = root
	m.adapterCurseForgeKey = curseForgeKey
}
