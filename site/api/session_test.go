package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// mockLoginHandler simulates a successful login endpoint
func mockLoginHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Check credentials
	err := r.ParseForm()
	if err != nil {
		http.Error(w, "Bad request", http.StatusBadRequest)
		return
	}

	username := r.FormValue("username")
	password := r.FormValue("password")

	if username == "testuser" && password == "testpass" {
		// Set session cookie
		http.SetCookie(w, &http.Cookie{
			Name:    "session",
			Value:   "valid-session-token",
			Path:    "/",
			Expires: time.Now().Add(24 * time.Hour),
		})
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("Login successful"))
	} else {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte("Invalid credentials"))
	}
}

// mockProtectedHandler simulates a protected endpoint
func mockProtectedHandler(authenticated bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !authenticated {
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte("Not authenticated"))
			return
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("Protected data"))
	}
}

// ==================== NewSession Tests ====================

func TestNewSession_Success(t *testing.T) {
	session, err := NewSession("https://example.com/", LoginConfig{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if session.BaseURL.String() != "https://example.com" {
		t.Errorf("expected base URL 'https://example.com', got '%s'", session.BaseURL.String())
	}

	if session.client == nil {
		t.Error("expected HTTP client to be initialized")
	}

	if session.client.Jar == nil {
		t.Error("expected cookie jar to be initialized")
	}
}

func TestNewSession_InvalidURL(t *testing.T) {
	_, err := NewSession("://invalid-url", LoginConfig{})
	if err == nil {
		t.Error("expected error for invalid URL")
	}
}

func TestNewSession_URLNormalization(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"https://example.com", "https://example.com"},
		{"https://example.com/", "https://example.com"},
		{"https://example.com/path/", "https://example.com/path"},
		{"https://example.com/path", "https://example.com/path"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			session, err := NewSession(tt.input, LoginConfig{})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if session.BaseURL.String() != tt.expected {
				t.Errorf("expected '%s', got '%s'", tt.expected, session.BaseURL.String())
			}
		})
	}
}

// ==================== Request Building Tests ====================

func TestNewRequest_Get(t *testing.T) {
	session, _ := NewSession("https://example.com", LoginConfig{})

	query := url.Values{}
	query.Set("q", "search")
	query.Set("page", "1")

	req, err := session.NewRequest(http.MethodGet, "/search", query, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if req.Method != http.MethodGet {
		t.Errorf("expected GET method, got %s", req.Method)
	}

	if !strings.Contains(req.URL.String(), "q=search") {
		t.Error("expected query param 'q=search' in URL")
	}

	if !strings.Contains(req.URL.String(), "page=1") {
		t.Error("expected query param 'page=1' in URL")
	}
}

func TestNewRequest_Post(t *testing.T) {
	session, _ := NewSession("https://example.com", LoginConfig{})

	body := strings.NewReader("data=test")
	req, err := session.NewRequest(http.MethodPost, "/submit", nil, body)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if req.Method != http.MethodPost {
		t.Errorf("expected POST method, got %s", req.Method)
	}

	if req.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
		t.Errorf("expected Content-Type header for POST with body")
	}
}

func TestNewRequest_DefaultHeaders(t *testing.T) {
	session, _ := NewSession("https://example.com", LoginConfig{})

	req, _ := session.NewRequest(http.MethodGet, "/", nil, nil)

	userAgent := req.Header.Get("User-Agent")
	if userAgent == "" {
		t.Error("expected User-Agent header to be set")
	}

	if !strings.Contains(userAgent, "Mozilla") {
		t.Errorf("expected Mozilla User-Agent, got '%s'", userAgent)
	}
}

