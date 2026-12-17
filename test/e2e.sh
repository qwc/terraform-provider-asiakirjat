#!/usr/bin/env bash
# End-to-end test: a real Asiakirjat, started from environment variables
# alone, managed through this provider by OpenTofu (or Terraform).
#
#   ASIAKIRJAT_BIN=/path/to/asiakirjat test/e2e.sh
#
# TF_BIN picks the CLI (default: tofu, else terraform on PATH).
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
: "${ASIAKIRJAT_BIN:?set ASIAKIRJAT_BIN to an asiakirjat binary}"
TF_BIN=${TF_BIN:-$(command -v tofu || command -v terraform || true)}
[ -n "$TF_BIN" ] || { echo "FAIL: neither tofu nor terraform on PATH; set TF_BIN" >&2; exit 1; }
port=${E2E_PORT:-18090}

work=$(mktemp -d)
server_pid=""
cleanup() {
	[ -n "$server_pid" ] && kill "$server_pid" 2>/dev/null || true
	rm -rf "$work"
}
trap cleanup EXIT

fail() { echo "FAIL: $*" >&2; exit 1; }
step() { echo "== $*"; }

step "build provider"
go -C "$root" build -o "$work/bin/terraform-provider-asiakirjat" .
cat > "$work/tfrc" <<RC
provider_installation {
  dev_overrides { "registry.terraform.io/qwc-open/asiakirjat" = "$work/bin" }
  direct {}
}
RC
export TF_CLI_CONFIG_FILE="$work/tfrc" TF_IN_AUTOMATION=1

