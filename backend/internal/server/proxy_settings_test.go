package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"go.uber.org/zap"
)

type proxyModeController struct{ value config.ProxyConfig }

func (p *proxyModeController) Proxy() config.ProxyConfig               { return p.value }
func (p *proxyModeController) SetProxy(value config.ProxyConfig) error { p.value = value; return nil }

func TestProxySettingsModeContract(t *testing.T) {
	ctl := &proxyModeController{}
	routes := NewHandler(Deps{ProxyCtl: ctl, Logger: zap.NewNop(), Store: newImportTestStore(t, t.TempDir())}).Routes()
	for _, tc := range []struct {
		body, mode string
		status     int
	}{
		{`{"proxy":{"mode":"system","enabled":true}}`, "system", 200},
		{`{"proxy":{"mode":"manual","url":"http://127.0.0.1:7897","enabled":true}}`, "manual", 200},
		{`{"proxy":{"mode":"direct","enabled":true}}`, "direct", 200},
		{`{"proxy":{"enabled":true,"url":"http://127.0.0.1:7890"}}`, "manual", 200},
		{`{"proxy":{"mode":"bad","enabled":false}}`, "", 400},
		{`{"proxy":{"mode":"manual","enabled":true}}`, "", 400},
	} {
		before := ctl.value
		r := httptest.NewRequest("PATCH", "http://127.0.0.1:8081/api/settings", strings.NewReader(tc.body))
		r.RemoteAddr = "127.0.0.1:12345"
		w := httptest.NewRecorder()
		routes.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Fatalf("%s: %d %s", tc.body, w.Code, w.Body.String())
		}
		if tc.status != http.StatusOK {
			if ctl.value != before {
				t.Fatal("invalid mode modified settings")
			}
			continue
		}
		var dto contracts.SettingsDTO
		if err := json.Unmarshal(w.Body.Bytes(), &dto); err != nil {
			t.Fatal(err)
		}
		if dto.Proxy.Mode != tc.mode || ctl.value.Mode != tc.mode {
			t.Fatalf("mode not persisted/returned: %+v %+v", dto.Proxy, ctl.value)
		}
	}
}
