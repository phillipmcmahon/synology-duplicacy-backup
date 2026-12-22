package command

import (
	"strconv"
	"strings"
	"testing"

	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/workflow"
	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/workflowcore"
)

func TestParseRequest_HelpHandled(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"--help"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if !result.Handled || result.Output == "" {
		t.Fatalf("unexpected parse result: %+v", result)
	}
}

func TestParseRequest_NoArgsHandledAsHelp(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest(nil, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if !result.Handled || result.Output == "" {
		t.Fatalf("unexpected parse result: %+v", result)
	}
}

func TestParseRequest_ConfigHelpHandled(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"config", "--help"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if !result.Handled || result.Output == "" || result.Request != nil {
		t.Fatalf("unexpected parse result: %+v", result)
	}
}

func TestParseRequest_NotifyHelpHandled(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"notify", "--help"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if !result.Handled || result.Output == "" || result.Request != nil {
		t.Fatalf("unexpected parse result: %+v", result)
	}
}

func TestParseRequest_UpdateHelpHandled(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"update", "--help"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if !result.Handled || result.Output == "" || result.Request != nil {
		t.Fatalf("unexpected parse result: %+v", result)
	}
}

func TestParseRequest_DiagnosticsHelpHandled(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"diagnostics", "--help"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if !result.Handled || result.Output == "" || result.Request != nil {
		t.Fatalf("unexpected parse result: %+v", result)
	}
}

func TestParseRequest_RollbackHelpHandled(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"rollback", "--help"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if !result.Handled || result.Output == "" || result.Request != nil {
		t.Fatalf("unexpected parse result: %+v", result)
	}
}

func TestParseRequest_RestoreHelpHandled(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"restore", "--help"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if !result.Handled || result.Output == "" || result.Request != nil {
		t.Fatalf("unexpected parse result: %+v", result)
	}
}

func TestParseRequest_HelpFullHandled(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"--help-full"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if !result.Handled || result.Output == "" {
		t.Fatalf("unexpected parse result: %+v", result)
	}
}

func TestParseRequest_ConfigHelpFullHandled(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"config", "--help-full"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if !result.Handled || result.Output == "" {
		t.Fatalf("unexpected parse result: %+v", result)
	}
}

func TestParseRequest_NotifyHelpFullHandled(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"notify", "--help-full"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if !result.Handled || result.Output == "" {
		t.Fatalf("unexpected parse result: %+v", result)
	}
}

func TestParseRequest_UpdateHelpFullHandled(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"update", "--help-full"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if !result.Handled || result.Output == "" || result.Request != nil {
		t.Fatalf("unexpected parse result: %+v", result)
	}
}

func TestParseRequest_DiagnosticsHelpFullHandled(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"diagnostics", "--help-full"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if !result.Handled || result.Output == "" || result.Request != nil {
		t.Fatalf("unexpected parse result: %+v", result)
	}
}

func TestParseRequest_RollbackHelpFullHandled(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"rollback", "--help-full"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if !result.Handled || result.Output == "" || result.Request != nil {
		t.Fatalf("unexpected parse result: %+v", result)
	}
}

func TestParseRequest_RestoreHelpFullHandled(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"restore", "--help-full"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if !result.Handled || result.Output == "" || result.Request != nil {
		t.Fatalf("unexpected parse result: %+v", result)
	}
}

func TestRestorePathHelp(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"short", []string{"--help"}},
		{"full", []string{"--help-full"}},
		{"restore", []string{"restore", "--help"}},
		{"restore-full", []string{"restore", "--help-full"}},
		{"run", []string{"restore", "run", "--help"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := ParseRequest(tc.args, meta, workflow.DefaultEnv())
			if err != nil || result == nil || !result.Handled || result.Request != nil {
				t.Fatalf("ParseRequest(%q) = %+v, %v", tc.args, result, err)
			}
			want := []string{"snapshot-relative path or glob", "--path 'docs/*'"}
			if tc.name != "short" {
				want = append(want, "Omit --path for a full revision", "Quote",
					"* matches zero or more characters", "? matches one character", "Both can match /",
					"filter directives and @file", "literal text", "unmatched selection fails",
					"without checking for matches")
			}
			if tc.args[len(tc.args)-1] == "--help-full" {
				want = append(want, "wrapper commands for full and selective restores",
					"duplicacy -no-script cat", "duplicacy -no-script restore",
					"-ignore-owner", "-hash", "0700", "0600", "DSM ACLs")
			}
			for _, token := range want {
				if !strings.Contains(result.Output, token) {
					t.Errorf("help missing %q", token)
				}
			}
			if strings.Contains(result.Output, "Duplicacy pattern") {
				t.Error("help promises native Duplicacy filter syntax for --path")
			}
		})
	}
}

