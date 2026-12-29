// SPDX-License-Identifier: Elastic-2.0

package enablebanking

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"regexp"
	"strings"
	"time"
	"unicode"

	eb "github.com/ostendorf-cloud/enablebanking-go"

	"github.com/ostendorf-cloud/cashflut/internal/bank"
	"github.com/ostendorf-cloud/cashflut/internal/title"
)

var (
	amountPattern   = regexp.MustCompile(`^-?[0-9]{1,15}(\.[0-9]{1,4})?$`)
	currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)
)

// signed sets the sign of a valid amount. Zero carries none.
func signed(amount string, negative bool) string {
	amount = strings.TrimPrefix(amount, "-")
	if negative && strings.Trim(amount, "0.") != "" {
		return "-" + amount
	}

	return amount
}

func mapAccount(a eb.AccountResource) bank.Account {
	// XXX is the code for no currency. Failing here would lose a session whose code is spent.
	currency := strings.ToUpper(a.Currency)
	if !currencyPattern.MatchString(currency) {
		currency = "XXX"
	}

	kind, uncertain := accountKind(a.CashAccountType, a.Details, a.Product)

	return bank.Account{
		UID:                a.UID,
		IdentificationHash: a.IdentificationHash,
		IBAN:               a.AccountID.IBAN,
		Currency:           currency,
		Kind:               kind,
		KindUncertain:      uncertain,
	}
}

// accountKind reads the kind from the code and the words of the product, and reports whether that is
// uncertain. CACC is the code of any account without a code of its own, so it needs a word to be sure.
func accountKind(code, details, product string) (string, bool) {
	fallback := bank.KindOther
	switch code {
	case "CARD":
		fallback = bank.KindCard
	case "LOAN":
		fallback = bank.KindLoan
	case "CACC":
		fallback = bank.KindCurrent
	case "SVGS":
		fallback = bank.KindSavings
	}
	hint := ""
	for _, word := range strings.FieldsFunc(strings.ToLower(details+" "+product), func(r rune) bool { return !unicode.IsLetter(r) }) {
		var kind string
		switch word {
		case "girokonto", "giro":
			kind = bank.KindCurrent
		case "tagesgeld", "tagesgeldkonto", "sparkonto":
			kind = bank.KindSavings
		case "festgeld", "festgeldkonto":
			kind = bank.KindFixedTerm
		case "kreditkarte", "kreditkartenkonto":
			kind = bank.KindCard
		default:
			continue
		}
		if hint != "" && hint != kind {
			return fallback, true
		}
		hint = kind
	}
	if code == "CARD" || code == "LOAN" {
		return fallback, hint != "" && hint != fallback
	}
	if hint == "" {
		return fallback, code != "SVGS"
	}
	if code == "SVGS" && hint != bank.KindFixedTerm {
		return fallback, hint != bank.KindSavings
	}
	return hint, false
}

func mapPage(in []eb.Transaction, from, currency string) bank.Page {
	rows := make([]bank.Transaction, 0, len(in))
	var refused []bank.Refusal
	for _, t := range in {
		booked := t.IsBooked()
		if !booked && !t.IsPending() && t.Status != eb.TransactionStatusHold {
			continue
		}
		date := formatDate(t.BookingDate)
		if date == "" {
			date = formatDate(t.ValueDate)
		}
		if date == "" {
			date = formatDate(t.TransactionDate)
		}
		if booked && date != "" && date < from {
			continue
		}

		amount, unit, shape := transactionAmount(t.Raw, currency)
		if date == "" || amount == "" || unit == "" || (t.CreditDebitIndicator != eb.CreditDebitDebit && t.CreditDebitIndicator != eb.CreditDebitCredit) {
			refused = append(refused, shape)
			continue
		}
		rows = append(rows, mapTransaction(t, date, amount, unit))
	}
	return bank.Page{Entries: rows, Refused: refused, Shape: entryShape(in)}
}

// entryShape counts the fields under names of its own, so no text of the bank reaches a log line.
func entryShape(in []eb.Transaction) bank.EntryShape {
	shape := bank.EntryShape{Count: len(in), Fields: map[string]int{}}
	for _, t := range in {
		if t.IsBooked() {
			shape.Booked++
		} else if t.IsPending() || t.Status == eb.TransactionStatusHold {
			shape.Pending++
		}
		party, account := t.Debtor, t.DebtorAccount
		if t.CreditDebitIndicator == eb.CreditDebitDebit {
			party, account = t.Creditor, t.CreditorAccount
		}
		for name, present := range map[string]bool{
			"entry_reference":           t.EntryReference != "",
			"booking_date":              !t.BookingDate.IsZero(),
			"booking_time":              !bookedAt(t).IsZero(),
			"value_date":                !t.ValueDate.IsZero(),
			"counterparty_name":         strings.TrimSpace(party.Name) != "",
			"counterparty_iban":         account.IBAN != "",
			"remittance_information":    strings.TrimSpace(strings.Join(t.RemittanceInformation, "")) != "",
			"note":                      strings.TrimSpace(t.Note) != "",
			"bank_code":                 t.BankTransactionCode.Code != "",
			"bank_code_description":     strings.TrimSpace(t.BankTransactionCode.Description) != "",
			"merchant_category_code":    t.MerchantCategoryCode != "",
			"balance_after_transaction": balanceAfter(t.Raw) != nil,
		} {
			if present {
				shape.Fields[name]++
			}
		}
	}
	return shape
}

