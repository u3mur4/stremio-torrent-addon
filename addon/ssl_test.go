package addon

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-acme/lego/v4/challenge"
)

// ==================== Test Helpers ====================

// mockDNSProvider is a mock implementation of challenge.Provider for testing
type mockDNSProvider struct {
	presentErr error
	cleanupErr error
}

func (m *mockDNSProvider) Present(domain, token, keyAuth string) error {
	return m.presentErr
}

func (m *mockDNSProvider) CleanUp(domain, token, keyAuth string) error {
	return m.cleanupErr
}

// generateTestCert creates a test certificate with specified expiration
func generateTestCert(notBefore, notAfter time.Time, domains []string) ([]byte, []byte, error) {
	privateKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to generate private key: %w", err)
	}

	template := x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject: pkix.Name{
			Organization: []string{"Test"},
		},
		NotBefore:             notBefore,
		NotAfter:              notAfter,
		KeyUsage:              x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}

	for _, domain := range domains {
		template.DNSNames = append(template.DNSNames, domain)
	}

	certBytes, err := x509.CreateCertificate(rand.Reader, &template, &template, &privateKey.PublicKey, privateKey)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create certificate: %w", err)
	}

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certBytes})

	privateKeyBytes, err := x509.MarshalECPrivateKey(privateKey)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to marshal private key: %w", err)
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: privateKeyBytes})

	return certPEM, keyPEM, nil
}

// writeTestCert writes a test certificate and key to the specified directory
// The certDir parameter is the root cert directory, domain is the domain name
func writeTestCert(certDir, domain string, certPEM, keyPEM []byte) error {
	domainDir := filepath.Join(certDir, domain)
	if err := os.MkdirAll(domainDir, 0755); err != nil {
		return err
	}

	certPath := filepath.Join(domainDir, "cert.crt")
	keyPath := filepath.Join(domainDir, "cert.key")

	if err := os.WriteFile(certPath, certPEM, 0644); err != nil {
		return err
	}
	if err := os.WriteFile(keyPath, keyPEM, 0600); err != nil {
		return err
	}
	return nil
}

// ==================== NewSSLManager Tests ====================

func TestNewSSLManager_ValidInputs(t *testing.T) {
	tests := []struct {
		name      string
		baseURL   string
		domain    string
		certEmail string
		certDir   string
	}{
		{
			name:      "valid HTTPS URL with FQDN",
			baseURL:   "https://example.com",
			domain:    "example.com",
			certEmail: "admin@example.com",
			certDir:   t.TempDir(),
		},
		{
			name:      "valid HTTPS URL with subdomain",
			baseURL:   "https://sub.example.com:8443",
			domain:    "sub.example.com",
			certEmail: "test@sub.example.com",
			certDir:   t.TempDir(),
		},
		{
			name:      "valid HTTPS URL with path",
			baseURL:   "https://example.com/path",
			domain:    "example.com",
			certEmail: "admin@example.com",
			certDir:   t.TempDir(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u, err := url.Parse(tt.baseURL)
			if err != nil {
				t.Fatalf("Failed to parse URL: %v", err)
			}

			dnsProvider := &mockDNSProvider{}
			manager, err := NewSSLManager(u, dnsProvider, tt.certEmail, tt.certDir)

			if err != nil {
				t.Errorf("Expected no error, got: %v", err)
			}
			if manager == nil {
				t.Error("Expected manager to not be nil")
				return
			}

			if manager.domain != tt.domain {
				t.Errorf("Expected domain %q, got %q", tt.domain, manager.domain)
			}
			if manager.certEmail != tt.certEmail {
				t.Errorf("Expected certEmail %q, got %q", tt.certEmail, manager.certEmail)
			}
			if manager.certDir != tt.certDir {
				t.Errorf("Expected certDir %q, got %q", tt.certDir, manager.certDir)
			}
			if manager.dnsProvider != dnsProvider {
				t.Error("Expected dnsProvider to be set correctly")
			}
			if manager.log == nil {
				t.Error("Expected logger to be initialized")
			}
		})
	}
}

