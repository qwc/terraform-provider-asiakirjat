# A group declared in config.yaml, looked up to grant it access.
data "asiakirjat_access_group" "auditors" {
  name = "Auditors"
}

resource "asiakirjat_access_grant" "auditors_read_handbook" {
  group_id   = data.asiakirjat_access_group.auditors.id
  project_id = asiakirjat_project.handbook.id
  role       = "viewer"
}
