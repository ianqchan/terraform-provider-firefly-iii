package firefly

// Enumerations extracted from the Firefly III OpenAPI v1 spec (vv6.6.2).
// See research/API-NOTES.md §4 for sources. When Firefly ships a new
// minor release, refresh by running yq against the new spec and diffing.
// A code generator is a documented follow-up (see PLAN.md §4).

// ShortAccountTypeProperty: account.type on write/read.
// The spec lists `import`, `initial-balance`, and `reconciliation` but
// notes they cannot be set manually. ValidAccountTypeWritable rejects
// those.
const (
	AccountTypeAsset           = "asset"
	AccountTypeExpense         = "expense"
	AccountTypeImport          = "import"
	AccountTypeRevenue         = "revenue"
	AccountTypeCash            = "cash"
	AccountTypeLiability       = "liability"
	AccountTypeLiabilities     = "liabilities"
	AccountTypeInitialBalance  = "initial-balance"
	AccountTypeReconciliation  = "reconciliation"
)

// ValidAccountTypesWritable is the subset users may set via the API.
var ValidAccountTypesWritable = []string{
	AccountTypeAsset,
	AccountTypeExpense,
	AccountTypeRevenue,
	AccountTypeCash,
	AccountTypeLiability,
	AccountTypeLiabilities,
}

// AccountRoleProperty: mandatory only when type=asset.
var ValidAccountRoles = []string{
	"defaultAsset",
	"sharedAsset",
	"savingAsset",
	"ccAsset",
	"cashWalletAsset",
}

// CreditCardTypeProperty: mandatory only when account_role=ccAsset.
// Yes, the only legal value is "monthlyFull".
var ValidCreditCardTypes = []string{"monthlyFull"}

// LiabilityTypeProperty: mandatory when type=liability.
var ValidLiabilityTypes = []string{"loan", "debt", "mortgage"}

// LiabilityDirectionProperty.
var ValidLiabilityDirections = []string{"credit", "debit"}

// InterestPeriodProperty: mandatory when type=liability.
var ValidInterestPeriods = []string{
	"daily", "weekly", "monthly", "quarterly", "half-year", "yearly",
}

// AutoBudgetType.
var ValidAutoBudgetTypes = []string{"reset", "rollover", "none"}

// AutoBudgetPeriod.
var ValidAutoBudgetPeriods = []string{
	"daily", "weekly", "monthly", "quarterly", "half-year", "yearly",
}

// RuleTriggerType: when the rule fires.
var ValidRuleTriggerTypes = []string{
	"store-journal", "update-journal", "manual-activation",
}

// RuleTriggerKeyword: type of an individual trigger inside a rule.
// Spec is the source of truth; this list is the union of values seen
// in vv6.6.2's RuleTriggerKeyword enum.
var ValidRuleTriggerKeywords = []string{
	"from_account_starts", "from_account_ends", "from_account_is", "from_account_contains",
	"to_account_starts", "to_account_ends", "to_account_is", "to_account_contains",
	"amount_less", "amount_exactly", "amount_more",
	"description_starts", "description_ends", "description_contains", "description_is",
	"transaction_type",
	"category_is", "budget_is", "tag_is", "currency_is",
	"has_attachments",
	"has_no_category", "has_any_category",
	"has_no_budget", "has_any_budget",
	"has_no_tag", "has_any_tag",
	"notes_contains", "notes_starts", "notes_end", "notes_are",
	"no_notes", "any_notes",
	"source_account_is", "destination_account_is",
	"source_account_starts", "source_account_ends", "source_account_contains",
	"destination_account_starts", "destination_account_ends", "destination_account_contains",
	"reconciled", "exists",
	"journal_id",
	"date_on", "date_before", "date_after",
	"interest_date_on", "interest_date_before", "interest_date_after",
	"book_date_on", "book_date_before", "book_date_after",
	"process_date_on", "process_date_before", "process_date_after",
	"due_date_on", "due_date_before", "due_date_after",
	"payment_date_on", "payment_date_before", "payment_date_after",
	"invoice_date_on", "invoice_date_before", "invoice_date_after",
	"created_at_on", "created_at_before", "created_at_after",
	"updated_at_on", "updated_at_before", "updated_at_after",
	"foreign_amount_less", "foreign_amount_more", "foreign_amount_exactly",
	"foreign_amount_is",
	"foreign_currency_is",
	"id",
	"external_id",
	"internal_reference",
	"bill_is",
	"external_url_contains", "external_url_starts", "external_url_ends", "external_url_is",
	"attachment_name_is", "attachment_name_contains", "attachment_name_starts", "attachment_name_ends",
	"attachment_notes_are", "attachment_notes_contains", "attachment_notes_starts", "attachment_notes_ends",
	"user_action",
}

// RuleActionKeyword: type of an individual action inside a rule.
var ValidRuleActionKeywords = []string{
	"user_action",
	"set_category", "clear_category",
	"set_budget", "clear_budget",
	"add_tag", "remove_tag", "remove_all_tags",
	"set_description", "append_description", "prepend_description",
	"set_source_account", "set_destination_account",
	"set_notes", "append_notes", "prepend_notes", "clear_notes",
	"link_to_bill",
	"convert_withdrawal", "convert_deposit", "convert_transfer",
	"delete_transaction",
	// Additional actions documented in newer Firefly minor releases.
	// Safe to include even on older instances - server validates.
	"switch_source_destination",
	"update_piggy",
	"set_external_id", "set_internal_reference", "set_external_url",
	"clear_external_id", "clear_internal_reference", "clear_external_url",
	"set_bill", "clear_bill",
}

// Contains is a tiny helper used by validators.
func Contains(haystack []string, needle string) bool {
	for _, v := range haystack {
		if v == needle {
			return true
		}
	}
	return false
}
