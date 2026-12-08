import type { ILeadRepository } from '../../domain/ILeadRepository';
import { LeadValidator } from '../../domain/Lead';
import type {
  LeadEntity,
  LeadFilter,
  LeadInput,
  LeadMeta,
  LeadPage,
  ScrapeSummary,
  WorkerHealth,
} from '../../domain/Lead';

/**
 * Application Service coordinating validation and persistence via ILeadRepository.
 * Depends purely on abstractions (Dependency Inversion Principle).
 */
export class LeadService {
  private readonly repo: ILeadRepository;
  private readonly validator: LeadValidator;

  constructor(repo: ILeadRepository, validator: LeadValidator) {
    this.repo = repo;
    this.validator = validator;
  }

  async getLeads(filter: LeadFilter): Promise<LeadPage> {
    return this.repo.list(filter);
  }

  async getLead(id: number): Promise<LeadEntity> {
    return this.repo.getById(id);
  }

  async createLead(rawInput: LeadInput): Promise<LeadEntity> {
    const cleanInput = this.validator.validateInput(rawInput);
    return this.repo.create(cleanInput);
  }

  async updateLead(id: number, rawInput: LeadInput): Promise<LeadEntity> {
    const cleanInput = this.validator.validateInput(rawInput);
    return this.repo.update(id, cleanInput);
  }

  async deleteLead(id: number): Promise<void> {
    return this.repo.delete(id);
  }

  async deleteSelectedLeads(ids: number[]): Promise<number> {
    const uniquePositive = Array.from(new Set(ids.filter((id) => Number.isInteger(id) && id > 0)));
    if (uniquePositive.length === 0) {
      return 0;
    }
    return this.repo.deleteMany(uniquePositive);
  }

  async deleteAllLeads(): Promise<number> {
    return this.repo.deleteAll();
  }

  async getMeta(): Promise<LeadMeta> {
    return this.repo.getMeta();
  }

  async syncNow(): Promise<ScrapeSummary> {
    return this.repo.triggerScrape();
  }

  async getWorkerHealth(): Promise<WorkerHealth> {
    return this.repo.getHealth();
  }
}
