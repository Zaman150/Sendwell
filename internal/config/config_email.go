package config

import "context"

type EmailConfig struct {
	EmailName    string
	EmailAddress string
}

func (c *Config) LoadEmailConfig(ctx context.Context) (*EmailConfig, error) {
	// Sendwell: an unset sender name is the brand name, not a refusal to boot.
	emailName, err := c.GetStringRaw(ctx, "EMAIL_NAME", "email/name")
	if err != nil {
		emailName = Brand().Name
	}

	emailAddress, err := c.GetStringRaw(ctx, "EMAIL_ADDRESS", "email/address")
	if err != nil {
		return nil, err
	}

	return &EmailConfig{
		EmailName:    emailName,
		EmailAddress: emailAddress,
	}, nil
}