step "start asiakirjat"
token=$(head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n')
ASIAKIRJAT_ADMIN_PASSWORD='e2e-admin-password!' \
ASIAKIRJAT_MANAGEMENT_TOKEN="$token" \
ASIAKIRJAT_SERVER_PORT="$port" \
ASIAKIRJAT_DB_DSN="$work/db.sqlite" \
ASIAKIRJAT_STORAGE_PATH="$work/data" \
	"$ASIAKIRJAT_BIN" -config "$work/none.yaml" >"$work/server.log" 2>&1 &
server_pid=$!
url="http://localhost:$port"
for _ in $(seq 50); do curl -fsS -o /dev/null "$url/" 2>/dev/null && break; sleep 0.2; done
export ASIAKIRJAT_URL="$url" ASIAKIRJAT_TOKEN="$token"

api() { curl -fsS -H "Authorization: Bearer $token" "$@"; }
tf() { "$TF_BIN" -chdir="$work/tf" "$@"; }
no_drift() {
	set +e; tf plan -detailed-exitcode -input=false -no-color >"$work/plan.txt"; code=$?; set -e
	[ "$code" = 0 ] || { cat "$work/plan.txt"; fail "plan after apply is not empty ($1)"; }
}
config() { mkdir -p "$work/tf"; cat > "$work/tf/main.tf"; }

step "create"
config <<'TF'
terraform {
  required_providers { asiakirjat = { source = "registry.terraform.io/qwc-open/asiakirjat" } }
}
provider "asiakirjat" {}

data "asiakirjat_org" "default" { slug = "default" }

resource "asiakirjat_org" "platform" {
  name           = "Platform"
  retention_days = 30
}

resource "asiakirjat_project" "handbook" {
  slug        = "handbook"
  org_id      = asiakirjat_org.platform.id
  exposure    = "authenticated"
  version_keep_pattern = "^v\\d+\\.\\d+\\.\\d+$"
}

resource "asiakirjat_access_group" "writers" {
  name = "Writers"
  members = [
    { type = "user", identifier = "alice" },
    { type = "ldap_group", identifier = "cn=writers,ou=groups,dc=example,dc=com" },
  ]
}

resource "asiakirjat_access_grant" "writers_handbook" {
  group_id   = asiakirjat_access_group.writers.id
  project_id = asiakirjat_project.handbook.id
  role       = "editor"
}

resource "asiakirjat_access_grant" "writers_platform" {
  group_id = asiakirjat_access_group.writers.id
  org_id   = asiakirjat_org.platform.id
  role     = "viewer"
}

output "default_org" { value = data.asiakirjat_org.default.id }
TF
tf init -input=false -no-color >/dev/null 2>&1 || true   # dev_overrides: init is optional
tf apply -auto-approve -input=false -no-color >"$work/apply.txt" || { cat "$work/apply.txt"; fail "apply"; }
no_drift "create"
api "$url/api/manage/projects?slug=handbook" | grep -q '"managed_by":"terraform"' || fail "project not marked managed_by terraform"
api "$url/api/manage/projects?slug=handbook" | grep -q '"name":"handbook"' || fail "project name did not default to the slug"
[ "$(tf output -raw default_org)" = 1 ] || fail "data source did not find the default org"

step "change: rename project, members, role, description"
sed -i 's/slug        = "handbook"/slug        = "manual"/; s/identifier = "alice"/identifier = "bob"/; s/role       = "editor"/role       = "admin"/' "$work/tf/main.tf"
sed -i 's/  name           = "Platform"/  name           = "Platform"\n  description    = "Platform team"/' "$work/tf/main.tf"
tf apply -auto-approve -input=false -no-color >"$work/apply.txt" || { cat "$work/apply.txt"; fail "apply change"; }
no_drift "change"
api "$url/api/manage/projects?slug=manual" | grep -q '"slug":"manual"' || fail "project was not renamed"
api "$url/api/manage/groups?name=Writers" | grep -q '"identifier":"bob"' || fail "member bob missing"
api "$url/api/manage/groups?name=Writers" | grep -q '"identifier":"alice"' && fail "member alice still there"
grep -q "destroyed" "$work/apply.txt" && grep -q "0 destroyed" "$work/apply.txt" || fail "a change replaced something"

step "drift: a project handed back in the web UI is marked again"
pid=$(api "$url/api/manage/projects?slug=manual" | sed 's/.*"id":\([0-9]*\).*/\1/')
api -X DELETE "$url/api/manage/projects/$pid/managed"
set +e; tf plan -detailed-exitcode -input=false -no-color >"$work/plan.txt"; code=$?; set -e
[ "$code" = 2 ] || fail "releasing the project did not show as drift"
tf apply -auto-approve -input=false -no-color >/dev/null
api "$url/api/manage/projects/$pid" | grep -q '"managed_by":"terraform"' || fail "project was not marked again"

step "import a project made outside Terraform, by slug"
api -X POST "$url/api/manage/projects" -d '{"slug":"legacy","name":"Legacy","managed_by":"ui"}' >/dev/null
cat >> "$work/tf/main.tf" <<'TF'

import {
  to = asiakirjat_project.legacy
  id = "legacy"
}

resource "asiakirjat_project" "legacy" {
  slug = "legacy"
  name = "Legacy"
}
TF
tf apply -auto-approve -input=false -no-color >"$work/apply.txt" || { cat "$work/apply.txt"; fail "import"; }
no_drift "import"
api "$url/api/manage/projects?slug=legacy" | grep -q '"managed_by":"terraform"' || fail "imported project not marked"

step "import a grant made outside Terraform; the apply takes it over"
gid=$(api "$url/api/manage/groups?name=Writers" | sed 's/.*"id":\([0-9]*\).*/\1/' | head -1)
lid=$(api "$url/api/manage/projects?slug=legacy" | sed 's/.*"id":\([0-9]*\).*/\1/')
grant=$(api -X POST "$url/api/manage/grants" -d "{\"group_id\":$gid,\"project_id\":$lid,\"role\":\"viewer\"}" | sed 's/.*"id":\([0-9]*\).*/\1/')
api -X DELETE "$url/api/manage/grants/$grant/managed"
api "$url/api/manage/grants/$grant" | grep -q '"source":"manual"' || fail "setup: grant not manual"
cat >> "$work/tf/main.tf" <<TF

import {
  to = asiakirjat_access_grant.writers_legacy
  id = "$grant"
}

resource "asiakirjat_access_grant" "writers_legacy" {
  group_id   = asiakirjat_access_group.writers.id
  project_id = asiakirjat_project.legacy.id
  role       = "viewer"
}
TF
tf apply -auto-approve -input=false -no-color >"$work/apply.txt" || { cat "$work/apply.txt"; fail "grant import"; }
no_drift "grant import"
api "$url/api/manage/grants/$grant" | grep -q '"source":"api"' || fail "imported grant was not taken over"

step "invalid configuration is caught before the server"
cp "$work/tf/main.tf" "$work/main.tf.good"
cat >> "$work/tf/main.tf" <<'TF'

resource "asiakirjat_access_grant" "broken" {
  group_id = 1
  user     = "alice"
  role     = "owner"
}
TF
tf validate -no-color >"$work/validate.txt" 2>&1 && fail "an invalid grant validated"
grep -q "Grant needs one subject" "$work/validate.txt" || { cat "$work/validate.txt"; fail "no subject error"; }
grep -q "Grant needs one scope" "$work/validate.txt" || fail "no scope error"
grep -q "Unknown role" "$work/validate.txt" || fail "no role error"
cp "$work/main.tf.good" "$work/tf/main.tf"

step "destroy refuses a project with versions unless force_destroy"
# Upload a version as the initial admin through the web form: the management
# token has only the manage scope and cannot upload.
jar="$work/cookies"
curl -fsS -c "$jar" -o /dev/null -d 'username=admin&password=e2e-admin-password!' "$url/login"
csrf=$(curl -fsS -b "$jar" "$url/project/manual/upload" | sed -n 's/.*name="csrf_token" value="\([^"]*\)".*/\1/p' | head -1)
[ -n "$csrf" ] || fail "setup: no CSRF token on the upload page"
mkdir -p "$work/site" && echo '<h1>Manual</h1>' > "$work/site/index.html"
tar -czf "$work/site.tar.gz" -C "$work/site" index.html
curl -fsS -b "$jar" -o /dev/null -F "csrf_token=$csrf" -F version=v1.0.0 -F "archive=@$work/site.tar.gz" "$url/project/manual/upload"
api "$url/api/manage/projects?slug=manual" | grep -q '"version_count":1' || fail "setup: upload did not land"
# -target keeps the rest of the config (and its import blocks) intact.
set +e; tf destroy -target=asiakirjat_project.handbook -auto-approve -input=false -no-color >"$work/destroy.txt" 2>&1; code=$?; set -e
[ "$code" != 0 ] || fail "destroy removed a project that holds versions"
grep -q "force_destroy = true" "$work/destroy.txt" || { cat "$work/destroy.txt"; fail "no force_destroy hint"; }
api "$url/api/manage/projects?slug=manual" | grep -q '"version_count":1' || fail "the refused destroy lost the project"
sed -i 's/  version_keep_pattern = /  force_destroy = true\n  version_keep_pattern = /' "$work/tf/main.tf"
tf apply -auto-approve -input=false -no-color >"$work/apply.txt" || { cat "$work/apply.txt"; fail "apply force_destroy"; }

step "destroy"
tf destroy -auto-approve -input=false -no-color >"$work/destroy.txt" || { cat "$work/destroy.txt"; fail "destroy"; }
[ "$(api "$url/api/manage/projects")" = "[]" ] || fail "projects left after destroy"
[ "$(api "$url/api/manage/groups")" = "[]" ] || fail "groups left after destroy"
api "$url/api/manage/orgs" | grep -q '"slug":"platform"' && fail "org left after destroy"

echo "PASS"
