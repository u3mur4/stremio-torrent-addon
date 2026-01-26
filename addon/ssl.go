package addon

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-acme/lego/v4/certcrypto"
	"github.com/go-acme/lego/v4/certificate"
	"github.com/go-acme/lego/v4/lego"
	legodesec "github.com/go-acme/lego/v4/providers/dns/desec"
	"github.com/go-acme/lego/v4/registration"
	"github.com/nrdcg/desec"
	"github.com/sirupsen/logrus"
)

const (
	// DNS provider configuration
	desecTTL                = 3600
	desecPropagationTimeout = 5 * time.Minute
	desecPollingInterval    = 10 * time.Second

	// Certificate configuration
	certKeyType = certcrypto.RSA2048
	certBundle  = true

	// Certificate validation
	certExpiryDays = 30

	// Renewal configuration
	renewalCheckInterval = 24 * time.Hour

)

type SSLManager struct {
	domain    string
	token     string
	cacheDir  string
	certDir   string
	certEmail string
}

func NewSSLManager(mainUrl string, desecToken string, certEmail string, cacheDir string) (*SSLManager, error) {
	if mainUrl == "" {
		return nil, fmt.Errorf("Url is required for SSL operations")
	}
	u, err := url.Parse(mainUrl)
	if err != nil {
		return nil, fmt.Errorf("invalid Url: %w", err)
	}
	if desecToken == "" {
		return nil, fmt.Errorf("DesecToken is required for SSL operations")
	}
	if certEmail == "" {
		return nil, fmt.Errorf("CertEmail is required for SSL operations")
	}
	return &SSLManager{
		domain:    u.Hostname(),
		token:     desecToken,
		cacheDir:  cacheDir,
		certDir:   filepath.Join(cacheDir, "certs"),
		certEmail: certEmail,
	}, nil
}

func (sm *SSLManager) ipCachePath() string {
	return filepath.Join(sm.cacheDir, "last_dns_ip")
}

func (sm *SSLManager) Update() error {
	if err := sm.syncDNS(); err != nil {
		return err
	}

	if !sm.CertExistsAndValid() {
		logrus.Info("Obtaining new certificate...")
		if err := sm.ObtainCert(); err != nil {
			return fmt.Errorf("failed to obtain certificate: %w", err)
		}
	}

	return nil
}

func (sm *SSLManager) syncDNS() error {
	localIP, err := GetLocalIP()
	if err != nil {
		logrus.Warnf("Failed to get local IP: %v", err)
		return err
	}

	path := sm.ipCachePath()
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to read IP cache file: %w", err)
	}
	cachedIP := string(data)

	if localIP != cachedIP {
		logrus.Info("DNS IP changed, updating...")
		if err := sm.forceUpdateDNS(localIP); err != nil {
			logrus.Warnf("Failed to update DNS: %v", err)
			return err
		}
	}
	return nil
}

func (sm *SSLManager) updateDeSECDNS(ip string) error {
	logrus.Infof("Updating deSEC DNS record for %s to %s", sm.domain, ip)

	apex, subname, err := parseDomain(sm.domain)
	if err != nil {
		return fmt.Errorf("failed to parse domain: %w", err)
	}

	client := desec.New(sm.token, desec.NewDefaultClientOptions())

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

	logrus.Infof("Successfully updated deSEC record for %s", sm.domain)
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

func (sm *SSLManager) forceUpdateDNS(localIP string) error {
	if err := sm.updateDeSECDNS(localIP); err != nil {
		return err
	}
	path := sm.ipCachePath()
	return os.WriteFile(path, []byte(localIP), 0644)
}

func (sm *SSLManager) CertPaths() (certPath, keyPath string) {
	return filepath.Join(sm.certDir, "cert.crt"), filepath.Join(sm.certDir, "cert.key")
}

func (sm *SSLManager) CertExistsAndValid() bool {
	certPath, _ := sm.CertPaths()
	content, err := os.ReadFile(certPath)
	if err != nil {
		return false
	}

	block, _ := pem.Decode(content)
	if block == nil {
		logrus.Errorf("failed to decode PEM block in %s", certPath)
		return false
	}

	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		logrus.Errorf("failed to parse certificate in %s: %v", certPath, err)
		return false
	}

	// Check if it expires in less than configured days
	expiryLimit := time.Now().AddDate(0, 0, certExpiryDays)
	if cert.NotAfter.Before(expiryLimit) {
		logrus.Warnf("Certificate %s expires soon: %v (limit: %d days)", certPath, cert.NotAfter, certExpiryDays)
		return false
	}

	return true
}

