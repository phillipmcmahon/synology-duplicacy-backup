package command

import (
	"strings"

	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/workflow"
)

const restoreUsageLine = "{{script}} restore <plan|list-revisions|run|select> [OPTIONS] <label>"

const restorePathHelp = `    Omit --path for a full revision. Quote a snapshot-relative path or glob
    so the shell passes it unchanged. Use --path 'docs/readme.md' for a file
    or --path 'docs/*' for the whole subtree, including empty directories.
    The glob matches the whole path. * matches zero or more characters and
    ? matches one character. Both can match /.
    For literal *, ? and \ use \*, \? and \\ in a single-quoted --path.
    --path-prefix and picker names are literal. Blank values are rejected.
    Duplicacy filter directives and @file are treated as literal text.
    For example, i: and e: do not start regular expressions.
    An unmatched selection fails before file transfer. A dry run previews
    the command without checking for matches.`

const restorePermissionsHelp = `    After confirmation the wrapper reads the revision manifest once with
    duplicacy -no-script cat -r N and runs duplicacy -no-script restore
    with -ignore-owner and -hash. It creates the selected directories and
    keeps the drill copy private. Directories use 0700. Regular files use
    0600 or 0700 if the owner execute bit was set. The workspace parent
    keeps its permissions. The drill does not reproduce DSM ACLs.
    A confirmed retry sets the job and .duplicacy to 0700 and the existing
    preferences file to 0600. Dry runs leave existing permissions unchanged.
    Duplicacy hooks are disabled for listing, the manifest and restore.`

var restoreCommandHelpLines = []string{
	"    select                 Choose a restore point, inspect it, or build a tree-based restore selection; confirm to restore into a drill workspace",
	"    plan                   Resolve a safe read-only restore drill plan for one label and storage",
	"    list-revisions         List visible backup revisions without executing a restore",
	"    run                    Prepare or reuse a drill workspace, then restore a revision, file or glob only there",
}

var restoreShortCommandHelpLines = []string{
	"    select                  guided operator flow",
	"    plan                    expert: explain resolved restore context",
	"    list-revisions          expert: list backup revisions",
	"    run                     expert: prepare a drill workspace and restore only there",
}

func restoreCommandHelpBlock() string {
	return strings.Join(restoreCommandHelpLines, "\n")
}

func restoreShortCommandHelpBlock() string {
	return strings.Join(restoreShortCommandHelpLines, "\n")
}

func restoreUsage(meta workflow.Metadata) string {
	return strings.ReplaceAll(restoreUsageLine, "{{script}}", meta.ScriptName)
}

func RestoreUsageText(meta workflow.Metadata, rt workflow.Env) string {
	return scriptTemplate(meta, `Usage: {{restore_usage}}

Restore commands:
{{restore_commands}}

Options:
    --storage <name>
    --workspace <path>      use this exact drill workspace path
    --workspace-root <path> run/select only; derive under an existing root
    --workspace-template <template>
                           run/select only; choose derived workspace child name
    --revision <id>         required for run
    --path <path>           run only, one quoted snapshot-relative path or glob
    --path-prefix <path>    select only; start the tree picker under a useful subtree
    --limit <count>         list-revisions default: 50
    --dry-run               run only; print planned restore without executing
    --yes                   run only; skip interactive confirmation
    --json-summary          list-revisions only
    --config-dir <path>     (default: $HOME/.config/duplicacy-backup)
    --secrets-dir <path>    (default: {{default_secrets_dir}})
    --help
    --help-full

Choosing files with --path:
{{restore_paths}}

Interactive restore select:
    Choose q at a restore prompt or in the tree picker to cancel cleanly before execution.
    During an active restore, Ctrl-C cancels the running Duplicacy process,
    keeps the drill workspace, does not delete restored files, and reports
    progress.

Examples:
    sudo {{script}} restore select --storage onsite-usb homes
    sudo {{script}} restore select --storage onsite-usb --path-prefix phillipmcmahon/code homes
    {{script}} restore plan --storage onsite-usb homes
    sudo {{script}} restore list-revisions --storage onsite-usb homes
    sudo {{script}} restore run --storage onsite-usb --revision 2403 --path docs/readme.md --yes homes
    {{script}} restore plan --storage offsite-storj homes

Use --help-full for the detailed restore reference.
`,
		"{{restore_usage}}", restoreUsage(meta),
		"{{restore_commands}}", restoreShortCommandHelpBlock(),
		"{{restore_paths}}", restorePathHelp,
		"{{default_secrets_dir}}", defaultSecretsDirDisplay(rt),
	)
}

