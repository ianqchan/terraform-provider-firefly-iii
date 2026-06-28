#!/usr/bin/env bash
# One-shot setup for the GCP side of the self-hosted Terraform Provider
# Registry. Creates:
#
#   * a public-read GCS bucket for serving the registry,
#   * a Workload Identity Pool + Provider trusting GitHub Actions OIDC
#     for *this specific repo* (no JSON keys ever leave GCP),
#   * a dedicated service account scoped to roles/storage.objectAdmin
#     on the bucket,
#   * an iam.workloadIdentityUser binding so the GitHub workflow can
#     impersonate that service account.
#
# Idempotent: every gcloud call is wrapped so re-running is safe.
#
# After the script finishes it prints the two repo-variable values you
# must set with `gh variable set`:
#
#   GCP_WORKLOAD_IDENTITY_PROVIDER
#   GCP_SERVICE_ACCOUNT
#
# Inputs (env vars; all required):
#   GCP_PROJECT_ID       e.g. quanianitis-homelab
#   GCS_BUCKET           e.g. quanianitis-terraform-provider
#   GITHUB_REPO          owner/repo, e.g. ian-cq/terraform-provider-firefly-iii
#
# Inputs (env vars; optional):
#   GCP_REGION           bucket location, default "us"
#   POOL_ID              WIF pool id, default "github-actions"
#   PROVIDER_ID          WIF provider id, default "github"
#   SA_NAME              service account id, default "tf-registry-publisher"
#   PUBLIC_READ          "true" to grant allUsers:objectViewer on the bucket
#                        (default true; flip to false if you front it with
#                        signed URLs or Cloudflare auth)
#
# Pre-reqs:
#   * gcloud >= 471 (workload-identity-pools subcommands)
#   * The caller is authenticated as a principal with roles/owner or at
#     least: roles/iam.workloadIdentityPoolAdmin,
#     roles/iam.serviceAccountAdmin, roles/storage.admin,
#     roles/resourcemanager.projectIamAdmin on the project.

set -euo pipefail

: "${GCP_PROJECT_ID:?GCP_PROJECT_ID is required}"
: "${GCS_BUCKET:?GCS_BUCKET is required}"
: "${GITHUB_REPO:?GITHUB_REPO is required (owner/repo)}"

GCP_REGION="${GCP_REGION:-us}"
POOL_ID="${POOL_ID:-github-actions}"
PROVIDER_ID="${PROVIDER_ID:-github}"
SA_NAME="${SA_NAME:-tf-registry-publisher}"
PUBLIC_READ="${PUBLIC_READ:-true}"

SA_EMAIL="${SA_NAME}@${GCP_PROJECT_ID}.iam.gserviceaccount.com"

echo "==> Using project: ${GCP_PROJECT_ID}"
gcloud config set project "${GCP_PROJECT_ID}" >/dev/null

PROJECT_NUMBER=$(gcloud projects describe "${GCP_PROJECT_ID}" --format='value(projectNumber)')
echo "    project number: ${PROJECT_NUMBER}"

# --- 1. Enable required APIs (idempotent). ---
echo "==> Enabling required APIs"
gcloud services enable \
  iam.googleapis.com \
  iamcredentials.googleapis.com \
  sts.googleapis.com \
  storage.googleapis.com

# --- 2. Create the GCS bucket if it doesn't already exist. ---
echo "==> Ensuring bucket gs://${GCS_BUCKET}"
if gcloud storage buckets describe "gs://${GCS_BUCKET}" >/dev/null 2>&1; then
  echo "    bucket already exists"
else
  gcloud storage buckets create "gs://${GCS_BUCKET}" \
    --project="${GCP_PROJECT_ID}" \
    --location="${GCP_REGION}" \
    --uniform-bucket-level-access \
    --public-access-prevention
  echo "    created"
fi

# The terraform registry needs unauthenticated GET on every object, so
# we have to *lift* public-access-prevention if PUBLIC_READ=true.
if [[ "${PUBLIC_READ}" == "true" ]]; then
  echo "==> Configuring bucket for public read"
  gcloud storage buckets update "gs://${GCS_BUCKET}" \
    --no-public-access-prevention
  gcloud storage buckets add-iam-policy-binding "gs://${GCS_BUCKET}" \
    --member="allUsers" \
    --role="roles/storage.objectViewer" >/dev/null
