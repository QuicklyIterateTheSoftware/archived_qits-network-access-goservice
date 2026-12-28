package api_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"qits.wohlben.eu/qits-network-access-goservice/internal/api"
	"qits.wohlben.eu/qits-network-access-goservice/internal/testkit"
)

// qits-5479: qits-idp enrolls, may repeat itself, and is told the conflicts apart. Nobody else enrolls for
// another person (qits-5483).
func TestOnlyTheIdpEnrollsForOthers(t *testing.T) {
	env := testkit.Start(t, testkit.Options{})
	const owner = "7c1d2e3f-4a5b-4c6d-8e7f-9a0b1c2d3e4f"
	const enrollments = "/network-access/api/enrollments"
	idpSub := "dev-qits-idp-goservice"
	idp := env.Idp.ServiceClientToken(t, "qits-idp-goservice")
	post := func(path, token, body string) (int, api.TunnelDto, api.ErrorBody) {
		t.Helper()
		req, err := http.NewRequest("POST", env.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var tunnel api.TunnelDto
		var refused api.ErrorBody
		if resp.StatusCode < 300 {
			err = json.NewDecoder(resp.Body).Decode(&tunnel)
		} else if resp.StatusCode == http.StatusConflict || resp.StatusCode == http.StatusServiceUnavailable {
			err = json.NewDecoder(resp.Body).Decode(&refused)
		}
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, tunnel, refused
	}
	device := func(name string, key int) string {
		return `{"ownerUserId":"` + owner + `","name":"` + name + `","publicKey":"` + testkit.Key(key) + `","management":"CLIENT"}`
	}
	refused := func(token, body, code string) {
		t.Helper()
		status, _, answer := post(enrollments, token, body)
		if status != http.StatusConflict || answer.Error != code {
			t.Errorf("%d %+v, want 409 %s", status, answer, code)
		}
	}

	if status, _, answer := post(enrollments, idp, device("phone", 1)); status != 503 || answer.Error != "no-edge" {
		t.Fatalf("without an edge: %d %+v", status, answer)
	}
	env.SeedEdge(t)
	status, first, _ := post(enrollments, idp, device("phone", 1))
	if status != http.StatusCreated {
		t.Fatalf("%d", status)
	}
	if status, again, _ := post(enrollments, idp, device("renamed", 1)); status != http.StatusCreated || again.PeerID != first.PeerID || again.TunnelIP != first.TunnelIP {
		t.Fatalf("again: %d %+v, want %+v", status, again, first)
	}
	refused(idp, device("phone", 2), "name-taken")
	refused(idp, strings.Replace(device("phone", 1), owner, "8d2e3f4a-5b6c-4d7e-9f80-a1b2c3d4e5f6", 1), "key-taken")

	// The way qits-idp takes a device away (qits:system may revoke).
	if status, _, _ := post("/network-access/api/peers/"+first.PeerID+"/revoke", idp, ""); status != http.StatusOK {
		t.Fatalf("revoke: %d", status)
	}
	refused(idp, device("phone", 1), "revoked")
	// The name alone is not enough: only the idp's own client enrolls, and nobody on its behalf.
	for what, token := range map[string]string{
		"qits-onboarding, retired": env.Idp.ServiceClientToken(t, "qits-onboarding"),
		"another service":          env.Idp.ServiceClientToken(t, "qits-idp"),
		"another environment":      env.Idp.Mint(t, "test-qits-idp-goservice", []string{api.RoleSystem, "clients/test-qits-idp-goservice"}, nil),
		"without its own role":     env.Idp.Mint(t, idpSub, []string{api.RoleSystem}, nil),
		"on behalf of it":          env.Idp.Mint(t, idpSub, []string{api.RoleSystem, "clients/" + idpSub}, map[string]any{"act": map[string]any{"sub": "someone"}}),
		"an admin":                 env.Idp.Mint(t, "alice", []string{api.RoleAdmin}, nil),
	} {
		if status, _, _ := post(enrollments, token, device("tablet", 9)); status != http.StatusForbidden {
			t.Errorf("%s enrolls: %d", what, status)
		}
	}

	// Nobody hands a device to another owner any more, the idp neither.
	req, err := http.NewRequest("POST", env.URL+enrollments+"/"+first.PeerID+"/owner", strings.NewReader(`{"ownerUserId":"alice"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+idp)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("hand over: %d, want 404", resp.StatusCode)
	}
}
