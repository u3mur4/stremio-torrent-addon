package main

import (
	"fmt"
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