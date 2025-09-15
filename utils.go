package main

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

// parseRangeHeader parses the Range header and returns the start and end values
func parseRangeHeader(header string, fileSize int64) (int64, int64, error) {
	if !strings.HasPrefix(header, "bytes=") {
		return 0, 0, fmt.Errorf("invalid range header")
	}

	rangeParts := strings.Split(header[6:], "-")
	if len(rangeParts) != 2 {
		return 0, 0, fmt.Errorf("invalid range format")
	}

	start, err := strconv.ParseInt(rangeParts[0], 10, 64)
	if err != nil {
		return 0, 0, err
	}

	var end int64
	if rangeParts[1] == "" {
		end = fileSize - 1
	} else {
		end, err = strconv.ParseInt(rangeParts[1], 10, 64)
		if err != nil {
			return 0, 0, err
		}
	}

	if start >= fileSize || end >= fileSize || start > end {
		return 0, 0, fmt.Errorf("invalid range values")
	}

	return start, end, nil
}

// GetContentType returns the MIME type based on the file extension.
// If the extension is not recognized as a video type, it returns "application/octet-stream".
func getContentTypeFromExtension(filename string) string {
	// Define a map of video file extensions to their MIME types
	videoMimeTypes := map[string]string{
		".mp4":  "video/mp4",
		".mkv":  "video/x-matroska",
		".avi":  "video/x-msvideo",
		".mov":  "video/quicktime",
		".wmv":  "video/x-ms-wmv",
		".flv":  "video/x-flv",
		".webm": "video/webm",
		".mpeg": "video/mpeg",
		".mpg":  "video/mpeg",
		".ts":   "video/mp2t",
		".m3u8": "application/vnd.apple.mpegurl",
		".vp8":  "video/webm", // vp8 is often found in WebM files
	}

	// Define a map of audio file extensions to their MIME types
	audioMimeTypes := map[string]string{
		".flac": "audio/flac",
		".mp3":  "audio/mpeg",
		".wav":  "audio/wav",
		".wma":  "audio/x-ms-wma",
		".aac":  "audio/aac",
		".ogg":  "audio/ogg",
	}

	// Get the file extension from the filename
	ext := strings.ToLower(filepath.Ext(filename))

	// Return the corresponding MIME type or "application/octet-stream" if not found
	if mimeType, found := videoMimeTypes[ext]; found {
		return mimeType
	}

	if mimeType, found := audioMimeTypes[ext]; found {
		return mimeType
	}

	return "application/octet-stream"
}

// parseRangeHeader parses the Range header and returns the start and end values
// func parseRangeHeader(header string, fileSize int64) (int64, int64, error) {
// 	if !strings.HasPrefix(header, "bytes=") {
// 		return 0, 0, fmt.Errorf("invalid range header")
// 	}

// 	rangeParts := strings.Split(header[6:], "-")
// 	if len(rangeParts) != 2 {
// 		return 0, 0, fmt.Errorf("invalid range format")
// 	}

// 	start, err := strconv.ParseInt(rangeParts[0], 10, 64)
// 	if err != nil {
// 		return 0, 0, err
// 	}

// 	var end int64
// 	if rangeParts[1] == "" {
// 		end = fileSize - 1
// 	} else {
// 		end, err = strconv.ParseInt(rangeParts[1], 10, 64)
// 		if err != nil {
// 			return 0, 0, err
// 		}
// 	}

// 	if fileSize <= 0 || start < 0 || start >= fileSize || end < start || end >= fileSize {
// 		return 0, 0, fmt.Errorf("invalid range values")
// 	}

// 	return start, end, nil
// }
