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
  status: LeadStatus;
  notes: string;
  scrapedAt: string;
  updatedAt: string;
}

export interface LeadInput {
  docketNumber: string;
  propertyAddress: string;
  town: string;
  saleDate: string;
  typeOfSale: string;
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
    this.status = props.status;
    this.notes = props.notes;
    this.scrapedAt = props.scrapedAt;
    this.updatedAt = props.updatedAt;
  }

  get displayTitle(): string {
    return this.propertyAddress || this.docketNumber;
  }

  get judicialCaseUrl(): string {
    const clean = this.docketNumber.replace(/[-\s]/g, '').toUpperCase();
    if (!clean) return '';
    return `https://civilinquiry.jud.ct.gov/CaseDetail/PublicCaseDetail.aspx?DocketNo=${encodeURIComponent(clean)}`;
  }

  get safeSourceUrl(): string {
    if (!this.sourceUrl) return '';
    try {
      const parsed = new URL(this.sourceUrl);
      return parsed.protocol === 'http:' || parsed.protocol === 'https:' ? parsed.href : '';
    } catch {
      return '';
    }
  }

  toInput(): LeadInput {
    return {
      docketNumber: this.docketNumber,
      propertyAddress: this.propertyAddress,
      town: this.town,
      saleDate: this.saleDate,
      typeOfSale: this.typeOfSale,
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
    const docketNumber = input.docketNumber.trim().toUpperCase();
    const propertyAddress = input.propertyAddress.trim();

    if (!docketNumber) {
      throw new DomainValidationError('Docket Number is required.');
    }
    if (!propertyAddress) {
      throw new DomainValidationError('Property Address is required.');
    }

    const sourceUrl = input.sourceUrl.trim();
    if (sourceUrl) {
      try {
        const parsed = new URL(sourceUrl);
        if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') {
          throw new DomainValidationError('Source URL must start with http:// or https://.');
        }
      } catch (err) {
        if (err instanceof DomainValidationError) throw err;
        throw new DomainValidationError('Source URL is not a valid URL.');
      }
    }

    return {
      docketNumber,
      propertyAddress,
      town: input.town.trim(),
      saleDate: input.saleDate.trim(),
      typeOfSale: input.typeOfSale.trim(),
      status: input.status,
      notes: input.notes.trim(),
      sourceUrl,
    };
  }
}
