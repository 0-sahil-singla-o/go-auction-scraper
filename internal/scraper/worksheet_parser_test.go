package scraper_test

import (
	"math"
	"testing"

	"go-auction-scraper/internal/scraper"
)

func TestParseWorksheetText_StandardJDCV77(t *testing.T) {
	const text = `
FORECLOSURE WORKSHEET
JD-CV-77 Rev. 12-16
Name of Case: NATIONSTAR MORTGAGE LLC vs. GIACOMI, ALAN M., et al.

1. Fair market value of property being foreclosed:                               $ 626,000.00
2. Updated debt:                                             $ 495,141.30        As of 08/10/2026
3. Condominium Common Charges Fee Priority Lien Amount:      $ n/a
4. List total encumbrances on the property prior to plaintiff's lien: $ 440.00
5. Total debt as of 08/10/2026 (Add lines 2 through 4):                          $ 495,581.30
6. Equity: (Subtract line 5 from line 1.)                                        $ 130,418.70
7. List the total amount of encumbrances subsequent plaintiff's lien:            $ 451,812.69
8. Attorney's fees:                                          $ 1,925.00
`

	got, complete := scraper.ParseWorksheetText(text)
	if !complete {
		t.Fatalf("expected complete=true, warnings=%v", got.Warnings)
	}
	if got.FairMarketValue != 626000.00 {
		t.Errorf("FMV = %.2f, want 626000.00", got.FairMarketValue)
	}
	if got.UpdatedDebt != 495141.30 {
		t.Errorf("UpdatedDebt = %.2f, want 495141.30", got.UpdatedDebt)
	}
	if got.TotalDebt != 495581.30 {
		t.Errorf("TotalDebt = %.2f, want 495581.30", got.TotalDebt)
	}
	if got.WorksheetEquity != 130418.70 {
		t.Errorf("WorksheetEquity = %.2f, want 130418.70", got.WorksheetEquity)
	}
	if got.SubsequentEncumbrances != 451812.69 {
		t.Errorf("SubsequentEncumbrances = %.2f, want 451812.69", got.SubsequentEncumbrances)
	}
	if math.Abs(got.TrueEquity-(-321393.99)) > 0.01 {
		t.Errorf("TrueEquity = %.2f, want -321393.99", got.TrueEquity)
	}
}

func TestParseWorksheetText_MathSelfHealingAndZeroSubsequent(t *testing.T) {
	// Line 5 and Line 6 numbers smudged/missing; Line 7 is "$ -".
	const ocrNoisy = `
1. Fair market value of property being foreclosed: S 420,000.00
2. Updated debt: $ 210,000.00
3. Condominium Common Charges Fee Priority Lien Amount: $ -
4. List total encumbrances on the property prior to plaintiff's lien: $ 5,000.00
5. Total debt as of 09/01/2026: [unreadable]
6. Equity: (Subtract line 5 from line 1.) [unreadable]
7. List the total amount of encumbrances subsequent plaintiff's lien: $ -
8. Attorney's fees: $ 2,100.00
`

	got, complete := scraper.ParseWorksheetText(ocrNoisy)
	if !complete {
		t.Fatalf("expected math self-healing to complete extraction, warnings=%v", got.Warnings)
	}
	if got.FairMarketValue != 420000.00 {
		t.Errorf("FMV = %.2f, want 420000.00", got.FairMarketValue)
	}
	if got.TotalDebt != 215000.00 {
		t.Errorf("TotalDebt = %.2f, want 215000.00", got.TotalDebt)
	}
	if got.WorksheetEquity != 205000.00 {
		t.Errorf("WorksheetEquity = %.2f, want 205000.00", got.WorksheetEquity)
	}
	if got.SubsequentEncumbrances != 0 {
		t.Errorf("SubsequentEncumbrances = %.2f, want 0", got.SubsequentEncumbrances)
	}
	if got.TrueEquity != 205000.00 {
		t.Errorf("TrueEquity = %.2f, want 205000.00", got.TrueEquity)
	}
}

