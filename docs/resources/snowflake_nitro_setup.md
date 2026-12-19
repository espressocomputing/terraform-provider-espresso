# espresso_snowflake_nitro_setup

Prepares Espresso's storage role for the narrow COPY wrapper. Skip this resource for inline UNLOAD and Arrow. Use a registered Snowflake account with working Espresso credentials and an organization admin key.

1. Apply the setup resource and outputs below. Run `terraform output -raw schema_sql` and review and execute the resulting SQL in Snowflake. It creates the schema and owner role.
2. Add the integration and ownership grant below. Apply with the Snowflake provider configured for ACCOUNTADMIN. If you already manage this integration, update or import it before applying.
3. Run the SQL from `terraform output -raw stage_sql`, then `terraform output -raw wrapper_sql`. Replace `<QUERY_ROLE>` in the grants for each role that runs Nitro queries.
4. Add [espresso_snowflake_nitro](snowflake_nitro.md) with `execution_mode = "proxy_scratch"` and `enabled = true`. Apply to synchronize trust and verify readiness.

```hcl
resource "espresso_snowflake_nitro_setup" "copy" {
  account = "acme"
}

output "schema_sql" {
  value = espresso_snowflake_nitro_setup.copy.schema_sql
}
output "stage_sql" {
  value = espresso_snowflake_nitro_setup.copy.stage_sql
}
output "wrapper_sql" {
  value = espresso_snowflake_nitro_setup.copy.wrapper_sql
}
```

With `snowflakedb/snowflake` v2, add the following after step 1.

```hcl
locals {
  copy_setup = espresso_snowflake_nitro_setup.copy
}

resource "snowflake_storage_integration_aws" "copy" {
  name                      = local.copy_setup.storage_integration
  enabled                   = true
  storage_provider          = "S3"
  storage_aws_role_arn      = local.copy_setup.storage_role_arn
  storage_aws_external_id   = local.copy_setup.storage_external_id
  storage_allowed_locations = [local.copy_setup.stage_url]
  use_privatelink_endpoint  = "false"
}

resource "snowflake_grant_ownership" "copy" {
  account_role_name   = local.copy_setup.owner_role
  outbound_privileges = "COPY"
  on {
    object_type = "INTEGRATION"
    object_name = snowflake_storage_integration_aws.copy.name
  }
}
```

The required `account` slug is also the resource ID. In addition to the attributes above, `database` and `schema_name` identify the wrapper namespace. Terraform stores the sensitive `storage_external_id` in state. Restrict access to state and saved plans.

Refresh reads the existing configuration. After rotating the external ID, apply the integration change and run the dashboard's Nitro onboarding checks to sync trust. Import with `terraform import espresso_snowflake_nitro_setup.copy acme`. Removing setup from state leaves Espresso's storage role intact. Disable routing before removing Snowflake resources.
