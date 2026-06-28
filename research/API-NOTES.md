# Firefly III API — notes for the Terraform provider

Source of truth: Firefly III OpenAPI v1 spec, version `vv6.6.2`
(downloaded into `research/firefly-iii-v6.6.2-v1.yaml`, ~766 KB / 25k lines).
Matches the v6.6.3 instance running in the homelab (the patch diff is
bug fixes only — no API surface change).

Upstream spec is generated from modular YAML in
`github.com/firefly-iii/api-docs` under `src/v1/{paths,schemas}` and
`src/shared/{filters,models,properties,responses}`. Re-downloading a
newer dist is one `gh api ... | base64 -d > research/<new>.yaml` away
when we want to track a release.

This file captures only what the provider needs to know. Long
descriptions and unrelated endpoints are intentionally omitted.

---

## 1. Transport & auth

- **Base URL:** `<firefly_root>/api`. For this homelab:
  `https://finance.62a.quanianitis.com/api`.
- **Content type:** request bodies are `application/json`. Responses
  for single/array objects use `application/vnd.api+json` (JSON:API
  shape: `{ "data": { "type", "id", "attributes": {...} } }` for
  single objects, `{ "data": [...], "meta": { "pagination": {...} } }`
  for collections).
- **Auth options (in order of provider preference):**
  1. **Personal Access Token** as `Authorization: Bearer <token>`
     (`local_bearer_auth` in the spec). Created by the user from
     `Profile → OAuth → Personal access tokens`. This is the only
     sane auth for a Terraform provider — no browser flow, long-lived,
     revocable.
  2. OAuth2 authorization-code flow (`firefly_iii_auth`). Not useful
     for a provider; we will not implement it.
- **Auth-via-proxy edge case (this homelab):** Firefly is fronted by
  Envoy Gateway with a JWT SecurityPolicy that injects `x-auth-email`.
  The API endpoints at `/api/...` are *not* gated by the JWT policy
  (the SecurityPolicy targets the UI routes). Bearer tokens work
  directly. If we ever decide to gate the API too, the provider will
  need a way to inject arbitrary headers — keep that as a future
  config knob (`extra_headers`), but do **not** add it on day one.
- **Custom header:** every request optionally accepts `X-Trace-Id`
  (UUID). The provider should generate one per request and surface
  it in error messages — makes server-side log correlation trivial.
- **Rate limiting:** the spec doesn't document one. Firefly does
  enforce per-route throttling (Laravel default), but for single-user
  Terraform runs we will not hit it. No retry-with-backoff needed in
  v0.

## 2. Conventions worth knowing

- **IDs are strings** in responses and bodies, even when they're
  integers in the DB (`"id": "23"`). The provider must model them as
  `types.String`, not `types.Int64`.
- **Money amounts are strings** (e.g. `"123.45"`), to avoid
  float weirdness. Same — `types.String`.
- **Timestamps** are ISO 8601 with timezone (`2026-04-01T00:00:00+00:00`).
- **Many `currency_*` fields are paired:** request bodies accept
  *either* `currency_id` *or* `currency_code` (the latter is friendlier
  in HCL — `"MYR"` vs hunting for an integer). Response always returns
  both. The provider should accept either as input and treat them as
  equivalent in plan diffing. Pick `currency_code` as the canonical
  attribute and expose `currency_id` as read-only computed.
- **`fire_webhooks: true/false`** appears on `BudgetStore`,
  `BudgetLimitStore`, etc. Defaults to `true` server-side. This is a
  per-write *behavioral* flag, not state — model it as an optional
  attribute and don't compare it in diffs.
- **`order` fields** (account ordering, rule ordering, budget
  ordering, trigger/action ordering inside a rule) come back from
  reads but are often auto-reassigned by the server when other
  objects move around. Treat as `Computed + Optional` and don't
  fight the server.
- **Tag path param is `tag` (string), not `id`.** `/v1/tags/{tag}` will
  accept either the tag string or its numeric ID. To avoid `terraform
  import` ambiguity and to survive renames, the provider must always
  call by **numeric ID** (which the response includes). The HCL
  resource exposes `tag` (the human label) as a regular updatable
  attribute.
