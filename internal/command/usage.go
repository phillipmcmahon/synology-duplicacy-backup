package command

import (
	"fmt"
	"strings"

	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/config"
	updatepkg "github.com/phillipmcmahon/synology-duplicacy-backup/internal/update"
	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/workflow"
)

func UsageText(meta workflow.Metadata, rt workflow.Env) string {
	return scriptTemplate(meta, `Usage: {{script}} <command> [OPTIONS] <label>
       {{script}} backup [OPTIONS] <label>
       {{script}} prune [OPTIONS] <label>
       {{script}} cleanup-storage [OPTIONS] <label>
       {{script}} config <validate|explain|paths> [OPTIONS] <label>
       {{script}} diagnostics [OPTIONS] <label>
       {{script}} health <status|doctor|verify> [OPTIONS] <label>
       {{script}} notify <test> [OPTIONS] <label|update>
       {{script}} restore <plan|list-revisions|run|select> [OPTIONS] <label>
       {{script}} update [OPTIONS]
       {{script}} rollback [OPTIONS]

Commands:
    Runtime operations     backup, prune, cleanup-storage
    Config and inspection  config, diagnostics, health
    Notifications          notify test, notify test update
    Restore drills         restore select (guided TUI), restore plan, restore list-revisions, restore run
    Managed install        update, rollback

Common options:
    --storage <name>       Select a configured storage entry where required
    --dry-run              Preview supported operations without making changes
    --verbose              Show detailed operational output where supported
    --json-summary         Write supported command summaries as JSON
    --config-dir <path>    Override config directory
    --secrets-dir <path>   Override secrets directory
    --help                 Show concise help
    --help-full            Show detailed help
    --version, -v          Show version

Command-specific options:
    --chunks               Health verify: download and check chunk contents
    --force                Prune: override thresholds; update: reinstall selected release
    --workspace <path>     Use this exact restore drill workspace path
    --workspace-root <path> Restore run/select: derive under existing root
    --workspace-template <template>
                           Restore run/select: name derived workspace child
    --revision <id>        Restore run: select backup revision
    --path <path>          Restore run takes one quoted snapshot-relative path or glob
                           Use --path 'docs/*' for a subtree. See restore --help.
    --path-prefix <path>   Restore select: start browsing under a snapshot-relative prefix
    --limit <count>        Restore list-revisions: bound listed results
    --provider <name>      Select notification provider for notify test
    --check-only           Inspect update or rollback without changing install
    --yes                  Skip update, rollback, or restore confirmation
    --keep <count>         Update retention count
    --attestations <mode>  Update release attestation mode

Examples:
    sudo {{script}} backup --storage onsite-usb homes
    sudo {{script}} backup --storage onsite-usb --json-summary --dry-run homes
    sudo {{script}} backup --storage offsite-storj homes
    sudo {{script}} prune --storage onsite-usb homes
    sudo {{script}} config validate --storage onsite-usb homes
    {{script}} diagnostics --storage onsite-usb homes
    sudo {{script}} health status --storage onsite-usb homes
    {{script}} notify test --storage onsite-usb homes
    sudo {{script}} restore select --storage onsite-usb homes
    {{script}} restore plan --storage onsite-usb homes
    sudo {{script}} restore run --storage onsite-usb --revision 2403 --path docs/readme.md --yes homes
    {{script}} update --check-only
    {{script}} rollback --check-only

Synology DSM only. Storage must already be initialized with Duplicacy.
Use --help-full for the detailed reference.
`)
}

func scriptTemplate(meta workflow.Metadata, template string, replacements ...string) string {
	pairs := []string{"{{script}}", meta.ScriptName}
	pairs = append(pairs, replacements...)
	return strings.NewReplacer(pairs...).Replace(template)
}

func defaultSecretsDirDisplay(rt workflow.Env) string {
	if rt.Getenv("DUPLICACY_BACKUP_SECRETS_DIR") != "" {
		return workflow.EffectiveSecretsDir(rt)
	}
	return "$HOME/.config/duplicacy-backup/secrets"
}

