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

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/azure-sdk-for-go/sdk/containers/azcontainerregistry"
)

const mcrHostname = "mcr.microsoft.com"

// Azure Resource Manager token scopes per cloud. The AAD token exchanged for an
// ACR refresh token must be issued for the ARM audience of the cloud hosting
// the registry; a public-cloud token is rejected by sovereign-cloud registries.
const (
	armScopePublic     = "https://management.azure.com/.default"
	armScopeGovernment = "https://management.usgovcloudapi.net/.default"
	armScopeChina      = "https://management.chinacloudapi.cn/.default"
	armScopeGermany    = "https://management.microsoftazure.de/.default"
)

// armScopeBySuffix maps the known ACR domain suffixes to the ARM token scope of
// the cloud that hosts them. The suffix/cloud association is not published
// through any SDK API; like the official Kubernetes and Azure credential
// providers, we maintain it here. It is the single source of truth for both
// registry detection (IsACRRegistry) and scope selection (ARMScopeForRegistry).
var armScopeBySuffix = map[string]string{
	".azurecr.io": armScopePublic,
	".azurecr.us": armScopeGovernment,
	".azurecr.cn": armScopeChina,
	".azurecr.de": armScopeGermany,
}

// acrSuffixScope returns the ARM token scope for the given hostname if it ends
// with a known ACR domain suffix.
func acrSuffixScope(host string) (string, bool) {
	for suffix, scope := range armScopeBySuffix {
		if strings.HasSuffix(host, suffix) {
			return scope, true
		}
	}
	return "", false
}

// armScopeByEnvironment maps AZURE_ENVIRONMENT values (the go-autorest cloud
// names honored by the docker-credential-acr-env helper this one replaces) to
// ARM token scopes. Keys are uppercase; lookups are case-insensitive.
var armScopeByEnvironment = map[string]string{
	"AZURECLOUD":             armScopePublic,
	"AZUREPUBLICCLOUD":       armScopePublic,
	"AZUREUSGOVERNMENT":      armScopeGovernment,
	"AZUREUSGOVERNMENTCLOUD": armScopeGovernment,
	"AZURECHINACLOUD":        armScopeChina,
	"AZUREGERMANCLOUD":       armScopeGermany,
}

// ARMScopeForRegistry returns the Azure Resource Manager token scope for the
// cloud that hosts the given ACR hostname.
//
// The registry's domain suffix is authoritative: *.azurecr.us, *.azurecr.cn
// and *.azurecr.de registries always live in their respective sovereign
// clouds, and *.azurecr.io in the public cloud. For hosts whose suffix does
// not identify a cloud (e.g. mcr.microsoft.com), the AZURE_ENVIRONMENT
// environment variable is honored when set to a cloud name recognized by the
// go-autorest based helper this one replaces (e.g. "AzureUSGovernmentCloud").
// Otherwise the public cloud scope is returned.
func ARMScopeForRegistry(serverURL string) string {
	host := serverURL
	if sURL, err := url.Parse(fmt.Sprintf("https://%s", serverURL)); err == nil && sURL.Hostname() != "" {
		host = sURL.Hostname()
	}
	if scope, ok := acrSuffixScope(host); ok {
		return scope
	}
	if env := os.Getenv("AZURE_ENVIRONMENT"); env != "" {
		if scope, ok := armScopeByEnvironment[strings.ToUpper(env)]; ok {
			return scope
		}
	}
	return armScopePublic
}

// IsACRRegistry returns true if the given server URL refers to an Azure Container Registry
// or Microsoft Container Registry endpoint.
//
// It recognises the following domains:
//   - *.azurecr.io  (Azure public cloud)
//   - *.azurecr.cn  (Azure China)
//   - *.azurecr.de  (Azure Germany)
//   - *.azurecr.us  (Azure US Government)
//   - mcr.microsoft.com (Microsoft Container Registry)
func IsACRRegistry(serverURL string) bool {
	sURL, err := url.Parse(fmt.Sprintf("https://%s", serverURL))
	if err != nil {
		return false
	}
	if sURL.Host != serverURL {
		return false
	}
	host := sURL.Hostname()
	if host == "" {
		return false
	}
	if _, ok := acrSuffixScope(host); ok {
		return true
	}
	return host == mcrHostname
}

// ExchangeACRAccessToken exchanges an Azure AD access token for an ACR refresh token.
// The serverURL should be the registry hostname (e.g. "myregistry.azurecr.io").
// The tenantID is the Azure AD tenant ID, and accessToken is a valid AAD bearer token.
func ExchangeACRAccessToken(ctx context.Context, serverURL, tenantID, accessToken string) (string, error) {
	endpoint := fmt.Sprintf("https://%s", serverURL)
	client, err := azcontainerregistry.NewAuthenticationClient(endpoint, nil)
	if err != nil {
		return "", fmt.Errorf("acr: failed to create authentication client: %w", err)
	}

	resp, err := client.ExchangeAADAccessTokenForACRRefreshToken(ctx,
		azcontainerregistry.PostContentSchemaGrantTypeAccessToken,
		serverURL,
		&azcontainerregistry.AuthenticationClientExchangeAADAccessTokenForACRRefreshTokenOptions{
			AccessToken: &accessToken,
			Tenant:      &tenantID,
		},
	)
	if err != nil {
		return "", fmt.Errorf("acr: failed to exchange AAD token for ACR refresh token: %w", err)
	}

	if resp.RefreshToken == nil {
		return "", fmt.Errorf("acr: received nil refresh token from ACR")
	}

	return *resp.RefreshToken, nil
}

// GetRegistryRefreshToken obtains an ACR refresh token for the given server URL
// using the provided Azure credential. It first acquires an AAD access token scoped
// to the Azure Resource Manager of the cloud hosting the registry (derived from
// the registry's domain suffix), then exchanges it for an ACR refresh token.
func GetRegistryRefreshToken(ctx context.Context, serverURL, tenantID string, cred azcore.TokenCredential) (string, error) {
	token, err := cred.GetToken(ctx, policy.TokenRequestOptions{
		Scopes: []string{ARMScopeForRegistry(serverURL)},
	})
	if err != nil {
		return "", fmt.Errorf("acr: failed to get AAD token: %w", err)
	}

	return ExchangeACRAccessToken(ctx, serverURL, tenantID, token.Token)
}
