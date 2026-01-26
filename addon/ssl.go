package addon

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-acme/lego/v4/certcrypto"
	"github.com/go-acme/lego/v4/certificate"
	"github.com/go-acme/lego/v4/lego"
	"github.com/go-acme/lego/v4/providers/dns/desec"
	"github.com/go-acme/lego/v4/registration"
	"github.com/sirupsen/logrus"
)

type SSLManager struct {
	domain    string
	token     string
	cacheDir  string
	certDir   string
	certEmail string
}

func NewSSLManager(mainUrl string, desecToken string, certEmail string, cacheDir string) (*SSLManager, error) {
	if desecToken == "" {
		return nil, fmt.Errorf("DesecToken is required for SSL operations")
	}
	if mainUrl == "" {
		return nil, fmt.Errorf("Url is required for SSL operations")
	}
	u, err := url.Parse(mainUrl)
	if err != nil {
		return nil, fmt.Errorf("invalid Url: %w", err)
	}
	return &SSLManager{
		domain:    u.Hostname(),
		token:     desecToken,
		cacheDir:  cacheDir,
		certDir:   filepath.Join(cacheDir, "certs"),
		certEmail: certEmail,
	}, nil
}

func (sm *SSLManager) Update() error {
	localIP, err := GetLocalIP()
	if err != nil {
		logrus.Warnf("Failed to get local IP: %v", err)
		return err
	}

	if sm.NeedsDNSUpdate(localIP) {
		logrus.Info("DNS IP changed, updating...")
		if err := sm.UpdateDNS(localIP); err != nil {
			logrus.Warnf("Failed to update DNS: %v", err)
			return err
		}
	}

	if sm.NeedsCert() {
		logrus.Info("Obtaining new certificate...")
		if err := sm.ObtainCert(); err != nil {
			return fmt.Errorf("failed to obtain certificate: %w", err)
		}
	}

	return nil
}

func (sm *SSLManager) NeedsDNSUpdate(localIP string) bool {
	cachedIP := sm.readDNSIP()
	return localIP != cachedIP
}

func (sm *SSLManager) updateDNS(ip string) error {
	logrus.Infof("Updating deSEC DNS record for %s to %s", sm.domain, ip)

	// We assume domain is something like stremio.morix.dedyn.io
	// deSEC API needs domain and subname.
	// For dedyn.io, usually the domain is the whole thing or morix.dedyn.io
	// Let's try to detect the domain part.
	parts := strings.Split(sm.domain, ".")
	if len(parts) < 3 {
		return fmt.Errorf("invalid domain format: %s", sm.domain)
	}

	// Assuming dedyn.io or similar 2-level TLD
	// If it's x.y.dedyn.io, domain is y.dedyn.io, subname is x
	// If it's y.dedyn.io, domain is y.dedyn.io, subname is @

	var apex, subname string
	if strings.HasSuffix(sm.domain, ".dedyn.io") {
		// e.g. stremio.morix.dedyn.io
		// morix.dedyn.io is the domain registered in deSEC
		// stremio is the subname
		apex = strings.Join(parts[len(parts)-3:], ".")    // morix.dedyn.io
		subname = strings.Join(parts[:len(parts)-3], ".") // stremio
		if subname == "" {
			subname = "" // apex record
		}
	} else {
		// Fallback for other domains
		apex = strings.Join(parts[len(parts)-2:], ".")
		subname = strings.Join(parts[:len(parts)-2], ".")
	}

	url := fmt.Sprintf("https://desec.io/api/v1/domains/%s/rrsets/%s/A/", apex, subname)
	if subname == "" {
		url = fmt.Sprintf("https://desec.io/api/v1/domains/%s/rrsets/%s/A/", apex, "@")
	}

	payload := map[string]interface{}{
		"subname": subname,
		"type":    "A",
		"records": []string{ip},
		"ttl":     3600,
	}

	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	req, err := http.NewRequest("PUT", url, bytes.NewBuffer(data))
	if err != nil {
		return err
	}

	req.Header.Set("Authorization", "Token "+sm.token)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusNoContent {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("deSEC API returned status %d: %s", resp.StatusCode, string(body))
	}

	logrus.Infof("Successfully updated deSEC record for %s", sm.domain)
	return nil
}

