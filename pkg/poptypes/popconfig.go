package poptypes

import (
	"fmt"
)

// PopConfig defines the pop configuration shared between manager and ippop
type PopConfig struct {
	Name        string `json:"name"`
	Id          string `json:"id"`
	Area        string `json:"area"`
	CountryCode string `json:"countryCode"`
	RpcClient   struct {
		Target string `json:"target"`
	} `json:"rpcClient"`
	WSURL    string `json:"wsUrl"`
	MaxCount int    `json:"maxCount"`
}

// Validate checks if the configuration is valid
func (c *PopConfig) Validate() error {
	if c.Id == "" {
		return fmt.Errorf("pop id is required")
	}
	if c.Name == "" {
		return fmt.Errorf("pop name is required")
	}
	// CountryCode and Area might be optional depending on business logic,
	// but usually required for scheduling.
	if c.CountryCode == "" {
		return fmt.Errorf("country code is required")
	}
	if c.RpcClient.Target == "" {
		return fmt.Errorf("rpc client target is required")
	}
	if c.WSURL == "" {
		return fmt.Errorf("ws url is required")
	}
	return nil
}
