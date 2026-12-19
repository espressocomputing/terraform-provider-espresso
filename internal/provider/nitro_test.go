package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestNitroRouting(t *testing.T) {
	ready := false
	var writes, checks int
	saved := nitroSettings{Mode: "proxy"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "POST /api/customers/acme/nitro/onboarding/setup":
			checks++
			var req map[string]string
			json.NewDecoder(r.Body).Decode(&req)
			if req["mode"] != "proxy_scratch" || req["format"] != "checks" {
				t.Errorf("unexpected check %v", req)
			}
			json.NewEncoder(w).Encode(map[string]bool{"ready": ready})
		case "PUT /api/customers/acme/settings/account-packer":
			writes++
			var body struct {
				Settings map[string]any
				Notes    string
			}
			json.NewDecoder(r.Body).Decode(&body)
			if body.Notes != "terraform" || r.Header.Get("X-Espresso-Client") != "terraform" {
				t.Error("missing audit attribution")
			}
			saved.Enabled = body.Settings["nitroEnabled"].(bool)
			if saved.Enabled {
				saved.Mode = body.Settings["nitroExecutionMode"].(string)
			} else if len(body.Settings) != 1 {
				t.Errorf("disable changed other settings: %v", body.Settings)
			}
			json.NewEncoder(w).Encode(saved)
		case "GET /api/customers/acme/settings/account-packer":
			json.NewEncoder(w).Encode(saved)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()
	ctx := context.Background()
	client := &apiClient{server.URL, "test"}
	res := New().ResourcesMap["espresso_snowflake_nitro"]
	data := schema.TestResourceDataRaw(t, res.Schema, map[string]any{"account": "acme", "enabled": true, "execution_mode": "proxy_scratch", "notes": "terraform"})
	if !res.CreateContext(ctx, data, client).HasError() || writes != 0 {
		t.Fatal("unready setup applied")
	}
	ready = true
	if d := res.CreateContext(ctx, data, client); d.HasError() || saved.Mode != "proxy_scratch" || data.Id() != "acme" {
		t.Fatalf("activation: %v %+v", d, saved)
	}
	saved.Mode = "arrow"
	if d := res.ReadContext(ctx, data, client); d.HasError() || data.Get("execution_mode") != "arrow" {
		t.Fatalf("drift: %v", d)
	}
	data.Set("enabled", false)
	if d := res.UpdateContext(ctx, data, client); d.HasError() || saved.Enabled || checks != 2 || writes != 2 {
		t.Fatalf("disable: %v", d)
	}
	if d := res.DeleteContext(ctx, data, client); d.HasError() || writes != 2 {
		t.Fatalf("unexpected delete: %v", d)
	}
}

func TestNitroSetup(t *testing.T) {
	var methods []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		methods = append(methods, r.Method)
		if r.URL.Path != "/api/customers/acme/nitro/onboarding/storage" {
			t.Errorf("unexpected %s", r.URL)
		}
		response := map[string]string{}
		for _, key := range nitroSetupFields {
			response[key] = key
		}
		response["storage_external_id"] = r.Method
		json.NewEncoder(w).Encode(response)
	}))
	defer server.Close()
	ctx := context.Background()
	client := &apiClient{server.URL, "test"}
	res := New().ResourcesMap["espresso_snowflake_nitro_setup"]
	if !res.Schema["storage_external_id"].Sensitive {
		t.Fatal("external ID must be sensitive")
	}
	data := schema.TestResourceDataRaw(t, res.Schema, map[string]any{"account": "acme"})
	if d := res.CreateContext(ctx, data, client); d.HasError() || data.Get("storage_external_id") != "POST" {
		t.Fatalf("setup: %v", d)
	}
	if d := res.ReadContext(ctx, data, client); d.HasError() || data.Get("storage_external_id") != "GET" {
		t.Fatalf("refresh: %v", d)
	}
	if d := res.DeleteContext(ctx, data, client); d.HasError() || len(methods) != 2 {
		t.Fatalf("unexpected delete: %v", d)
	}
}
