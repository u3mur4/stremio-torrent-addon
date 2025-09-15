package main

import (
	"fmt"
	"os"

	"github.com/gin-gonic/gin"
)

func exitIfErr(err error) {
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}
}

func main() {
	gin.SetMode(gin.ReleaseMode)

	addon, err := NewAddonServerFromConfig()
	exitIfErr(err)

	engine := addon.Router()
	engine.Run(fmt.Sprintf(":52002"))

}
