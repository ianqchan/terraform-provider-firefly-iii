# AGENTS.md — terraform-provider-firefly-iii

Context manifest for coding agents working on this repository. Read
before editing.

---

## What this is

A Terraform provider (plugin-framework, protocol v6) for the
[Firefly III](https://www.firefly-iii.org/) personal-finance API.
Published to a self-hosted registry at
`terraform.quanianitis.com/ian-cq/firefly-iii`, backed by a GCS bucket
(`gs://quanianitis-terraform-provider`). GitHub Actions cuts a new
patch release on every push to `main` — see `.github/workflows/release.yaml`.

Consumer today: `~/code/personal-infra/firefly/base/` (accounts,
categories, tags for Ian's personal Firefly instance running in the
homelab k3s cluster, namespace `firefly`).

---

## Local development loop

The registry-round-trip loop (push → CI → publish → `terraform init
-upgrade` in the consumer) takes 5–10 minutes and needs a real git
commit. That's fine for the final ship, but painful for iteration.
Use `dev_overrides` instead.

### One-time setup (already done on the homelab)

`~/.terraformrc`:

```hcl
provider_installation {
  dev_overrides {
    "terraform.quanianitis.com/ian-cq/firefly-iii" = "/home/quanianitis/code/terraform-provider-firefly-iii/bin"
  }
  direct {}
}
```

### Per-iteration loop

```sh
# 1. Edit code under internal/provider/
# 2. Rebuild
make dev                          # go build -o bin/terraform-provider-firefly-iii ./

# 3. Test against a live Firefly (see next section)
FIREFLY_PAT=$(kubectl get secret -n firefly shared-homelab-secrets \
  -o jsonpath='{.data.firefly-pat-token}' | base64 -d)
export FIREFLYIII_TOKEN="$FIREFLY_PAT"
cd /tmp/opencode/tf-firefly-test
terraform apply -auto-approve
terraform destroy -auto-approve
```

Signals the override is working:

- terraform prints `Provider development overrides are in effect`
  at the top of every run
- `terraform init` is **not** run and would in fact refuse to install
  from the registry while the override is active — ignore any lockfile
  drift, `plan`/`apply`/`destroy` still work

If you don't see the warning, `dev_overrides` isn't loading and you're
testing against the last-published registry version — stop and fix.

---

## Testing against live Firefly

There is no mock Firefly. Test against the real k3s-hosted instance
via a systemd-user port-forward and a scratch workspace with local
state.

### Bring up the port-forward

```sh
systemd-run --user --unit=firefly-pf --property=Type=simple \
  kubectl port-forward -n firefly svc/firefly 18080:8080

# verify
curl -sS -H "Authorization: Bearer $FIREFLY_PAT" \
  http://localhost:18080/api/v1/about | jq .data

# tear down when done
systemctl --user stop firefly-pf
```

Using `systemd-run --user` (not `nohup &` or `kubectl ... &`) is
deliberate: opencode / agent shells lose backgrounded jobs on tool-
call boundaries, and a stray port-forward left running from a previous
session will conflict. Systemd-user gives it a named unit you can
stop cleanly and inspect with `systemctl --user status`.

### Scratch workspace pattern

Do **not** point the dev-override at the real
`~/code/personal-infra/firefly/base` config for exploratory work.
That has a GCS backend + 1Password data sources; a bad apply writes to
production state. Instead build a throwaway workspace under
`/tmp/opencode/tf-firefly-test/`:

- Symlink the resource `.tf` files (`accounts.tf`, `categories.tf`,
  `tags.tf`, plus `variables.tf` / `outputs.tf`) from the real base
  config so the schema coverage matches production.
- Write a fresh `main.tf` in the scratch dir that:
  - Declares only the fireflyiii provider (no 1Password, no gcs
    backend)
  - Sets `base_url = "http://localhost:18080"`
  - Reads the token from `FIREFLYIII_TOKEN` env var (the provider
    supports this — see `internal/provider/provider.go`)
- `terraform init` once (installs onepassword etc.; the dev override
  handles fireflyiii), then iterate `apply` / `plan` / `destroy`.

The `terraform destroy` in the scratch workspace cleans up real
Firefly resources, so a full apply-then-destroy cycle leaves the
server unchanged.

### If apply fails mid-run

Firefly resources are usually independent; a partial apply may leave
orphans. Two recovery paths, in order of preference:

1. `terraform destroy -auto-approve` in the scratch workspace — it
   destroys whatever is in state.
2. If state is empty but Firefly has orphans, delete via the API
   directly (Firefly's PAT bearer works for everything):
   ```sh
   for kind in tags categories accounts; do
     curl -sS -H "Authorization: Bearer $FIREFLY_PAT" \
       "http://localhost:18080/api/v1/$kind?limit=200" \
       | jq -r '.data[] | .id' \
       | while read id; do
           curl -sS -o /dev/null -w '%{http_code}\n' -X DELETE \
             -H "Authorization: Bearer $FIREFLY_PAT" \
             "http://localhost:18080/api/v1/$kind/$id"
         done
   done
   ```
   The `Cash account` (type `cash`, id typically 21) is a Firefly
   system account and cannot be deleted; skip it.

---

## Framework gotchas learned the hard way

### Server-side normalisation of free-text fields

Firefly silently strips trailing whitespace on write for `notes` and
`description` fields. A heredoc config of `"foo\n"` round-trips to
stored `"foo"`. The plugin-framework has *two* consistency checks
that both break in the naive fix path:

1. **`Provider produced invalid plan`** — plan value must equal config
   value for Optional (and Optional+Computed with non-null config)
   attributes. Trimming at plan time to match the eventual stored
   value trips this.
2. **`Provider produced inconsistent result after apply`** — post-apply
   state must equal plan value. Passing the config through untouched
   makes state (`"foo"`) diverge from plan (`"foo\n"`) and trips this.

There is no plan-modifier that satisfies both simultaneously. The
Optional+Computed → mark plan Unknown escape hatch also fails: core
rejects Unknown plans against non-null configs on Optional+Computed
attributes.

**The blessed solution is a custom `basetypes.StringValuableWithSemanticEquals`
type.** See `internal/provider/fireflytypes/trimmed_string.go`. It
tells terraform core to treat `"foo"` and `"foo\n"` as identical for
both consistency checks, no plan modifier required. Equivalent to
SDKv2's `DiffSuppressFunc`.

Any new free-text attribute on a Firefly resource — `notes`,
`description`, and probably `narrative`/`memo` if they get added —
must use `fireflytypes.TrimmedStringType{}` with a
`fireflytypes.TrimmedStringValue` in the model, or it will start
tripping these errors the first time someone writes a heredoc.

**Do not** re-introduce a trailing-whitespace plan modifier. That
approach has been tried and fails in the ways described above; the
old file (`planmodifiers/trim_trailing_whitespace.go`) was deleted
deliberately.

### Computed attributes must be known after apply

Any attribute declared `Computed: true` must have a non-Unknown value
when the framework writes state at the end of Create/Update. If the
API doesn't return a value (or returns a misleading one you're
choosing not to trust), you must explicitly set the model field to
`types.StringNull()` (or the equivalent typed null) in the
`resourceToState` mapper. Leaving it as the plan-time Unknown will
produce `Provider returned invalid result object after apply`.

Concrete case: revenue/expense accounts. Firefly returns the *user's
default currency* on those account types regardless of what was sent
(they inherit per-transaction currency at runtime). Trusting the
server response creates permanent drift when the default differs from
the tf-declared value, so the provider skips reading currency_code
back. But the skip left currency_id as Unknown → error. Fix in
`account_resource.go`: pin both to `types.StringNull()` for
revenue/expense.

### Plan modifiers that mutate the plan value need `Computed: true`

If a plan modifier writes to `resp.PlanValue`, the attribute must be
declared `Computed: true` in the schema (usually `Optional: true,
Computed: true`). Otherwise terraform core rejects the divergence
between plan and config with `Provider produced invalid plan`. See
the `Uppercase` modifier's usage on `currency_code` and `iban` for the
pattern.

This is necessary but not sufficient: even with `Computed: true`, if
the config is non-null, plan must equal config unless the plan is
Unknown. Which is why the trim modifier didn't work — see the
custom-type discussion above.

### `strFromTF` / `strToTF` helpers assume `types.String`

`internal/provider/helpers.go` has `strFromTF(v types.String) *string`
and `strToTF(*string) types.String` conversion helpers used everywhere.
When you switch a model field to a custom type like
`fireflytypes.TrimmedStringValue`, do **not** try to pass it directly
to `strFromTF` — the type will not match. Use the custom type's own
`AsPointer()` method for outbound, and
`fireflytypes.NewTrimmedStringPointerValue(*string)` for inbound.

---

## Repository conventions

- **`internal/provider/`** — one file per resource + one per data
  source. Naming: `foo_resource.go` and `foo_data_source.go`. Each
  file is self-contained; put schema, model struct, CRUD, and any
  resource-local helpers in the same file.
- **`internal/provider/fireflytypes/`** — custom attribute types.
  Small (one type per file), with usage docs at the top explaining
  which framework consistency check they exist to satisfy.
- **`internal/provider/planmodifiers/`** — reusable plan modifiers
  that legitimately mutate the plan (e.g. `UppercaseString` for IBAN /
  currency code, where the attribute is Optional+Computed and the
  server-side normalisation is a simple deterministic transform).
  This directory should stay small; when in doubt, reach for a
  custom type instead.
- **`internal/firefly/`** — thin API client. One file per Firefly
  entity (`accounts.go`, `categories.go`, etc.), plus `enums.go` for
  string enum whitelists and `errors.go` for the shared error taxonomy.
- **`.github/workflows/release.yaml`** — GitHub Actions release
  pipeline. Every push to `main` bumps the patch version, tags, runs
  goreleaser, and publishes to the GCS-backed registry. There is no
  manual release path; the workflow is the source of truth.

---

## Release workflow

Any push to `main` triggers `.github/workflows/release.yaml`, which:

1. Runs `go build / vet / test -race` (gates the release)
2. Computes next patch version from most-recent `v*.*.*` tag
3. Creates + pushes the tag to `main`'s HEAD
4. Runs goreleaser (matrix: darwin/linux amd64/arm64, minus linux/arm64)
5. Uploads binaries + protocol JSONs + versions index to GCS

To bump minor or major, manually push a tag before merging. There is
no way to do this from the workflow.

To ship a change:

```sh
# 1. commit
git add -A
git commit -m "..."

# 2. push (see AGENTS.md at ~/claude-agent/AGENTS.md for the
# SSH_AUTH_SOCK / gh-credential dance on this specific homelab)
SSH_AUTH_SOCK=/run/user/1000/openssh_agent git push origin main

# 3. wait for CI (or watch it)
gh run watch --repo ian-cq/terraform-provider-firefly-iii --exit-status

# 4. in the consumer:
cd ~/code/personal-infra/firefly/base
terraform init -upgrade   # re-solves constraint, updates .terraform.lock.hcl
terraform plan            # confirm no drift with the new version
```

---

## Hard rules

- **Never** put the Firefly PAT, GPG passphrase, or any secret in
  source, tests, commit messages, or agent logs. The PAT is retrieved
  live from the k8s secret; don't cache it anywhere.
- **Never** run `apply` / `destroy` against the real
  `~/code/personal-infra/firefly/base` config from an agent shell as
  a "test". Use the `/tmp/opencode/tf-firefly-test/` scratch workspace
  pattern above. The real config writes to a GCS-backed state Ian
  depends on for actual money-tracking.
- **Never** re-introduce the trim-trailing-whitespace plan modifier
  approach. It doesn't work; the custom type approach is correct.
  See the framework-gotchas section above.
- **Never** force-push, rewrite history, or push to any branch other
  than `main`. The release pipeline assumes linear history on `main`.
- Every non-trivial session writes a dated note under
  `~/claude-agent/logs/YYYY-MM-DD-<topic>.md` per the homelab AGENTS.md.
  That's where audit-trail lives — bullets, decisions taken *and the
  alternative not taken*, followups.
