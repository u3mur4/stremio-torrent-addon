package torrent

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"time"
)

// Struct to hold the serialized cookies
type serializableCookie struct {
	Name     string    `json:"name"`
	Value    string    `json:"value"`
	Path     string    `json:"path"`
	Domain   string    `json:"domain"`
	Expires  time.Time `json:"expires"`
	Secure   bool      `json:"secure"`
	HttpOnly bool      `json:"http_only"`
}

// SaveCookiesToFile serializes and saves the cookies to a file
func cookiesToReader(jar *cookiejar.Jar, u *url.URL) (io.Reader, error) {
	// Extract cookies from the jar for the given URL
	cookies := jar.Cookies(u)

	// Convert cookies to a serializable format
	serializableCookies := make([]serializableCookie, len(cookies))
	for i, cookie := range cookies {
		serializableCookies[i] = serializableCookie{
			Name:     cookie.Name,
			Value:    cookie.Value,
			Path:     cookie.Path,
			Domain:   cookie.Domain,
			Expires:  cookie.Expires,
			Secure:   cookie.Secure,
			HttpOnly: cookie.HttpOnly,
		}
	}

	// Marshal the cookies into JSON
	data, err := json.MarshalIndent(serializableCookies, "", "  ")
	if err != nil {
		return nil, err
	}

	return bytes.NewReader(data), nil
}

// LoadCookiesFromFile loads cookies from a file and adds them to the jar
func cookiesFromFile(jar *cookiejar.Jar, filePath string, u *url.URL) error {
	// Read the JSON data from the file
	data, err := os.ReadFile(filePath)
	if err != nil {
		return err
	}

	// Deserialize the JSON data into cookies
	var serializableCookies []serializableCookie
	err = json.Unmarshal(data, &serializableCookies)
	if err != nil {
		return err
	}

	// Convert them back to http.Cookies
	cookies := make([]*http.Cookie, len(serializableCookies))
	for i, sc := range serializableCookies {
		cookies[i] = &http.Cookie{
			Name:     sc.Name,
			Value:    sc.Value,
			Path:     sc.Path,
			Domain:   sc.Domain,
			Expires:  sc.Expires,
			Secure:   sc.Secure,
			HttpOnly: sc.HttpOnly,
		}
	}

	// Add the cookies to the jar
	jar.SetCookies(u, cookies)
	return nil
}
