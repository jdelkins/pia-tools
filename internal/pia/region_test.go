package pia

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const v7Sample = `{"groups":{"wg":[{"name":"wireguard","ports":[1337]}]},"regions":[
{"id":"al","name":"Albania","country":"AL","auto_region":true,"dns":"albania.pvt.site","port_forward":true,"geo":false,"offline":false,"servers":{
"awg":[{"ip":"192.0.2.3","cn":"Server-1","port":1338}],
"ovpntcp":[{"ip":"192.0.2.2","cn":"Server-1","van":true}],
"wg":[{"ip":"192.0.2.1","cn":"Server-1"}],
"meta":[{"ip":"192.0.2.4","cn":"Server-1"}]}},
{"id":"morocco","name":"Morocco","port_forward":false,"offline":false,"servers":{"meta":[{"ip":"192.0.2.5","cn":"Server-2"}],"awg":[{"ip":"192.0.2.6","cn":"Server-2","port":1338}]}},
{"id":"down","name":"Down","port_forward":true,"offline":true,"servers":{"wg":[{"ip":"192.0.2.7","cn":"Server-3"}]}}
]}
{"signature":"trailing data after the JSON document"}`

func withServerList(t *testing.T, handler http.HandlerFunc) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	old := serverListURL
	serverListURL = server.URL
	t.Cleanup(func() { serverListURL = old })
}

func TestServerListURLIsV7(t *testing.T) {
	if !strings.HasSuffix(serverListURL, "/vpninfo/servers/v7") {
		t.Errorf("serverListURL = %q, want the v7 endpoint", serverListURL)
	}
}

func TestRegionsDecodesV7(t *testing.T) {
	withServerList(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(v7Sample))
	})
	regions, err := Regions()
	if err != nil {
		t.Fatal(err)
	}
	if len(regions) != 3 {
		t.Fatalf("got %d regions, want 3", len(regions))
	}

	al := regions[0]
	if al.Id != "al" || !al.PortForward || al.Offline || !al.HasWg() {
		t.Errorf("unexpected region: %+v", al)
	}
	if wg := al.WgServer(); wg.Ip != "192.0.2.1" || wg.Cn != "Server-1" {
		t.Errorf("WgServer = %+v", wg)
	}
	if meta := al.MetaServer(); meta == nil || meta.Ip != "192.0.2.4" {
		t.Errorf("MetaServer = %+v", meta)
	}

	if morocco := regions[1]; morocco.HasWg() || morocco.WgServer() != nil {
		t.Errorf("region without wg should report no WireGuard server: %+v", morocco)
	}
	if !regions[2].Offline {
		t.Error("offline flag was not decoded")
	}
}

func TestRegionsHTTPError(t *testing.T) {
	withServerList(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusNotFound)
	})
	if _, err := Regions(); err == nil {
		t.Error("expected an error for a non-200 response")
	}
}

func TestFindRegionRejectsUnusableRegions(t *testing.T) {
	withServerList(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(v7Sample))
	})
	for id, want := range map[string]string{
		"down":    "offline",
		"morocco": "WireGuard",
		"nowhere": "Could not find",
	} {
		_, err := FindRegion(id)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("FindRegion(%q) error = %v, want it to contain %q", id, err, want)
		}
	}
}

func TestSetPingTimeSkipsUnusableRegions(t *testing.T) {
	for _, r := range []Region{
		{Offline: true, Servers: map[string][]Server{"wg": {{Ip: "192.0.2.1"}}}},
		{Servers: map[string][]Server{"wg": {}}},
	} {
		r.PingTime = 1
		r.setPingTime()
		if r.PingTime != 0 {
			t.Errorf("PingTime = %v for %+v, want 0", r.PingTime, r)
		}
	}
}
