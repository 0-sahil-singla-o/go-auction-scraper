import type { ILeadRepository } from '../../domain/ILeadRepository';
import type {
  LeadEntity,
  LeadFilter,
  LeadInput,
  LeadMeta,
  LeadPage,
  ScrapeSummary,
  WorkerHealth,
} from '../../domain/Lead';
import { HttpClient } from '../http/HttpClient';
import { LeadMapper } from '../mappers/LeadMapper';
import type { HealthDTO, LeadDTO, LeadMetaDTO, ScrapeSummaryDTO } from '../mappers/LeadMapper';

interface ListLeadsResponseDTO {
  leads: LeadDTO[];
  total: number;
  limit: number;
  offset: number;
}

interface SingleLeadResponseDTO {
  lead: LeadDTO;
}

interface MetaResponseDTO {
  meta: LeadMetaDTO;
}

interface ScrapeResponseDTO {
  summary: ScrapeSummaryDTO;
}

interface BulkDeleteResponseDTO {
  deleted_count: number;
}

/**
 * Concrete Repository implementation backed by the Go REST API.
 */
export class ApiLeadRepository implements ILeadRepository {
  private readonly http: HttpClient;

  constructor(http: HttpClient) {
    this.http = http;
  }

  async list(filter: LeadFilter): Promise<LeadPage> {
    const params = new URLSearchParams({
      limit: String(filter.limit),
      offset: String(filter.offset),
    });
    if (filter.query) params.set('q', filter.query);
    if (filter.town) params.set('town', filter.town);
    if (filter.status) params.set('status', filter.status);

    const data = await this.http.get<ListLeadsResponseDTO>(`/api/v1/leads?${params.toString()}`);
    return {
      leads: (data.leads ?? []).map(LeadMapper.toDomain),
      total: data.total ?? 0,
      limit: data.limit ?? filter.limit,
      offset: data.offset ?? filter.offset,
    };
  }

  async getById(id: number): Promise<LeadEntity> {
    const data = await this.http.get<SingleLeadResponseDTO>(`/api/v1/leads/${id}`);
    return LeadMapper.toDomain(data.lead);
  }

  async create(input: LeadInput): Promise<LeadEntity> {
    const payload = LeadMapper.toPayloadDTO(input);
    const data = await this.http.post<SingleLeadResponseDTO>('/api/v1/leads', payload);
    return LeadMapper.toDomain(data.lead);
  }

  async update(id: number, input: LeadInput): Promise<LeadEntity> {
    const payload = LeadMapper.toPayloadDTO(input);
    const data = await this.http.put<SingleLeadResponseDTO>(`/api/v1/leads/${id}`, payload);
    return LeadMapper.toDomain(data.lead);
  }

  async delete(id: number): Promise<void> {
    await this.http.delete(`/api/v1/leads/${id}`);
  }

  async deleteMany(ids: number[]): Promise<number> {
    const data = await this.http.post<BulkDeleteResponseDTO>('/api/v1/leads/bulk-delete', { ids });
    return data.deleted_count ?? 0;
  }

  async deleteAll(): Promise<number> {
    const data = await this.http.delete<BulkDeleteResponseDTO>('/api/v1/leads');
    return data.deleted_count ?? 0;
  }

  async getMeta(): Promise<LeadMeta> {
    const data = await this.http.get<MetaResponseDTO>('/api/v1/leads/meta');
    return LeadMapper.metaToDomain(data.meta);
  }

  async triggerScrape(): Promise<ScrapeSummary> {
    const data = await this.http.post<ScrapeResponseDTO>('/api/v1/scrape/run', undefined, 600_000);
    return LeadMapper.summaryToDomain(data.summary);
  }

  async getHealth(): Promise<WorkerHealth> {
    const data = await this.http.get<HealthDTO>('/health');
    return LeadMapper.healthToDomain(data);
  }
}