func TestUsageTextTemplatesAreFullyResolved(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	rt := workflow.DefaultEnv()
	for name, text := range map[string]string{
		"usage":         UsageText(meta, rt),
		"full":          FullUsageText(meta, rt),
		"config":        ConfigUsageText(meta, rt),
		"config-full":   FullConfigUsageText(meta, rt),
		"diagnostics":   DiagnosticsUsageText(meta, rt),
		"diag-full":     FullDiagnosticsUsageText(meta, rt),
		"notify":        NotifyUsageText(meta, rt),
		"notify-full":   FullNotifyUsageText(meta, rt),
		"rollback":      RollbackUsageText(meta, rt),
		"rollback-full": FullRollbackUsageText(meta, rt),
		"restore":       RestoreUsageText(meta, rt),
		"restore-full":  FullRestoreUsageText(meta, rt),
		"update":        UpdateUsageText(meta, rt),
		"update-full":   FullUpdateUsageText(meta, rt),
	} {
		if strings.Contains(text, "{{") || strings.Contains(text, "}}") {
			t.Fatalf("%s usage contains unresolved template marker: %q", name, text)
		}
	}
}

func TestParseRequest_SetsCommandDiscriminator(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	rt := workflow.DefaultEnv()
	cases := []struct {
		name string
		args []string
		want string
	}{
		{name: "backup", args: []string{"backup", "--storage", "onsite-usb", "homes"}, want: "backup"},
		{name: "cleanup-storage", args: []string{"cleanup-storage", "--storage", "onsite-usb", "homes"}, want: "cleanup-storage"},
		{name: "config", args: []string{"config", "validate", "--storage", "onsite-usb", "homes"}, want: "config"},
		{name: "diagnostics", args: []string{"diagnostics", "--storage", "onsite-usb", "homes"}, want: "diagnostics"},
		{name: "health", args: []string{"health", "status", "--storage", "onsite-usb", "homes"}, want: "health"},
		{name: "notify", args: []string{"notify", "test", "--storage", "onsite-usb", "homes"}, want: "notify"},
		{name: "prune", args: []string{"prune", "--storage", "onsite-usb", "homes"}, want: "prune"},
		{name: "restore", args: []string{"restore", "plan", "--storage", "onsite-usb", "homes"}, want: "restore"},
		{name: "rollback", args: []string{"rollback", "--check-only"}, want: "rollback"},
		{name: "update", args: []string{"update", "--check-only"}, want: "update"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := ParseRequest(tc.args, meta, rt)
			if err != nil {
				t.Fatalf("ParseRequest() error = %v", err)
			}
			if result.Request.Command != tc.want {
				t.Fatalf("Request.Command = %q, want %q", result.Request.Command, tc.want)
			}
		})
	}
}

func TestParseRequest_ConfigValidate(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"config", "validate", "--storage", "onsite-usb", "homes"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if result.Request.ConfigCommand != "validate" || result.Request.Source != "homes" || result.Request.Target() != "onsite-usb" {
		t.Fatalf("result.Request = %+v", result.Request)
	}
}

func TestParseRequest_ConfigValidateVerbose(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"config", "validate", "--verbose", "--storage", "onsite-usb", "homes"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if result.Request.ConfigCommand != "validate" || result.Request.Source != "homes" || result.Request.Target() != "onsite-usb" || !result.Request.Verbose {
		t.Fatalf("result.Request = %+v", result.Request)
	}
}

func TestParseRequest_ConfigExplainExplicitTarget(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"config", "explain", "--storage", "offsite-storj", "homes"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if result.Request.ConfigCommand != "explain" || result.Request.Target() != "offsite-storj" {
		t.Fatalf("result.Request = %+v", result.Request)
	}
}