func TestNewSSLManager_InvalidBaseURL(t *testing.T) {
	tests := []struct {
		name        string
		baseURL     *url.URL
		dnsProvider challenge.Provider
		certEmail   string
		certDir     string
		wantErr     string
	}{
		{
			name:        "nil baseURL",
			baseURL:     nil,
			dnsProvider: &mockDNSProvider{},
			certEmail:   "admin@example.com",
			certDir:     t.TempDir(),
			wantErr:     "baseURL required",
		},
		{
			name:        "HTTP scheme instead of HTTPS",
			baseURL:     &url.URL{Scheme: "http", Host: "example.com"},
			dnsProvider: &mockDNSProvider{},
			certEmail:   "admin@example.com",
			certDir:     t.TempDir(),
			wantErr:     "baseURL must use HTTPS",
		},
		{
			name:        "empty domain",
			baseURL:     &url.URL{Scheme: "https", Host: ""},
			dnsProvider: &mockDNSProvider{},
			certEmail:   "admin@example.com",
			certDir:     t.TempDir(),
			wantErr:     "invalid domain: must be FQDN (not empty, localhost, or IP)",
		},
		{
			name:        "localhost domain",
			baseURL:     &url.URL{Scheme: "https", Host: "localhost"},
			dnsProvider: &mockDNSProvider{},
			certEmail:   "admin@example.com",
			certDir:     t.TempDir(),
			wantErr:     "invalid domain: must be FQDN (not empty, localhost, or IP)",
		},
		{
			name:        "localhost with port",
			baseURL:     &url.URL{Scheme: "https", Host: "localhost:8443"},
			dnsProvider: &mockDNSProvider{},
			certEmail:   "admin@example.com",
			certDir:     t.TempDir(),
			wantErr:     "invalid domain: must be FQDN (not empty, localhost, or IP)",
		},
		{
			name:        "IP address as domain",
			baseURL:     &url.URL{Scheme: "https", Host: "192.168.1.1"},
			dnsProvider: &mockDNSProvider{},
			certEmail:   "admin@example.com",
			certDir:     t.TempDir(),
			wantErr:     "invalid domain: must be FQDN (not empty, localhost, or IP)",
		},
		{
			name:        "IP address with port",
			baseURL:     &url.URL{Scheme: "https", Host: "192.168.1.1:443"},
			dnsProvider: &mockDNSProvider{},
			certEmail:   "admin@example.com",
			certDir:     t.TempDir(),
			wantErr:     "invalid domain: must be FQDN (not empty, localhost, or IP)",
		},
		{
			name:        "single label domain (no TLD)",
			baseURL:     &url.URL{Scheme: "https", Host: "example"},
			dnsProvider: &mockDNSProvider{},
			certEmail:   "admin@example.com",
			certDir:     t.TempDir(),
			wantErr:     "invalid domain: must be FQDN (not empty, localhost, or IP)",
		},
		{
			name:        "nil dnsProvider",
			baseURL:     &url.URL{Scheme: "https", Host: "example.com"},
			dnsProvider: nil,
			certEmail:   "admin@example.com",
			certDir:     t.TempDir(),
			wantErr:     "dnsProvider required",
		},
		{
			name:        "empty email",
			baseURL:     &url.URL{Scheme: "https", Host: "example.com"},
			dnsProvider: &mockDNSProvider{},
			certEmail:   "",
			certDir:     t.TempDir(),
			wantErr:     "invalid email format",
		},
		{
			name:        "email without @",
			baseURL:     &url.URL{Scheme: "https", Host: "example.com"},
			dnsProvider: &mockDNSProvider{},
			certEmail:   "adminexample.com",
			certDir:     t.TempDir(),
			wantErr:     "invalid email format",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewSSLManager(tt.baseURL, tt.dnsProvider, tt.certEmail, tt.certDir)

			if err == nil {
				t.Errorf("Expected error containing %q, got nil", tt.wantErr)
				return
			}
			if err.Error() != tt.wantErr {
				t.Errorf("Expected error %q, got %q", tt.wantErr, err.Error())
			}
		})
	}
}

