//go:build ignore

package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

func main() {
	vendorDir := "vendor"
	if err := os.MkdirAll(vendorDir, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "Error creating vendor directory: %v\n", err)
		os.Exit(1)
	}

	files := []struct {
		url      string
		filename string
	}{
		{
			url:      "https://cdn.jsdelivr.net/npm/@picocss/pico@2/css/pico.min.css",
			filename: "pico.min.css",
		},
		{
			url:      "https://cdn.jsdelivr.net/npm/alpinejs@3.x.x/dist/cdn.min.js",
			filename: "alpine.min.js",
		},
	}

	for _, file := range files {
		if err := downloadFile(file.url, filepath.Join(vendorDir, file.filename)); err != nil {
			fmt.Fprintf(os.Stderr, "Error downloading %s: %v\n", file.url, err)
			os.Exit(1)
		}
		fmt.Printf("Downloaded: %s\n", file.filename)
	}
}

func downloadFile(url, filepath string) error {
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("bad status: %s", resp.Status)
	}

	out, err := os.Create(filepath)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, resp.Body)
	return err
}