func TestParseRequest_Diagnostics(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"diagnostics", "--storage", "offsite-storj", "--json-summary", "--config-dir", "/cfg", "--secrets-dir", "/sec", "homes"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if result.Request.DiagnosticsCommand != "diagnostics" ||
		result.Request.Target() != "offsite-storj" ||
		result.Request.Source != "homes" ||
		result.Request.ConfigDir != "/cfg" ||
		result.Request.SecretsDir != "/sec" ||
		!result.Request.JSONSummary {
		t.Fatalf("result.Request = %+v", result.Request)
	}
}

func TestParseRequest_TargetFlag(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"health", "verify", "--storage", "offsite-storj", "homes"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if result.Request.Target() != "offsite-storj" {
		t.Fatalf("Target() = %q", result.Request.Target())
	}
}

func TestParseRequest_NotifyTest(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"notify", "test", "--storage", "offsite-storj", "--provider", "ntfy", "--severity", "critical", "--summary", "Smoke", "--message", "Synthetic", "--json-summary", "--dry-run", "homes"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if result.Request.NotifyCommand != "test" ||
		result.Request.Target() != "offsite-storj" ||
		result.Request.NotifyProvider != "ntfy" ||
		result.Request.NotifySeverity != "critical" ||
		result.Request.NotifySummary != "Smoke" ||
		result.Request.NotifyMessage != "Synthetic" ||
		!result.Request.JSONSummary ||
		!result.Request.DryRun {
		t.Fatalf("result.Request = %+v", result.Request)
	}
}

func TestParseRequest_NotifyTestAllowsOmittedEvent(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"notify", "test", "--storage", "offsite-storj", "homes"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if result.Request.NotifyEvent != "" {
		t.Fatalf("NotifyEvent = %q, want empty", result.Request.NotifyEvent)
	}
}

func TestParseRequest_NotifyTestUpdate(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"notify", "test", "update", "--provider", "ntfy", "--event", "update_install_failed", "--dry-run", "--config-dir", "/cfg"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if result.Request.NotifyCommand != "test" ||
		result.Request.NotifyScope != "update" ||
		result.Request.NotifyProvider != "ntfy" ||
		result.Request.NotifyEvent != "update_install_failed" ||
		result.Request.ConfigDir != "/cfg" ||
		result.Request.Source != "" ||
		result.Request.Target() != "" ||
		!result.Request.DryRun {
		t.Fatalf("result.Request = %+v", result.Request)
	}
}

func TestParseRequest_NotifyTestUpdateRejectsTarget(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	_, err := ParseRequest([]string{"notify", "test", "update", "--storage", "onsite-usb"}, meta, workflow.DefaultEnv())
	if err == nil || !strings.Contains(err.Error(), "does not use --storage") {
		t.Fatalf("ParseRequest() err = %v", err)
	}
}

func TestParseRequest_RestorePlan(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"restore", "plan", "--storage", "offsite-storj", "--config-dir", "/cfg", "--secrets-dir", "/sec", "homes"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if result.Request.RestoreCommand != "plan" ||
		result.Request.Target() != "offsite-storj" ||
		result.Request.ConfigDir != "/cfg" ||
		result.Request.SecretsDir != "/sec" ||
		result.Request.Source != "homes" {
		t.Fatalf("result.Request = %+v", result.Request)
	}
}

func TestParseRequest_RestoreRunRemoteWithSecrets(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"restore", "run", "--storage", "offsite-storj", "--revision", "2403", "--path", "docs/readme.md", "--workspace", "/restore/homes", "--config-dir", "/cfg", "--secrets-dir", "/sec", "--yes", "homes"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if result.Request.RestoreCommand != "run" ||
		result.Request.Target() != "offsite-storj" ||
		result.Request.RestoreRevision != 2403 ||
		result.Request.RestorePath != "docs/readme.md" ||
		result.Request.RestoreWorkspace != "/restore/homes" ||
		result.Request.ConfigDir != "/cfg" ||
		result.Request.SecretsDir != "/sec" ||
		!result.Request.RestoreYes ||
		result.Request.Source != "homes" {
		t.Fatalf("result.Request = %+v", result.Request)
	}
}

