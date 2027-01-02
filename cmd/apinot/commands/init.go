package commands

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/ClayMichael2004/apinot/internal/config"
	"github.com/ClayMichael2004/apinot/internal/providers"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

var (
	flagInitDir      string
	flagInitForce    bool
	flagInitEnvFile  string
	flagInitNoDotenv bool
)

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Create .apinot.yaml by scanning your local .env",
	Long:  `Looks for API keys in your .env file and creates a ready-to-edit .apinot.yaml config file in this folder.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		dir := flagInitDir
		if dir == "" {
			dir = "."
		}

		targetFile := filepath.Join(dir, ".apinot.yaml")
		if _, err := os.Stat(targetFile); err == nil && !flagInitForce {
			fmt.Printf("⚠️  %s already exists. Use --force to overwrite.\n", targetFile)
			return nil
		}

		resolver, err := config.NewSecretResolverWithOptions(dir, flagInitEnvFile, flagInitNoDotenv)
		if err != nil {
			return err
		}
		allProviders := providers.GetAll()

		cfg := config.DefaultConfig()
		detectedCount := 0

		fmt.Println("🔍 Scanning for provider credentials...")

		for _, p := range allProviders {
			detected := p.Detect(resolver)
			pCfg := cfg.Providers[p.ID()]
			pCfg.Enabled = config.BoolPtr(detected)
			if detected {
				detectedCount++
				fmt.Printf("  ✓ Found credentials for: %s (%s)\n", p.Name(), p.Category())
			}
			cfg.Providers[p.ID()] = pCfg
		}

		data, err := yaml.Marshal(cfg)
		if err != nil {
			return fmt.Errorf("failed to marshal config: %w", err)
		}

		header := "# apinot Configuration File\n# Generated automatically by `apinot init`\n\n"
		fullContent := append([]byte(header), data...)

		if err := config.WriteFileAtomic(targetFile, fullContent, 0600); err != nil {
			return fmt.Errorf("failed to write %s: %w", targetFile, err)
		}

		absPath, _ := filepath.Abs(targetFile)
		fmt.Printf("\n✨ Successfully generated configuration: %s\n", absPath)
		fmt.Printf("Active providers enabled: %d of %d\n", detectedCount, len(allProviders))
		fmt.Println("Run `apinot check` to test your API health and balances.")

		return nil
	},
}

func init() {
	initCmd.Flags().StringVarP(&flagInitDir, "dir", "d", ".", "Directory containing .env to initialize")
	initCmd.Flags().BoolVarP(&flagInitForce, "force", "f", false, "Overwrite existing .apinot.yaml")
	initCmd.Flags().StringVar(&flagInitEnvFile, "env-file", "", "Path to a specific .env file")
	initCmd.Flags().BoolVar(&flagInitNoDotenv, "no-dotenv", false, "Ignore .env files and read system environment variables only")
}