func TestParseWorksheetText_NegativeEquityFormats(t *testing.T) {
	const parenNeg = `
1. Fair market value of property being foreclosed: $ 300,000.00
2. Updated debt: $ 320,000.00
5. Total debt as of 09/01/2026 (Add lines 2 through 4): $ 320,000.00
6. Equity: (Subtract line 5 from line 1.) ($ 20,000.00)
7. List the total amount of encumbrances subsequent plaintiff's lien: $ 10,000.00
`
	got, complete := scraper.ParseWorksheetText(parenNeg)
	if !complete {
		t.Fatalf("expected complete=true, warnings=%v", got.Warnings)
	}
	if got.WorksheetEquity != -20000.00 {
		t.Errorf("WorksheetEquity = %.2f, want -20000.00", got.WorksheetEquity)
	}
	if got.TrueEquity != -30000.00 {
		t.Errorf("TrueEquity = %.2f, want -30000.00", got.TrueEquity)
	}
}

func TestParseWorksheetText_BlankLine5AndLine7DoNotCaptureNextLineNumber(t *testing.T) {
	// Regression test for JD-CV-77 Rev. 4-26 PDFs where Line 5 '$' or Line 7 '$' is left blank
	// right before "6. Equity" and "8. Attorney's fees".
	const text = `
FORECLOSURE WORKSHEET
JD-CV-77 Rev. 4-26

1. Fair market value of property being foreclosed:
   The appraisal report MUST be dated within 120 days of judgment: $ 151,000.00

2. Updated debt: $ 4,267.30

3. Amount of Condominium Common Charges Fee with priority over plaintiff's lien, if any: $

4. List other encumbrances on the property prior to plaintiff's lien: $

5. Total debt plus encumbrances prior to plaintiff's lien: (Add lines 2 through 4) $

6. Equity: (Subtract line 5 from line 1.) $ 146,732.70

7. List the total amount of encumbrances subsequent to plaintiff's lien: $

8. Attorney's fees: $ 3,000.00
`

	got, complete := scraper.ParseWorksheetText(text)
	if !complete {
		t.Fatalf("expected complete=true, warnings=%v", got.Warnings)
	}
	if got.FairMarketValue != 151000.00 {
		t.Errorf("FMV = %.2f, want 151000.00", got.FairMarketValue)
	}
	if got.TotalDebt != 4267.30 {
		t.Errorf("TotalDebt = %.2f, want 4267.30", got.TotalDebt)
	}
	if got.WorksheetEquity != 146732.70 {
		t.Errorf("WorksheetEquity = %.2f, want 146732.70", got.WorksheetEquity)
	}
	if got.SubsequentEncumbrances != 0 {
		t.Errorf("SubsequentEncumbrances = %.2f, want 0.00", got.SubsequentEncumbrances)
	}
	if got.TrueEquity != 146732.70 {
		t.Errorf("TrueEquity = %.2f, want 146732.70", got.TrueEquity)
	}
}

func TestParseWorksheetText_OCRCommaAndSectionSignAndDoubleDollar(t *testing.T) {
	const ocrText = `
1, Fair market value of property being foreclosed:
The appraisal report (NOT merely the affidavit of the appraiser) MUST be
dated within 120 days of the date of judgment, regardless of whether an
initial judgment is being entered or a judgment is being reopened. § 925,000.00
2. Updated debt: $ $495,220.55
3. Amount of Condominium Common Charges Fee with priority over plaintiff's lien, if any: $ 0.00
4. List other €fcumbrances on the property prior to plaintiff's lien: $ 0.00
5. Total debt plus encumbrances prior to plaintiff's lien: (Add lines 2 through 4) $ 495,220.55
6. Equity: (Subtract line 5 from line 1.) $ $429,779.45
7. List the total amount of encumbrances subsequent to plaintiff's lien: $ 0.00
8. Attorney's fees: $ 8,745.00
`

	got, complete := scraper.ParseWorksheetText(ocrText)
	if !complete {
		t.Fatalf("expected complete=true, warnings=%v", got.Warnings)
	}
	if got.FairMarketValue != 925000.00 {
		t.Errorf("FMV = %.2f, want 925000.00", got.FairMarketValue)
	}
	if got.UpdatedDebt != 495220.55 {
		t.Errorf("UpdatedDebt = %.2f, want 495220.55", got.UpdatedDebt)
	}
	if got.TotalDebt != 495220.55 {
		t.Errorf("TotalDebt = %.2f, want 495220.55", got.TotalDebt)
	}
	if got.TrueEquity != 429779.45 {
		t.Errorf("TrueEquity = %.2f, want 429779.45", got.TrueEquity)
	}
}