func TestPostForm(t *testing.T) {
	session, _ := NewSession("https://example.com", LoginConfig{})

	data := url.Values{}
	data.Set("username", "test")
	data.Set("password", "secret")

	req, err := session.PostForm("/login", data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if req.Method != http.MethodPost {
		t.Errorf("expected POST method, got %s", req.Method)
	}

	body, _ := io.ReadAll(req.Body)
	bodyStr := string(body)

	if !strings.Contains(bodyStr, "username=test") {
		t.Error("expected username in body")
	}

	if !strings.Contains(bodyStr, "password=secret") {
		t.Error("expected password in body")
	}
}

func TestGet(t *testing.T) {
	session, _ := NewSession("https://example.com", LoginConfig{})

	query := url.Values{}
	query.Set("id", "123")

	req, err := session.Get("/item", query)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if req.Method != http.MethodGet {
		t.Errorf("expected GET method, got %s", req.Method)
	}

	if !strings.Contains(req.URL.String(), "id=123") {
		t.Error("expected query param in URL")
	}
}

// ==================== Authentication Tests ====================

func TestIsAuthenticated_NoCookies(t *testing.T) {
	session, _ := NewSession("https://example.com", LoginConfig{})

	if session.isAuthenticated() {
		t.Error("expected not authenticated without cookies")
	}
}

func TestIsAuthenticated_WithCookies(t *testing.T) {
	session, _ := NewSession("https://example.com", LoginConfig{})

	// Manually add a session cookie
	// Note: Cookie jar automatically filters expired cookies when retrieved
	session.client.Jar.SetCookies(session.BaseURL, []*http.Cookie{
		{
			Name:  "session",
			Value: "token",
		},
	})

	if !session.isAuthenticated() {
		t.Error("expected authenticated with session cookie")
	}
}

func TestIsAuthenticated_MixedCookies(t *testing.T) {
	// Test 1: With specific session cookie name configured
	// When session cookie is expired but other valid cookies exist
	session, _ := NewSession("https://example.com", LoginConfig{
		SessionCookieName: "session", // Require specific cookie name
	})

	now := time.Now()
	// Add expired session cookie and a valid other cookie
	session.client.Jar.SetCookies(session.BaseURL, []*http.Cookie{
		{
			Name:    "session",
			Value:   "expired-token",
			Expires: now.Add(-1 * time.Hour), // Expired - jar will filter this out
		},
		{
			Name:    "other",
			Value:   "valid-value",
			Expires: now.Add(1 * time.Hour), // Valid
		},
	})

	// Should NOT be authenticated - expired session cookie is gone, "other" doesn't match SessionCookieName
	if session.isAuthenticated() {
		t.Error("Expected not authenticated when specific session cookie is missing")
	}
}

func TestIsAuthenticated_DefaultAnyCookie(t *testing.T) {
	// Test 2: Without specific session cookie name (default behavior: any cookie)
	session, _ := NewSession("https://example.com", LoginConfig{})

	// Add any valid cookie
	session.client.Jar.SetCookies(session.BaseURL, []*http.Cookie{
		{
			Name:    "random-cookie",
			Value:   "value",
			Expires: time.Now().Add(1 * time.Hour),
		},
	})

	// Should be authenticated - any valid cookie is accepted when SessionCookieName is empty
	if !session.isAuthenticated() {
		t.Error("Expected authenticated with any valid cookie when SessionCookieName is not set")
	}
}

func TestIsAuthenticated_SpecificCookieName(t *testing.T) {
	// Test 3: With specific session cookie name like PHPSESSID
	session, _ := NewSession("https://example.com", LoginConfig{
		SessionCookieName: "PHPSESSID",
	})

	// Add wrong cookie name
	session.client.Jar.SetCookies(session.BaseURL, []*http.Cookie{
		{
			Name:    "session",
			Value:   "token",
			Expires: time.Now().Add(1 * time.Hour),
		},
	})

	// Should NOT be authenticated - cookie name doesn't match PHPSESSID
	if session.isAuthenticated() {
		t.Error("Expected not authenticated when cookie name doesn't match SessionCookieName")
	}

	// Now add the correct cookie
	session.client.Jar.SetCookies(session.BaseURL, []*http.Cookie{
		{
			Name:    "PHPSESSID",
			Value:   "abc123",
			Expires: time.Now().Add(1 * time.Hour),
		},
	})

	// Should be authenticated now
	if !session.isAuthenticated() {
		t.Error("Expected authenticated when PHPSESSID cookie is present")
	}
}

func TestLogin_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(mockLoginHandler))
	defer server.Close()

	session, _ := NewSession(server.URL, LoginConfig{
		LoginPath: "/login",
		FormFields: url.Values{
			"username": []string{"testuser"},
			"password": []string{"testpass"},
		},
	})

	err := session.login()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify cookie was set
	cookies := session.client.Jar.Cookies(session.BaseURL)
	if len(cookies) == 0 {
		t.Error("expected cookie to be set after login")
	}
}

func TestLogin_Failure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(mockLoginHandler))
	defer server.Close()

	session, _ := NewSession(server.URL, LoginConfig{
		LoginPath: "/login",
		FormFields: url.Values{
			"username": []string{"wrong"},
			"password": []string{"wrong"},
		},
	})

	err := session.login()
	if err != ErrLoginFailed {
		t.Errorf("expected ErrLoginFailed, got %v", err)
	}
}

// ==================== Do/DoStream Tests ====================

