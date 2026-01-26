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

func parseRangeHeader(header string, fileSize int64) (int64, int64, error) {
	if !strings.HasPrefix(header, "bytes=") {
		return 0, 0, errors.New("invalid range header")
	}
	parts := strings.Split(header[6:], "-")
	if len(parts) != 2 {
		return 0, 0, errors.New("invalid range format")
	}
	start, _ := strconv.ParseInt(parts[0], 10, 64)
	end := fileSize - 1
	if parts[1] != "" {
		end, _ = strconv.ParseInt(parts[1], 10, 64)
	}
	return start, end, nil
}

func handleRangeHeader(c *gin.Context, fileLength int64) (int64, int64, error) {
	start, end, err := parseRangeHeader(c.GetHeader("Range"), fileLength)
	if err != nil {
		c.Header("Content-Range", fmt.Sprintf("bytes */%d", fileLength))
		c.Status(http.StatusRequestedRangeNotSatisfiable)
	}
	return start, end, err
}

func streamReader(c *gin.Context, r io.Reader, contentType string, start, end int64, fileLength int64) {
	c.Header("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, fileLength))
	c.Header("Accept-Ranges", "bytes")
	c.Header("Content-Length", fmt.Sprintf("%d", end-start+1))
	c.Header("Content-Type", contentType)
	c.Status(http.StatusPartialContent)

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
