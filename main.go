package main

import (
	"fmt"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cobra"
)

func exitIfErr(err error) {
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}
}

func getCli() *cobra.Command {
	// rootCmd represents the base command when called without any subcommands
	var config string
	var rootCmd = &cobra.Command{
		Use:   "simple-cli",
		Short: "A simple CLI tool",
		Long:  `A simple CLI tool that accepts a --config flag.`,
		Run: func(cmd *cobra.Command, args []string) {
			gin.SetMode(gin.ReleaseMode)
			if config == "" {
				fmt.Println("No config file provided. Use --config to specify a configuration file.")
				return
			}

			addon, err := NewAddonServerFromConfig(config)
			exitIfErr(err)

			engine := addon.Router()
			engine.Run(fmt.Sprintf(":52002"))
		},
	}
	// Define the --config flag for the root command
	rootCmd.PersistentFlags().StringVar(&config, "config", "", "Path to the config file")
	rootCmd.MarkFlagRequired("config")

	return rootCmd
}

func main() {
	rootCmd := getCli()

	// Execute the command
	if err := rootCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