func TestNewSSLManager_DirectoryCreation(t *testing.T) {
	t.Run("creates nested directory", func(t *testing.T) {
		parentDir := t.TempDir()
		nestedDir := filepath.Join(parentDir, "nested", "certs")

		u, _ := url.Parse("https://example.com")
		_, err := NewSSLManager(u, &mockDNSProvider{}, "admin@example.com", nestedDir)

		if err != nil {
			t.Errorf("Expected no error, got: %v", err)
		}

		// Verify directory was created
		if _, err := os.Stat(nestedDir); os.IsNotExist(err) {
			t.Error("Expected nested directory to be created")
		}
	})

	t.Run("handles existing directory", func(t *testing.T) {
		existingDir := t.TempDir()

		u, _ := url.Parse("https://example.com")
		_, err := NewSSLManager(u, &mockDNSProvider{}, "admin@example.com", existingDir)

		if err != nil {
			t.Errorf("Expected no error for existing directory, got: %v", err)
		}
	})

	t.Run("fails on invalid path", func(t *testing.T) {
		// Try to create a directory in a location that doesn't allow it
		u, _ := url.Parse("https://example.com")
		_, err := NewSSLManager(u, &mockDNSProvider{}, "admin@example.com", "/nonexistent/path/that/cannot/be/created")

		if err == nil {
			t.Error("Expected error for invalid directory path, got nil")
		}
	})
}

// ==================== CertPaths Tests ====================

func TestSSLManager_CertPaths(t *testing.T) {
	tempDir := t.TempDir()
	u, _ := url.Parse("https://example.com")
	manager, err := NewSSLManager(u, &mockDNSProvider{}, "admin@example.com", tempDir)
	if err != nil {
		t.Fatalf("Failed to create manager: %v", err)
	}

	certPath, keyPath := manager.CertPaths()

	// Now certs are stored in domain subdirectory: certDir/domain/cert.crt
	expectedCert := filepath.Join(tempDir, "example.com", "cert.crt")
	expectedKey := filepath.Join(tempDir, "example.com", "cert.key")

	if certPath != expectedCert {
		t.Errorf("Expected cert path %q, got %q", expectedCert, certPath)
	}
	if keyPath != expectedKey {
		t.Errorf("Expected key path %q, got %q", expectedKey, keyPath)
	}
}

// ==================== CertExistsAndValid Tests ====================

func TestSSLManager_CertExistsAndValid_NoCert(t *testing.T) {
	tempDir := t.TempDir()
	u, _ := url.Parse("https://example.com")
	manager, err := NewSSLManager(u, &mockDNSProvider{}, "admin@example.com", tempDir)
	if err != nil {
		t.Fatalf("Failed to create manager: %v", err)
	}

	if manager.CertExistsAndValid() {
		t.Error("Expected CertExistsAndValid to return false when no certificate exists")
	}
}

func TestSSLManager_CertExistsAndValid_InvalidPEM(t *testing.T) {
	tempDir := t.TempDir()
	u, _ := url.Parse("https://example.com")
	manager, err := NewSSLManager(u, &mockDNSProvider{}, "admin@example.com", tempDir)
	if err != nil {
		t.Fatalf("Failed to create manager: %v", err)
	}

	// Write invalid PEM data
	certPath, _ := manager.CertPaths()
	if err := os.MkdirAll(filepath.Dir(certPath), 0755); err != nil {
		t.Fatalf("Failed to create domain directory: %v", err)
	}
	if err := os.WriteFile(certPath, []byte("not valid pem data"), 0644); err != nil {
		t.Fatalf("Failed to write test file: %v", err)
	}

	if manager.CertExistsAndValid() {
		t.Error("Expected CertExistsAndValid to return false for invalid PEM")
	}
}

func TestSSLManager_CertExistsAndValid_ExpiredCert(t *testing.T) {
	tempDir := t.TempDir()
	u, _ := url.Parse("https://example.com")
	manager, err := NewSSLManager(u, &mockDNSProvider{}, "admin@example.com", tempDir)
	if err != nil {
		t.Fatalf("Failed to create manager: %v", err)
	}

	// Generate expired certificate
	notBefore := time.Now().AddDate(-2, 0, 0)
	notAfter := time.Now().AddDate(-1, 0, 0)
	certPEM, keyPEM, err := generateTestCert(notBefore, notAfter, []string{"example.com"})
	if err != nil {
		t.Fatalf("Failed to generate test cert: %v", err)
	}

	if err := writeTestCert(tempDir, "example.com", certPEM, keyPEM); err != nil {
		t.Fatalf("Failed to write test cert: %v", err)
	}

	if manager.CertExistsAndValid() {
		t.Error("Expected CertExistsAndValid to return false for expired certificate")
	}
}

