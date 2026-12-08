package domain

import "errors"

// Sentinel errors mapped to HTTP status codes or evaluation outcomes.
var (
	ErrLeadNotFound     = errors.New("lead not found")
	ErrDuplicateDocket  = errors.New("docket number already exists")
	ErrInvalidLead      = errors.New("docket_number and property_address are required")
	ErrNoWorksheetFound = errors.New("no foreclosure worksheet found")
)
