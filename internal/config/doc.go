// Package config parses and validates all runtime configuration from environment
// variables (godotenv in dev). It is the single source of config; domain packages
// receive typed config values rather than calling os.Getenv directly.
package config
