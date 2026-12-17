// Copyright 2026 docker-credential-acr authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package registry

import "testing"

func TestIsACRRegistry(t *testing.T) {
	tests := []struct {
		name      string
		serverURL string
		want      bool
	}{
		// Positive cases
		{name: "azurecr.io", serverURL: "myregistry.azurecr.io", want: true},
		{name: "azurecr.cn", serverURL: "myregistry.azurecr.cn", want: true},
		{name: "azurecr.de", serverURL: "myregistry.azurecr.de", want: true},
		{name: "azurecr.us", serverURL: "myregistry.azurecr.us", want: true},
		{name: "mcr", serverURL: "mcr.microsoft.com", want: true},
		{name: "nested subdomain", serverURL: "my.nested.registry.azurecr.io", want: true},
		{name: "dedicated data endpoint", serverURL: "myregistry.westeurope.data.azurecr.io", want: true},

		// Negative cases
		{name: "azurecr.me", serverURL: "myregistry.azurecr.me", want: false},
		{name: "lookalike suffix", serverURL: "evil.azurecr.io.attacker.com", want: false},
		{name: "lookalike suffix nested", serverURL: "myregistry.azurecr.io.example.org", want: false},
		{name: "apex only", serverURL: "azurecr.io", want: false},
		{name: "docker hub", serverURL: "index.docker.io", want: false},
		{name: "gcr", serverURL: "gcr.io", want: false},
		{name: "ecr", serverURL: "123456789.dkr.ecr.us-east-1.amazonaws.com", want: false},
		{name: "localhost", serverURL: "localhost", want: false},
		{name: "localhost with port", serverURL: "localhost:5000", want: false},
		{name: "ip address", serverURL: "192.168.1.1", want: false},
		{name: "empty", serverURL: "", want: false},
		{name: "ipv6 zone", serverURL: "[::1%25.azurecr.io]", want: false},
		{name: "ipv6 zone with port", serverURL: "[2001:db8::1%25x.azurecr.io]:443", want: false},
		{name: "percent-encoded", serverURL: "foo%C3%A9.azurecr.io", want: false},
		{name: "userinfo", serverURL: "user@myregistry.azurecr.io", want: false},
		{name: "path", serverURL: "myregistry.azurecr.io/path", want: false},
		{name: "query", serverURL: "myregistry.azurecr.io?q", want: false},
		{name: "fragment", serverURL: "myregistry.azurecr.io#f", want: false},
		{name: "with port", serverURL: "myregistry.azurecr.io:443", want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := IsACRRegistry(tt.serverURL)
			if got != tt.want {
				t.Errorf("IsACRRegistry(%q) = %v, want %v", tt.serverURL, got, tt.want)
			}
		})
	}
}

func TestARMScopeForRegistry(t *testing.T) {
	tests := []struct {
		name      string
		serverURL string
		env       string
		want      string
	}{
		{name: "public cloud", serverURL: "myregistry.azurecr.io", want: armScopePublic},
		{name: "us government", serverURL: "myregistry.azurecr.us", want: armScopeGovernment},
		{name: "china", serverURL: "myregistry.azurecr.cn", want: armScopeChina},
		{name: "germany", serverURL: "myregistry.azurecr.de", want: armScopeGermany},
		{name: "mcr", serverURL: "mcr.microsoft.com", want: armScopePublic},
		{name: "us government with port", serverURL: "myregistry.azurecr.us:443", want: armScopeGovernment},
		{name: "public dedicated data endpoint", serverURL: "myregistry.westeurope.data.azurecr.io", want: armScopePublic},
		{name: "government dedicated data endpoint", serverURL: "myregistry.usgovvirginia.data.azurecr.us", want: armScopeGovernment},
		{name: "unknown host defaults to public", serverURL: "example.com", want: armScopePublic},

		// AZURE_ENVIRONMENT is a fallback for hosts whose suffix does not
		// identify a cloud; it never overrides a known suffix.
		{name: "env fallback for unknown host", serverURL: "mcr.microsoft.com", env: "AzureUSGovernmentCloud", want: armScopeGovernment},
		{name: "env fallback case-insensitive", serverURL: "mcr.microsoft.com", env: "azurechinacloud", want: armScopeChina},
		{name: "env fallback legacy government name", serverURL: "example.com", env: "AzureUSGovernment", want: armScopeGovernment},
		{name: "unrecognized env ignored", serverURL: "mcr.microsoft.com", env: "NotACloud", want: armScopePublic},
		{name: "suffix wins over env", serverURL: "myregistry.azurecr.us", env: "AzurePublicCloud", want: armScopeGovernment},
		{name: "public suffix wins over env", serverURL: "myregistry.azurecr.io", env: "AzureUSGovernmentCloud", want: armScopePublic},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.env != "" {
				t.Setenv("AZURE_ENVIRONMENT", tt.env)
			}
			got := ARMScopeForRegistry(tt.serverURL)
			if got != tt.want {
				t.Errorf("ARMScopeForRegistry(%q) = %q, want %q", tt.serverURL, got, tt.want)
			}
		})
	}
}
