package domain

// ExistingLeadCache stores O(1) lookup sets loaded from the local DB before scraping starts.
type ExistingLeadCache struct {
	Dockets   map[string]struct{}
	Addresses map[string]struct{}
}

// NewExistingLeadCache initializes empty lookup sets.
func NewExistingLeadCache() *ExistingLeadCache {
	return &ExistingLeadCache{
		Dockets:   make(map[string]struct{}),
		Addresses: make(map[string]struct{}),
	}
}

// Contains returns true if the docket number or normalized address already exists in the cache.
func (c *ExistingLeadCache) Contains(docketNumber, propertyAddress string) bool {
	if c == nil {
		return false
	}

	cleanDocket := CleanDocket(docketNumber)
	if cleanDocket != "" && cleanDocket != "N/A" {
		if _, exists := c.Dockets[cleanDocket]; exists {
			return true
		}
	}

	normAddr := NormalizeAddress(propertyAddress)
	if normAddr != "" {
		if _, exists := c.Addresses[normAddr]; exists {
			return true
		}
	}

	return false
}

// Add inserts a docket and normalized address into the cache so intra-batch duplicates are also skipped.
func (c *ExistingLeadCache) Add(docketNumber, propertyAddress string) {
	if c == nil {
		return
	}

	cleanDocket := CleanDocket(docketNumber)
	if cleanDocket != "" && cleanDocket != "N/A" {
		c.Dockets[cleanDocket] = struct{}{}
	}

	normAddr := NormalizeAddress(propertyAddress)
	if normAddr != "" {
		c.Addresses[normAddr] = struct{}{}
	}
}