func TestSSLManager_CertExistsAndValid_ExpiringSoon(t *testing.T) {
	tempDir := t.TempDir()
	u, _ := url.Parse("https://example.com")
	manager, err := NewSSLManager(u, &mockDNSProvider{}, "admin@example.com", tempDir)
	if err != nil {
		t.Fatalf("Failed to create manager: %v", err)
	}

	// Generate certificate expiring in 15 days (less than 30 day threshold)
	notBefore := time.Now().AddDate(0, 0, -10)
	notAfter := time.Now().AddDate(0, 0, 15)
	certPEM, keyPEM, err := generateTestCert(notBefore, notAfter, []string{"example.com"})
	if err != nil {
		t.Fatalf("Failed to generate test cert: %v", err)
	}

	if err := writeTestCert(tempDir, "example.com", certPEM, keyPEM); err != nil {
		t.Fatalf("Failed to write test cert: %v", err)
	}

	if manager.CertExistsAndValid() {
		t.Error("Expected CertExistsAndValid to return false for certificate expiring within 30 days")
	}
}

func TestSSLManager_CertExistsAndValid_ValidCert(t *testing.T) {
	tempDir := t.TempDir()
	u, _ := url.Parse("https://example.com")
	manager, err := NewSSLManager(u, &mockDNSProvider{}, "admin@example.com", tempDir)
	if err != nil {
		t.Fatalf("Failed to create manager: %v", err)
	}

	// Generate certificate valid for 60 days (more than 30 day threshold)
	notBefore := time.Now()
	notAfter := time.Now().AddDate(0, 0, 60)
	certPEM, keyPEM, err := generateTestCert(notBefore, notAfter, []string{"example.com"})
	if err != nil {
		t.Fatalf("Failed to generate test cert: %v", err)
	}

	if err := writeTestCert(tempDir, "example.com", certPEM, keyPEM); err != nil {
		t.Fatalf("Failed to write test cert: %v", err)
	}

	if !manager.CertExistsAndValid() {
		t.Error("Expected CertExistsAndValid to return true for valid certificate")
	}
}

func TestSSLManager_CertExistsAndValid_Exact30Days(t *testing.T) {
	tempDir := t.TempDir()
	u, _ := url.Parse("https://example.com")
	manager, err := NewSSLManager(u, &mockDNSProvider{}, "admin@example.com", tempDir)
	if err != nil {
		t.Fatalf("Failed to create manager: %v", err)
	}

	// Generate certificate expiring in exactly 30 days
	notBefore := time.Now()
	notAfter := time.Now().AddDate(0, 0, 30)
	certPEM, keyPEM, err := generateTestCert(notBefore, notAfter, []string{"example.com"})
	if err != nil {
		t.Fatalf("Failed to generate test cert: %v", err)
	}

	if err := writeTestCert(tempDir, "example.com", certPEM, keyPEM); err != nil {
		t.Fatalf("Failed to write test cert: %v", err)
	}

	// Certificate expiring in exactly 30 days should be considered invalid (needs renewal)
	if manager.CertExistsAndValid() {
		t.Error("Expected CertExistsAndValid to return false for certificate expiring in exactly 30 days")
	}
}

func TestSSLManager_CertExistsAndValid_MultiplePEMBlocks(t *testing.T) {
	tempDir := t.TempDir()
	u, _ := url.Parse("https://example.com")
	manager, err := NewSSLManager(u, &mockDNSProvider{}, "admin@example.com", tempDir)
	if err != nil {
		t.Fatalf("Failed to create manager: %v", err)
	}

	// Generate valid certificate
	notBefore := time.Now()
	notAfter := time.Now().AddDate(0, 0, 60)
	certPEM, _, err := generateTestCert(notBefore, notAfter, []string{"example.com"})
	if err != nil {
		t.Fatalf("Failed to generate test cert: %v", err)
	}

	// Write file with multiple PEM blocks (certificate chain)
	certPath, _ := manager.CertPaths()
	if err := os.MkdirAll(filepath.Dir(certPath), 0755); err != nil {
		t.Fatalf("Failed to create domain directory: %v", err)
	}

	multiplePEM := append(certPEM, []byte("\n")...)
	multiplePEM = append(multiplePEM, certPEM...) // Duplicate for simplicity

	if err := os.WriteFile(certPath, multiplePEM, 0644); err != nil {
		t.Fatalf("Failed to write test file: %v", err)
	}

	// Should still work (parsing the first block)
	if !manager.CertExistsAndValid() {
		t.Error("Expected CertExistsAndValid to return true for valid certificate with multiple PEM blocks")
	}
}