func (sm *SSLManager) UpdateDNS(localIP string) error {
	if err := sm.updateDNS(localIP); err != nil {
		return err
	}
	return sm.cacheDNSIP(localIP)
}

func (sm *SSLManager) CertPaths() (certPath, keyPath string) {
	return filepath.Join(sm.certDir, "cert.crt"), filepath.Join(sm.certDir, "cert.key")
}

func (sm *SSLManager) certExistsAndValid() bool {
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

	// Check if it expires in less than 30 days
	expiryLimit := time.Now().AddDate(0, 0, 30)
	if cert.NotAfter.Before(expiryLimit) {
		logrus.Warnf("Certificate %s expires soon: %v (limit: 30 days)", certPath, cert.NotAfter)
		return false
	}

	return true
}

func (sm *SSLManager) NeedsCert() bool {
	return !sm.certExistsAndValid()
}

func (sm *SSLManager) obtainCert() (*certificate.Resource, error) {
	logrus.Infof("Obtaining certificate for %s", sm.domain)

	// Set environment variables for lego's desec provider
	os.Setenv("DESEC_TOKEN", sm.token)
	os.Setenv("DESEC_TTL", "3600")
	os.Setenv("DESEC_PROPAGATION_TIMEOUT", "300")
	os.Setenv("DESEC_POLLING_INTERVAL", "15")

	// Create a user. New accounts need an email and private key
	privateKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}

	myUser := MyUser{
		Email: sm.certEmail,
		key:   privateKey,
	}

	config := lego.NewConfig(&myUser)

	// This CA URL is configured for a specific user, such as a production-ready CA.
	// You can also use the Let's Encrypt Staging URL for development:
	// config.CADirURL = "https://acme-staging-v02.api.letsencrypt.org/directory"
	config.CADirURL = lego.LEDirectoryProduction
	config.Certificate.KeyType = certcrypto.RSA2048

	// A client facilitates communication with the CA server.
	client, err := lego.NewClient(config)
	if err != nil {
		return nil, err
	}

	// Set up deSEC provider
	desecConfig := desec.NewDefaultConfig()
	desecConfig.Token = sm.token
	desecConfig.PropagationTimeout = 5 * time.Minute
	desecConfig.PollingInterval = 10 * time.Second

	provider, err := desec.NewDNSProviderConfig(desecConfig)
	if err != nil {
		return nil, err
	}

	err = client.Challenge.SetDNS01Provider(provider) // Use default resolvers
	if err != nil {
		return nil, err
	}

	// New users will need to register
	reg, err := client.Registration.Register(registration.RegisterOptions{TermsOfServiceAgreed: true})
	if err != nil {
		return nil, err
	}
	myUser.Registration = reg

	request := certificate.ObtainRequest{
		Domains: []string{sm.domain},
		Bundle:  true,
	}
	certificates, err := client.Certificate.Obtain(request)
	if err != nil {
		return nil, err
	}

	return certificates, nil
}

func (sm *SSLManager) saveCerts(certs *certificate.Resource) error {
	certPath, keyPath := sm.CertPaths()
	err := os.MkdirAll(filepath.Dir(certPath), 0755)
	if err != nil {
		return err
	}

	err = os.WriteFile(certPath, certs.Certificate, 0644)
	if err != nil {
		return err
	}

	return os.WriteFile(keyPath, certs.PrivateKey, 0600)
}

func (sm *SSLManager) ObtainCert() error {
	certs, err := sm.obtainCert()
	if err != nil {
		return err
	}
	return sm.saveCerts(certs)
}

func (sm *SSLManager) StartRenewalLoop(ctx context.Context) {
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if sm.NeedsCert() {
				if err := sm.ObtainCert(); err != nil {
					logrus.Errorf("Certificate renewal failed for %s: %v", sm.domain, err)
				}
			}
		}
	}
}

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

func (sm *SSLManager) readDNSIP() string {
	path := filepath.Join(sm.cacheDir, "last_dns_ip")
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}

func (sm *SSLManager) cacheDNSIP(ip string) error {
	path := filepath.Join(sm.cacheDir, "last_dns_ip")
	return os.WriteFile(path, []byte(ip), 0644)
}
