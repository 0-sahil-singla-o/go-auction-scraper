package scraper

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"go-auction-scraper/internal/domain"
)

var (
	// Matches signed/parenthesized currency values. '$' / '§' are unconditional; OCR-misread 'S' must
	// be uppercase and not trailing an alphabetic word (avoids matching "lines 2"). Horizontal whitespace
	// ([ \t]*) prevents a blank '$' at end-of-line from matching the next line's number (e.g. "$\n6.").
	dollarMoneyRegex  = regexp.MustCompile(`(\(?-?[ \t]*(?:\$|§)[ \t]*-?[ \t]*\(?[\d,]+(?:\.\d{1,2})?\)?|\$?\(?-?[ \t]*(?:^|[^A-Za-z])S[ \t]*-?[ \t]*\(?[\d,]+(?:\.\d{1,2})?\)?)`)
	bareSignedMoneyRe = regexp.MustCompile(`(?:^|[ \t])(-[ \t]*[\d,]+(?:\.\d{1,2})?|\([\d,]+(?:\.\d{1,2})?\))(?:[ \t\r\n]|$)`)
	zeroDashRegex     = regexp.MustCompile(`(?:\$|§|(?:^|[^A-Za-z])S)[ \t]*-+|(?i:\bn[ \t]*/[ \t]*a\b|\bnone\b)`)

	line1StartRegex = regexp.MustCompile(`(?i)(?:^|\n)\s*1[.,:;)]?\s*Fair\s+market\s+value`)
	line2StartRegex = regexp.MustCompile(`(?i)(?:^|\n)\s*2[.,:;)]?\s*Updated\s+debt`)
	line3StartRegex = regexp.MustCompile(`(?i)(?:^|\n)\s*3[.,:;)]?\s*(?:Amount\s+of\s+)?Condominium`)
	line4StartRegex = regexp.MustCompile(`(?i)(?:^|\n)\s*4[.,:;)]?\s*List\s+(?:other|total)\s+`)
	line5StartRegex = regexp.MustCompile(`(?i)(?:^|\n)\s*5[.,:;)]?\s*Total\s+debt`)
	line6StartRegex = regexp.MustCompile(`(?i)(?:^|\n)\s*6[.,:;)]?\s*Equity`)
	line7StartRegex = regexp.MustCompile(`(?i)(?:^|\n)\s*7[.,:;)]?\s*List\s+the\s+total\s+amount`)
	line8StartRegex = regexp.MustCompile(`(?i)(?:^|\n)\s*8[.,:;)]?\s*Attorney`)

	// Fallback label regexes when numbered anchors are obscured by heavy OCR noise.
	fallbackFMVRegex        = regexp.MustCompile(`(?s)(?i:Fair\s+market\s+value)[\s\S]{0,300}?((?:\$|§|(?:^|[^A-Za-z])S)[ \t]*-?[\d,]+(?:\.\d{1,2})?)`)
	fallbackUpdatedRegex    = regexp.MustCompile(`(?i:Updated\s+debt)[^\n\r]*?((?:\$|§|(?:^|[^A-Za-z])S)[ \t]*-?[\d,]+(?:\.\d{1,2})?)`)
	fallbackTotalDebtRegex  = regexp.MustCompile(`(?i:Total\s+debt)[^\n\r]*?((?:\$|§|(?:^|[^A-Za-z])S)[ \t]*-?[\d,]+(?:\.\d{1,2})?)`)
	fallbackEquityRegex     = regexp.MustCompile(`(?:6[.,:;)]?\s*)?(?i:Equity)\s*:[^\n\r]{0,120}?(-?[ \t]*(?:\$|§|(?:^|[^A-Za-z])S)[ \t]*-?[\d,]+(?:\.\d{1,2})?|\(?(?:\$|§|(?:^|[^A-Za-z])S)[ \t]*[\d,]+(?:\.\d{1,2})?\)?|\$[ \t]*-)`)
	fallbackSubsequentRegex = regexp.MustCompile(`(?i:encumbrances\s+subsequent)[^\n\r]{0,120}?((?:\$|§|(?:^|[^A-Za-z])S)[ \t]*[\d,]+(?:\.\d{1,2})?|\$[ \t]*-|(?i:\bn[ \t]*/[ \t]*a\b|\bnone\b))`)
)