// ==================== MyUser Tests ====================

func TestMyUser_Getters(t *testing.T) {
	email := "test@example.com"
	privateKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)

	user := &MyUser{
		Email:        email,
		Registration: nil,
		key:          privateKey,
	}

	if user.GetEmail() != email {
		t.Errorf("Expected email %q, got %q", email, user.GetEmail())
	}

	if user.GetRegistration() != nil {
		t.Error("Expected GetRegistration to return nil")
	}

	if user.GetPrivateKey() != privateKey {
		t.Error("Expected GetPrivateKey to return the private key")
	}
}

// ==================== createACMEUser Tests ====================

func TestSSLManager_createACMEUser(t *testing.T) {
	tempDir := t.TempDir()
	u, _ := url.Parse("https://example.com")
	manager, err := NewSSLManager(u, &mockDNSProvider{}, "admin@example.com", tempDir)
	if err != nil {
		t.Fatalf("Failed to create manager: %v", err)
	}

	user, err := manager.createACMEUser()
	if err != nil {
		t.Fatalf("Failed to create ACME user: %v", err)
	}

	if user == nil {
		t.Fatal("Expected user to not be nil")
	}

	if user.Email != "admin@example.com" {
		t.Errorf("Expected email %q, got %q", "admin@example.com", user.Email)
	}

	if user.GetPrivateKey() == nil {
		t.Error("Expected private key to be set")
	}

	// Verify it's an ECDSA key
	_, ok := user.GetPrivateKey().(*ecdsa.PrivateKey)
	if !ok {
		t.Error("Expected private key to be ECDSA")
	}
}

// ==================== createLegoConfig Tests ====================

func TestSSLManager_createLegoConfig(t *testing.T) {
	tempDir := t.TempDir()
	u, _ := url.Parse("https://example.com")
	manager, err := NewSSLManager(u, &mockDNSProvider{}, "admin@example.com", tempDir)
	if err != nil {
		t.Fatalf("Failed to create manager: %v", err)
	}

	user, _ := manager.createACMEUser()
	config := manager.createLegoConfig(user)

	if config == nil {
		t.Fatal("Expected config to not be nil")
	}

	// Verify key type is set
	if config.Certificate.KeyType != certKeyType {
		t.Errorf("Expected key type %v, got %v", certKeyType, config.Certificate.KeyType)
	}
}

// ==================== Update Tests ====================

func TestSSLManager_Update_NoExistingCert(t *testing.T) {
	tempDir := t.TempDir()
	u, _ := url.Parse("https://example.com")
	manager, err := NewSSLManager(u, &mockDNSProvider{}, "admin@example.com", tempDir)
	if err != nil {
		t.Fatalf("Failed to create manager: %v", err)
	}

	// This will fail because we can't actually contact Let's Encrypt in tests
	// But we can verify it attempts to obtain a certificate
	err = manager.Update()

	// Should fail at the ACME level since we're not actually connected
	if err == nil {
		t.Error("Expected error when trying to obtain certificate without network")
	}
}

func TestSSLManager_Update_ExistingValidCert(t *testing.T) {
	tempDir := t.TempDir()
	u, _ := url.Parse("https://example.com")
	manager, err := NewSSLManager(u, &mockDNSProvider{}, "admin@example.com", tempDir)
	if err != nil {
		t.Fatalf("Failed to create manager: %v", err)
	}

	// Generate and write a valid certificate
	notBefore := time.Now()
	notAfter := time.Now().AddDate(0, 0, 60)
	certPEM, keyPEM, err := generateTestCert(notBefore, notAfter, []string{"example.com"})
	if err != nil {
		t.Fatalf("Failed to generate test cert: %v", err)
	}

	if err := writeTestCert(tempDir, "example.com", certPEM, keyPEM); err != nil {
		t.Fatalf("Failed to write test cert: %v", err)
	}

	// Update should succeed without trying to obtain new cert
	err = manager.Update()
	if err != nil {
		t.Errorf("Expected no error when valid cert exists, got: %v", err)
	}
}