func TestParseRequest_RestoreRunMissingLabelUsesLabelError(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	_, err := ParseRequest([]string{"restore", "run", "--storage", "onsite-usb", "--revision", "2403", "--path", "docs/*", "--yes"}, meta, workflow.DefaultEnv())
	if err == nil || !strings.Contains(err.Error(), "backup label required") {
		t.Fatalf("ParseRequest() err = %v", err)
	}
}

func TestParseRequest_RestoreListRevisions(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"restore", "list-revisions", "--storage", "offsite-storj", "--limit", "25", "--json-summary", "--config-dir", "/cfg", "--secrets-dir", "/sec", "homes"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if result.Request.RestoreCommand != "list-revisions" ||
		result.Request.Target() != "offsite-storj" ||
		result.Request.RestoreLimit != 25 ||
		!result.Request.JSONSummary ||
		result.Request.ConfigDir != "/cfg" ||
		result.Request.SecretsDir != "/sec" ||
		result.Request.Source != "homes" {
		t.Fatalf("result.Request = %+v", result.Request)
	}
}

func TestParseRequest_RestoreRun(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"restore", "run", "--storage", "onsite-usb", "--revision", "2403", "--path", "docs", "--workspace-root", "/restore", "--workspace-template", "{label}-{storage}-{revision}-{run_timestamp}", "--dry-run", "--yes", "homes"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if result.Request.RestoreCommand != "run" ||
		result.Request.Target() != "onsite-usb" ||
		result.Request.RestoreRevision != 2403 ||
		result.Request.RestorePath != "docs" ||
		result.Request.RestoreWorkspaceRoot != "/restore" ||
		result.Request.RestoreWorkspaceTemplate != "{label}-{storage}-{revision}-{run_timestamp}" ||
		!result.Request.DryRun ||
		!result.Request.RestoreYes ||
		result.Request.Source != "homes" {
		t.Fatalf("result.Request = %+v", result.Request)
	}
}

func TestParseRequest_RestoreSelect(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"restore", "select", "--storage", "onsite-usb", "--workspace-root", "/restore", "--workspace-template", "{label}-{storage}-{run_timestamp}", "--path-prefix", "phillipmcmahon/code", "--config-dir", "/cfg", "--secrets-dir", "/sec", "homes"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if result.Request.RestoreCommand != "select" ||
		result.Request.Target() != "onsite-usb" ||
		result.Request.RestoreWorkspaceRoot != "/restore" ||
		result.Request.RestoreWorkspaceTemplate != "{label}-{storage}-{run_timestamp}" ||
		result.Request.RestorePathPrefix != "phillipmcmahon/code" ||
		result.Request.ConfigDir != "/cfg" ||
		result.Request.SecretsDir != "/sec" ||
		result.Request.Source != "homes" {
		t.Fatalf("result.Request = %+v", result.Request)
	}
}

func TestParseRequest_RestoreRunRequiresRevision(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	_, err := ParseRequest([]string{"restore", "run", "--storage", "onsite-usb", "homes"}, meta, workflow.DefaultEnv())
	if err == nil || !strings.Contains(err.Error(), "requires --revision") {
		t.Fatalf("ParseRequest() err = %v", err)
	}
}

func TestParseRequest_RestorePlanRejectsRuntimeFlags(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	_, err := ParseRequest([]string{"restore", "plan", "--storage", "onsite-usb", "--dry-run", "homes"}, meta, workflow.DefaultEnv())
	if err == nil || !strings.Contains(err.Error(), "unknown option --dry-run") {
		t.Fatalf("ParseRequest() err = %v", err)
	}
}

func TestParseRequest_RestoreUnknownCommandFails(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	_, err := ParseRequest([]string{"restore", "execute", "--storage", "onsite-usb", "homes"}, meta, workflow.DefaultEnv())
	if err == nil || !strings.Contains(err.Error(), "unknown restore command") {
		t.Fatalf("ParseRequest() err = %v", err)
	}
}

