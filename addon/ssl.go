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
	"github.com/go-acme/lego/v4/challenge"
	"github.com/go-acme/lego/v4/lego"
	"github.com/go-acme/lego/v4/registration"
	"github.com/sirupsen/logrus"
	"github.com/u3mur4/stremio-torrent-addon/logger"
)

const (

	// Certificate configuration
	certKeyType = certcrypto.RSA2048
	certBundle  = true

	// Certificate validation
	certExpiryDays = 30

	// Renewal configuration
	renewalCheckInterval = 24 * time.Hour
)

type SSLManager struct {
	domain      string
	certDir     string
	certEmail   string
	dnsProvider challenge.Provider
	log         *logrus.Entry
}

func NewSSLManager(baseURL *url.URL, dnsProvider challenge.Provider, certEmail string, certDir string) (*SSLManager, error) {
	if baseURL == nil {
		return nil, fmt.Errorf("baseURL is required for SSL operations")
	}
	if baseURL.Scheme != "https" {
		return nil, fmt.Errorf("baseURL must use HTTPS scheme")
	}
	domain := baseURL.Hostname()
	if domain == "" {
		return nil, fmt.Errorf("domain is required for SSL operations")
	}
	if domain == "localhost" {
		return nil, fmt.Errorf("domain is required for SSL operations")
	}
	if net.ParseIP(domain) != nil {
		return nil, fmt.Errorf("domain is required for SSL operations")
	}
	if len(strings.Split(domain, ".")) < 2 {
		return nil, fmt.Errorf("domain must have at least two parts")
	}
	if dnsProvider == nil {
		return nil, fmt.Errorf("dnsProvider is required for SSL operations")
	}
	if certEmail == "" {
		return nil, fmt.Errorf("CertEmail is required for SSL operations")
	}
	err := ensureDirExists(certDir)
	if err != nil {
		return nil, fmt.Errorf("failed to create cert directory: %w", err)
	}

	return &SSLManager{
		domain:      domain,
		dnsProvider: dnsProvider,
		certDir:     certDir,
		certEmail:   certEmail,
		log:         logger.L.WithField("component", "ssl"),
	}, nil
}

func (sm *SSLManager) Update() error {
	if !sm.CertExistsAndValid() {
		sm.log.WithField("domain", sm.domain).Info("obtaining new certificate")
		if err := sm.ObtainCert(); err != nil {
			return fmt.Errorf("failed to obtain certificate: %w", err)
		}
	}
	return nil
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
		sm.log.WithField("path", certPath).Error("failed to decode PEM block")
		return false
	}

	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		sm.log.WithError(err).WithField("path", certPath).Error("failed to parse certificate")
		return false
	}

	expiryLimit := time.Now().AddDate(0, 0, certExpiryDays)
	if cert.NotAfter.Before(expiryLimit) {
		sm.log.WithFields(map[string]interface{}{
			"expires": cert.NotAfter,
			"days":    certExpiryDays,
		}).Warn("certificate expires soon, will renew")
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

func (sm *SSLManager) ObtainCert() error {
	certs, err := sm.obtainCert()
	if err != nil {
		return err
	}
	// File permissions
	const CertFileMode = 0644
	const KeyFileMode = 0600
	const DirFileMode = 0755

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
					sm.log.WithError(err).Error("certificate renewal failed")
				}
			}
		}
	}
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
	sm.log.WithField("domain", sm.domain).Info("requesting certificate from Let's Encrypt")

	user, err := sm.createACMEUser()
	if err != nil {
		return nil, err
	}

	config := sm.createLegoConfig(user)

	client, err := lego.NewClient(config)
	if err != nil {
		return nil, fmt.Errorf("failed to create lego client: %w", err)
	}

	if err := client.Challenge.SetDNS01Provider(sm.dnsProvider); err != nil {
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
