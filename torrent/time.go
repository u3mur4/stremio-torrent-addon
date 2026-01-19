package torrent

import (
	"time"
)

const DefaultExpiration = 7 * 24 * time.Hour

func ParseExpiration(duration string) time.Duration {
	if duration == "" {
		return DefaultExpiration
	}
	d, err := time.ParseDuration(duration)
	if err != nil {
		return DefaultExpiration
	}
	return d
}

func GetSiteExpiration(duration string, defaults map[string]time.Duration) time.Duration {
	d := ParseExpiration(duration)
	if d == DefaultExpiration && defaults != nil {
		if def, ok := defaults["default"]; ok {
			return def
		}
	}
	return d
}