func TestParseFailureContext_HealthUsesSharedFlags(t *testing.T) {
	ctx := ParseFailureContext([]string{
		"health", "verify",
		"--storage", "offsite-storj",
		"--json-summary",
		"--verbose",
		"--config-dir", "/cfg",
		"--secrets-dir", "/sec",
		"homes",
	})
	if ctx.Kind != FailureRequestHealth || !ctx.JSONSummary {
		t.Fatalf("ctx = %+v", ctx)
	}
	if ctx.Request.HealthCommand != "verify" ||
		ctx.Request.Target() != "offsite-storj" ||
		ctx.Request.ConfigDir != "/cfg" ||
		ctx.Request.SecretsDir != "/sec" ||
		ctx.Request.Source != "homes" ||
		!ctx.Request.JSONSummary ||
		!ctx.Request.Verbose {
		t.Fatalf("request = %+v", ctx.Request)
	}
}

func TestParseFailureContext_NotifyUsesSharedFlags(t *testing.T) {
	ctx := ParseFailureContext([]string{
		"notify", "test",
		"--storage", "offsite-storj",
		"--provider", "ntfy",
		"--severity", "critical",
		"--summary", "Synthetic summary",
		"--message", "Synthetic message",
		"--event", "notification_test",
		"--dry-run",
		"--json-summary",
		"--config-dir", "/cfg",
		"--secrets-dir", "/sec",
		"homes",
	})
	if ctx.Kind != FailureRequestNotify || !ctx.JSONSummary {
		t.Fatalf("ctx = %+v", ctx)
	}
	if ctx.Request.NotifyCommand != "test" ||
		ctx.Request.Target() != "offsite-storj" ||
		ctx.Request.NotifyProvider != "ntfy" ||
		ctx.Request.NotifySeverity != "critical" ||
		ctx.Request.NotifySummary != "Synthetic summary" ||
		ctx.Request.NotifyMessage != "Synthetic message" ||
		ctx.Request.NotifyEvent != "notification_test" ||
		ctx.Request.ConfigDir != "/cfg" ||
		ctx.Request.SecretsDir != "/sec" ||
		ctx.Request.Source != "homes" ||
		!ctx.Request.DryRun ||
		!ctx.Request.JSONSummary {
		t.Fatalf("request = %+v", ctx.Request)
	}
}

func TestParseRequest_HealthStatus(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"health", "status", "--storage", "onsite-usb", "--json-summary", "homes"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if result.Request.HealthCommand != "status" || !result.Request.JSONSummary {
		t.Fatalf("result.Request = %+v", result.Request)
	}
}

func TestParseRequest_Update(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"update", "--check-only", "--force", "--keep", "3", "--version", "v4.1.8", "--attestations", "required", "--yes", "--config-dir", "/cfg"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if result.Request.UpdateCommand != "update" ||
		!result.Request.UpdateCheckOnly ||
		!result.Request.UpdateForce ||
		!result.Request.UpdateYes ||
		result.Request.UpdateKeep != 3 ||
		result.Request.UpdateVersion != "v4.1.8" ||
		result.Request.UpdateAttestations != "required" ||
		result.Request.ConfigDir != "/cfg" {
		t.Fatalf("result.Request = %+v", result.Request)
	}
}

func TestParseRequest_Rollback(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"rollback", "--check-only", "--version", "v5.1.1", "--yes"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if result.Request.RollbackCommand != "rollback" ||
		!result.Request.RollbackCheckOnly ||
		!result.Request.RollbackYes ||
		result.Request.RollbackVersion != "v5.1.1" {
		t.Fatalf("result.Request = %+v", result.Request)
	}
}

func TestParseRequest_RollbackRejectsUnexpectedArgs(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	_, err := ParseRequest([]string{"rollback", "homes"}, meta, workflow.DefaultEnv())
	if err == nil || !strings.Contains(err.Error(), "unexpected extra arguments: homes") {
		t.Fatalf("ParseRequest() err = %v", err)
	}
}

func TestParseRequest_UpdateRejectsInvalidAttestationMode(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	_, err := ParseRequest([]string{"update", "--attestations", "maybe"}, meta, workflow.DefaultEnv())
	if err == nil {
		t.Fatal("expected error")
	}
	reqErr, ok := err.(*workflowcore.RequestError)
	if !ok || !reqErr.ShowUsage {
		t.Fatalf("error = %#v", err)
	}
	if got := err.Error(); got != "--attestations must be one of: off, auto, required" {
		t.Fatalf("error = %q", got)
	}
}