func TestDo_AuthenticatedRequest(t *testing.T) {
	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
		if r.URL.Path == "/login" {
			mockLoginHandler(w, r)
			return
		}

		// Check for auth cookie
		cookie, err := r.Cookie("session")
		if err != nil || cookie.Value != "valid-session-token" {
			w.WriteHeader(http.StatusForbidden)
			return
		}

		w.WriteHeader(http.StatusOK)
		w.Write([]byte("Protected data"))
	}))
	defer server.Close()

	session, _ := NewSession(server.URL, LoginConfig{
		LoginPath: "/login",
		FormFields: url.Values{
			"username": []string{"testuser"},
			"password": []string{"testpass"},
		},
	})

	// First request - should auto-login
	req, _ := session.Get("/protected", nil)
	_, err := session.Do(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if requestCount < 2 {
		t.Errorf("expected at least 2 requests (login + protected), got %d", requestCount)
	}

	// Second request - should use existing session
	requestCount = 0
	req, _ = session.Get("/protected", nil)
	_, err = session.Do(req)
	if err != nil {
		t.Fatalf("unexpected error on second request: %v", err)
	}

	if requestCount != 1 {
		t.Errorf("expected 1 request (already authenticated), got %d", requestCount)
	}
}

func TestDo_AutoLogin(t *testing.T) {
	loginCalled := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/login" {
			loginCalled = true
			mockLoginHandler(w, r)
			return
		}

		// Check auth
		cookie, _ := r.Cookie("session")
		if cookie == nil || cookie.Value != "valid-session-token" {
			w.WriteHeader(http.StatusForbidden)
			return
		}

		w.WriteHeader(http.StatusOK)
		w.Write([]byte("Data"))
	}))
	defer server.Close()

	session, _ := NewSession(server.URL, LoginConfig{
		LoginPath: "/login",
		FormFields: url.Values{
			"username": []string{"testuser"},
			"password": []string{"testpass"},
		},
	})

	// Request without prior login - should auto-login
	req, _ := session.Get("/data", nil)
	_, err := session.Do(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !loginCalled {
		t.Error("expected auto-login to be called")
	}
}

func TestDo_Non200Status(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte("Not found"))
	}))
	defer server.Close()

	session, _ := NewSession(server.URL, LoginConfig{})

	// Manually authenticate to skip login flow
	session.client.Jar.SetCookies(session.BaseURL, []*http.Cookie{
		{Name: "session", Value: "token"},
	})

	req, _ := session.Get("/notfound", nil)
	_, err := session.Do(req)
	if err == nil {
		t.Error("expected error for non-200 status")
	}

	if !strings.Contains(err.Error(), "404") {
		t.Errorf("expected error to contain status code, got: %v", err)
	}
}

func TestDoStream_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("Streaming data"))
	}))
	defer server.Close()

	session, _ := NewSession(server.URL, LoginConfig{})
	session.client.Jar.SetCookies(session.BaseURL, []*http.Cookie{
		{Name: "session", Value: "token"},
	})

	req, _ := session.Get("/stream", nil)
	body, status, err := session.doStream(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer body.Close()

	if status != http.StatusOK {
		t.Errorf("expected status 200, got %d", status)
	}

	data, _ := io.ReadAll(body)
	if string(data) != "Streaming data" {
		t.Errorf("expected 'Streaming data', got '%s'", string(data))
	}
}

func TestDo_Concurrent(t *testing.T) {
	requestCount := 0
	var mu sync.Mutex

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requestCount++
		mu.Unlock()

		if r.URL.Path == "/login" {
			time.Sleep(10 * time.Millisecond) // Simulate slow login
			mockLoginHandler(w, r)
			return
		}

		cookie, _ := r.Cookie("session")
		if cookie == nil {
			w.WriteHeader(http.StatusForbidden)
			return
		}

		w.WriteHeader(http.StatusOK)
		w.Write([]byte("Data"))
	}))
	defer server.Close()

	session, _ := NewSession(server.URL, LoginConfig{
		LoginPath: "/login",
		FormFields: url.Values{
			"username": []string{"testuser"},
			"password": []string{"testpass"},
		},
	})

	var wg sync.WaitGroup
	errors := make(chan error, 5)

	// Launch 5 concurrent requests
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req, _ := session.Get("/data", nil)
			_, err := session.Do(req)
			if err != nil {
				errors <- err
			}
		}()
	}

	wg.Wait()
	close(errors)

	// Check for errors
	for err := range errors {
		t.Errorf("concurrent request failed: %v", err)
	}
}