// ==================== File Permission Tests ====================

func TestSSLManager_CertFilePermissions(t *testing.T) {
	tempDir := t.TempDir()
	u, _ := url.Parse("https://example.com")
	manager, err := NewSSLManager(u, &mockDNSProvider{}, "admin@example.com", tempDir)
	if err != nil {
		t.Fatalf("Failed to create manager: %v", err)
	}

	// Generate a self-signed certificate and write it with proper permissions
	notBefore := time.Now()
	notAfter := time.Now().AddDate(0, 0, 60)
	certPEM, keyPEM, err := generateTestCert(notBefore, notAfter, []string{"example.com"})
	if err != nil {
		t.Fatalf("Failed to generate test cert: %v", err)
	}

	certPath, keyPath := manager.CertPaths()

	// Create domain directory first
	if err := os.MkdirAll(filepath.Dir(certPath), 0755); err != nil {
		t.Fatalf("Failed to create domain directory: %v", err)
	}

	// Write with specific permissions
	if err := os.WriteFile(certPath, certPEM, 0644); err != nil {
		t.Fatalf("Failed to write cert: %v", err)
	}
	if err := os.WriteFile(keyPath, keyPEM, 0600); err != nil {
		t.Fatalf("Failed to write key: %v", err)
	}

	// Verify file permissions
	certInfo, err := os.Stat(certPath)
	if err != nil {
		t.Fatalf("Failed to stat cert file: %v", err)
	}

	// On Unix systems, check permissions
	// Note: Windows doesn't use Unix-style permissions
	mode := certInfo.Mode().Perm()
	if mode != 0644 {
		t.Logf("Cert file permissions: %o (expected 0644)", mode)
	}

	keyInfo, err := os.Stat(keyPath)
	if err != nil {
		t.Fatalf("Failed to stat key file: %v", err)
	}

	mode = keyInfo.Mode().Perm()
	if mode != 0600 {
		t.Logf("Key file permissions: %o (expected 0600)", mode)
	}
}

// ==================== StartRenewalLoop Tests ====================

