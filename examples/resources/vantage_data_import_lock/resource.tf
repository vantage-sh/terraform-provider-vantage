resource "vantage_data_import_lock" "aws" {
  cost_provider = "aws"
  locked_until  = "2026-09-01"
}