// MyUser implements the ACME user interface for certificate management
type MyUser struct {
	Email        string
	Registration *registration.Resource
	key          crypto.PrivateKey
}

func (u *MyUser) GetEmail() string {
	return u.Email
}

func (u *MyUser) GetRegistration() *registration.Resource {
	return u.Registration
}

func (u *MyUser) GetPrivateKey() crypto.PrivateKey {
	return u.key
}

func (sm *SSLManager) createACMEUser() (*MyUser, error) {
	privateKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("failed to generate private key: %w", err)
	}

	return &MyUser{
		Email: sm.certEmail,
		key:   privateKey,
	}, nil
}

func (sm *SSLManager) createLegoConfig(user *MyUser) *lego.Config {
	config := lego.NewConfig(user)
	config.CADirURL = lego.LEDirectoryProduction
	config.Certificate.KeyType = certKeyType
	return config
}

func (sm *SSLManager) setupDNSProvider() (*legodesec.DNSProvider, error) {
	desecConfig := legodesec.NewDefaultConfig()
	desecConfig.Token = sm.token
	desecConfig.PropagationTimeout = desecPropagationTimeout
	desecConfig.PollingInterval = desecPollingInterval

	provider, err := legodesec.NewDNSProviderConfig(desecConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create deSEC DNS provider: %w", err)
	}

	return provider, nil
}

func (sm *SSLManager) registerUser(client *lego.Client, user *MyUser) error {
	reg, err := client.Registration.Register(registration.RegisterOptions{TermsOfServiceAgreed: true})
	if err != nil {
		return fmt.Errorf("failed to register ACME user: %w", err)
	}
	user.Registration = reg
	return nil
}

func (sm *SSLManager) obtainCert() (*certificate.Resource, error) {
	logrus.Infof("Obtaining certificate for %s", sm.domain)

	user, err := sm.createACMEUser()
	if err != nil {
		return nil, err
	}

	config := sm.createLegoConfig(user)

	client, err := lego.NewClient(config)
	if err != nil {
		return nil, fmt.Errorf("failed to create lego client: %w", err)
	}

	provider, err := sm.setupDNSProvider()
	if err != nil {
		return nil, err
	}

	if err := client.Challenge.SetDNS01Provider(provider); err != nil {
		return nil, fmt.Errorf("failed to set DNS provider: %w", err)
	}

	if err := sm.registerUser(client, user); err != nil {
		return nil, err
	}

	request := certificate.ObtainRequest{
		Domains: []string{sm.domain},
		Bundle:  certBundle,
	}

	certificates, err := client.Certificate.Obtain(request)
	if err != nil {
		return nil, fmt.Errorf("failed to obtain certificate: %w", err)
	}

	return certificates, nil
}

func (sm *SSLManager) ObtainCert() error {
	certs, err := sm.obtainCert()
	if err != nil {
		return err
	}
	// File permissions
	const CertFileMode = 0644
	const KeyFileMode  = 0600
	const DirFileMode  = 0755

	certPath, keyPath := sm.CertPaths()
	if err := os.MkdirAll(filepath.Dir(certPath), DirFileMode); err != nil {
		return fmt.Errorf("failed to create certificate directory: %w", err)
	}

	if err := os.WriteFile(certPath, certs.Certificate, CertFileMode); err != nil {
		return fmt.Errorf("failed to write certificate file: %w", err)
	}

	if err := os.WriteFile(keyPath, certs.PrivateKey, KeyFileMode); err != nil {
		return fmt.Errorf("failed to write private key file: %w", err)
	}

	return nil
}

func (sm *SSLManager) StartRenewalLoop(ctx context.Context) {
	ticker := time.NewTicker(renewalCheckInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if !sm.CertExistsAndValid() {
				if err := sm.ObtainCert(); err != nil {
					logrus.Errorf("Certificate renewal failed for %s: %v", sm.domain, err)
				}
			}
		}
	}
}

func GetLocalIP() (string, error) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return "", err
	}
	for _, address := range addrs {
		// check the address type and if it is not a loopback the display it
		if ipnet, ok := address.(*net.IPNet); ok && !ipnet.IP.IsLoopback() {
			if ipnet.IP.To4() != nil {
				// Often people want the first non-loopback IPv4 address
				// This might need refinement if there are multiple interfaces
				return ipnet.IP.String(), nil
			}
		}
	}
	return "", fmt.Errorf("no local IP address found")
}