func TestParseRequest_UpdateRejectsUnexpectedArgs(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	_, err := ParseRequest([]string{"update", "homes"}, meta, workflow.DefaultEnv())
	if err == nil {
		t.Fatal("expected error")
	}
	reqErr, ok := err.(*workflowcore.RequestError)
	if !ok || !reqErr.ShowUsage {
		t.Fatalf("error = %#v", err)
	}
	if got := err.Error(); got != "unexpected extra arguments: homes" {
		t.Fatalf("error = %q", got)
	}
}

func TestParseRequest_HealthUnknownCommandFails(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	_, err := ParseRequest([]string{"health", "nope", "homes"}, meta, workflow.DefaultEnv())
	if err == nil {
		t.Fatal("expected error")
	}
	reqErr, ok := err.(*workflowcore.RequestError)
	if !ok || !reqErr.ShowUsage {
		t.Fatalf("error = %#v", err)
	}
}

func TestParseRequest_RejectsOldTopLevelOperationFlags(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	_, err := ParseRequest([]string{"--storage", "onsite-usb", "homes"}, meta, workflow.DefaultEnv())
	if err == nil {
		t.Fatal("expected error")
	}
	reqErr, ok := err.(*workflowcore.RequestError)
	if !ok || !reqErr.ShowUsage {
		t.Fatalf("error = %#v", err)
	}
	if got := err.Error(); got != "unknown top-level option --storage; use a command such as backup, prune, or cleanup-storage" {
		t.Fatalf("error = %q", got)
	}
}

func TestParseRequest_BackupCommand(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"backup", "--storage", "onsite-usb", "homes"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if !result.Request.DoBackup || result.Request.DoPrune || result.Request.DoCleanupStore {
		t.Fatalf("result.Request = %+v", result.Request)
	}
}

func TestParseRequest_CleanupStorageCommand(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"cleanup-storage", "--storage", "onsite-usb", "homes"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if result.Request.DoBackup || result.Request.DoPrune || !result.Request.DoCleanupStore {
		t.Fatalf("result.Request = %+v", result.Request)
	}
}

func TestParseRequest_RuntimeCommandsRejectOldOperationFlags(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	for _, args := range [][]string{
		{"backup", "--storage", "onsite-usb", "--prune", "homes"},
		{"prune", "--storage", "onsite-usb", "--backup", "homes"},
		{"cleanup-storage", "--storage", "onsite-usb", "--fix-perms", "homes"},
	} {
		_, err := ParseRequest(args, meta, workflow.DefaultEnv())
		if err == nil || !strings.Contains(err.Error(), "unknown option") {
			t.Fatalf("args %v err = %v", args, err)
		}
	}
}

func TestParseRequest_PruneForce(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"prune", "--storage", "onsite-usb", "--force", "homes"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if !result.Request.DoPrune || !result.Request.ForcePrune {
		t.Fatalf("result.Request = %+v", result.Request)
	}
}

func TestParseRequest_Verbose(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"backup", "--storage", "onsite-usb", "--verbose", "homes"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if !result.Request.Verbose {
		t.Fatal("expected Verbose true")
	}
}

func TestParseRequest_JSONSummary(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"backup", "--storage", "onsite-usb", "--json-summary", "homes"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if !result.Request.JSONSummary {
		t.Fatal("expected JSONSummary true")
	}
}

func TestParseRequest_FixPermsCommandIsRemoved(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	_, err := ParseRequest([]string{"fix-perms", "--storage", "onsite-usb", "homes"}, meta, workflow.DefaultEnv())
	if err == nil || !strings.Contains(err.Error(), "unknown command fix-perms") {
		t.Fatalf("ParseRequest() error = %v", err)
	}
}

func TestParseRequest_FixPermsFlagIsRemoved(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	_, err := ParseRequest([]string{"backup", "--storage", "onsite-usb", "--fix-perms", "homes"}, meta, workflow.DefaultEnv())
	if err == nil || !strings.Contains(err.Error(), "unknown option --fix-perms") {
		t.Fatalf("ParseRequest() error = %v", err)
	}
}

