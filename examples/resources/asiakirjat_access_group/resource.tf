resource "asiakirjat_access_group" "platform" {
  name        = "Platform"
  description = "Platform engineers"
  members = [
    { type = "ldap_group", identifier = "cn=platform,ou=groups,dc=example,dc=com" },
    { type = "user", identifier = "contractor1" },
  ]
}
