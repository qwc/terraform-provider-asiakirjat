# terraform-provider-asiakirjat

A Terraform / OpenTofu provider for [Asiakirjat](https://git.mmo.to/qwc-open/asiakirjat),
the self-hosted documentation server. It manages an instance's **contents**:
organizations, projects, access groups and grants, through the instance's
management API.

It does not manage:

- **Versions, uploads and pins.** They change at runtime, through CI.
- **Per-project CI robots and tokens.** Each project manages its own.
- **The deployment itself.** The `deploy/terraform` module in the Asiakirjat
  repository does that, and can pass this provider its token.

Requires an Asiakirjat with the management API (issue #198).

## Getting a token

The provider needs a global token with the **manage** scope, belonging to an
instance-administrator robot. The simplest way to get one is to set it on the server:

```sh
openssl rand -hex 32   # the token
```

Then set `ASIAKIRJAT_MANAGEMENT_TOKEN` on the server, e.g. via the deploy
module's `secret_env`. On startup the server makes it the token of a robot
called `management-api`; changing the variable rotates it, unsetting it
revokes it. No one has to sign in to the web UI.

Alternatively, create such a robot and token in **Admin > Robot Users**.

## Provider configuration

```hcl
provider "asiakirjat" {
  url        = "https://docs.example.com"   # or ASIAKIRJAT_URL
  token      = var.asiakirjat_token          # or ASIAKIRJAT_TOKEN
  managed_by = "terraform"                  # default
}
```

`managed_by` is what the web UI shows as managing the objects. Objects
this provider writes are read-only in the web UI.

## Resources

| Resource | |
|---|---|
| `asiakirjat_org` | An organization with retention defaults for its projects. `slug` cannot change. |
| `asiakirjat_project` | A project's settings. Changing `slug` renames it in place. Destroying one that holds versions needs `force_destroy = true`. |
| `asiakirjat_access_group` | A named set of users, LDAP groups and OAuth2 groups. `members` lists the ones Terraform owns; members added in the web UI or by `config.yaml` are left alone and shown in `other_members`. Destroying one that still grants access needs `force_destroy = true`. |
| `asiakirjat_access_grant` | A role (`viewer`, `editor`, `admin`) for a group (`group_id`) or user (`user`) on an organization (`org_id`) or project (`project_id`). Changing the subject or scope replaces the grant. |

Data sources `asiakirjat_org`, `asiakirjat_project` (by `slug`) and
`asiakirjat_access_group` (by `name`) look up existing objects, e.g. a group
declared in `config.yaml`.

See [examples/complete/main.tf](examples/complete/main.tf) for a whole configuration, and [docs/](docs/index.md) for the reference the registry shows, generated with `go generate ./...`.

## Importing what exists

Organizations and projects import by slug, groups by name, grants by ID:

```hcl
import {
  to = asiakirjat_project.handbook
  id = "handbook"
}
```

Grant IDs are listed by `GET /api/manage/grants?project_id=...` on the server.

The first apply after importing marks the object as managed. A grant made in
the web UI is taken over by Terraform at that point.

## Things to know

- **Ownership is shared, not exclusive.** Terraform owns only what it
  writes. A grant or member added in the web UI next to Terraform's stays,
  and does not show as drift. A grant `config.yaml` declares belongs to
  `config.yaml`; declaring the same one here fails with a conflict.
- **Handing back.** An object released in the web UI (or with
  `DELETE /api/manage/.../managed`) shows as drift, and the next apply
  marks it as managed again. To give it up for good, remove it from the
  configuration with a `removed` block.
- **Users must exist** before a grant can name them. LDAP and OAuth2 users
  exist once they have signed in. Granting to a group avoids the problem.

## Releases

Pushing a `v*` tag runs `.forgejo/workflows/release.yml`: GoReleaser builds
zips for Linux, macOS, Windows and FreeBSD (amd64, arm64), writes
`SHA256SUMS`, signs it, and publishes a Forgejo release with the registry
manifest. A tag with a suffix (`v0.1.0-rc1`) becomes a pre-release.

The signing key is a dedicated RSA key (the Terraform registry does not take
ECC keys), stored without a passphrase in the repository secret
`GPG_PRIVATE_KEY`:

```sh
gpg --batch --passphrase '' --quick-gen-key \
  "terraform-provider-asiakirjat releases" rsa4096 sign never
gpg --armor --export-secret-keys <fingerprint>   # -> secret GPG_PRIVATE_KEY (not --export-secret-subkeys)
gpg --armor --export <fingerprint>               # -> public key, for the registry
```

**GitHub and the public registry.** `github.com/qwc/terraform-provider-asiakirjat`
is a push mirror of this repository. With the secret `GH_RELEASE_TOKEN` set
(a fine-grained GitHub token with Contents read/write on the mirror), the
release job waits for the mirror to carry the tag over and then publishes the
same signed files as a GitHub release, which the Terraform registry picks up.
Without the secret that step does nothing.

To try a release without the registry, unpack its zip for your platform into a
filesystem mirror, e.g.
`~/.terraform.d/plugins/registry.terraform.io/qwc-open/asiakirjat/0.1.0/linux_amd64/`.

## Development

```sh
go build ./...
go test ./...

# End-to-end: a real Asiakirjat, driven by OpenTofu (or TF_BIN=terraform).
ASIAKIRJAT_BIN=/path/to/asiakirjat test/e2e.sh
```

To try a local build, point a CLI config at it:

```hcl
# ~/.tofurc or ~/.terraformrc
provider_installation {
  dev_overrides { "registry.terraform.io/qwc-open/asiakirjat" = "/path/to/dir/with/binary" }
  direct {}
}
```

Use the full source address `registry.terraform.io/qwc-open/asiakirjat` in
`required_providers`. OpenTofu otherwise looks for `qwc-open/asiakirjat` in
its own registry and the override does not match.

## License

[Mozilla Public License 2.0](LICENSE).
