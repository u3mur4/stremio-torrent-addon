package main

import (
	"fmt"
	"os"

	"github.com/sirupsen/logrus"
)

func exitIfErr(err error) {
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}
}

func main() {
	logrus.SetLevel(logrus.DebugLevel)

	addon, err := NewAddonServerFromConfig()
	exitIfErr(err)

	engine := addon.Router()
	engine.Run(fmt.Sprintf(":52002"))

}
