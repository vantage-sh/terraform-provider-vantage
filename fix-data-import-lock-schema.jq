# Terraform reserves "provider" as a root resource attribute. The API field
# stays provider; the generated Terraform attribute is cost_provider.
def rename_lock_provider:
  if .properties.provider.type != "string" then
    error("Expected data import lock provider to be a string")
  else
    .properties.provider.description = "The cost provider whose processed months are locked, for example aws or gcp. An account has one lock per provider. This is the API provider field."
    | .properties.cost_provider = .properties.provider
    | del(.properties.provider)
    | .required |= map(if . == "provider" then "cost_provider" else . end)
  end;

if (.components.schemas.DataImportLock | type) != "object"
  or (.components.schemas.createDataImportLock | type) != "object"
then
  error("Data import lock schemas were not found")
else
  .components.schemas.DataImportLock |= rename_lock_provider
  | .components.schemas.createDataImportLock |= rename_lock_provider
end