- **JSON:API envelope.** Responses for `GET /v1/<thing>/{id}` are:
  ```json
  { "data": { "type": "categories", "id": "5",
              "attributes": { "name": "Lunch", "notes": null, ... },
              "links": { "self": "..." } } }
  ```
  Collections add a `meta.pagination` block with `total`, `count`,
  `per_page`, `current_page`, `total_pages`, `links`. The provider's
  HTTP client should unwrap `.data.attributes` transparently and
  expose just the attribute struct to resource code.
- **Pagination.** Default page size 50, max usually 200. Query params:
  `?page=N&limit=L`. Most list endpoints we'll call are for data-source
  lookups (find-by-name); we should walk all pages until exhausted but
  cap at something like 10k items to avoid runaway loops.
- **Pagination + `start`/`end` on read.** Several `GET` endpoints
  (notably `/v1/accounts`, `/v1/budgets/{id}`) accept `start` and
  `end` date filters that *change the computed fields in the
  response* (balances, sums). For Resource Reads, **omit `start`/`end`**
  so we always get the server's idea of "now" and avoid spurious
  drift. Data sources can expose these as optional inputs.

## 3. Resources in scope

| Firefly object | HCL resource          | Path                  | Key write fields                                                                                                                                                                      |
|----------------|------------------------|------------------------|----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| Account        | `fireflyiii_account`   | `/v1/accounts`         | `name*`, `type*`, `iban`, `bic`, `account_number`, `opening_balance`, `opening_balance_date`, `virtual_balance`, `currency_code`/`currency_id`, `active`, `order`, `include_net_worth`, `account_role`, `credit_card_type`, `monthly_payment_date`, `liability_type`, `liability_direction`, `interest`, `interest_period`, `notes`, `latitude`/`longitude`/`zoom_level` |
| Category       | `fireflyiii_category`  | `/v1/categories`       | `name*`, `notes`                                                                                                                                                                       |
| Tag            | `fireflyiii_tag`       | `/v1/tags`             | `tag*`, `date`, `description`, `latitude`/`longitude`/`zoom_level`                                                                                                                     |
| Budget         | `fireflyiii_budget`    | `/v1/budgets`          | `name*`, `active`, `notes`, `auto_budget_type`, `auto_budget_currency_code`, `auto_budget_amount`, `auto_budget_period`                                                                |
| Budget limit   | `fireflyiii_budget_limit` | `/v1/budgets/{id}/limits` | `amount*`, `start*`, `end*`, `budget_id*`, `currency_code`, `notes`. Sub-resource of Budget. Multiple per budget (time-bounded). |
| Rule group     | `fireflyiii_rule_group`| `/v1/rule-groups`      | `title*`, `description`, `order`, `active`                                                                                                                                             |
| Rule           | `fireflyiii_rule`      | `/v1/rules`            | `title*`, `description`, `rule_group_id*`, `order`, `trigger*` (enum), `active`, `strict`, `stop_processing`, `triggers*` (list, nested block), `actions*` (list, nested block)         |

`*` = required by the API. `triggers` and `actions` for rules are
nested blocks holding `{ type, value, order, active, prohibited (triggers only), stop_processing }`.

**Not in scope (per user brief):** transactions, bills, piggy banks,
recurrences, attachments, currencies, exchange rates, users,
webhooks, object groups, available_budgets, links. Mention them in
the README so users know they're out of scope; design the client
package so they can be added later without churn.

## 4. Enumerations (verbatim from spec)

These are the constraint sets the provider must validate on plan,
otherwise the server returns 422 with a JSON validation error blob.

- **`ShortAccountTypeProperty`** (used as `account.type` on write):
  `asset`, `expense`, `import`, `revenue`, `cash`, `liability`,
  `liabilities`, `initial-balance`, `reconciliation`. Spec note:
  `import`, `initial-balance`, `reconciliation` *cannot be set
  manually* — validate against the user-settable subset only.
- **`AccountRoleProperty`** (mandatory only when `type=asset`):
  `defaultAsset`, `sharedAsset`, `savingAsset`, `ccAsset`,
  `cashWalletAsset`, or null.
