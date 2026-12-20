# espresso_snowflake_nitro

Manages Nitro routing for a registered Snowflake account. Use an organization key with admin access. Import by account slug with `terraform import espresso_snowflake_nitro.example acme`. Removing the resource leaves routing unchanged.

```hcl
resource "espresso_snowflake_nitro" "example" {
  account        = "acme"
  enabled        = true
  execution_mode = "proxy"
  notes          = "Enable streaming UNLOAD"
}
```

- `account` (required) is the Espresso account slug and resource ID.
- `enabled` (required) turns routing on or off. Disabling preserves the account's last mode. While disabled, `execution_mode` selects the mode for the next activation.
- `execution_mode` defaults to `proxy` for streaming Parquet UNLOAD with inline credentials. If Snowflake policy restricts inline credentials or UNLOAD, use `proxy_scratch` and complete [COPY wrapper setup](snowflake_nitro_setup.md) first. Reserve `arrow` for demos. Its I/O cannot stream and is roughly 2x slower.
- `notes` (optional) records the reason in settings history.

Applying the wrapper mode synchronizes storage trust. The dashboard checks readiness before enabling or switching modes. Resolve any failed checks before retrying.
