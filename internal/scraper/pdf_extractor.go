package scraper

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"go-auction-scraper/internal/domain"

	"github.com/ledongthuc/pdf"
)

const minWorksheetTextLen = 300

// MultiStagePDFExtractor implements domain.PDFExtractor with a 3-stage waterfall (no AI):
//  1. pdftotext -layout (Poppler CLI)
//  2. Pure-Go PDF parser fallback (github.com/ledongthuc/pdf)
//  3. pdftoppm -> PNG -> tesseract OCR
type MultiStagePDFExtractor struct {
	cmdTimeout time.Duration
	logger     *slog.Logger
}

// NewMultiStagePDFExtractor constructs a 3-stage PDF extractor.
func NewMultiStagePDFExtractor(cmdTimeout time.Duration, logger *slog.Logger) *MultiStagePDFExtractor {
	if cmdTimeout <= 0 {
		cmdTimeout = 45 * time.Second
	}
	return &MultiStagePDFExtractor{
		cmdTimeout: cmdTimeout,
		logger:     logger,
	}
}

// Extract runs the 3-stage waterfall against pdfBytes until required financial fields are complete.
func (e *MultiStagePDFExtractor) Extract(
	ctx context.Context,
	pdfBytes []byte,
	docketNumber string,
) (domain.ExtractedWorksheetFields, error) {
	if len(pdfBytes) == 0 {
		return domain.ExtractedWorksheetFields{}, fmt.Errorf("empty pdf buffer for %s", docketNumber)
	}

	cleanDocket := domain.CleanDocket(docketNumber)
	tmpFile, err := os.CreateTemp("", fmt.Sprintf("ws_%s_*.pdf", cleanDocket))
	if err != nil {
		return domain.ExtractedWorksheetFields{}, fmt.Errorf("create temp pdf: %w", err)
	}
	pdfPath := tmpFile.Name()
	defer func() {
		_ = os.Remove(pdfPath)
	}()

	if _, err := tmpFile.Write(pdfBytes); err != nil {
		_ = tmpFile.Close()
		return domain.ExtractedWorksheetFields{}, fmt.Errorf("write temp pdf: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return domain.ExtractedWorksheetFields{}, fmt.Errorf("close temp pdf: %w", err)
	}

	var warnings []string

	// Stage 1: pdftotext -layout
	if text, err := e.extractViaPdftotext(ctx, pdfPath); err != nil {
		warnings = append(warnings, fmt.Sprintf("pdftotext error: %v", err))
	} else if len(strings.TrimSpace(text)) >= minWorksheetTextLen {
		fields, complete := ParseWorksheetText(text)
		if complete {
			fields.ExtractionMethod = "pdftotext"
			fields.OCRUsed = false
			fields.Warnings = append(warnings, fields.Warnings...)
			return fields, nil
		}
		warnings = append(warnings, "pdftotext extracted text but required fields were incomplete")
	} else {
		warnings = append(warnings, fmt.Sprintf("pdftotext text too short (%d chars)", len(strings.TrimSpace(text))))
	}

	// Stage 2: pure-Go PDF parser fallback
	if text, err := extractViaPureGoPDF(pdfBytes); err != nil {
		warnings = append(warnings, fmt.Sprintf("pdf-go error: %v", err))
	} else if len(strings.TrimSpace(text)) >= minWorksheetTextLen {
		fields, complete := ParseWorksheetText(text)
		if complete {
			fields.ExtractionMethod = "pdf-go"
			fields.OCRUsed = false
			fields.Warnings = append(warnings, fields.Warnings...)
			return fields, nil
		}
		warnings = append(warnings, "pdf-go extracted text but required fields were incomplete")
	} else {
		warnings = append(warnings, fmt.Sprintf("pdf-go text too short (%d chars)", len(strings.TrimSpace(text))))
	}

	// Stage 3: pdftoppm -> PNG -> tesseract OCR
	ocrText, err := e.extractViaOCR(ctx, pdfPath, cleanDocket)
	if err != nil {
		warnings = append(warnings, fmt.Sprintf("ocr error: %v", err))
	} else if strings.TrimSpace(ocrText) != "" {
		fields, complete := ParseWorksheetText(ocrText)
		if complete {
			fields.ExtractionMethod = "ocr"
			fields.OCRUsed = true
			fields.Warnings = append(warnings, fields.Warnings...)
			return fields, nil
		}
		warnings = append(warnings, "ocr text extracted but required fields remained incomplete")
	}

	return domain.ExtractedWorksheetFields{
		ExtractionMethod: "failed",
		Warnings:         warnings,
	}, fmt.Errorf("all pdf extraction strategies failed for %s: %s", cleanDocket, strings.Join(warnings, "; "))
}

func (e *MultiStagePDFExtractor) extractViaPdftotext(ctx context.Context, pdfPath string) (string, error) {
	cmdCtx, cancel := context.WithTimeout(ctx, e.cmdTimeout)
	defer cancel()

	cmd := exec.CommandContext(cmdCtx, "pdftotext", "-layout", pdfPath, "-")
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func extractViaPureGoPDF(pdfBytes []byte) (string, error) {
	reader, err := pdf.NewReader(bytes.NewReader(pdfBytes), int64(len(pdfBytes)))
	if err != nil {
		return "", err
	}
	plainReader, err := reader.GetPlainText()
	if err != nil {
		return "", err
	}
	data, err := io.ReadAll(io.LimitReader(plainReader, 2<<20))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (e *MultiStagePDFExtractor) extractViaOCR(ctx context.Context, pdfPath, cleanDocket string) (string, error) {
	imgDir, err := os.MkdirTemp("", fmt.Sprintf("ocr_%s_*", cleanDocket))
	if err != nil {
		return "", fmt.Errorf("create ocr temp dir: %w", err)
	}
	defer func() {
		_ = os.RemoveAll(imgDir)
	}()

	outPrefix := filepath.Join(imgDir, "page")
	ppmCtx, cancelPPM := context.WithTimeout(ctx, e.cmdTimeout)
	defer cancelPPM()

	ppmCmd := exec.CommandContext(ppmCtx, "pdftoppm", "-png", "-r", "150", "-l", "2", pdfPath, outPrefix)
	if err := ppmCmd.Run(); err != nil {
		return "", fmt.Errorf("pdftoppm: %w", err)
	}

	images, err := filepath.Glob(filepath.Join(imgDir, "page*.png"))
	if err != nil || len(images) == 0 {
		return "", fmt.Errorf("pdftoppm produced no page images")
	}
	sort.Strings(images)

	var pages []string
	for _, imgPath := range images {
		tessCtx, cancelTess := context.WithTimeout(ctx, e.cmdTimeout)
		cmd := exec.CommandContext(tessCtx, "tesseract", imgPath, "stdout", "-l", "eng", "--oem", "1", "--psm", "6")
		out, tessErr := cmd.Output()
		cancelTess()
		if tessErr != nil {
			if e.logger != nil {
				e.logger.Warn("tesseract failed for page",
					slog.String("docket", cleanDocket),
					slog.String("page", filepath.Base(imgPath)),
					slog.String("error", tessErr.Error()),
				)
			}
			continue
		}
		pages = append(pages, string(out))
	}

	if len(pages) == 0 {
		return "", fmt.Errorf("tesseract failed on all pages")
	}
	return strings.Join(pages, "\n\n--- PAGE BREAK ---\n\n"), nil
}
