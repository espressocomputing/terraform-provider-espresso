package provider

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func nitroAccount() *schema.Schema {
	return &schema.Schema{Type: schema.TypeString, Required: true, ForceNew: true, ValidateFunc: validation.StringIsNotEmpty}
}

func nitroResource() *schema.Resource {
	resource := managed([4]operation{applyNitro, readNitro, applyNitro, noop}, map[string]*schema.Schema{
		"account":        nitroAccount(),
		"enabled":        {Type: schema.TypeBool, Required: true},
		"execution_mode": {Type: schema.TypeString, Optional: true, Default: "proxy", ValidateFunc: validation.StringInSlice([]string{"proxy", "proxy_scratch", "arrow"}, false)},
		"notes":          {Type: schema.TypeString, Optional: true},
	})
	resource.Importer = &schema.ResourceImporter{StateContext: schema.ImportStatePassthroughContext}
	return resource
}

type nitroSettings struct {
	Enabled bool   `json:"nitroEnabled"`
	Mode    string `json:"nitroExecutionMode,omitempty"`
}

func applyNitro(ctx context.Context, data *schema.ResourceData, client *apiClient) error {
	account := data.Get("account").(string)
	base := "/api/customers/" + url.PathEscape(account)
	settings := nitroSettings{Enabled: data.Get("enabled").(bool)}
	if settings.Enabled {
		settings.Mode = data.Get("execution_mode").(string)
	}
	// The integration now exists in Snowflake. Sync trust before the read-only activation gate.
	if settings.Mode == "proxy_scratch" {
		var result struct {
			Ready  bool                                           `json:"ready"`
			Checks []struct{ Status, Step, Label, Detail string } `json:"checks"`
		}
		if err := client.do(ctx, http.MethodPost, base+"/nitro/onboarding/setup", map[string]string{"mode": settings.Mode, "format": "checks"}, &result); err != nil {
			return err
		}
		if !result.Ready {
			var issues []string
			for _, c := range result.Checks {
				if c.Status != "pass" && (c.Step != "proxy_activation" || c.Status == "unknown") {
					issues = append(issues, c.Label+": "+c.Detail)
				}
			}
			return fmt.Errorf("Nitro COPY setup incomplete: %s", strings.Join(issues, ", "))
		}
	}
	body := map[string]any{"settings": settings, "notes": data.Get("notes")}
	var saved nitroSettings
	if err := client.do(ctx, http.MethodPut, base+"/settings/account-packer", body, &saved); err != nil {
		return err
	}
	if saved.Enabled != settings.Enabled || (settings.Enabled && saved.Mode != settings.Mode) {
		return errors.New("Espresso did not confirm the requested Nitro settings")
	}
	data.SetId(account)
	return nil
}

func readNitro(ctx context.Context, data *schema.ResourceData, client *apiClient) error {
	var saved nitroSettings
	if err := client.do(ctx, http.MethodGet, "/api/customers/"+url.PathEscape(data.Id())+"/settings/account-packer", nil, &saved); err != nil {
		return err
	}
	if saved.Enabled || data.Get("execution_mode") == "" {
		if err := data.Set("execution_mode", saved.Mode); err != nil {
			return err
		}
	}
	return errors.Join(data.Set("account", data.Id()), data.Set("enabled", saved.Enabled))
}

var nitroSetupFields = []string{"database", "schema_name", "owner_role", "stage_url", "storage_integration", "storage_role_arn", "storage_external_id", "schema_sql", "stage_sql", "wrapper_sql"}

func nitroSetupResource() *schema.Resource {
	fields := map[string]*schema.Schema{"account": nitroAccount()}
	for _, key := range nitroSetupFields {
		fields[key] = &schema.Schema{Type: schema.TypeString, Computed: true, Sensitive: key == "storage_external_id"}
	}
	return &schema.Resource{
		Schema: fields, CreateContext: diagnose(nitroSetup(http.MethodPost)), ReadContext: diagnose(nitroSetup(http.MethodGet)),
		DeleteContext: diagnose(noop), Importer: &schema.ResourceImporter{StateContext: schema.ImportStatePassthroughContext},
	}
}

func nitroSetup(method string) operation {
	return func(ctx context.Context, data *schema.ResourceData, client *apiClient) error {
		account := data.Id()
		if method == http.MethodPost {
			account = data.Get("account").(string)
		}
		var setup map[string]string
		if err := client.do(ctx, method, "/api/customers/"+url.PathEscape(account)+"/nitro/onboarding/storage", nil, &setup); err != nil {
			return err
		}
		if err := data.Set("account", account); err != nil {
			return err
		}
		for _, key := range nitroSetupFields {
			if setup[key] == "" {
				return fmt.Errorf("missing Nitro setup field %s", key)
			}
			if err := data.Set(key, setup[key]); err != nil {
				return err
			}
		}
		data.SetId(account)
		return nil
	}
}
