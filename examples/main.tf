terraform {
  required_providers {
    asiakirjat = {
      source = "registry.terraform.io/qwc-open/asiakirjat"
    }
  }
}

# url and token can also come from ASIAKIRJAT_URL and ASIAKIRJAT_TOKEN.
provider "asiakirjat" {
  url = "https://docs.example.com"
}

resource "asiakirjat_org" "platform" {
  name           = "Platform Team"
  slug           = "platform"
  retention_days = 30
}

resource "asiakirjat_project" "handbook" {
  slug                      = "handbook"
  name                      = "Platform Handbook"
  org_id                    = asiakirjat_org.platform.id
  exposure                  = "authenticated"
  version_keep_pattern      = "^v\\d+\\.\\d+\\.\\d+$"
  version_immutable_pattern = "^v\\d+\\.\\d+\\.\\d+$"
}

resource "asiakirjat_access_group" "platform" {
  name        = "Platform"
  description = "Platform engineers"
  members = [
    { type = "ldap_group", identifier = "cn=platform,ou=groups,dc=example,dc=com" },
    { type = "user", identifier = "contractor1" },
  ]
}

# Everyone in the group may read every project of the organization...
resource "asiakirjat_access_grant" "platform_reads_org" {
  group_id = asiakirjat_access_group.platform.id
  org_id   = asiakirjat_org.platform.id
  role     = "viewer"
}

# ...and edit the handbook.
resource "asiakirjat_access_grant" "platform_edits_handbook" {
  group_id   = asiakirjat_access_group.platform.id
  project_id = asiakirjat_project.handbook.id
  role       = "editor"
}

# A group declared in config.yaml, looked up to grant it access.
data "asiakirjat_access_group" "auditors" {
  name = "Auditors"
}

resource "asiakirjat_access_grant" "auditors_read_handbook" {
  group_id   = data.asiakirjat_access_group.auditors.id
  project_id = asiakirjat_project.handbook.id
  role       = "viewer"
}
