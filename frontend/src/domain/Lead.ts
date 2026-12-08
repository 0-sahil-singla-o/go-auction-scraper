export const LEAD_STATUSES = ['New', 'Contacted', 'Qualified', 'Archived'] as const;

export type LeadStatus = (typeof LEAD_STATUSES)[number];

export interface LeadProps {
  id: number;
  town: string;
  sourceUrl: string;
  docketNumber: string;
  saleDate: string;
  typeOfSale: string;
  propertyAddress: string;
  normalizedAddress: string;
  sellerName: string;
  fairMarketValue: number;
  updatedDebt: number;
  totalDebt: number;
  worksheetEquity: number;
  subsequentEncumbrances: number;
  trueEquity: number;
  worksheetDate: string;
  pdfUrl: string;
  judicialDocketUrl: string;
  extractionMethod: string;
  ocrUsed: boolean;
  status: LeadStatus;
  notes: string;
  scrapedAt: string;
  updatedAt: string;
}

export interface LeadInput {
  docketNumber: string;
  propertyAddress: string;
  sellerName: string;
  town: string;
  saleDate: string;
  typeOfSale: string;
  fairMarketValue: number;
  updatedDebt: number;
  totalDebt: number;
  worksheetEquity: number;
  subsequentEncumbrances: number;
  trueEquity: number;
  worksheetDate: string;
  pdfUrl: string;
  judicialDocketUrl: string;
  status: LeadStatus;
  notes: string;
  sourceUrl: string;
}

export interface LeadFilter {
  query: string;
  town: string;
  status: LeadStatus | '';
  limit: number;
  offset: number;
}

export interface TownCount {
  town: string;
  count: number;
}

export interface LeadMeta {
  total: number;
  statusCounts: Record<LeadStatus, number>;
  towns: TownCount[];
}

export interface LeadPage {
  leads: LeadEntity[];
  total: number;
  limit: number;
  offset: number;
}

export interface ScrapeSummary {
  townsDiscovered: number;
  townsScraped: number;
  townsFailed: number;
  totalScraped: number;
  duplicatesSkipped: number;
  worksheetsAttempted: number;
  worksheetsSucceeded: number;
  worksheetsFailed: number;
  noWorksheetSkipped: number;
  lowEquitySkipped: number;
  newSaved: number;
  durationMs: number;
  completedAt: string;
}

export interface WorkerHealth {
  status: string;
  workerIdleSeconds?: number;
  workerLastAction?: string;
  workerLastActivity?: string;
}

function sanitizeHttpUrl(raw: string): string {
  if (!raw) return '';
  try {
    const parsed = new URL(raw);
    return parsed.protocol === 'http:' || parsed.protocol === 'https:' ? parsed.href : '';
  } catch {
    return '';
  }
}

/**
 * Domain Entity encapsulating a single Seller Lead and its computed behaviors.
 */
export class LeadEntity {
  readonly id: number;
  readonly town: string;
  readonly sourceUrl: string;
  readonly docketNumber: string;
  readonly saleDate: string;
  readonly typeOfSale: string;
  readonly propertyAddress: string;
  readonly normalizedAddress: string;
  readonly sellerName: string;
  readonly fairMarketValue: number;
  readonly updatedDebt: number;
  readonly totalDebt: number;
  readonly worksheetEquity: number;
  readonly subsequentEncumbrances: number;
  readonly trueEquity: number;
  readonly worksheetDate: string;
  readonly pdfUrl: string;
  readonly judicialDocketUrl: string;
  readonly extractionMethod: string;
  readonly ocrUsed: boolean;
  readonly status: LeadStatus;
  readonly notes: string;
  readonly scrapedAt: string;
  readonly updatedAt: string;

  constructor(props: LeadProps) {
    this.id = props.id;
    this.town = props.town;
    this.sourceUrl = props.sourceUrl;
    this.docketNumber = props.docketNumber;
    this.saleDate = props.saleDate;
    this.typeOfSale = props.typeOfSale;
    this.propertyAddress = props.propertyAddress;
    this.normalizedAddress = props.normalizedAddress;
    this.sellerName = props.sellerName;
    this.fairMarketValue = props.fairMarketValue;
    this.updatedDebt = props.updatedDebt;
    this.totalDebt = props.totalDebt;
    this.worksheetEquity = props.worksheetEquity;
    this.subsequentEncumbrances = props.subsequentEncumbrances;
    this.trueEquity = props.trueEquity;
    this.worksheetDate = props.worksheetDate;
    this.pdfUrl = props.pdfUrl;
    this.judicialDocketUrl = props.judicialDocketUrl;
    this.extractionMethod = props.extractionMethod;
    this.ocrUsed = props.ocrUsed;
    this.status = props.status;
    this.notes = props.notes;
    this.scrapedAt = props.scrapedAt;
    this.updatedAt = props.updatedAt;
  }