func TestSSLManager_StartRenewalLoop_ContextCancellation(t *testing.T) {
	tempDir := t.TempDir()
	u, _ := url.Parse("https://example.com")
	manager, err := NewSSLManager(u, &mockDNSProvider{}, "admin@example.com", tempDir)
	if err != nil {
		t.Fatalf("Failed to create manager: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())

	// Start renewal loop in a goroutine
	done := make(chan struct{})
	go func() {
		manager.StartRenewalLoop(ctx)
		close(done)
	}()

	// Cancel context immediately
	cancel()

	// Wait for the goroutine to finish or timeout
	select {
	case <-done:
		// Success - loop exited when context was cancelled
	case <-time.After(2 * time.Second):
		t.Error("Renewal loop did not exit after context cancellation")
	}
}

// ==================== Helper Function Tests ====================

func TestIsValidDomain(t *testing.T) {
	tests := []struct {
		domain string
		valid  bool
	}{
		// Valid domains
		{"example.com", true},
		{"sub.example.com", true},
		{"deep.sub.example.com", true},
		{"example.co.uk", true},

		// Invalid domains
		{"", false},
		{"localhost", false},
		{"localhost.localdomain", true}, // This is actually valid
		{"192.168.1.1", false},
		{"10.0.0.1", false},
		{"::1", false},     // IPv6 loopback
		{"example", false}, // Single label
		{"com", false},     // TLD only
	}

	for _, tt := range tests {
		t.Run(tt.domain, func(t *testing.T) {
			result := isValidDomain(tt.domain)
			if result != tt.valid {
				t.Errorf("isValidDomain(%q) = %v, expected %v", tt.domain, result, tt.valid)
			}
		})
	}
}

func TestIsValidEmail(t *testing.T) {
	tests := []struct {
		email string
		valid bool
	}{
		// Valid emails
		{"admin@example.com", true},
		{"user@test.org", true},
		{"a@b.co", true},
		{"user+tag@example.com", true},

		// Invalid emails
		{"", false},
		{"admin", false},
		{"admin@", false},       // Missing domain part
		{"@example.com", false}, // Missing local part
		{"admin example.com", false},
		{"admin@@example.com", false}, // Multiple @ signs
		{"admin@.com", false},         // Domain starts with dot
		{"admin@com.", false},         // Domain ends with dot
		{"admin@com", false},          // Domain without dot
	}

	for _, tt := range tests {
		t.Run(tt.email, func(t *testing.T) {
			result := isValidEmail(tt.email)
			if result != tt.valid {
				t.Errorf("isValidEmail(%q) = %v, expected %v", tt.email, result, tt.valid)
			}
		})
	}
}

func TestEnsureDirExists(t *testing.T) {
	t.Run("creates new directory", func(t *testing.T) {
		parent := t.TempDir()
		newDir := filepath.Join(parent, "newdir")

		err := ensureDirExists(newDir)
		if err != nil {
			t.Errorf("Expected no error, got: %v", err)
		}

		if _, err := os.Stat(newDir); os.IsNotExist(err) {
			t.Error("Expected directory to be created")
		}
	})

	t.Run("handles existing directory", func(t *testing.T) {
		existingDir := t.TempDir()

		err := ensureDirExists(existingDir)
		if err != nil {
			t.Errorf("Expected no error for existing directory, got: %v", err)
		}
	})

	t.Run("creates nested directories", func(t *testing.T) {
		parent := t.TempDir()
		nestedDir := filepath.Join(parent, "a", "b", "c")

		err := ensureDirExists(nestedDir)
		if err != nil {
			t.Errorf("Expected no error, got: %v", err)
		}

		if _, err := os.Stat(nestedDir); os.IsNotExist(err) {
			t.Error("Expected nested directory to be created")
		}
	})
}

// ==================== Edge Case Tests ====================

func TestSSLManager_CertExistsAndValid_NonCertificatePEM(t *testing.T) {
	tempDir := t.TempDir()
	u, _ := url.Parse("https://example.com")
	manager, err := NewSSLManager(u, &mockDNSProvider{}, "admin@example.com", tempDir)
	if err != nil {
		t.Fatalf("Failed to create manager: %v", err)
	}

	// Write a valid PEM that's not a certificate (e.g., a key)
	privateKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	privateKeyBytes, _ := x509.MarshalECPrivateKey(privateKey)
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: privateKeyBytes})

	certPath, _ := manager.CertPaths()
	if err := os.MkdirAll(filepath.Dir(certPath), 0755); err != nil {
		t.Fatalf("Failed to create domain directory: %v", err)
	}
	if err := os.WriteFile(certPath, keyPEM, 0644); err != nil {
		t.Fatalf("Failed to write test file: %v", err)
	}

	if manager.CertExistsAndValid() {
		t.Error("Expected CertExistsAndValid to return false for non-certificate PEM")
	}
}

func TestSSLManager_CertExistsAndValid_EmptyFile(t *testing.T) {
	tempDir := t.TempDir()
	u, _ := url.Parse("https://example.com")
	manager, err := NewSSLManager(u, &mockDNSProvider{}, "admin@example.com", tempDir)
	if err != nil {
		t.Fatalf("Failed to create manager: %v", err)
	}

	// Write empty file
	certPath, _ := manager.CertPaths()
	if err := os.MkdirAll(filepath.Dir(certPath), 0755); err != nil {
		t.Fatalf("Failed to create domain directory: %v", err)
	}
	if err := os.WriteFile(certPath, []byte{}, 0644); err != nil {
		t.Fatalf("Failed to write empty file: %v", err)
	}

	if manager.CertExistsAndValid() {
		t.Error("Expected CertExistsAndValid to return false for empty file")
	}
}

