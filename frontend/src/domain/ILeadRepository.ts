import type {
  LeadEntity,
  LeadFilter,
  LeadInput,
  LeadMeta,
  LeadPage,
  ScrapeSummary,
  WorkerHealth,
} from './Lead';

/**
 * Repository abstraction (Dependency Inversion Principle).
 * Application services depend on this interface, never on fetch/HTTP specifics.
 */
export interface ILeadRepository {
  list(filter: LeadFilter): Promise<LeadPage>;
  getById(id: number): Promise<LeadEntity>;
  create(input: LeadInput): Promise<LeadEntity>;
  update(id: number, input: LeadInput): Promise<LeadEntity>;
  delete(id: number): Promise<void>;
  deleteMany(ids: number[]): Promise<number>;
  deleteAll(): Promise<number>;
  getMeta(): Promise<LeadMeta>;
  triggerScrape(): Promise<ScrapeSummary>;
  getHealth(): Promise<WorkerHealth>;
}
