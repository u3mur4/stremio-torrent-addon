package addon

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
)

func parseRangeHeader(header string, fileLength int64) (start, end int64, partial bool, err error) {
	if header == "" {
		return 0, fileLength - 1, false, nil
	}

	if !strings.HasPrefix(header, "bytes=") {
		return 0, 0, false, errors.New("invalid range prefix")
	}

	parts := strings.SplitN(header[6:], "-", 2)
	if len(parts) != 2 {
		return 0, 0, false, errors.New("invalid range format")
	}

	if parts[0] == "" {
		// Suffix range: -500 (last 500 bytes)
		i, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil {
			return 0, 0, false, err
		}
		start = fileLength - i
		if start < 0 {
			start = 0
		}
		end = fileLength - 1
	} else {
		start, err = strconv.ParseInt(parts[0], 10, 64)
		if err != nil {
			return 0, 0, false, err
		}
		if parts[1] == "" {
			end = fileLength - 1
		} else {
			end, err = strconv.ParseInt(parts[1], 10, 64)
			if err != nil {
				return 0, 0, false, err
			}
		}
	}

	if start > end || start >= fileLength {
		return 0, 0, false, errors.New("requested range not satisfiable")
	}

	if end >= fileLength {
		end = fileLength - 1
	}

	return start, end, true, nil
}

func setStreamHeaders(c *gin.Context, contentType string, fileLength int64) (int64, int64, error) {
	start, end, partial, err := parseRangeHeader(c.GetHeader("Range"), fileLength)
	if err != nil {
		c.Header("Content-Range", fmt.Sprintf("bytes */%d", fileLength))
		c.Status(http.StatusRequestedRangeNotSatisfiable)
		return 0, 0, err
	}

	c.Header("Accept-Ranges", "bytes")
	c.Header("Content-Length", fmt.Sprintf("%d", end-start+1))
	c.Header("Content-Type", contentType)

	if partial {
		c.Header("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, fileLength))
		c.Status(http.StatusPartialContent)
	} else {
		c.Status(http.StatusOK)
	}

	return start, end, nil
}

func streamFile(c *gin.Context, r io.Reader, start, end int64) {
	if seeker, ok := r.(io.Seeker); ok {
		seeker.Seek(start, io.SeekStart)
	}

	c.Stream(func(w io.Writer) bool {
		written, err := io.CopyN(w, r, end-start+1)
		if err != nil {
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				logrus.WithField("written", written).Warn("Stream timeout")
			} else if err != io.EOF {
				logrus.WithError(err).WithField("written", written).Info("stream stopped abruptly")
			}
			return false
		}
		return false
	})
}
