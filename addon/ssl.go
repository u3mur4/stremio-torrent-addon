package addon

import (
	"bytes"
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

func UpdateDNS(domain, token, ip string) error {
	logrus.Infof("Updating deSEC DNS record for %s to %s", domain, ip)

	// We assume domain is something like stremio.morix.dedyn.io
	// deSEC API needs domain and subname.
	// For dedyn.io, usually the domain is the whole thing or morix.dedyn.io
	// Let's try to detect the domain part.
	parts := strings.Split(domain, ".")
	if len(parts) < 3 {
		return fmt.Errorf("invalid domain format: %s", domain)
	}

	// Assuming dedyn.io or similar 2-level TLD
	// If it's x.y.dedyn.io, domain is y.dedyn.io, subname is x
	// If it's y.dedyn.io, domain is y.dedyn.io, subname is @

	var apex, subname string
	if strings.HasSuffix(domain, ".dedyn.io") {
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

	req.Header.Set("Authorization", "Token "+token)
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

	logrus.Infof("Successfully updated deSEC record for %s", domain)
	return nil
}

func ObtainCert(domain, token string) (*certificate.Resource, error) {
	logrus.Infof("Obtaining certificate for %s", domain)

	// Set environment variables for lego's desec provider
	os.Setenv("DESEC_TOKEN", token)
	os.Setenv("DESEC_TTL", "3600")
	os.Setenv("DESEC_PROPAGATION_TIMEOUT", "300")
	os.Setenv("DESEC_POLLING_INTERVAL", "15")

	// Create a user. New accounts need an email and private key
	privateKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}

	myUser := MyUser{
		Email: "admin@" + domain, // Dummy email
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
	desecConfig.Token = token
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
		Domains: []string{domain},
		Bundle:  true,
	}
	certificates, err := client.Certificate.Obtain(request)
	if err != nil {
		return nil, err
	}

	return certificates, nil
}

func SaveCerts(certPath, keyPath string, certs *certificate.Resource) error {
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

func CertExistsAndValid(certPath string, xDays int) bool {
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

	// Check if it expires in less than xDays
	expiryLimit := time.Now().AddDate(0, 0, xDays)
	if cert.NotAfter.Before(expiryLimit) {
		logrus.Warnf("Certificate %s expires soon: %v (limit: %d days)", certPath, cert.NotAfter, xDays)
		return false
	}

	return true
}

func RenewalLoop(certPath, keyPath, domain, token string) {
	logrus.Infof("Starting certificate renewal loop for %s", domain)
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()

	for {
		// Wait for next tick
		<-ticker.C

		logrus.Debugf("Checking certificate renewal for %s", domain)
		// We renew if it expires in less than 30 days
		if !CertExistsAndValid(certPath, 30) {
			logrus.Infof("Renewing certificate for %s...", domain)
			certs, err := ObtainCert(domain, token)
			if err != nil {
				logrus.Errorf("Failed to renew certificate for %s: %v", domain, err)
				continue
			}

			err = SaveCerts(certPath, keyPath, certs)
			if err != nil {
				logrus.Errorf("Failed to save renewed certificates for %s: %v", domain, err)
				continue
			}
			logrus.Infof("Successfully renewed certificate for %s", domain)
		}
	}
}

func dnsCachePath() (string, error) {
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dirPath := filepath.Join(cacheDir, "stremio-torrent-addon")
	if err := os.MkdirAll(dirPath, 0755); err != nil {
		return "", err
	}
	return filepath.Join(dirPath, "last_dns_ip"), nil
}

func readDNSIP() string {
	path, err := dnsCachePath()
	if err != nil {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}

func cacheDNSIP(ip string) error {
	path, err := dnsCachePath()
	if err != nil {
		return err
	}
	return os.WriteFile(path, []byte(ip), 0644)
}