- **`CreditCardTypeProperty`** (mandatory only when
  `account_role=ccAsset`): `monthlyFull` or null. (Yes, just one.)
- **`LiabilityTypeProperty`** (mandatory when `type=liability`):
  `loan`, `debt`, `mortgage`, null.
- **`LiabilityDirectionProperty`**: `credit`, `debit`, null.
- **`InterestPeriodProperty`** (mandatory when `type=liability`):
  `daily`, `weekly`, `monthly`, `quarterly`, `half-year`, `yearly`, null.
- **`AutoBudgetType`**: `reset`, `rollover`, `none`, null.
- **`AutoBudgetPeriod`**: `daily`, `weekly`, `monthly`, `quarterly`,
  `half-year`, `yearly`, null.
- **`RuleTriggerType`** (when the rule fires): `store-journal`,
  `update-journal`, `manual-activation`.
- **`RuleTriggerKeyword`** (38+ values). Captured at
  `research/schemas-extracted.yaml` lines for `RuleTriggerKeyword`.
  Highlights: `from_account_starts/ends/is/contains`,
  `to_account_*`, `amount_less/exactly/more`, `description_*`,
  `transaction_type`, `category_is`, `budget_is`, `tag_is`,
  `currency_is`, `has_attachments`, `has_no_category`,
  `has_any_category`, `has_no_budget`, `has_any_budget`, `has_no_tag`,
  `has_any_tag`, `notes_contains/starts/end/are`, `no_notes`,
  `any_notes`, `source_account_is`, `destination_account_is`,
  `source_account_starts`, ... — full set lives in the spec and must
  be embedded in a generated `keyword.go` so the validator stays in
  sync with upstream.
- **`RuleActionKeyword`**: `user_action`, `set_category`,
  `clear_category`, `set_budget`, `clear_budget`, `add_tag`,
  `remove_tag`, `remove_all_tags`, `set_description`,
  `append_description`, `prepend_description`, `set_source_account`,
  `set_destination_account`, `set_notes`, `append_notes`,
  `prepend_notes`, `clear_notes`, `link_to_bill`,
  `convert_withdrawal`, `convert_deposit`, `convert_transfer`,
  `delete_transaction`.

> **Decision:** rather than maintain these by hand, generate
> `internal/firefly/enums_gen.go` from the OpenAPI spec at build time
> (a tiny `go run ./internal/cmd/gen-enums` against the YAML in
> `research/`). One source of truth, easy to refresh when Firefly
> ships a new minor.

## 5. CRUD semantics, gotchas, and drift

- **Create:** `POST /v1/<thing>` with the JSON body. 200 (not 201)
  with `{data: {type, id, attributes}}`. Provider must capture
  `data.id` as the resource ID.
- **Read:** `GET /v1/<thing>/{id}`. 404 → state is gone → resource
  must be removed from state (standard Terraform pattern). Firefly
  returns a structured JSON error on 404 — check for it explicitly,
  not just status code (some misconfigurations 200 with empty data).
- **Update:** `PUT /v1/<thing>/{id}`. Firefly's `*Update` schemas are
  mostly the same as `*Store` but with looser `required` (e.g.
  `TagModelUpdate` has no required fields). The provider should send
  the **full** desired state on every update — Firefly's PUT is a
  replace, not a merge, except for fields where omission means
  "leave as-is" (the spec calls those out per-field, e.g.
  account location: omitting = keep, sending `null` = clear). We
  will send everything we know to avoid surprises.
- **Delete:** `DELETE /v1/<thing>/{id}`. 204 No Content. Some
  cascades:
  - Deleting a `rule_group` deletes its rules.
  - Deleting a `category`/`budget`/`tag` unsets it from related
    transactions but does not delete the transactions.
  - Deleting an `account` of type `asset` deletes its transactions.
    **This is destructive and irreversible** — the provider must put a
    big `lifecycle { prevent_destroy = true }`-style warning in the
    resource docs and consider exposing a `safe_delete` knob that
    refuses to delete asset accounts with non-zero balance.