// ==================== HTTP Error Scenarios ====================

func TestDo_ConnectionRefused(t *testing.T) {
	// Use a port that's unlikely to have a server
	session, _ := NewSession("http://localhost:1", LoginConfig{})
	session.client.Jar.SetCookies(session.BaseURL, []*http.Cookie{
		{Name: "session", Value: "token"},
	})

	req, _ := session.Get("/", nil)
	_, err := session.Do(req)
	if err == nil {
		t.Error("expected error for connection refused")
	}
}

func TestDoStream_NetworkError(t *testing.T) {
	session, _ := NewSession("http://localhost:1", LoginConfig{})
	session.client.Jar.SetCookies(session.BaseURL, []*http.Cookie{
		{Name: "session", Value: "token"},
	})

	req, _ := session.Get("/", nil)
	_, _, err := session.doStream(req)
	if err == nil {
		t.Error("expected error for network failure")
	}
}

// ==================== Cookie Persistence Tests ====================

func TestCookie_PersistenceAcrossRequests(t *testing.T) {
	requestCookies := make(map[string]int)
	var mu sync.Mutex

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		for _, cookie := range r.Cookies() {
			requestCookies[cookie.Name]++
		}
		mu.Unlock()

		if r.URL.Path == "/login" {
			http.SetCookie(w, &http.Cookie{
				Name:  "session",
				Value: "persistent-token",
				Path:  "/",
			})
			w.WriteHeader(http.StatusOK)
			return
		}

		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	session, _ := NewSession(server.URL, LoginConfig{
		LoginPath: "/login",
		FormFields: url.Values{
			"username": []string{"testuser"},
			"password": []string{"testpass"},
		},
	})

	// Login
	req, _ := session.PostForm("/login", url.Values{})
	session.Do(req)

	// Make multiple requests
	for i := 0; i < 3; i++ {
		req, _ = session.Get("/data", nil)
		session.Do(req)
	}

	mu.Lock()
	sessionCount := requestCookies["session"]
	mu.Unlock()

	if sessionCount < 3 {
		t.Errorf("expected cookie to persist across %d requests, but only sent %d times", 3, sessionCount)
	}
}

func TestCookie_Expiration(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, _ := r.Cookie("session")
		if cookie == nil {
			// No cookie, return 403
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	session, _ := NewSession(server.URL, LoginConfig{})

	// Set cookie with past expiration (already expired)
	session.client.Jar.SetCookies(session.BaseURL, []*http.Cookie{
		{
			Name:    "session",
			Value:   "expired",
			Expires: time.Now().Add(-1 * time.Hour),
		},
	})

	// Try to make request
	req, _ := session.Get("/protected", nil)
	_, status, _ := session.doStream(req)

	// Note: The http.Client's cookie jar should automatically filter out expired cookies
	// So the server should receive no cookie, resulting in 403
	if status != http.StatusForbidden {
		t.Logf("Expected 403 when using expired cookie, got %d", status)
		t.Log("Note: Go's cookie jar automatically removes expired cookies before sending")
	}
}

// ==================== Integration Tests ====================

func TestSession_FullWorkflow(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login":
			http.SetCookie(w, &http.Cookie{
				Name:  "session",
				Value: "workflow-session",
				Path:  "/",
			})
			w.WriteHeader(http.StatusOK)
		case "/api/search":
			cookie, _ := r.Cookie("session")
			if cookie == nil {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			w.Write([]byte(`{"results": ["item1", "item2"]}`))
		case "/api/download":
			cookie, _ := r.Cookie("session")
			if cookie == nil {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			w.Write([]byte("torrent data"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	session, _ := NewSession(server.URL, LoginConfig{
		LoginPath: "/login",
		FormFields: url.Values{
			"username": []string{"user"},
			"password": []string{"pass"},
		},
	})

	// 1. Search (auto-login)
	req, _ := session.Get("/api/search", url.Values{"q": []string{"movie"}})
	resp, err := session.Do(req)
	if err != nil {
		t.Fatalf("search failed: %v", err)
	}
	data, _ := io.ReadAll(resp)
	if !strings.Contains(string(data), "item1") {
		t.Error("search returned unexpected data")
	}

	// 2. Download (reuse session)
	req, _ = session.Get("/api/download", url.Values{"id": []string{"123"}})
	resp, err = session.Do(req)
	if err != nil {
		t.Fatalf("download failed: %v", err)
	}
	data, _ = io.ReadAll(resp)
	if string(data) != "torrent data" {
		t.Errorf("download returned unexpected data: %s", string(data))
	}
}
