package main

import (
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/fleet"
	"github.com/spf13/cobra"
)

func newFleetCommand(configPath *string) *cobra.Command {
	root := &cobra.Command{Use: "fleet", Short: "Inspect local relay maintenance state", Args: noCommandArgs}
	var node string
	var asJSON bool
	status := &cobra.Command{Use: "image-status", Short: "Output one relay's image maintenance status as JSON without changing the database", Args: noCommandArgsJSON(&asJSON),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if uuid.Validate(node) != nil || len(node) != 36 {
				return failCommand(cmd, asJSON, exitUsage, "USAGE_INVALID", "a relay UUID is required", "node", nil)
			}
			cfg, _, err := loadCommandConfig(configPath)
			if err != nil {
				return failCommand(cmd, asJSON, exitConfig, "CONFIG_INVALID", "configuration is invalid", "config", err)
			}
			db, closeDB, err := openConfiguredDatabase(cmd.Context(), cfg, databaseReadOnly, commandLogger(cmd, true))
			if err != nil {
				return failCommand(cmd, asJSON, exitDatabase, "DATABASE_CONNECTION_FAILED", "database connection failed", "database", err)
			}
			defer closeDB()
			result, err := fleet.ReadImageStatus(db.WithContext(cmd.Context()), node, time.Now().UTC())
			if err != nil {
				return failCommand(cmd, asJSON, exitDatabase, "FLEET_NOT_AVAILABLE", "external image status unavailable", "fleet", err)
			}
			if !asJSON {
				_, err = fmt.Fprintf(cmd.OutOrStdout(), "%s %s current=%t drained=%t sessions=%d spare=%t\n", result.Node, result.Version, result.Current, result.Drained, result.Sessions, result.Spare)
				return err
			}
			return writeJSON(cmd.OutOrStdout(), struct {
				Schema int  `json:"schema_version"`
				OK     bool `json:"ok"`
				fleet.ImageStatus
			}{cliSchemaVersion, true, result})
		}}
	status.Flags().BoolVar(&asJSON, "json", true, "write a structured status report")
	status.Flags().StringVar(&node, "node", "", "UUID of the relay managed by the external updater")
	root.AddCommand(status)
	return root
}
