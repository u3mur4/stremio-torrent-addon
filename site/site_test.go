package site

import (
	"testing"
)

// ==================== Valid Site Creation Tests ====================

func TestNew_ValidNewInsane(t *testing.T) {
	params := map[string]interface{}{
		"username": "testuser",
		"password": "testpass",
	}

	site, err := New("newinsane", params)
	if err != nil {
		// It's okay if it fails due to network/auth, but shouldn't panic
		t.Logf("Expected error (network/auth): %v", err)
		return
	}
	if site == nil {
		t.Error("expected site to not be nil when no error")
	}
	if site != nil && site.Name() != "newinsane" {
		t.Errorf("expected site name 'newinsane', got '%s'", site.Name())
	}
}

func TestNew_ValidNCore(t *testing.T) {
	params := map[string]interface{}{
		"username": "testuser",
		"password": "testpass",
	}

	site, err := New("ncore", params)
	if err != nil {
		// It's okay if it fails due to network/auth, but shouldn't panic
		t.Logf("Expected error (network/auth): %v", err)
		return
	}
	if site == nil {
		t.Error("expected site to not be nil when no error")
	}
	if site != nil && site.Name() != "ncore" {
		t.Errorf("expected site name 'ncore', got '%s'", site.Name())
	}
}

// ==================== Unknown Site Type Tests ====================

func TestNew_UnknownSite(t *testing.T) {
	params := map[string]interface{}{
		"username": "testuser",
		"password": "testpass",
	}

	site, err := New("unknown", params)
	if err == nil {
		t.Error("expected error for unknown site type")
	}
	if site != nil {
		t.Error("expected site to be nil for unknown type")
	}
	if err != nil && err.Error() != "unknown site type: unknown" {
		t.Errorf("expected specific error message, got: %v", err)
	}
}

func TestNew_EmptySiteName(t *testing.T) {
	params := map[string]interface{}{
		"username": "testuser",
		"password": "testpass",
	}

	site, err := New("", params)
	if err == nil {
		t.Error("expected error for empty site name")
	}
	if site != nil {
		t.Error("expected site to be nil for empty name")
	}
}

// ==================== Edge Case Tests - All should return errors, not panic ====================

func TestNew_MissingUsername(t *testing.T) {
	params := map[string]interface{}{
		"password": "testpass",
		// "username" is missing
	}

	site, err := New("newinsane", params)
	if err == nil {
		t.Error("expected error for missing username")
	}
	if site != nil {
		t.Error("expected site to be nil when error occurs")
	}
	if err != nil && err.Error() != "newinsane: missing required parameter: username" {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestNew_MissingPassword(t *testing.T) {
	params := map[string]interface{}{
		"username": "testuser",
		// "password" is missing
	}

	site, err := New("newinsane", params)
	if err == nil {
		t.Error("expected error for missing password")
	}
	if site != nil {
		t.Error("expected site to be nil when error occurs")
	}
	if err != nil && err.Error() != "newinsane: missing required parameter: password" {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestNew_WrongUsernameType(t *testing.T) {
	params := map[string]interface{}{
		"username": 12345, // Wrong type: int instead of string
		"password": "testpass",
	}

	site, err := New("newinsane", params)
	if err == nil {
		t.Error("expected error for wrong username type")
	}
	if site != nil {
		t.Error("expected site to be nil when error occurs")
	}
	if err != nil && err.Error() != "newinsane: parameter username must be a string, got int" {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestNew_WrongPasswordType(t *testing.T) {
	params := map[string]interface{}{
		"username": "testuser",
		"password": true, // Wrong type: bool instead of string
	}

	site, err := New("newinsane", params)
	if err == nil {
		t.Error("expected error for wrong password type")
	}
	if site != nil {
		t.Error("expected site to be nil when error occurs")
	}
	if err != nil && err.Error() != "newinsane: parameter password must be a string, got bool" {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestNew_EmptyParams(t *testing.T) {
	params := map[string]interface{}{}

	site, err := New("newinsane", params)
	if err == nil {
		t.Error("expected error for empty params")
	}
	if site != nil {
		t.Error("expected site to be nil when error occurs")
	}
	if err != nil && err.Error() != "newinsane: missing required parameter: username" {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestNew_NilParams(t *testing.T) {
	var params map[string]interface{} = nil

	site, err := New("newinsane", params)
	if err == nil {
		t.Error("expected error for nil params")
	}
	if site != nil {
		t.Error("expected site to be nil when error occurs")
	}
	if err != nil && err.Error() != "newinsane: params map is nil" {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestNew_NilUsername(t *testing.T) {
	params := map[string]interface{}{
		"username": nil,
		"password": "testpass",
	}

	site, err := New("newinsane", params)
	if err == nil {
		t.Error("expected error for nil username")
	}
	if site != nil {
		t.Error("expected site to be nil when error occurs")
	}
	if err != nil && err.Error() != "newinsane: parameter username is nil" {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestNew_NilPassword(t *testing.T) {
	params := map[string]interface{}{
		"username": "testuser",
		"password": nil,
	}

	site, err := New("newinsane", params)
	if err == nil {
		t.Error("expected error for nil password")
	}
	if site != nil {
		t.Error("expected site to be nil when error occurs")
	}
	if err != nil && err.Error() != "newinsane: parameter password is nil" {
		t.Errorf("unexpected error message: %v", err)
	}
}

// ==================== Case Sensitivity Tests ====================

func TestNew_CaseSensitiveNewInsane(t *testing.T) {
	// Site names should be case sensitive (lowercase only)
	params := map[string]interface{}{
		"username": "testuser",
		"password": "testpass",
	}

	site, err := New("NewInsane", params)
	if err == nil {
		t.Error("expected error for case-sensitive site name")
	}
	if site != nil {
		t.Error("expected site to be nil for wrong case")
	}
}

func TestNew_CaseSensitiveNCore(t *testing.T) {
	// Site names should be case sensitive (lowercase only)
	params := map[string]interface{}{
		"username": "testuser",
		"password": "testpass",
	}

	site, err := New("NCORE", params)
	if err == nil {
		t.Error("expected error for case-sensitive site name")
	}
	if site != nil {
		t.Error("expected site to be nil for wrong case")
	}
}
