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
triggers [`.github/workflows/release.yml`](./.github/workflows/release.yml),
which runs three jobs in sequence:

1. **`goreleaser`** — builds the binary for every platform in
   [`.goreleaser.yaml`](./.goreleaser.yaml), packs each into a zip,
   writes a `SHA256SUMS`, GPG-signs it, creates the GitHub Release
   with the artifacts attached, and uploads `dist/` as a workflow
   artifact.
2. **`registry`** — downloads `dist/`, generates the Terraform
   Provider Registry Protocol JSONs (per-platform `download/<os>/<arch>`
   responses + a `version-entry.json` for this release) from
   `SHA256SUMS`, and uploads the resulting tree as a workflow
   artifact. No GCP credentials are needed for this job.
3. **`publish`** — authenticates to GCP via Workload Identity
   Federation, downloads both artifacts, uploads the binaries to
   `gs://${GCS_BUCKET}/downloads/v<version>/`, uploads the protocol
   JSONs under `v1/providers/...`, reads-modifies-writes the
   aggregate `versions` index so re-runs and version replays are
   safe, and (re-)uploads `.well-known/terraform.json` so a fresh
   bucket is self-bootstrapping.

### Required GitHub repo secrets / variables

Secrets:
- `GPG_PRIVATE_KEY` — ASCII-armored private key (`gpg --export-secret-keys -a`)
- `GPG_PASSPHRASE`
- `GPG_FINGERPRINT` — long-form fingerprint (e.g. `03D21858C2832B22`)
- `GPG_PUBLIC_KEY` — ASCII-armored public key (`gpg --export -a`)

Variables:
- `GCS_BUCKET` — `quanianitis-terraform-provider`
- `REGISTRY_HOSTNAME` — `terraform.quanianitis.com`
- `GCP_WORKLOAD_IDENTITY_PROVIDER` — full WIF provider resource name
- `GCP_SERVICE_ACCOUNT` — service account email with
  `roles/storage.objectAdmin` on the bucket

### One-time GCP provisioning

Run these once locally with `gcloud auth login` first. No JSON
service-account key is ever issued — the GitHub workflow
authenticates via Workload Identity Federation (OIDC token exchange).

```sh
# Inputs you supply.
export GCP_PROJECT_ID=<your project>
export GCS_BUCKET=quanianitis-terraform-provider
export GITHUB_REPO=ian-cq/terraform-provider-firefly-iii
export POOL_ID=github-actions
export PROVIDER_ID=github
export SA_NAME=tf-registry-publisher
export SA_EMAIL="${SA_NAME}@${GCP_PROJECT_ID}.iam.gserviceaccount.com"

gcloud config set project "$GCP_PROJECT_ID"
PROJECT_NUMBER=$(gcloud projects describe "$GCP_PROJECT_ID" --format='value(projectNumber)')

# 1. Enable APIs.
gcloud services enable \
  iam.googleapis.com iamcredentials.googleapis.com \
  sts.googleapis.com storage.googleapis.com

# 2. Create the public-read bucket.
gcloud storage buckets create "gs://${GCS_BUCKET}" \
  --location=us --uniform-bucket-level-access --public-access-prevention
gcloud storage buckets update "gs://${GCS_BUCKET}" --no-public-access-prevention
gcloud storage buckets add-iam-policy-binding "gs://${GCS_BUCKET}" \
  --member=allUsers --role=roles/storage.objectViewer

# 3. Service account scoped to the bucket.
gcloud iam service-accounts create "$SA_NAME" \
  --display-name="Terraform Provider Registry publisher"
gcloud storage buckets add-iam-policy-binding "gs://${GCS_BUCKET}" \
  --member="serviceAccount:${SA_EMAIL}" \
  --role=roles/storage.objectAdmin

# 4. Workload Identity Pool + GitHub OIDC provider locked to this repo.
gcloud iam workload-identity-pools create "$POOL_ID" \
  --location=global --display-name="GitHub Actions"
gcloud iam workload-identity-pools providers create-oidc "$PROVIDER_ID" \
  --workload-identity-pool="$POOL_ID" --location=global \
  --display-name="GitHub OIDC" \
  --issuer-uri="https://token.actions.githubusercontent.com" \
  --attribute-mapping="google.subject=assertion.sub,attribute.repository=assertion.repository,attribute.repository_owner=assertion.repository_owner,attribute.ref=assertion.ref" \
  --attribute-condition="assertion.repository=='${GITHUB_REPO}'"

# 5. Let the GitHub repo impersonate the SA.
POOL_NAME=$(gcloud iam workload-identity-pools describe "$POOL_ID" \
  --location=global --format='value(name)')
gcloud iam service-accounts add-iam-policy-binding "$SA_EMAIL" \
  --role=roles/iam.workloadIdentityUser \
  --member="principalSet://iam.googleapis.com/${POOL_NAME}/attribute.repository/${GITHUB_REPO}"

# 6. Feed the values into GitHub Actions.
WIF_PROVIDER="projects/${PROJECT_NUMBER}/locations/global/workloadIdentityPools/${POOL_ID}/providers/${PROVIDER_ID}"
gh variable set GCP_WORKLOAD_IDENTITY_PROVIDER --body "$WIF_PROVIDER" -R "$GITHUB_REPO"
gh variable set GCP_SERVICE_ACCOUNT            --body "$SA_EMAIL"     -R "$GITHUB_REPO"
```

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