func TestParseRequest_InvalidLabel(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	_, err := ParseRequest([]string{"backup", "--storage", "onsite-usb", "../etc"}, meta, workflow.DefaultEnv())
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestParseRequest_ExtraPositionalArgsFail(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	_, err := ParseRequest([]string{"backup", "--storage", "onsite-usb", "homes", "extra"}, meta, workflow.DefaultEnv())
	if err == nil {
		t.Fatal("expected error")
	}
	reqErr, ok := err.(*workflowcore.RequestError)
	if !ok || !reqErr.ShowUsage {
		t.Fatalf("error = %#v", err)
	}
	if got := err.Error(); got != "unexpected extra arguments: extra" {
		t.Fatalf("error = %q", got)
	}
}

func TestParseRequest_VersionHandled(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.2.3", "now", t.TempDir())
	result, err := ParseRequest([]string{"--version"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if !result.Handled || !strings.Contains(result.Output, "duplicacy-backup 1.2.3") {
		t.Fatalf("unexpected parse result: %+v", result)
	}
}

func TestParseRequest_VersionShortHandled(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.2.3", "now", t.TempDir())
	result, err := ParseRequest([]string{"-v"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if !result.Handled || !strings.Contains(result.Output, "duplicacy-backup 1.2.3") {
		t.Fatalf("unexpected parse result: %+v", result)
	}
}

func TestParseRequest_ConfigNoActionShowsUsage(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"config"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if !result.Handled || !strings.Contains(result.Output, "config <validate|explain|paths>") {
		t.Fatalf("unexpected parse result: %+v", result)
	}
}

func TestParseRequest_NotifyNoActionShowsUsage(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	result, err := ParseRequest([]string{"notify"}, meta, workflow.DefaultEnv())
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	if !result.Handled || !strings.Contains(result.Output, "notify <test>") {
		t.Fatalf("unexpected parse result: %+v", result)
	}
}

func TestParseRequest_NotifyUnknownCommandFails(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	_, err := ParseRequest([]string{"notify", "unknown", "homes"}, meta, workflow.DefaultEnv())
	if err == nil {
		t.Fatal("expected error")
	}
	reqErr, ok := err.(*workflowcore.RequestError)
	if !ok || !reqErr.ShowUsage {
		t.Fatalf("error = %#v", err)
	}
}

func TestParseRequest_ConfigUnknownCommandFails(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	_, err := ParseRequest([]string{"config", "unknown", "homes"}, meta, workflow.DefaultEnv())
	if err == nil {
		t.Fatal("expected error")
	}
	reqErr, ok := err.(*workflowcore.RequestError)
	if !ok || !reqErr.ShowUsage {
		t.Fatalf("error = %#v", err)
	}
}

func TestParseRequest_OptionValueErrors(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	cases := [][]string{
		{"backup", "--config-dir"},
		{"backup", "--secrets-dir"},
		{"config", "validate", "--config-dir"},
		{"config", "validate", "--secrets-dir"},
		{"notify", "test", "--provider"},
		{"notify", "test", "--severity"},
		{"notify", "test", "--summary"},
		{"notify", "test", "--message"},
	}
	for _, args := range cases {
		if _, err := ParseRequest(args, meta, workflow.DefaultEnv()); err == nil {
			t.Fatalf("expected error for args %v", args)
		}
	}
}

func TestParseRequest_UnknownOptionsFail(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	cases := [][]string{
		{"backup", "--storage", "onsite-usb", "--mystery", "homes"},
		{"config", "validate", "--storage", "onsite-usb", "--mystery", "homes"},
		{"notify", "test", "--storage", "onsite-usb", "--mystery", "homes"},
	}
	for _, args := range cases {
		_, err := ParseRequest(args, meta, workflow.DefaultEnv())
		if err == nil || !strings.Contains(err.Error(), "unknown option") {
			t.Fatalf("args %v err = %v", args, err)
		}
	}
}

func TestParseRequest_ConfigExtraArgsFail(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	_, err := ParseRequest([]string{"config", "validate", "--storage", "onsite-usb", "homes", "extra"}, meta, workflow.DefaultEnv())
	if err == nil || !strings.Contains(err.Error(), "unexpected extra arguments") {
		t.Fatalf("err = %v", err)
	}
}

func TestParseRequest_TargetRequiredForRuntimeConfigAndHealth(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	for _, args := range [][]string{
		{"backup", "homes"},
		{"config", "validate", "homes"},
		{"diagnostics", "homes"},
		{"health", "status", "homes"},
		{"notify", "test", "homes"},
	} {
		if _, err := ParseRequest(args, meta, workflow.DefaultEnv()); err == nil || !strings.Contains(err.Error(), "--storage is required") {
			t.Fatalf("args %v err = %v", args, err)
		}
	}
}

func TestParseRequest_NotifyRejectsInvalidProviderAndSeverity(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "1.0.0", "now", t.TempDir())
	if _, err := ParseRequest([]string{"notify", "test", "--storage", "onsite-usb", "--provider", "email", "homes"}, meta, workflow.DefaultEnv()); err == nil || !strings.Contains(err.Error(), "unsupported notify provider") {
		t.Fatalf("provider err = %v", err)
	}
	if _, err := ParseRequest([]string{"notify", "test", "--storage", "onsite-usb", "--severity", "low", "homes"}, meta, workflow.DefaultEnv()); err == nil || !strings.Contains(err.Error(), "unsupported notify severity") {
		t.Fatalf("severity err = %v", err)
	}
}

func TestVersionText(t *testing.T) {
	text := VersionText(workflow.MetadataForLogDir("duplicacy-backup", "2.1.3", "now", t.TempDir()))
	if !strings.Contains(text, "duplicacy-backup 2.1.3 (built now)") {
		t.Fatalf("VersionText() = %q", text)
	}
}

func TestRequiredValueDoesNotConsumeAnotherOption(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "dev", "now", t.TempDir())
	for _, args := range [][]string{
		{"notify", "test", "--storage", "onsite", "--message", "--dry-run", "homes"},
		{"notify", "test", "--storage", "onsite", "--summary", "--json-summary", "homes"},
		{"update", "--version", "--check-only"},
		{"restore", "run", "--storage", "onsite", "--revision", "1", "--path", " ", "--yes", "homes"},
		{"update", "--keep", ""},
	} {
		if _, err := ParseRequest(args, meta, workflow.DefaultEnv()); err == nil || !strings.Contains(err.Error(), "requires a value") {
			t.Errorf("args %q got error %v", args, err)
		}
	}
	got, err := parseNotifyFlags([]string{"--message", "--custom message", "--dry-run", "homes"})
	if err != nil || got.NotifyMessage != "--custom message" || !got.DryRun {
		t.Fatalf("hyphenated value: %+v, %v", got, err)
	}
}

func TestNonNegativeIntBoundaries(t *testing.T) {
	max := int(^uint(0) >> 1)
	for _, value := range []string{"", " ", "-1", "+1", "2.5", strconv.FormatUint(uint64(max)+1, 10), "18446744073709551617"} {
		if _, err := parseNonNegativeInt(value, "--keep"); err == nil {
			t.Errorf("accepted %q", value)
		}
	}
	for _, n := range []int{0, 1, max} {
		if got, err := parseNonNegativeInt(strconv.Itoa(n), "--keep"); err != nil || got != n {
			t.Errorf("got %d %v, want %d", got, err, n)
		}
	}
}

func TestChunksOnlyForHealthVerify(t *testing.T) {
	meta := workflow.MetadataForLogDir("duplicacy-backup", "dev", "now", t.TempDir())
	rt := workflow.DefaultEnv()
	for _, action := range []string{"status", "doctor", "verify"} {
		args := []string{"health", action, "--storage", "onsite", "--chunks", "--json-summary", "homes"}
		got, err := ParseRequest(args, meta, rt)
		if action != "verify" {
			if err == nil || !strings.Contains(err.Error(), "--chunks") {
				t.Errorf("%s accepted --chunks: %v", action, err)
			}
			continue
		}
		if err != nil || !got.Request.HealthChunks || !got.Request.JSONSummary || !ParseFailureContext(args).Request.HealthChunks {
			t.Fatalf("verify --chunks: %+v %v", got, err)
		}
	}
	for _, text := range []string{UsageText(meta, rt), FullUsageText(meta, rt)} {
		if !strings.Contains(text, "--chunks") {
			t.Error("missing --chunks help")
		}
	}
}
