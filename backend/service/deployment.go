package service

import (
	"crypto/x509"
	"encoding/pem"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/model"
	"os"
	"time"
)

// DeploymentSummary deliberately excludes file paths, credentials, DNs and
// network destinations that can contain secret parameters.
type DeploymentSummary struct {
	Rendezvous   string
	RelayURLs    map[string]string
	Profile      uint64
	Fingerprint  string
	FactorReady  bool
	Sessions     *int64
	LDAP         bool
	API          string
	Relay        string
	WebMode      string
	Instances    []ServerControlInstance
	Certificates []CertificateSummary
}
type CertificateSummary struct {
	Instance string
	CA       bool
	NotAfter *time.Time
}

func WorkspaceDeployment() DeploymentSummary {
	c := RuntimeConfig(Config)
	info := DeploymentSummary{FactorReady: AllService.TwoFactorService != nil && AllService.TwoFactorService.aead != nil, LDAP: c.Ldap.Enable, API: CurrentPolicy(Config).ClientAPI, Relay: c.Rustdesk.RelayServer, WebMode: string(c.WebClient.EffectiveMode())}
	if c.WebClient.Enabled() {
		public := c.WebClient.PublicConfig()
		info.Rendezvous = public.RendezvousWSSURL
		info.RelayURLs = public.RelayWSSURLs
		info.Profile = public.ProfileGeneration
		info.Fingerprint = public.ServerKeyFingerprint
	}
	var count int64
	if DB.Model(&model.UserToken{}).Where("revoked_at IS NULL AND expired_at > ?", time.Now().Unix()).Count(&count).Error == nil {
		info.Sessions = &count
	}
	if AllService.StarryControlService != nil {
		info.Instances = AllService.StarryControlService.Instances()
	}
	add := func(id string, ca bool, path string) {
		if path == "" {
			return
		}
		result := CertificateSummary{Instance: id, CA: ca}
		data, _ := os.ReadFile(path)
		for len(data) > 0 {
			block, rest := pem.Decode(data)
			if block == nil {
				break
			}
			data = rest
			if block.Type != "CERTIFICATE" {
				continue
			}
			if cert, err := x509.ParseCertificate(block.Bytes); err == nil && (result.NotAfter == nil || cert.NotAfter.Before(*result.NotAfter)) {
				result.NotAfter = &cert.NotAfter
			}
		}
		info.Certificates = append(info.Certificates, result)
	}
	for _, i := range c.ServerControl.Instances {
		if !i.Enabled {
			continue
		}
		add(i.ID, true, i.CAFile)
		add(i.ID, false, i.ClientCertFile)
	}
	if c.Auth.Internal.Enabled {
		add("Kessoku", true, c.Auth.Internal.ClientCAFile)
		add("Kessoku", false, c.Auth.Internal.ServerCertFile)
	}
	return info
}
