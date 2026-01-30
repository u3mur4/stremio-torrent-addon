package site

import (
	"fmt"

	"github.com/u3mur4/stremio-torrent-addon/site/api"
	"github.com/u3mur4/stremio-torrent-addon/site/ncore"
	"github.com/u3mur4/stremio-torrent-addon/site/newinsane"
)

// getStringParam safely extracts a string parameter from the params map
func getStringParam(params map[string]interface{}, key string) (string, error) {
	if params == nil {
		return "", fmt.Errorf("params map is nil")
	}

	value, exists := params[key]
	if !exists {
		return "", fmt.Errorf("missing required parameter: %s", key)
	}

	if value == nil {
		return "", fmt.Errorf("parameter %s is nil", key)
	}

	strValue, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("parameter %s must be a string, got %T", key, value)
	}

	return strValue, nil
}

func New(name string, params map[string]interface{}) (api.Site, error) {
	switch name {
	case "newinsane":
		username, err := getStringParam(params, "username")
		if err != nil {
			return nil, fmt.Errorf("newinsane: %w", err)
		}
		password, err := getStringParam(params, "password")
		if err != nil {
			return nil, fmt.Errorf("newinsane: %w", err)
		}
		return newinsane.New(username, password)
	case "ncore":
		username, err := getStringParam(params, "username")
		if err != nil {
			return nil, fmt.Errorf("ncore: %w", err)
		}
		password, err := getStringParam(params, "password")
		if err != nil {
			return nil, fmt.Errorf("ncore: %w", err)
		}
		return ncore.New(username, password)
	default:
		return nil, fmt.Errorf("unknown site type: %s", name)
	}
}