func FullRestoreUsageText(meta workflow.Metadata, rt workflow.Env) string {
	cfgDir := workflow.EffectiveConfigDir(rt)
	return scriptTemplate(meta, `Usage: {{restore_usage}}

RESTORE COMMANDS:
{{restore_commands}}

OPTIONS:
    --storage <name>        Select the named storage config (required)
    --workspace <path>     Use this exact drill workspace path
    --workspace-root <path>
                           Run/select only; derive under an existing root; cannot be combined with --workspace
    --workspace-template <template>
                           Run/select only; name the derived child folder; cannot be combined with --workspace
    --revision <id>        Required for run
    --path <path>          Run only, one quoted snapshot-relative path or glob
    --path-prefix <path>   select only; start browsing under a snapshot-relative prefix
    --limit <count>        Limit listed revisions (default: 50)
    --dry-run              run only; print planned restore without executing
    --yes                  run only; skip interactive confirmation
    --json-summary         list-revisions only; write machine-readable output
    --config-dir <path>    Override config directory (default: $HOME/.config/duplicacy-backup)
    --secrets-dir <path>   Override secrets directory (default: {{default_secrets_dir}})
    --help                 Show the concise restore help message
    --help-full            Show the detailed restore help message

BEHAVIOUR:
    operator default:
      - start with restore select for most live operator restores
      - choose a restore point first, then inspect only or restore
      - for restore actions, review the exact restore commands before confirming
    restore plan:
      - reads the selected label config
      - shows the resolved source path, storage value, config file, and applicable secrets file
      - reads the storage state file when available to show the latest known backup revision
      - shows workspace setup and listing commands
      - prints wrapper commands for full and selective restores using restore run
      - does not create directories, write Duplicacy preferences, execute duplicacy restore, or copy data back
    restore list-revisions:
      - creates a temporary Duplicacy workspace unless --workspace is supplied
      - requires --workspace to point at a workspace containing .duplicacy/preferences when supplied
      - runs duplicacy list and prints visible revisions
      - does not run duplicacy restore or copy data back
    restore run:
      - requires --revision <id>
      - when --workspace is omitted, derives a predictable workspace from a template
      - uses --workspace-root <path> to derive that predictable workspace under an existing operator-chosen parent
      - uses --workspace-template <template> to choose the derived child folder name
      - supports {label}, {storage}, {snapshot_timestamp}, {revision}, and {run_timestamp}
      - uses --workspace <path> only when you need an exact workspace path
      - creates that workspace and writes .duplicacy/preferences when needed
      - rejects the live source path, source-child workspaces, and non-empty unprepared workspaces
      - runs duplicacy restore only from the drill workspace
      - takes one snapshot-relative path or glob with --path
      - uses --yes for non-interactive execution
      - prints coloured status/progress to stderr during workspace preparation and restore execution
      - writes the final restore report to stdout, with compact Duplicacy totals on success and emitted diagnostics on failure
      - never restores over the live source path and never copies data back
    restore select:
      - requires an interactive terminal
      - is the primary operator restore flow
      - guides restore-point selection before offering inspect-only, full restore, or tree-based selective restore
      - at the restore-point prompt, enter the displayed choice number, or type a revision ID with r<id> or rev <id>
      - uses arrow keys to move through the snapshot tree
      - uses Right to expand directories and Left to collapse them
      - uses Space to select or clear the current file or subtree
      - uses Tab to switch between the tree and the primitive detail pane
      - uses g to continue with the current selection and generate the restore commands
      - uses q to cancel selection or quit inspection
      - accepts q at text prompts to cancel cleanly before execution
      - accepts "--path-prefix <path>" to start browsing from a useful subtree
      - shows the exact restore run primitives that the current selection compiles to
      - inspect-only remains read-only and does not run duplicacy restore
      - for restore actions, shows the generated restore commands and asks for confirmation
      - shows listing progress before the picker and restore progress after confirmation
      - delegates restore actions to restore run, which prepares the workspace when needed
      - when --workspace is omitted for restore actions, uses a drill workspace named from the selected restore point by default, for example <label>-<storage>-<restore-point-timestamp>-rev<id>
      - accepts --workspace-root to place that derived workspace under an existing shared-folder root
      - accepts --workspace-template to choose the derived child folder name
      - never copies data back

    expert path:
      - use restore plan, restore list-revisions, and restore run for explicit, scriptable, or incident-runbook-driven recovery
      - restore run self-prepares a predictable drill workspace when --workspace is omitted
      - pass --workspace-root when you want an existing chosen parent with a derived restore-job folder
      - pass --workspace only when you need a specific exact destination

    cancellation:
      - use q at restore select prompts or inside the picker to leave without restoring
      - answering no at the final confirmation prints the generated command report and exits without restoring
      - during an active restore, Ctrl-C cancels Duplicacy, keeps the drill workspace, does not delete restored files, and reports progress
      - cancelling before confirmation does not prepare a workspace or run duplicacy restore

CHOOSING FILES WITH --path:
{{restore_paths}}

DRILL PERMISSIONS:
{{restore_permissions}}

DEFAULT LOCATIONS:
    Config dir             : {{config_dir}}
    Secrets dir            : {{default_secrets_dir}}

SAFETY MODEL:
    Inspect restored data before copying it back. Preview with rsync --dry-run.
    The -rt preview skips symbolic links. New files can retain private modes.
    Check ownership and DSM ACLs. See docs/restore-drills.md for details.
    Use sudo for local filesystem repositories; object repositories and remote
    mounted filesystem repositories remain governed by credentials or mount
    permissions.

EXAMPLES:
    sudo {{script}} restore select --storage onsite-usb homes
    sudo {{script}} restore select --storage onsite-usb --workspace-root /volume1/restore-drills homes
    sudo {{script}} restore select --storage onsite-usb --workspace-template '{label}-{revision}-{storage}-{run_timestamp}' homes
    sudo {{script}} restore select --storage onsite-usb --path-prefix phillipmcmahon/code homes
    {{script}} restore plan --storage onsite-usb homes
    {{script}} restore plan --storage offsite-storj homes
    sudo {{script}} restore list-revisions --storage onsite-usb homes
    {{script}} restore list-revisions --storage offsite-storj --json-summary homes
    sudo {{script}} restore run --storage onsite-usb --revision 2403 --path docs/readme.md --dry-run homes
    sudo {{script}} restore run --storage onsite-usb --revision 2403 --workspace-root /volume1/restore-drills --path docs/readme.md --yes homes
    sudo {{script}} restore run --storage onsite-usb --revision 2403 --workspace-template '{label}-{revision}-{storage}-{run_timestamp}' --path docs/readme.md --yes homes
    sudo {{script}} restore run --storage onsite-usb --revision 2403 --path 'docs/*' --yes homes
    {{script}} restore plan --storage offsite-storj --config-dir /opt/etc --secrets-dir /opt/secrets homes
`,
		"{{restore_usage}}", restoreUsage(meta),
		"{{restore_commands}}", restoreCommandHelpBlock(),
		"{{restore_paths}}", restorePathHelp,
		"{{restore_permissions}}", restorePermissionsHelp,
		"{{default_secrets_dir}}", defaultSecretsDirDisplay(rt),
		"{{config_dir}}", cfgDir,
	)
}
