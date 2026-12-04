package config

import "fmt"

var (
	Version    = "0.5.0"
	PHPVersion = "7.4.33"
	Name       = "GoPHP"
	GitCommit  = "unknown"
	BuildTime  = "unknown"
)

// GetServerSoftware returns the server software string, potentially obfuscated for security
func GetServerSoftware() string {
	if !Get().GetBool("expose_php") && Get().GetValue("expose_php") != "" {
		return Name
	}
	return fmt.Sprintf("%s/%s", Name, Version)
}