- **Per-field "omit vs null" semantics on update.** Spec is
  inconsistent. Documented examples:
  - `account.opening_balance_date`: nullable, omitting clears? Not
    stated — *test before relying on either*.
  - `account.latitude/longitude/zoom_level`: omitting = keep,
    null = remove (spec is explicit).
  - `account.opening_balance`: silently coupled to
    `opening_balance_date` — sending one without the other can 422.
  - `rule.triggers`/`actions`: PUT replaces the whole array. There
    is no PATCH for individual triggers. The provider must always
    submit the full desired list.

  **Mitigation:** when in doubt, send the field with its current
  value rather than omitting it. The provider's update path
  reads-modify-writes from the planned state, not a sparse patch.
- **Server-side mutation of submitted values.** Several fields are
  normalised on store/update:
  - `iban` is uppercased and stripped of spaces.
  - `currency_code` resolves to `currency_id`; the response carries
    both, and they may not equal what was sent if the user typed a
    code with wrong case.
  - `auto_budget_amount` numeric formatting may change
    (`"100"` → `"100.00"`).
  These cause spurious "drift" if the provider naively round-trips.
  **Mitigation:** normalise inputs in the plan modifier
  (uppercase iban; format amounts to 2dp) so plan = server state.
- **Plural type names in JSON:API.** `data.type` is plural
  (`"accounts"`, `"categories"`, `"tags"`, `"budgets"`, `"rules"`,
  `"rule_groups"`). Not load-bearing for the provider but good to
  sanity-check before unmarshaling.
- **`rule_group` deletion when rules exist:** allowed, cascades to
  rules. Document this. Terraform's own dependency graph will not
  prevent it — the user must explicitly `depends_on` the rules they
  want preserved (impossible here, since they live inside the
  group).

## 6. Error shape

All errors return a JSON body. Two shapes observed:

```json
// 422 validation error
{ "message": "The given data was invalid.",
  "errors": { "name": ["The name field is required."] } }
```

```json
// 401/403/404/500
{ "message": "Unauthenticated." }
```

Provider HTTP client should decode this into a typed `APIError`
that exposes `Status int`, `Message string`, `Errors map[string][]string`,
and `TraceID string` (echoed back from `X-Trace-Id`). Diagnostics
should print the full thing — Firefly's error messages are useful.

## 7. Useful endpoints we are *not* turning into resources but want as data sources or lookups

- `GET /v1/currencies` — to validate `currency_code` inputs without
  hitting 422. Optional; can also rely on server-side validation.
- `GET /v1/accounts?type=asset|expense|...` — handy for "find the
  account by name" data source.
- `GET /v1/categories`, `GET /v1/budgets`, `GET /v1/tags`,
  `GET /v1/rule-groups`, `GET /v1/rules` — list endpoints supporting
  `?page=&limit=`. Provide data sources `fireflyiii_<thing>` (lookup
  by name/title returning ID) for each in-scope resource.

## 8. Things this provider deliberately will NOT do (v0)

- No transaction management. (Belongs in an importer, not in
  declarative IaC.)
- No piggy bank / bill / recurrence management.
- No user or system-admin endpoints.
- No webhooks management. (Possibly a v0.x addition — webhooks are
  declarative-friendly, but out of the user's stated scope.)
- No OAuth2 authorization-code support.
- No automatic retry/backoff. If a single Firefly call fails, the
  Terraform run fails. (Firefly is local — failures are signal, not
  noise.)

## 9. Prior art

- `renescheepers/terraform-provider-firefly3` (GitHub, 2★, last
  updated 2026-02-28). Uses `terraform-plugin-framework`. Implements
  only `category`, `rule`, `rule_group`. Has a minimal in-repo
  `internal/client`. Worth reading for layout reference, **not** to
  fork — we want broader coverage and a generated client.
- `jreyesr/terraform-provider-firefly` (2023, "toy", abandoned).
  Ignorable.
- `gofireflyio/terraform-provider-firefly` — **different Firefly**
  (firefly.ai cloud cost), name collision only.

Implication for our naming: avoid `firefly` and `firefly3` to dodge
both collisions. Use `fireflyiii` (matches the canonical project
name "Firefly III") as the provider type, addressable in HCL as
`fireflyiii_<resource>`.
