package addon

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/go-acme/lego/v4/challenge"
	legodesec "github.com/go-acme/lego/v4/providers/dns/desec"
	"github.com/nrdcg/desec"
	"github.com/sirupsen/logrus"
)

const (
	// DNS provider configuration
	desecTTL                = 3600
	desecPropagationTimeout = 5 * time.Minute
	desecPollingInterval    = 10 * time.Second
)

type DesecManager struct {
	token  string
	domain string
}

func NewDesecManager(token, domain string) *DesecManager {
	return &DesecManager{
		token:  token,
		domain: domain,
	}
}

func (dm *DesecManager) AccountEmail() (string, error) {
	client := desec.New(dm.token, desec.NewDefaultClientOptions())
	account, err := client.Account.RetrieveInformation(context.Background())
	if err != nil {
		return "", fmt.Errorf("failed to retrieve deSEC account info: %w", err)
	}
	return account.Email, nil
}

func (dm *DesecManager) SyncDNS() error {
	localIP, err := GetLocalIP()
	if err != nil {
		logrus.Warnf("Failed to get local IP: %v", err)
		return err
	}

	logrus.Info("Updating DNS...")
	if err := dm.UpdateDeSECDNS(localIP); err != nil {
		return err
	}
	return nil
}

func (dm *DesecManager) UpdateDeSECDNS(ip string) error {
	logrus.Infof("Updating deSEC DNS record for %s to %s", dm.domain, ip)

	apex, subname, err := parseDomain(dm.domain)
	if err != nil {
		return fmt.Errorf("failed to parse domain: %w", err)
	}

	client := desec.New(dm.token, desec.NewDefaultClientOptions())

	rrSet := desec.RRSet{
		SubName: subname,
		Type:    "A",
		Records: []string{ip},
		TTL:     desecTTL,
	}

	// Use Replace (PUT) to completely overwrite the record set.
	_, err = client.Records.Replace(context.Background(), apex, subname, "A", rrSet)
	if err != nil {
		return fmt.Errorf("deSEC API error: %w", err)
	}

	logrus.Infof("Successfully updated deSEC record for %s", dm.domain)
	return nil
}

func parseDomain(fullDomain string) (apex, subname string, err error) {
	parts := strings.Split(fullDomain, ".")
	if len(parts) < 2 {
		return "", "", fmt.Errorf("invalid domain format: %s", fullDomain)
	}

	// Logic for dedyn.io domains: the apex is the last 3 parts.
	// e.g., for 'sub.domain.dedyn.io', apex='domain.dedyn.io', subname='sub'
	// for 'domain.dedyn.io', apex='domain.dedyn.io', subname=''
	if strings.HasSuffix(fullDomain, ".dedyn.io") && len(parts) >= 3 {
		apex = strings.Join(parts[len(parts)-3:], ".")
		subname = strings.Join(parts[:len(parts)-3], ".")
		return apex, subname, nil
	}

	// Generic fallback logic: the apex is the last 2 parts (e.g., example.com).
	// This is a common pattern for standard TLDs, but might not cover
	// all possible cases (e.g., .co.uk, which would need a public suffix list).
	apex = strings.Join(parts[len(parts)-2:], ".")
	subname = strings.Join(parts[:len(parts)-2], ".")
	return apex, subname, nil
}

func (dm *DesecManager) SetupDNSProvider() (challenge.Provider, error) {
	desecConfig := legodesec.NewDefaultConfig()
	desecConfig.Token = dm.token
	desecConfig.PropagationTimeout = desecPropagationTimeout
	desecConfig.PollingInterval = desecPollingInterval

	provider, err := legodesec.NewDNSProviderConfig(desecConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create deSEC DNS provider: %w", err)
	}

	return provider, nil
}
