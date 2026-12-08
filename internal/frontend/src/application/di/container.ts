import { LeadValidator } from '../../domain/Lead';
import { HttpClient } from '../../infrastructure/http/HttpClient';
import { ApiLeadRepository } from '../../infrastructure/repositories/ApiLeadRepository';
import { LeadService } from '../services/LeadService';

const DEFAULT_API_BASE_URL = 'http://localhost:8080';

/**
 * Dependency Injection Composition Root.
 * Wires infrastructure adapters into application services in a single place.
 */
class AppContainer {
  private leadServiceInstance: LeadService | null = null;

  get leadService(): LeadService {
    if (!this.leadServiceInstance) {
      const baseUrl = import.meta.env.VITE_API_BASE_URL || DEFAULT_API_BASE_URL;
      const httpClient = new HttpClient(baseUrl);
      const leadRepo = new ApiLeadRepository(httpClient);
      const validator = new LeadValidator();
      this.leadServiceInstance = new LeadService(leadRepo, validator);
    }
    return this.leadServiceInstance;
  }
}

export const appContainer = new AppContainer();