  get displayTitle(): string {
    return this.sellerName || this.propertyAddress || this.docketNumber;
  }

  get judicialCaseUrl(): string {
    if (this.judicialDocketUrl) {
      const safe = sanitizeHttpUrl(this.judicialDocketUrl);
      if (safe) return safe;
    }
    const clean = this.docketNumber.replace(/[-\s]/g, '').toUpperCase();
    if (!clean) return '';
    return `https://civilinquiry.jud.ct.gov/CaseDetail/PublicCaseDetail.aspx?DocketNo=${encodeURIComponent(clean)}`;
  }

  get safeSourceUrl(): string {
    return sanitizeHttpUrl(this.sourceUrl);
  }

  get safePdfUrl(): string {
    return sanitizeHttpUrl(this.pdfUrl);
  }

  toInput(): LeadInput {
    return {
      docketNumber: this.docketNumber,
      propertyAddress: this.propertyAddress,
      sellerName: this.sellerName,
      town: this.town,
      saleDate: this.saleDate,
      typeOfSale: this.typeOfSale,
      fairMarketValue: this.fairMarketValue,
      updatedDebt: this.updatedDebt,
      totalDebt: this.totalDebt,
      worksheetEquity: this.worksheetEquity,
      subsequentEncumbrances: this.subsequentEncumbrances,
      trueEquity: this.trueEquity,
      worksheetDate: this.worksheetDate,
      pdfUrl: this.pdfUrl,
      judicialDocketUrl: this.judicialDocketUrl,
      status: this.status,
      notes: this.notes,
      sourceUrl: this.sourceUrl,
    };
  }
}

export class DomainValidationError extends Error {
  constructor(message: string) {
    super(message);
    this.name = 'DomainValidationError';
  }
}

/**
 * Encapsulates domain validation rules before any lead is sent to persistence.
 */
export class LeadValidator {
  validateInput(input: LeadInput): LeadInput {
    const docketNumber = input.docketNumber.replace(/[-\s]/g, '').trim().toUpperCase();
    const propertyAddress = input.propertyAddress.trim();

    if (!docketNumber) {
      throw new DomainValidationError('Docket Number is required.');
    }
    if (!propertyAddress) {
      throw new DomainValidationError('Property Address is required.');
    }

    const sourceUrl = this.validateOptionalUrl(input.sourceUrl, 'Source URL');
    const pdfUrl = this.validateOptionalUrl(input.pdfUrl, 'Worksheet PDF URL');
    const judicialDocketUrl = this.validateOptionalUrl(input.judicialDocketUrl, 'Judicial Docket URL');

    return {
      docketNumber,
      propertyAddress,
      sellerName: input.sellerName.trim(),
      town: input.town.trim(),
      saleDate: input.saleDate.trim(),
      typeOfSale: input.typeOfSale.trim(),
      fairMarketValue: Number.isFinite(input.fairMarketValue) ? input.fairMarketValue : 0,
      updatedDebt: Number.isFinite(input.updatedDebt) ? input.updatedDebt : 0,
      totalDebt: Number.isFinite(input.totalDebt) ? input.totalDebt : 0,
      worksheetEquity: Number.isFinite(input.worksheetEquity) ? input.worksheetEquity : 0,
      subsequentEncumbrances: Number.isFinite(input.subsequentEncumbrances) ? input.subsequentEncumbrances : 0,
      trueEquity: Number.isFinite(input.trueEquity) ? input.trueEquity : 0,
      worksheetDate: input.worksheetDate.trim(),
      pdfUrl,
      judicialDocketUrl,
      status: input.status,
      notes: input.notes.trim(),
      sourceUrl,
    };
  }

  private validateOptionalUrl(raw: string, label: string): string {
    const trimmed = raw.trim();
    if (!trimmed) return '';
    try {
      const parsed = new URL(trimmed);
      if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') {
        throw new DomainValidationError(`${label} must start with http:// or https://.`);
      }
      return trimmed;
    } catch (err) {
      if (err instanceof DomainValidationError) throw err;
      throw new DomainValidationError(`${label} is not a valid URL.`);
    }
  }
}