func FullUsageText(meta workflow.Metadata, rt workflow.Env) string {
	cfgDir := workflow.EffectiveConfigDir(rt)
	return scriptTemplate(meta, `Usage: {{script}} <command> [OPTIONS] <label>
       {{script}} backup [OPTIONS] <label>
       {{script}} prune [OPTIONS] <label>
       {{script}} cleanup-storage [OPTIONS] <label>
       {{script}} config <validate|explain|paths> [OPTIONS] <label>
       {{script}} diagnostics [OPTIONS] <label>
       {{script}} health <status|doctor|verify> [OPTIONS] <label>
       {{script}} notify <test> [OPTIONS] <label|update>
       {{script}} restore <plan|list-revisions|run|select> [OPTIONS] <label>
       {{script}} update [OPTIONS]
       {{script}} rollback [OPTIONS]

COMMAND OVERVIEW:
    Runtime operations      Run or maintain one configured storage entry
      backup                Run a backup for the selected label and storage
      prune                 Run threshold-guarded prune for the selected label and storage
                              Root is required for local filesystem repositories,
                              including --dry-run previews
      cleanup-storage       Request storage maintenance:
                              duplicacy prune -exhaustive -exclusive
                              Use only when no other client is writing to the same storage
                              Root is required for local filesystem repositories,
                              except --dry-run simulation
    Config and inspection   Read, explain, validate, or diagnose configured storage
      config validate       Validate backup-readiness, including source path and configured secrets
                              Use sudo when validating local filesystem repository readiness
      config explain        Show resolved config values for the selected storage
      config paths          Show resolved config, source, log, and secrets paths
      diagnostics           Print a redacted support bundle for one label and storage
      health status         Fast read-only health summary for operators and schedulers
                              Use sudo for local filesystem repositories
      health doctor         Read-only environment and storage diagnostics
                              Use sudo for local filesystem repositories
      health verify         Check chunk references in the listed revisions
                              Use sudo for local filesystem repositories

    Notifications           Send explicit synthetic notification checks
      notify test           Send a simulated notification through configured providers
      notify test update    Send a simulated update notification through global update config

    Restore drills          Restore from snapshots without writing to the live source
      restore select        Guided TUI restore path: choose a restore point, inspect it, select files/subtrees, and confirm drill restore execution
      restore plan          Print a read-only Duplicacy restore-drill plan without executing a restore
      restore list-revisions
                            List visible backup revisions without executing a restore
      restore run           Prepare or reuse a drill workspace, then restore a revision, file or glob only there

    Managed install         Manage the installed application binary
      update                Check GitHub for a newer published release and install it through the packaged installer
      rollback              Inspect or activate a retained managed-install version

PLATFORM AND SETUP BOUNDARIES:
    Production use is Synology DSM only. Operational commands refuse to run on
    non-Synology hosts.

    The selected storage must already be initialized with the Duplicacy CLI.
    {{script}} validates, backs up to, prunes, checks, and restores from
    existing Duplicacy repositories; it does not create new repositories.

COMMON OPTIONS:
    --storage <name>        Select the named storage config where the command uses label storage
    --dry-run                Simulate supported actions without making changes
    --verbose                Show detailed operational logging and command details
    --json-summary           Write a machine-readable command summary to stdout
    --config-dir <path>      Override config directory (default: $HOME/.config/duplicacy-backup)
    --secrets-dir <path>     Override secrets directory (default: {{default_secrets_dir}})
    --help                   Show the concise help message
    --help-full              Show the detailed help message
    --version, -v            Show version and build information

COMMAND-SPECIFIC OPTIONS:
    --chunks                 Health verify: download and check chunk contents
                              This can read the entire repository and incur transfer costs.
    --force                  Prune: override thresholds; update: reinstall selected release
    --workspace <path>       Use this exact restore drill workspace path
    --workspace-root <path>  Restore run/select: derive under existing root
    --workspace-template <template>
                              Restore run/select: name derived workspace child
    --revision <id>          Restore run: select backup revision
    --path <path>            Restore run takes one quoted snapshot-relative path or glob
    --path-prefix <path>     Restore select: start browsing under a snapshot-relative prefix
    --limit <count>          Restore list-revisions: bound listed results
    --provider <name>        Select notification provider for notify test
    --severity <level>       Select notification severity for notify test
    --event <name>           Select notification event for notify test
    --check-only             Inspect update or rollback without changing install
    --yes                    Skip update, rollback, or restore confirmation
    --keep <count>           Update retention count (default: {{default_keep}})
    --attestations <mode>    Update release attestation mode

ENVIRONMENT VARIABLES:
    DUPLICACY_BACKUP_CONFIG_DIR   Override config directory (--config-dir takes precedence)
    DUPLICACY_BACKUP_SECRETS_DIR  Override secrets directory (--secrets-dir takes precedence)
    DUPLICACY_BACKUP_FORCE_COLOUR Force ANSI colour output when set to 1

SAFE PRUNE THRESHOLDS:
    Max Delete Percent       : {{safe_prune_max_delete_percent}}% (default {{safe_prune_max_delete_percent}}%)
    Max Delete Count         : {{safe_prune_max_delete_count}} (default {{safe_prune_max_delete_count}})
    Min revisions for % check: {{safe_prune_min_total_for_percent}} (default {{safe_prune_min_total_for_percent}})

CONFIG FILE LOCATION:
    $HOME/.config/duplicacy-backup/<label>-backup.toml
    Effective default: {{config_dir}}/<label>-backup.toml
    Override with --config-dir or DUPLICACY_BACKUP_CONFIG_DIR
    Global app config, when used: {{config_dir}}/{{app_config_file}}

CONFIG STRUCTURE:
    label config files define:
      source_path       # required for backup/full config validate; optional for restore-only DR access
      [common]
      [health]
      [health.notify]
      [storage.<name>]
      optional [storage.<name>.health]
      optional [storage.<name>.health.notify]
    each [storage.<name>] entry must include:
      location = "local" | "remote"
      storage = "<duplicacy storage value>"

    STORAGE SECRETS:
      Duplicacy storage entries load runtime preference keys from:
        {{default_secrets_dir}}/<label>-secrets.toml
      Path-based Duplicacy storage entries do not use storage credentials
      Any storage entry may also store optional health_webhook_bearer_token / health_ntfy_token there
      Override directory with --secrets-dir or DUPLICACY_BACKUP_SECRETS_DIR
      Use [storage.<name>.keys] tables with Duplicacy key names such as:
        s3_id      # s3, s3c, minio, minios
        s3_secret  # s3, s3c, minio, minios
        storj_key        # native storj
        storj_passphrase # native storj
      Use [storage.<name>] for:
        optional health_webhook_bearer_token
        optional health_ntfy_token

    CONFIG VALIDATE PERMISSIONS:
      config validate reports:
        Source Path Access : Present when source_path exists and is a directory
        Btrfs Source       : Valid when source_path is a Btrfs subvolume root
        Repository Access  : Requires sudo for local filesystem repositories

HEALTH STATE:
    Storage-specific run and health state are stored under:
      {{state_dir}}/<label>.<storage>.json
    Health commands combine this state with live storage inspection.

HEALTH CONFIG:
    Optional [health] table keys:
      freshness_warn_hours
      freshness_fail_hours
      doctor_warn_after_hours
      verify_warn_after_hours

    Optional [health.notify] table keys:
      webhook_url
      optional [health.notify.ntfy]:
        url = "https://ntfy.sh"
        topic = "duplicacy-alerts"
      notify_on = ["degraded", "unhealthy"]
      send_for = ["doctor", "verify"]  # add backup, prune, cleanup-storage to opt runtime alerts in
      interactive = false

    Optional secrets key:
      health_webhook_bearer_token
      health_ntfy_token

UPDATE NOTIFY CONFIG:
    Optional global update notification config lives in {{config_dir}}/{{app_config_file}}:
      [update.notify]
      notify_on = ["failed"]
      interactive = false

      [update.notify.ntfy]
      url = "https://ntfy.sh"
      topic = "duplicacy-updates"

    Update notifications are not label/storage scoped and do not read storage secrets.

ARGUMENTS:
    label                    Backup label

INTERACTIVE SAFETY RAILS:
    Interactive terminal runs ask for confirmation before:
      - forced prune
      - cleanup-storage
    Non-interactive runs continue without confirmation so scheduled jobs are unaffected

COMMAND MODEL:
    Runtime operations are first-class commands. Use "backup --storage ...",
    "prune --storage ...", or "cleanup-storage --storage ...".

OUTPUT MODEL:
    Report-style commands such as config, diagnostics, restore plan, and
    restore list-revisions print compact plain reports. Long-running or
    state-changing commands such as backup, prune, cleanup-storage, and health
    print timestamped framed logs so progress, alerts, and final status remain
    visible in terminals, scheduled-task logs, and captured smoke outputs.
    Both modes use the same operator vocabulary for shared concepts such as
    Config File, Source Path, Repository Access, Requires sudo, and Valid.

PRIVILEGE MODEL:
    Run commands as the operator user by default. Root is required for backup,
    prune, prune --dry-run, and actual cleanup-storage mutation against
    local filesystem repositories. Those repositories are protected OS
    resources, and prune previews inspect repository metadata.
    Remote mounted filesystem repositories and object repositories are governed
    by mount permissions or Duplicacy credentials.
    cleanup-storage --dry-run is simulation-only and does not scan repository
    chunks.
    Root-required commands should be invoked with sudo from the operator
    account, not from a direct root shell. Direct root execution is rejected
    for profile-using commands unless explicit profile roots are supplied, so
    config, secrets, logs, state, and locks cannot silently fall back to /root.

JSON SUMMARY:
    --json-summary writes a machine-readable completion summary to stdout.
    Human-readable logs continue to be written to stderr.

EXIT CODES:
    0                        Success. Health commands use 0 for healthy.
    1                        General command failure. Health commands use 1 for degraded.
    2                        Health unhealthy, or health pre-run failure before a health result can be produced.
                             Restore selection cancellation before execution exits 0.

RESTORE PLANNING AND DISCOVERY:
    restore plan is read-only. It resolves the label, storage and drill
    workspace and prints wrapper commands for full and selective restores
    using restore run.
    It does not create directories, write preferences, run duplicacy restore, or
    copy data back to the live source path.

    restore list-revisions is also read-only. It creates a
    temporary Duplicacy workspace when --workspace is not supplied, runs Duplicacy
    list from that workspace, and removes the temporary workspace before
    returning. If --workspace is supplied, it must already contain
    .duplicacy/preferences. Use --json-summary when a machine-readable listing
    is useful.

RESTORE EXECUTION:
    restore run prepares the drill workspace when needed and then executes
    duplicacy restore only inside that workspace. When --workspace is omitted,
    the workspace is derived from --workspace-root plus this default template:
    {label}-{storage}-{snapshot_timestamp}-rev{revision}.
    Use --workspace-root to choose an existing parent root while keeping a
    derived job folder. Use --workspace-template to choose that child folder
    name from {label}, {storage}, {snapshot_timestamp}, {revision}, and
    {run_timestamp}. Use --workspace only when you need an exact workspace path.
    source_path is only live-source and copy-back context; restore-only DR
    access does not require it.
    It never restores over the live source path and never copies data back.
    Use --dry-run to preview the command and --yes for unattended execution.
    Progress goes to stderr. The final report on stdout includes Duplicacy
    totals on success and available diagnostics on failure.

CHOOSING FILES WITH --path:
{{restore_paths}}

DRILL PERMISSIONS:
{{restore_permissions}}

RESTORE SELECTION:
    restore select is the primary operator restore path. It first presents
    restore points, then lets operators choose inspect-only, full restore, or
    tree-based selective restore. For restore actions, it shows the exact
    restore run commands, asks for confirmation, and then delegates to
    restore run. The tree picker lets operators move through the snapshot tree,
    select one file, or select a directory subtree as a glob.
    Press g to continue with the current selection and generate the restore
    commands, or q to cancel selection or quit inspection. Use --path-prefix
    to start from a useful subtree in large backups.
    Text prompts also accept q to cancel cleanly before execution. During an
    active restore, Ctrl-C cancels the running Duplicacy process, keeps the
    drill workspace, does not delete restored files, and reports progress.
    Inspect-only remains read-only. The picker is convenience; the command
    model is the contract.

    restore plan, restore list-revisions, and restore run remain the
    expert and scriptable restore primitives. Use them when you want fully
    explicit step-by-step control, automation, or a documented recovery
    procedure without the interactive guide.

EXAMPLES:
    sudo {{script}} backup --storage onsite-usb homes
    sudo {{script}} backup --storage onsite-usb --json-summary --dry-run homes
    sudo {{script}} health status --storage onsite-usb homes
    sudo {{script}} health doctor --json-summary --storage onsite-usb homes
    {{script}} health verify --storage offsite-storj homes
    sudo {{script}} health verify --chunks --storage onsite-usb homes
    sudo {{script}} prune --storage onsite-usb homes
    sudo {{script}} prune --storage onsite-usb --force homes
    sudo {{script}} cleanup-storage --storage onsite-usb homes
    sudo {{script}} backup --storage offsite-storj homes
    sudo {{script}} backup --storage onsite-usb --verbose homes
    sudo {{script}} backup --storage onsite-usb --config-dir /opt/etc homes
    sudo {{script}} backup --secrets-dir /opt/secrets --storage offsite-storj homes
    sudo {{script}} config validate --storage onsite-usb homes
    {{script}} config explain --storage offsite-storj homes
    {{script}} config paths --storage onsite-usb homes
    {{script}} diagnostics --storage onsite-usb homes
    sudo {{script}} restore select --storage onsite-usb homes
    sudo {{script}} restore select --storage onsite-usb --path-prefix phillipmcmahon/code homes
    {{script}} restore plan --storage onsite-usb homes
    {{script}} restore plan --storage offsite-storj homes
    sudo {{script}} restore list-revisions --storage onsite-usb homes
    sudo {{script}} restore run --storage onsite-usb --revision 2403 --path docs/readme.md --yes homes
    {{script}} notify test --storage onsite-usb homes
    {{script}} rollback --check-only
    {{script}} rollback --yes
    {{script}} update --check-only
    {{script}} update --yes
`,
		"{{restore_paths}}", restorePathHelp,
		"{{restore_permissions}}", restorePermissionsHelp,
		"{{default_secrets_dir}}", defaultSecretsDirDisplay(rt),
		"{{default_keep}}", fmt.Sprint(updatepkg.DefaultKeep),
		"{{safe_prune_max_delete_percent}}", fmt.Sprint(config.DefaultSafePruneMaxDeletePercent),
		"{{safe_prune_max_delete_count}}", fmt.Sprint(config.DefaultSafePruneMaxDeleteCount),
		"{{safe_prune_min_total_for_percent}}", fmt.Sprint(config.DefaultSafePruneMinTotalForPercent),
		"{{config_dir}}", cfgDir,
		"{{app_config_file}}", config.DefaultAppConfigFile,
		"{{state_dir}}", meta.StateDir,
	)
}

func VersionText(meta workflow.Metadata) string {
	return fmt.Sprintf("%s %s (built %s)\n", meta.ScriptName, meta.Version, meta.BuildTime)
}
