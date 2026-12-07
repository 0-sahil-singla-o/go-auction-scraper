package scraper_test

import (
	"strings"
	"testing"
	"time"

	"go-auction-scraper/internal/scraper"
)

func TestParseTownLinksFromReader(t *testing.T) {
	const sampleHTML = `
	<html><body>
		<table>
			<tr><td><a href="PendPostbyTownDetails.aspx?Town=Amston">Amston</a></td><td>1</td></tr>
			<tr><td><a href="PendPostbyTownDetails.aspx?Town=Bloomfield ">Bloomfield </a></td><td>2</td></tr>
			<tr><td><a href="PendPostbyTownDetails.aspx?Town=Amston">Amston</a></td><td>1</td></tr>
			<tr><td><a href="OtherPage.aspx">Ignore Me</a></td><td>0</td></tr>
		</table>
	</body></html>`

	links, err := scraper.ParseTownLinksFromReader(
		strings.NewReader(sampleHTML),
		"https://sso.eservices.jud.ct.gov/foreclosures/Public/PendPostbyTownList.aspx",
	)
	if err != nil {
		t.Fatalf("ParseTownLinksFromReader error: %v", err)
	}

	if len(links) != 2 {
		t.Fatalf("expected 2 unique town links, got %d: %+v", len(links), links)
	}

	if links[0].Town != "Amston" || links[0].URL != "https://sso.eservices.jud.ct.gov/foreclosures/Public/PendPostbyTownDetails.aspx?Town=Amston" {
		t.Fatalf("unexpected first town link: %+v", links[0])
	}
	if links[1].Town != "Bloomfield" || links[1].URL != "https://sso.eservices.jud.ct.gov/foreclosures/Public/PendPostbyTownDetails.aspx?Town=Bloomfield" {
		t.Fatalf("unexpected second town link: %+v", links[1])
	}
}

func TestParseTownDetailFromReader(t *testing.T) {
	const sampleTownHTML = `
	<html><body>
		<table id="cphBody_GridView1">
			<tr>
				<th>#</th><th>Sale Date</th><th>Docket Number</th><th>Type of Sale & Property Address</th><th>View Notice</th>
			</tr>
			<tr>
				<td>1</td>
				<td><span>01/16/2027<br>12:00PM</span></td>
				<td><a href="PendPostbyDocketNo.aspx?DocketNo=NNHCV266173171S">NNHCV266173171S</a></td>
				<td><span>PUBLIC AUCTION FORECLOSURE SALE: <br> ADDRESS: 4 Pineview Drive Unit 4 Branford, 06405</span></td>
				<td><a href="PendPostDetailPublic.aspx?PostingId=62044">View Full Notice</a></td>
			</tr>
		</table>
	</body></html>`

	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	records, err := scraper.ParseTownDetailFromReader(
		strings.NewReader(sampleTownHTML),
		"Branford",
		"https://sso.eservices.jud.ct.gov/foreclosures/Public/PendPostbyTownDetails.aspx?Town=Branford",
		now,
	)
	if err != nil {
		t.Fatalf("ParseTownDetailFromReader error: %v", err)
	}

	if len(records) != 1 {
		t.Fatalf("expected 1 record, got %d", len(records))
	}

	rec := records[0]
	if rec.DocketNumber != "NNHCV266173171S" {
		t.Errorf("DocketNumber = %q, want NNHCV266173171S", rec.DocketNumber)
	}
	if rec.SaleDate != "01/16/2027 12:00PM" {
		t.Errorf("SaleDate = %q, want %q", rec.SaleDate, "01/16/2027 12:00PM")
	}
	if rec.TypeOfSale != "PUBLIC AUCTION FORECLOSURE SALE:" {
		t.Errorf("TypeOfSale = %q, want %q", rec.TypeOfSale, "PUBLIC AUCTION FORECLOSURE SALE:")
	}
	if rec.PropertyAddress != "4 Pineview Drive Unit 4 Branford, 06405" {
		t.Errorf("PropertyAddress = %q, want %q", rec.PropertyAddress, "4 Pineview Drive Unit 4 Branford, 06405")
	}
	if rec.NormalizedAddr != "4 pineview drive unit 4 branford 06405" {
		t.Errorf("NormalizedAddr = %q", rec.NormalizedAddr)
	}
}