fi

# --- 3. Service account that the workflow will impersonate. ---
echo "==> Ensuring service account ${SA_EMAIL}"
if gcloud iam service-accounts describe "${SA_EMAIL}" >/dev/null 2>&1; then
  echo "    SA already exists"
else
  gcloud iam service-accounts create "${SA_NAME}" \
    --display-name="Terraform Provider Registry publisher" \
    --description="Used by GitHub Actions to publish provider releases to ${GCS_BUCKET}"
fi

echo "==> Granting roles/storage.objectAdmin on gs://${GCS_BUCKET} to ${SA_EMAIL}"
gcloud storage buckets add-iam-policy-binding "gs://${GCS_BUCKET}" \
  --member="serviceAccount:${SA_EMAIL}" \
  --role="roles/storage.objectAdmin" >/dev/null

# --- 4. Workload Identity Pool + GitHub OIDC provider. ---
echo "==> Ensuring WIF pool ${POOL_ID}"
if gcloud iam workload-identity-pools describe "${POOL_ID}" \
     --location="global" >/dev/null 2>&1; then
  echo "    pool already exists"
else
  gcloud iam workload-identity-pools create "${POOL_ID}" \
    --location="global" \
    --display-name="GitHub Actions"
fi

POOL_NAME=$(gcloud iam workload-identity-pools describe "${POOL_ID}" \
  --location="global" --format='value(name)')

echo "==> Ensuring WIF provider ${PROVIDER_ID}"
if gcloud iam workload-identity-pools providers describe "${PROVIDER_ID}" \
     --workload-identity-pool="${POOL_ID}" \
     --location="global" >/dev/null 2>&1; then
  echo "    provider already exists"
else
  # The attribute-condition restricts which GitHub repos are allowed to
  # exchange an OIDC token for a GCP STS token. Without this, ANY public
  # GitHub repo could federate against your pool.
  gcloud iam workload-identity-pools providers create-oidc "${PROVIDER_ID}" \
    --workload-identity-pool="${POOL_ID}" \
    --location="global" \
    --display-name="GitHub OIDC" \
    --issuer-uri="https://token.actions.githubusercontent.com" \
    --attribute-mapping="google.subject=assertion.sub,attribute.repository=assertion.repository,attribute.repository_owner=assertion.repository_owner,attribute.ref=assertion.ref" \
    --attribute-condition="assertion.repository=='${GITHUB_REPO}'"
fi

# --- 5. Allow the GitHub repo to impersonate the SA via that pool. ---
PRINCIPAL_SET="principalSet://iam.googleapis.com/${POOL_NAME}/attribute.repository/${GITHUB_REPO}"
echo "==> Binding ${PRINCIPAL_SET} -> roles/iam.workloadIdentityUser on ${SA_EMAIL}"
gcloud iam service-accounts add-iam-policy-binding "${SA_EMAIL}" \
  --role="roles/iam.workloadIdentityUser" \
  --member="${PRINCIPAL_SET}" >/dev/null

# --- 6. Print the values the GitHub workflow needs. ---
WIF_PROVIDER_FULL="projects/${PROJECT_NUMBER}/locations/global/workloadIdentityPools/${POOL_ID}/providers/${PROVIDER_ID}"

cat <<EOF

============================================================
 Done. Set these GitHub repo variables (or use \`gh variable set\`):

   GCP_WORKLOAD_IDENTITY_PROVIDER = ${WIF_PROVIDER_FULL}
   GCP_SERVICE_ACCOUNT            = ${SA_EMAIL}

 Convenience (run from a checkout of ${GITHUB_REPO}):

   gh variable set GCP_WORKLOAD_IDENTITY_PROVIDER \\
     --body "${WIF_PROVIDER_FULL}" -R ${GITHUB_REPO}
   gh variable set GCP_SERVICE_ACCOUNT \\
     --body "${SA_EMAIL}" -R ${GITHUB_REPO}

 Bucket: gs://${GCS_BUCKET}
   Public read: ${PUBLIC_READ}
   Service URL after Cloudflare:
     https://${REGISTRY_HOSTNAME:-terraform.quanianitis.com}/.well-known/terraform.json
============================================================
EOF
