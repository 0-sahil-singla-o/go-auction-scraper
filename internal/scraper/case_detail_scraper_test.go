package scraper_test

import (
	"strings"
	"testing"

	"go-auction-scraper/internal/scraper"
)

func TestParseCaseDetailFromReader_AndPickLatest(t *testing.T) {
	const sampleHTML = `
	<html><body>
		<table>
			<tr>
				<td><span>P-01</span></td>
				<td><span id="ctl00_lblPtyPartyName">NATIONSTAR MORTGAGE LLC</span></td>
			</tr>
			<tr>
				<td><span>D-01</span></td>
				<td><span id="ctl00_CaseDetailParties1_gvParties_ctl04_lblPtyPartyName" style="font-weight:bold;">ALAN M. GIACOMI</span></td>
			</tr>
		</table>
		<table>
			<tr>
				<td>111.00</td><td>03/10/2020</td><td>P</td>
				<td><a href="../DocumentInquiry/DocumentInquiry.aspx?DocumentNo=14613103">FORECLOSURE WORKSHEET JD-CV-77</a></td>
			</tr>
			<tr>
				<td>250.00</td><td>08/13/2026</td><td>P</td>
				<td><a href="../DocumentInquiry/DocumentInquiry.aspx?DocumentNo=33327218">FORECLOSURE WORKSHEET JD-CV-77</a></td>
			</tr>
			<tr>
				<td>180.00</td><td>05/01/2023</td><td>P</td>
				<td><a href="../DocumentInquiry/DocumentInquiry.aspx?DocumentNo=23862307">FORECLOSURE WORKSHEET JD-CV-77</a></td>
			</tr>
		</table>
	</body></html>`

	res, err := scraper.ParseCaseDetailFromReader(
		strings.NewReader(sampleHTML),
		"https://civilinquiry.jud.ct.gov/CaseDetail/PublicCaseDetail.aspx?DocketNo=UWYCV176034914S",
	)
	if err != nil {
		t.Fatalf("ParseCaseDetailFromReader error: %v", err)
	}

	if res.SellerName != "ALAN M. GIACOMI" {
		t.Fatalf("SellerName = %q, want %q", res.SellerName, "ALAN M. GIACOMI")
	}
	if len(res.Worksheets) != 3 {
		t.Fatalf("expected 3 worksheets, got %d", len(res.Worksheets))
	}

	latest := scraper.PickLatestWorksheet(res.Worksheets)
	if latest.Date != "08/13/2026" {
		t.Fatalf("latest.Date = %q, want 08/13/2026", latest.Date)
	}
	wantURL := "https://civilinquiry.jud.ct.gov/DocumentInquiry/DocumentInquiry.aspx?DocumentNo=33327218"
	if latest.URL != wantURL {
		t.Fatalf("latest.URL = %q, want %q", latest.URL, wantURL)
	}
}

func TestValidateCaseDetailReader_RejectsErrorPage(t *testing.T) {
	const errorHTML = `
	<html>
	<head><title>Error Page</title></head>
	<body>
		<div id="ctl00_ContentPlaceHolder1_pnlError">The Page Can Not Be Displayed !</div>
	</body>
	</html>`

	err := scraper.ValidateCaseDetailReader(
		strings.NewReader(errorHTML),
		"https://civilinquiry.jud.ct.gov/ErrorPage.aspx",
	)
	if err == nil {
		t.Fatal("expected ValidateCaseDetailReader to reject ErrorPage.aspx HTML")
	}
}
