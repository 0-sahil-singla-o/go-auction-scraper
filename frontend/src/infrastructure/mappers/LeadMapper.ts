import { LEAD_STATUSES, LeadEntity } from '../../domain/Lead';
import type { LeadInput, LeadMeta, LeadStatus, ScrapeSummary, WorkerHealth } from '../../domain/Lead';

export interface LeadDTO {
  id: number;
  town: string;
  source_url: string;
  docket_number: string;
  sale_date: string;
  type_of_sale: string;
  property_address: string;
  normalized_address: string;
  seller_name: string;
  fair_market_value: number;
  updated_debt: number;
  total_debt: number;
  worksheet_equity: number;
  subsequent_encumbrances: number;
  true_equity: number;
  worksheet_date: string;
  pdf_url: string;
  judicial_docket_url: string;
  extraction_method: string;
  ocr_used: boolean;
  status: string;
  notes: string;
  scraped_at: string;
  updated_at: string;
}

export interface LeadPayloadDTO {
  docket_number: string;
  property_address: string;
  seller_name: string;
  town: string;
  sale_date: string;
  type_of_sale: string;
  fair_market_value: number;
  updated_debt: number;
  total_debt: number;
  worksheet_equity: number;
  subsequent_encumbrances: number;
  true_equity: number;
  worksheet_date: string;
  pdf_url: string;
  judicial_docket_url: string;
  status: string;
  notes: string;
  source_url: string;
}

export interface LeadMetaDTO {
  total: number;
  status_counts?: Record<string, number>;
  towns?: Array<{ town: string; count: number }>;
}

export interface ScrapeSummaryDTO {
  towns_discovered: number;
  towns_scraped: number;
  towns_failed: number;
  total_scraped: number;
  duplicates_skipped: number;
  worksheets_attempted: number;
  worksheets_succeeded: number;
  worksheets_failed: number;
  no_worksheet_skipped: number;
  low_equity_skipped: number;
  new_saved: number;
  duration_ms: number;
  completed_at: string;
}

export interface HealthDTO {
  status: string;
  worker_idle_seconds?: number;
  worker_last_action?: string;
  worker_last_activity?: string;
}

/**
 * Adapter/Mapper isolating snake_case Go REST DTOs from camelCase Domain Entities.
 */
export class LeadMapper {
  static toDomain(dto: LeadDTO): LeadEntity {
    return new LeadEntity({
      id: dto.id,
      town: dto.town ?? '',
      sourceUrl: dto.source_url ?? '',
      docketNumber: dto.docket_number ?? '',
      saleDate: dto.sale_date ?? '',
      typeOfSale: dto.type_of_sale ?? '',
      propertyAddress: dto.property_address ?? '',
      normalizedAddress: dto.normalized_address ?? '',
      sellerName: dto.seller_name ?? '',
      fairMarketValue: dto.fair_market_value ?? 0,
      updatedDebt: dto.updated_debt ?? 0,
      totalDebt: dto.total_debt ?? 0,
      worksheetEquity: dto.worksheet_equity ?? 0,
      subsequentEncumbrances: dto.subsequent_encumbrances ?? 0,
      trueEquity: dto.true_equity ?? 0,
      worksheetDate: dto.worksheet_date ?? '',
      pdfUrl: dto.pdf_url ?? '',
      judicialDocketUrl: dto.judicial_docket_url ?? '',
      extractionMethod: dto.extraction_method ?? '',
      ocrUsed: Boolean(dto.ocr_used),
      status: LeadMapper.normalizeStatus(dto.status),
      notes: dto.notes ?? '',
      scrapedAt: dto.scraped_at ?? '',
      updatedAt: dto.updated_at ?? dto.scraped_at ?? '',
    });
  }

  static toPayloadDTO(input: LeadInput): LeadPayloadDTO {
    return {
      docket_number: input.docketNumber,
      property_address: input.propertyAddress,
      seller_name: input.sellerName,
      town: input.town,
      sale_date: input.saleDate,
      type_of_sale: input.typeOfSale,
      fair_market_value: input.fairMarketValue,
      updated_debt: input.updatedDebt,
      total_debt: input.totalDebt,
      worksheet_equity: input.worksheetEquity,
      subsequent_encumbrances: input.subsequentEncumbrances,
      true_equity: input.trueEquity,
      worksheet_date: input.worksheetDate,
      pdf_url: input.pdfUrl,
      judicial_docket_url: input.judicialDocketUrl,
      status: input.status,
      notes: input.notes,
      source_url: input.sourceUrl,
    };
  }

  static metaToDomain(dto: LeadMetaDTO): LeadMeta {
    const counts = dto.status_counts ?? {};
    return {
      total: dto.total ?? 0,
      statusCounts: {
        New: counts.New ?? 0,
        Contacted: counts.Contacted ?? 0,
        Qualified: counts.Qualified ?? 0,
        Archived: counts.Archived ?? 0,
      },
      towns: dto.towns ?? [],
    };
  }

  static summaryToDomain(dto: ScrapeSummaryDTO): ScrapeSummary {
    return {
      townsDiscovered: dto.towns_discovered ?? 0,
      townsScraped: dto.towns_scraped ?? 0,
      townsFailed: dto.towns_failed ?? 0,
      totalScraped: dto.total_scraped ?? 0,
      duplicatesSkipped: dto.duplicates_skipped ?? 0,
      worksheetsAttempted: dto.worksheets_attempted ?? 0,
      worksheetsSucceeded: dto.worksheets_succeeded ?? 0,
      worksheetsFailed: dto.worksheets_failed ?? 0,
      noWorksheetSkipped: dto.no_worksheet_skipped ?? 0,
      lowEquitySkipped: dto.low_equity_skipped ?? 0,
      newSaved: dto.new_saved ?? 0,
      durationMs: dto.duration_ms ?? 0,
      completedAt: dto.completed_at ?? '',
    };
  }

  static healthToDomain(dto: HealthDTO): WorkerHealth {
    return {
      status: dto.status ?? 'ok',
      workerIdleSeconds: dto.worker_idle_seconds,
      workerLastAction: dto.worker_last_action,
      workerLastActivity: dto.worker_last_activity,
    };
  }

  private static normalizeStatus(raw: string): LeadStatus {
    return LEAD_STATUSES.includes(raw as LeadStatus) ? (raw as LeadStatus) : 'New';
  }
}