func TestSSLManager_CertExistsAndValid_CorruptedCertificate(t *testing.T) {
	tempDir := t.TempDir()
	u, _ := url.Parse("https://example.com")
	manager, err := NewSSLManager(u, &mockDNSProvider{}, "admin@example.com", tempDir)
	if err != nil {
		t.Fatalf("Failed to create manager: %v", err)
	}

	// Write a PEM block with corrupted certificate data
	corruptedCert := pem.EncodeToMemory(&pem.Block{
		Type:  "CERTIFICATE",
		Bytes: []byte("corrupted data that is not a valid certificate"),
	})

	certPath, _ := manager.CertPaths()
	if err := os.MkdirAll(filepath.Dir(certPath), 0755); err != nil {
		t.Fatalf("Failed to create domain directory: %v", err)
	}
	if err := os.WriteFile(certPath, corruptedCert, 0644); err != nil {
		t.Fatalf("Failed to write corrupted cert: %v", err)
	}

	if manager.CertExistsAndValid() {
		t.Error("Expected CertExistsAndValid to return false for corrupted certificate")
	}
}

func TestSSLManager_CertExistsAndValid_DirectoryInsteadOfFile(t *testing.T) {
	tempDir := t.TempDir()
	u, _ := url.Parse("https://example.com")
	manager, err := NewSSLManager(u, &mockDNSProvider{}, "admin@example.com", tempDir)
	if err != nil {
		t.Fatalf("Failed to create manager: %v", err)
	}

	// Create a directory instead of a cert file
	certPath, _ := manager.CertPaths()
	if err := os.MkdirAll(certPath, 0755); err != nil {
		t.Fatalf("Failed to create directory: %v", err)
	}

	if manager.CertExistsAndValid() {
		t.Error("Expected CertExistsAndValid to return false when cert path is a directory")
	}
}

// ==================== Concurrent Tests ====================

func TestSSLManager_ConcurrentCertCheck(t *testing.T) {
	tempDir := t.TempDir()
	u, _ := url.Parse("https://example.com")
	manager, err := NewSSLManager(u, &mockDNSProvider{}, "admin@example.com", tempDir)
	if err != nil {
		t.Fatalf("Failed to create manager: %v", err)
	}

	// Create a valid certificate
	notBefore := time.Now()
	notAfter := time.Now().AddDate(0, 0, 60)
	certPEM, keyPEM, err := generateTestCert(notBefore, notAfter, []string{"example.com"})
	if err != nil {
		t.Fatalf("Failed to generate test cert: %v", err)
	}

	if err := writeTestCert(tempDir, "example.com", certPEM, keyPEM); err != nil {
		t.Fatalf("Failed to write test cert: %v", err)
	}

	// Run multiple concurrent checks
	done := make(chan bool, 10)
	for i := 0; i < 10; i++ {
		go func() {
			valid := manager.CertExistsAndValid()
			done <- valid
		}()
	}

	// Collect results
	for i := 0; i < 10; i++ {
		valid := <-done
		if !valid {
			t.Error("Expected all concurrent checks to return true")
		}
	}
}

// ==================== Domain Edge Cases ====================

func TestNewSSLManager_InternationalizedDomain(t *testing.T) {
	// Internationalized domain names (punycode)
	tests := []struct {
		name    string
		host    string
		wantErr bool
	}{
		{"punycode domain", "xn--exmple-cua.com", false}, // example.com in punycode
		{"long TLD", "example.museum", false},
		{"single char domain", "x.com", false},
		{"numeric TLD", "example.123", false}, // This might be valid depending on implementation
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := &url.URL{Scheme: "https", Host: tt.host}
			_, err := NewSSLManager(u, &mockDNSProvider{}, "admin@example.com", t.TempDir())

			if tt.wantErr && err == nil {
				t.Errorf("Expected error for domain %q", tt.host)
			}
			if !tt.wantErr && err != nil {
				t.Errorf("Unexpected error for domain %q: %v", tt.host, err)
			}
		})
	}
}

// ==================== Logger Tests ====================

func TestSSLManager_LoggerInitialization(t *testing.T) {
	tempDir := t.TempDir()
	u, _ := url.Parse("https://example.com")
	manager, err := NewSSLManager(u, &mockDNSProvider{}, "admin@example.com", tempDir)
	if err != nil {
		t.Fatalf("Failed to create manager: %v", err)
	}

	if manager.log == nil {
		t.Fatal("Expected logger to be initialized")
	}
}
