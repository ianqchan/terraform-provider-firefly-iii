# terraform-provider-firefly-iii

A Terraform provider for [Firefly III](https://www.firefly-iii.org) —
the open-source personal finance manager. Lets you declaratively
manage the **structural** parts of your Firefly instance (accounts,
categories, tags, budgets, rules) as code.

**Status:** pre-alpha. See [`PLAN.md`](./PLAN.md) for the build
plan and [`research/API-NOTES.md`](./research/API-NOTES.md) for the
distilled API reference this provider is built against.

## Naming

- Repo: `terraform-provider-firefly-iii`
- Go module: `github.com/ian-cq/terraform-provider-firefly-iii`
- Provider type (HCL prefix): `fireflyiii` (no hyphens — HCL
  resource type identifiers must match `[a-z][a-z0-9_]*`)
- Resources are addressed as `fireflyiii_account`,
  `fireflyiii_category`, etc.
- Future registry source (not published yet): `ian-cq/firefly-iii`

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

## Spec version

Built against the Firefly III OpenAPI spec `vv6.6.2`, which matches
Firefly III v6.6.x deployments. Newer Firefly minors are likely
fine; we'll bump the snapshot in `research/` deliberately.

## License

To be decided at first tagged release. Default direction: MPL-2.0.

## Prior art (and why we're building this anyway)

- `renescheepers/terraform-provider-firefly3` — covers only
  `category`, `rule`, `rule_group`. We want broader coverage.
- `jreyesr/terraform-provider-firefly` — abandoned 2023 toy.

See `research/API-NOTES.md` §9.