// The codes of ISO 20022, as the API gives them: the family in code and the sub-family in sub_code,
// or all of it in one of them. A bank may send a numbering of its own, which says nothing here.
var (
	// Miscellaneous credit and debit operations of an account, and fixed-term deposits.
	interestCode = regexp.MustCompile(`^((ACMT-)?(MCOP|MDOP)|(LDAS-)?FTDP)-INTR$`)
	cardCode     = regexp.MustCompile(`^(PMNT-)?CCRD-POS[CDP]$`)
	transferCode = regexp.MustCompile(`^(PMNT-)?(ICDT|RCDT|IRCT|RRCT)(-ESCT)?$`)
	tradeCode    = regexp.MustCompile(`^(SECU-)?SETT-TRAD$`)
)

func codeKind(c eb.BankTransactionCode, direction eb.CreditDebitIndicator) string {
	code := strings.Join(strings.FieldsFunc(strings.ToUpper(c.Code+" "+c.SubCode), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}), "-")
	switch {
	case interestCode.MatchString(code):
		return title.Interest
	case cardCode.MatchString(code):
		return title.CardPayment
	case transferCode.MatchString(code):
		return title.Transfer
	case tradeCode.MatchString(code) && direction == eb.CreditDebitDebit:
		return title.Buy
	case tradeCode.MatchString(code) && direction == eb.CreditDebitCredit:
		return title.Sell
	}
	return ""
}

// entryTitle returns what names an entry without a counterparty and a purpose. References, agents
// and card numbers identify and do not name, so they are left out.
func entryTitle(t eb.Transaction) (text, kind string) {
	text = title.First(t.Note, t.BankTransactionCode.Description)
	kind = codeKind(t.BankTransactionCode, t.CreditDebitIndicator)
	switch {
	case kind != "":
	case t.CreditDebitIndicator == eb.CreditDebitDebit:
		kind = title.Expense
	case t.CreditDebitIndicator == eb.CreditDebitCredit:
		kind = title.Income
	}
	return text, kind
}

// bookedAt returns the booking date when the bank gives a time with it, else zero. The library reads
// a plain date as midnight, which orders nothing.
func bookedAt(t eb.Transaction) time.Time {
	var entry struct {
		BookingDate jsontext.Value `json:"booking_date"`
	}
	if t.BookingDate.IsZero() || json.Unmarshal(t.Raw, &entry) != nil || len(entry.BookingDate) <= len(`"2006-01-02"`) {
		return time.Time{}
	}
	return t.BookingDate
}

func formatDate(d time.Time) string {
	if d.IsZero() {
		return ""
	}

	return d.Format(time.DateOnly)
}

func mapTransaction(t eb.Transaction, booking, amount, unit string) bank.Transaction {
	row := bank.Transaction{
		Booked:               t.IsBooked(),
		Reference:            t.EntryReference,
		BookingDate:          booking,
		ValueDate:            formatDate(t.ValueDate),
		Currency:             unit,
		Purpose:              strings.Join(t.RemittanceInformation, " "),
		BankCode:             t.BankTransactionCode.Code,
		MerchantCategoryCode: t.MerchantCategoryCode,
		Raw:                  t.Raw,
		BookedAt:             bookedAt(t),
		BalanceAfter:         balanceAfter(t.Raw),
	}
	row.TitleText, row.TitleKind = entryTitle(t)

	// The indicator alone gives the direction.
	if t.CreditDebitIndicator == eb.CreditDebitDebit {
		row.Amount = signed(amount, true)
		row.CounterpartyName, row.CounterpartyIBAN = t.Creditor.Name, t.CreditorAccount.IBAN
	} else {
		row.Amount = signed(amount, false)
		row.CounterpartyName, row.CounterpartyIBAN = t.Debtor.Name, t.DebtorAccount.IBAN
	}
	return row
}

var ratePattern = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)

// StoredDetails reads individual fields so that a malformed optional value affects only that field.
func (p *Provider) StoredDetails(raw []byte) bank.Details {
	var t eb.Transaction
	if json.Unmarshal(raw, &t) != nil {
		return bank.Details{}
	}
	d := bank.Details{
		DebtorName: t.Debtor.Name, CreditorName: t.Creditor.Name, TransactionDate: formatDate(t.TransactionDate),
		EntryReference: t.EntryReference, ReferenceNumber: t.ReferenceNumber,
		BankDescription: t.BankTransactionCode.Description, BankSubcode: t.BankTransactionCode.SubCode, Note: t.Note,
	}
	if b := t.BalanceAfterTransaction; b != nil && amountPattern.MatchString(b.Value) && currencyPattern.MatchString(b.Currency) {
		d.BalanceAfter, d.BalanceCurrency = b.Value, b.Currency
	}
	var extra struct {
		Original jsontext.Value `json:"original_amount"`
		End      jsontext.Value `json:"end_to_end_id"`
	}
	if json.Unmarshal(raw, &extra) == nil {
		var original eb.Amount
		if json.Unmarshal(extra.Original, &original) == nil && amountPattern.MatchString(original.Value) && currencyPattern.MatchString(original.Currency) {
			d.OriginalAmount, d.OriginalCurrency = original.Value, original.Currency
		}
		var end string
		if json.Unmarshal(extra.End, &end) == nil {
			d.EndToEndID = end
		}
	}
	var exchange struct {
		Rate string `json:"exchange_rate"`
		Unit string `json:"unit_currency"`
		Kind string `json:"rate_type"`
	}
	if json.Unmarshal(t.ExchangeRate, &exchange) == nil && ratePattern.MatchString(exchange.Rate) {
		d.ExchangeRate, d.RateType = exchange.Rate, exchange.Kind
		if currencyPattern.MatchString(exchange.Unit) {
			d.UnitCurrency = exchange.Unit
		}
	}
	return d
}
