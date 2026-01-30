package addon

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-acme/lego/v4/challenge"
	legodesec "github.com/go-acme/lego/v4/providers/dns/desec"
	"github.com/sirupsen/logrus"
	"github.com/u3mur4/stremio-torrent-addon/logger"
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
	log    *logrus.Entry
}

func NewDesecManager(token, domain string) *DesecManager {
	return &DesecManager{
		token:  token,
		domain: domain,
		log:    logger.L.WithField("component", "desec"),
	}
}

func (dm *DesecManager) AccountEmail() (string, error) {
	var account struct {
		Email string `json:"email"`
	}
	if err := dm.apiCall(context.Background(), http.MethodGet, "/auth/account/", nil, &account); err != nil {
		return "", err
	}
	return account.Email, nil
}

func (dm *DesecManager) getCachePath() string {
	return filepath.Join(os.TempDir(), fmt.Sprintf("stremio-torrent-addon-ip-%s.cache", dm.domain))
}

func (dm *DesecManager) SyncDNS() error {
	localIP, err := LocalIP()
	if err != nil {
		return err
	}

	cachePath := dm.getCachePath()
	if cachedIP, err := os.ReadFile(cachePath); err == nil {
		if string(cachedIP) == localIP {
			dm.log.WithField("ip", localIP).Debug("IP unchanged, skipping DNS update")
			return nil
		}
	}

	if err := dm.UpdateDeSECDNS(localIP); err != nil {
		return err
	}

	if err := os.WriteFile(cachePath, []byte(localIP), 0644); err != nil {
		dm.log.WithError(err).Warn("failed to cache IP")
	}

	return nil
}

func (dm *DesecManager) UpdateDeSECDNS(ip string) error {
	dm.log.WithFields(map[string]interface{}{
		"domain": dm.domain,
		"ip":     ip,
	}).Info("updating DNS record")

	apex, subname, err := parseDomain(dm.domain)
	if err != nil {
		return fmt.Errorf("failed to parse domain: %w", err)
	}

	payload := []struct {
		SubName string   `json:"subname"`
		Type    string   `json:"type"`
		Records []string `json:"records"`
		TTL     int      `json:"ttl"`
	}{
		{
			SubName: subname,
			Type:    "A",
			Records: []string{ip},
			TTL:     desecTTL,
		},
	}

	path := fmt.Sprintf("/domains/%s/rrsets/", apex)
	return dm.apiCall(context.Background(), http.MethodPatch, path, payload, nil)
}

func (dm *DesecManager) apiCall(ctx context.Context, method, path string, body interface{}, response interface{}) error {
	var bodyReader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, "https://desec.io/api/v1"+path, bodyReader)
	if err != nil {
		return err
	}

	req.Header.Set("Authorization", "Token "+dm.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("deSEC API error (%d): %s", resp.StatusCode, string(b))
	}

	if response != nil {
		return json.NewDecoder(resp.Body).Decode(response)
	}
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
