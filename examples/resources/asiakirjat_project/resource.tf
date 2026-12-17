resource "asiakirjat_project" "handbook" {
  slug                      = "handbook"
  name                      = "Platform Handbook"
  org_id                    = asiakirjat_org.platform.id
  exposure                  = "authenticated"
  version_keep_pattern      = "^v\\d+\\.\\d+\\.\\d+$"
  version_immutable_pattern = "^v\\d+\\.\\d+\\.\\d+$"
}
