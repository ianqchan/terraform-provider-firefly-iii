# terraform-provider-firefly-iii

A Terraform provider for [Firefly III](https://www.firefly-iii.org) —
the open-source personal finance manager. Lets you declaratively
manage the **structural** parts of your Firefly instance (accounts,
categories, tags, budgets, rules) as code.

**Status:** v0 in development. See [`PLAN.md`](./PLAN.md) for the
build plan and [`research/API-NOTES.md`](./research/API-NOTES.md) for
the distilled API reference this provider is built against.

## Quick start

```hcl
terraform {
  required_providers {
    fireflyiii = {
      source  = "terraform.quanianitis.com/ian-cq/firefly-iii"
      version = "~> 0.1"
    }
  }
}

provider "fireflyiii" {
  # Or set FIREFLYIII_BASE_URL and FIREFLYIII_TOKEN in the environment.
  base_url = "https://finance.example.com"
  token    = var.firefly_pat
}

resource "fireflyiii_category" "groceries" {
  name = "Groceries"
}
```

See [`examples/provider/provider.tf`](./examples/provider/provider.tf)
for a smoke test that exercises one of each resource.

## Naming

- Repo: `terraform-provider-firefly-iii`
- Go module: `github.com/ian-cq/terraform-provider-firefly-iii`
- Provider type (HCL prefix): `fireflyiii` (no hyphens — HCL
  resource type identifiers must match `[a-z][a-z0-9_]*`)
- Resources are addressed as `fireflyiii_account`,
  `fireflyiii_category`, etc.
- Registry source: `terraform.quanianitis.com/ian-cq/firefly-iii`
  (self-hosted, see [Custom registry](#custom-registry) below)

## Scope

In scope for v0.1:

- `fireflyiii_account` (asset / expense / revenue / liability)
- `fireflyiii_category`
- `fireflyiii_tag`
- `fireflyiii_budget` + `fireflyiii_budget_limit`
- `fireflyiii_rule_group` + `fireflyiii_rule`

Out of scope (use the Firefly III web UI or its data importer):

- Transactions, bills, piggy banks, recurrences, attachments,
  currencies, exchange rates, users, webhooks, object groups.

See `PLAN.md` §0 for the full goals / non-goals.

## Custom registry

This provider is published to a self-hosted Terraform Provider
Registry at `https://terraform.quanianitis.com`, backed by
`gs://quanianitis-terraform-provider` and fronted by Cloudflare.

### Bucket layout

```
gs://quanianitis-terraform-provider/
├── .well-known/terraform.json
├── v1/providers/ian-cq/firefly-iii/
│   ├── versions
│   └── <X.Y.Z>/download/<os>/<arch>
└── downloads/v<X.Y.Z>/
    ├── terraform-provider-firefly-iii_<X.Y.Z>_<os>_<arch>.zip
    ├── terraform-provider-firefly-iii_<X.Y.Z>_SHA256SUMS
    └── terraform-provider-firefly-iii_<X.Y.Z>_SHA256SUMS.sig
```

### Cloudflare / DNS

The hostname `terraform.quanianitis.com` is a Cloudflare-proxied
CNAME pointing at the GCS bucket (via `c.storage.googleapis.com`
plus an Origin Rule rewriting `Host` to
`quanianitis-terraform-provider.storage.googleapis.com`). Cloudflare
terminates TLS; the bucket itself does not need to match the hostname.

The bucket is publicly readable (`allUsers:objectViewer`), so any
client reaching the Cloudflare edge can fetch the protocol JSONs and
the zip artifacts.

### How releases get there

Pushing a semver tag (`git tag v0.1.0 && git push origin v0.1.0`)
triggers [`.github/workflows/release.yml`](./.github/workflows/release.yml):

1. `goreleaser` builds the binary for every platform in
   [`.goreleaser.yaml`](./.goreleaser.yaml), packs each into a zip,
   writes a `SHA256SUMS`, and GPG-signs it.
2. The same workflow uploads the zips, checksums, and signature to
   `gs://${GCS_BUCKET}/downloads/v<version>/`.
3. [`scripts/publish-registry.sh`](./scripts/publish-registry.sh)
   generates the per-platform `download/<os>/<arch>` JSON responses
   plus the aggregate `versions` index, and uploads them under
   `v1/providers/ian-cq/firefly-iii/`.
4. The same script re-uploads `.well-known/terraform.json` (cheap,
   idempotent — makes a fresh bucket self-bootstrapping).
5. `goreleaser` also publishes a GitHub Release with the artifacts
   attached as a belt-and-braces distribution.

### Required GitHub repo secrets / variables

Secrets:
- `GPG_PRIVATE_KEY` — ASCII-armored private key (`gpg --export-secret-keys -a`)
- `GPG_PASSPHRASE`
- `GPG_FINGERPRINT` — long-form fingerprint (e.g. `03D21858C2832B22`)
- `GPG_PUBLIC_KEY` — ASCII-armored public key (`gpg --export -a`)

Variables (or secrets, your choice):
- `GCS_BUCKET` — `quanianitis-terraform-provider`
- `REGISTRY_HOSTNAME` — `terraform.quanianitis.com`
- `GCP_WORKLOAD_IDENTITY_PROVIDER` — full WIF provider resource name
- `GCP_SERVICE_ACCOUNT` — service account email with
  `roles/storage.objectAdmin` on the bucket

### One-shot GCP provisioning

[`scripts/setup-gcp-wif.sh`](./scripts/setup-gcp-wif.sh) provisions the
bucket, Workload Identity Pool, OIDC provider (locked to this repo),
service account, and IAM bindings in one idempotent run. Auth is
strictly OIDC — **no JSON service-account keys are ever created**.

```sh
gcloud auth login
GCP_PROJECT_ID=<your-project> \
GCS_BUCKET=quanianitis-terraform-provider \
GITHUB_REPO=ian-cq/terraform-provider-firefly-iii \
  ./scripts/setup-gcp-wif.sh
```

The script prints the `GCP_WORKLOAD_IDENTITY_PROVIDER` and
`GCP_SERVICE_ACCOUNT` values to feed back into `gh variable set`.

## Spec version

Built against the Firefly III OpenAPI spec `vv6.6.2`, which matches
Firefly III v6.6.x deployments. Newer Firefly minors are likely
fine; we'll bump the snapshot in `research/` deliberately.

## License

MPL-2.0. See [`LICENSE`](./LICENSE).

## Prior art (and why we're building this anyway)

- `renescheepers/terraform-provider-firefly3` — covers only
  `category`, `rule`, `rule_group`. We want broader coverage.
- `jreyesr/terraform-provider-firefly` — abandoned 2023 toy.

See `research/API-NOTES.md` §9.
