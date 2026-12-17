resource "asiakirjat_org" "platform" {
  name                 = "Platform Team"
  slug                 = "platform"
  retention_days       = 30
  version_keep_pattern = "^v\\d+\\.\\d+\\.\\d+$"
}
