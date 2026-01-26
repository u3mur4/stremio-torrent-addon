package site

import (
	"fmt"

	"github.com/u3mur4/stremio-torrent-addon/site/api"
	"github.com/u3mur4/stremio-torrent-addon/site/ncore"
	"github.com/u3mur4/stremio-torrent-addon/site/newinsane"
)

func New(name string, params map[string]interface{}) (api.Site, error) {
	switch name {
	case "newinsane":
		username := params["username"].(string)
		password := params["password"].(string)
		return newinsane.New(username, password)
	case "ncore":
		username := params["username"].(string)
		password := params["password"].(string)
		return ncore.New(username, password)
	default:
		return nil, fmt.Errorf("unknown site type: %s", name)
	}
}
