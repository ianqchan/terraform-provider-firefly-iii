terraform {
  required_version = ">= 1.5"
  required_providers {
    fireflyiii = {
      source  = "terraform.quanianitis.com/ian-cq/firefly-iii"
      version = "~> 0.1"
    }
  }
}

provider "fireflyiii" {
  # base_url and token sourced from FIREFLYIII_BASE_URL / FIREFLYIII_TOKEN.
}

# A minimal smoke-test set: one of each resource the v0 provider supports.
# Run with FIREFLYIII_BASE_URL and FIREFLYIII_TOKEN set, plus a
# terraform-rc that dev_overrides this provider to the local binary:
#
#   cat > ~/.terraformrc <<EOF
#   provider_installation {
#     dev_overrides {
#       "ian-cq/firefly-iii" = "/home/quanianitis/go/bin"
#     }
#     direct {}
#   }
#   EOF
#
# Then: terraform plan
#
# Note: with dev_overrides Terraform skips `init`; running `apply`
# against the real Firefly instance will create real records. Use
# `plan` for the smoke test.

resource "fireflyiii_category" "demo_groceries" {
  name  = "tf-demo-groceries"
  notes = "Created by terraform-provider-firefly-iii smoke test."
}

resource "fireflyiii_tag" "demo_recurring" {
  tag         = "tf-demo-recurring"
  description = "Marks recurring transactions."
}

resource "fireflyiii_budget" "demo_food" {
  name  = "tf-demo-food"
  notes = "Demo budget."
}

resource "fireflyiii_budget_limit" "demo_food_jan" {
  budget_id     = fireflyiii_budget.demo_food.id
  start         = "2026-01-01"
  end           = "2026-01-31"
  amount        = "300.00"
  currency_code = "MYR"
}

resource "fireflyiii_account" "demo_cash" {
  name          = "tf-demo-cash-wallet"
  type          = "asset"
  account_role  = "cashWalletAsset"
  currency_code = "MYR"
}

resource "fireflyiii_rule_group" "demo_grp" {
  title       = "tf-demo-rules"
  description = "Demo rule group."
}

resource "fireflyiii_rule" "demo_tag_groceries" {
  title         = "tf-demo: tag groceries"
  rule_group_id = fireflyiii_rule_group.demo_grp.id
  trigger       = "store-journal"
  strict        = true

  triggers {
    type  = "description_contains"
    value = "grocer"
  }

  actions {
    type  = "set_category"
    value = fireflyiii_category.demo_groceries.name
  }
  actions {
    type  = "add_tag"
    value = fireflyiii_tag.demo_recurring.tag
  }
}
