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

# A single user, by username.
resource "asiakirjat_access_grant" "alice_admins_handbook" {
  user       = "alice"
  project_id = asiakirjat_project.handbook.id
  role       = "admin"
}