// ParseWorksheetText extracts JD-CV-77 financial lines using section-bounded parsing and
// accounting self-healing (no AI fallback needed). Returns complete=true when FMV, UpdatedDebt,
// and TotalDebt are all resolved.
func ParseWorksheetText(rawText string) (domain.ExtractedWorksheetFields, bool) {
	normalized := normalizeWorksheetText(rawText)
	var out domain.ExtractedWorksheetFields

	sec1 := sliceSection(normalized, line1StartRegex, line2StartRegex)
	sec2 := sliceSection(normalized, line2StartRegex, line3StartRegex)
	sec3 := sliceSection(normalized, line3StartRegex, line4StartRegex)
	sec4 := sliceSection(normalized, line4StartRegex, line5StartRegex)
	sec5 := sliceSection(normalized, line5StartRegex, line6StartRegex)
	sec6 := sliceSection(normalized, line6StartRegex, line7StartRegex)
	sec7 := sliceSection(normalized, line7StartRegex, line8StartRegex)

	fmv, hasFMV := parseAmountFromSection(sec1, false)
	if !hasFMV {
		fmv, hasFMV = parseAmountFromFallback(normalized, fallbackFMVRegex, false)
	}

	updatedDebt, hasUpdated := parseAmountFromSection(sec2, false)
	if !hasUpdated {
		updatedDebt, hasUpdated = parseAmountFromFallback(normalized, fallbackUpdatedRegex, false)
	}

	condoLien, _ := parseAmountFromSection(sec3, true)
	priorEnc, _ := parseAmountFromSection(sec4, true)

	totalDebt, hasTotal := parseAmountFromSection(sec5, false)
	if !hasTotal {
		totalDebt, hasTotal = parseAmountFromFallback(normalized, fallbackTotalDebtRegex, false)
	}

	equity, hasEquity := parseAmountFromSection(sec6, true)
	if !hasEquity {
		equity, hasEquity = parseAmountFromFallback(normalized, fallbackEquityRegex, true)
	}

	subsequent, hasSub := parseAmountFromSection(sec7, true)
	if !hasSub {
		subsequent, _ = parseAmountFromFallback(normalized, fallbackSubsequentRegex, true)
	}

	// Accounting self-healing using JD-CV-77 identities:
	//   Line 5 (Total Debt) = Line 2 + Line 3 + Line 4
	//   Line 6 (Equity)     = Line 1 (FMV) - Line 5 (Total Debt)
	if !hasTotal {
		if hasUpdated {
			totalDebt = roundCents(updatedDebt + condoLien + priorEnc)
			hasTotal = true
			out.Warnings = append(out.Warnings, "computed Line 5 (Total Debt) from Lines 2-4")
		} else if hasFMV && hasEquity {
			totalDebt = roundCents(fmv - equity)
			hasTotal = true
			out.Warnings = append(out.Warnings, "computed Line 5 (Total Debt) from Line 1 - Line 6")
		}
	}

	if !hasUpdated && hasTotal {
		updatedDebt = roundCents(totalDebt - condoLien - priorEnc)
		hasUpdated = true
		out.Warnings = append(out.Warnings, "computed Line 2 (Updated Debt) from Line 5")
	}

	if !hasEquity && hasFMV && hasTotal {
		equity = roundCents(fmv - totalDebt)
		hasEquity = true
		out.Warnings = append(out.Warnings, "computed Line 6 (Equity) from Line 1 - Line 5")
	}

	// If Line 6 had an obvious negative/mismatch while Line 1 and Line 5 are valid, flag for inspection.
	if hasFMV && hasTotal && hasEquity {
		expected := roundCents(fmv - totalDebt)
		if math.Abs(expected-equity) > 5.0 {
			out.Warnings = append(out.Warnings, "Line 6 differs from (Line 1 - Line 5); keeping worksheet value")
		}
	}

	out.FairMarketValue = roundCents(fmv)
	out.UpdatedDebt = roundCents(updatedDebt)
	out.TotalDebt = roundCents(totalDebt)
	out.WorksheetEquity = roundCents(equity)
	out.SubsequentEncumbrances = roundCents(subsequent)
	out.TrueEquity = roundCents(equity - subsequent)

	complete := hasFMV && hasUpdated && hasTotal
	return out, complete
}

func normalizeWorksheetText(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = strings.Join(strings.Fields(line), " ")
	}
	return strings.Join(lines, "\n")
}

func sliceSection(text string, startRe, endRe *regexp.Regexp) string {
	startLoc := startRe.FindStringIndex(text)
	if startLoc == nil {
		return ""
	}
	rest := text[startLoc[0]:]
	if endRe == nil {
		return rest
	}
	// Search for end anchor after the start match so identical prefixes don't zero-slice.
	offset := startLoc[1] - startLoc[0]
	if offset < len(rest) {
		if endLoc := endRe.FindStringIndex(rest[offset:]); endLoc != nil {
			return rest[:offset+endLoc[0]]
		}
	}
	return rest
}

func parseAmountFromSection(section string, allowZeroDash bool) (float64, bool) {
	if strings.TrimSpace(section) == "" {
		return 0, false
	}

	for _, re := range []*regexp.Regexp{dollarMoneyRegex, bareSignedMoneyRe} {
		matches := re.FindAllString(section, -1)
		for _, m := range matches {
			if val, ok := parseSignedMoney(m); ok {
				return val, true
			}
		}
	}

	if allowZeroDash && zeroDashRegex.MatchString(section) {
		return 0, true
	}
	return 0, false
}

func parseAmountFromFallback(text string, re *regexp.Regexp, allowZeroDash bool) (float64, bool) {
	m := re.FindStringSubmatch(text)
	if len(m) < 2 {
		return 0, false
	}
	if val, ok := parseSignedMoney(m[1]); ok {
		return val, true
	}
	if allowZeroDash && zeroDashRegex.MatchString(m[1]) {
		return 0, true
	}
	return 0, false
}

func parseSignedMoney(raw string) (float64, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, false
	}

	negative := strings.Contains(s, "-") || (strings.Contains(s, "(") && strings.Contains(s, ")"))

	var digits strings.Builder
	hasDigit := false
	for _, r := range s {
		if (r >= '0' && r <= '9') || r == '.' {
			digits.WriteRune(r)
			if r >= '0' && r <= '9' {
				hasDigit = true
			}
		}
	}
	if !hasDigit {
		return 0, false
	}

	val, err := strconv.ParseFloat(digits.String(), 64)
	if err != nil {
		return 0, false
	}
	if negative {
		val = -val
	}
	return val, true
}

func roundCents(v float64) float64 {
	return math.Round(v*100) / 100
}
