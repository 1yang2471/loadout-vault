package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"loadout-vault/internal/lockfile"
	"loadout-vault/internal/lolcfg"
	"loadout-vault/internal/osinput"
	"loadout-vault/internal/riotclient"
	"loadout-vault/internal/winproc"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "detect":
		cmdDetect(os.Args[2:])
	case "snapshot":
		cmdSnapshot(os.Args[2:])
	case "plan":
		cmdPlan(os.Args[2:])
	case "restore":
		cmdRestore(os.Args[2:])
	case "schema":
		cmdSchema(os.Args[2:])
	case "diff":
		cmdDiff(os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `LoadoutVault - settings snapshots for League of Legends (CN / international client)

Usage:
  lvault detect
  lvault snapshot [--dir <install|Game/Config|Config>] [--out file.lvs] [--dpi 800] [--mouse <model>] [--force]
  lvault plan     <file.lvs> [--dir <install|Game/Config|Config>] [--include-hardware]
  lvault restore  <file.lvs> [--dir <install|Game/Config|Config>] [--include-hardware] [--backup dir] [--yes]
  lvault schema   [--dir <install|Game/Config|Config>] [--json]
  lvault diff     <file.lvs> [--dir <install|Game/Config|Config>] [--json]

--dpi accepts 1-32000. --out refuses to overwrite an existing file unless
--force is given. restore --backup defaults to loadout-backups/<timestamp>.
schema and diff are read-only diagnostics: they print setting names and types,
never setting values.`)
}

func cmdDetect(args []string) {
	fs := flag.NewFlagSet("detect", flag.ExitOnError)
	dir := fs.String("dir", "", "extra install root or Game/Config directory")
	ordered, err := reorderArgs(args, map[string]bool{"dir": true})
	if err != nil {
		fatal(err)
	}
	fs.Parse(ordered)

	var installs []lolcfg.Install
	if *dir != "" {
		cfg, err := resolveConfigDir(*dir)
		if err != nil {
			fatal(err)
		}
		inst, ok := lolcfg.InstallForConfigDir(cfg)
		if !ok {
			fatal(fmt.Errorf("not a League config directory: %s", cfg))
		}
		installs = []lolcfg.Install{inst}
	} else {
		installs, err = lolcfg.DetectInstalls()
		if err != nil {
			fatal(err)
		}
	}
	if len(installs) == 0 {
		fmt.Println("no League client install found; pass --dir <install root>")
		return
	}
	for _, inst := range installs {
		fmt.Printf("root:    %s\nconfig:  %s\nregion:  %s（%s）\n", inst.Root, inst.ConfigDir, inst.Region, lolcfg.RegionName(inst.Region))
		if acct, err := riotclient.CurrentAccount(inst.Root); err == nil {
			line := "account: " + acct.Name
			if acct.Platform != "" {
				line += " · " + riotclient.PlatformName(acct.Platform) + "（" + acct.Platform + "）"
			}
			fmt.Println(line)
		} else {
			fmt.Printf("account: 读不到（%v）\n", err)
		}
		fmt.Println()
	}
}

func cmdSnapshot(args []string) {
	fs := flag.NewFlagSet("snapshot", flag.ExitOnError)
	dir := fs.String("dir", "", "install root or Game/Config directory")
	out := fs.String("out", "", "output snapshot (.lvs)")
	dpi := fs.Int("dpi", 0, "mouse DPI (optional, metadata only)")
	mouse := fs.String("mouse", "", "mouse model (optional, metadata only)")
	force := fs.Bool("force", false, "overwrite an existing output file")
	ordered, err := reorderArgs(args, map[string]bool{"dir": true, "out": true, "dpi": true, "mouse": true})
	if err != nil {
		fatal(err)
	}
	fs.Parse(ordered)

	if err := validateDPI(*dpi); err != nil {
		fatal(err)
	}
	cfg, region := findInstall(*dir)
	release := lockInstance(cfg)
	defer release()
	ctx := lolcfg.SnapshotContext{DPI: *dpi, Mouse: *mouse}
	if ptr, err := osinput.ReadPointer(); err == nil {
		ctx.OSPointerSpeed = ptr.Speed
		accel := ptr.Accel
		ctx.OSAccel = &accel
	}
	if display, err := osinput.ReadDisplay(); err == nil {
		ctx.Desktop = &lolcfg.DesktopContext{
			Width:        display.Width,
			Height:       display.Height,
			RefreshHz:    display.RefreshHz,
			ScalePercent: display.ScalePercent,
		}
	}
	opts := lolcfg.SnapshotOptions{}
	if !ctx.Empty() {
		opts.Context = &ctx
	}
	snap, err := lolcfg.CreateSnapshot(cfg, region, opts)
	if err != nil {
		fatal(err)
	}
	name := *out
	if name == "" {
		name = "loadout-" + time.Now().Format("20060102-150405") + ".lvs"
	}
	if err := checkSnapshotOutput(name, *force); err != nil {
		fatal(err)
	}
	if err := snap.Save(name); err != nil {
		fatal(err)
	}
	fmt.Printf("snapshot: %s\nfiles:    %d\nversion:  %s\nresolution: %s\n",
		name, len(snap.Files), snap.Manifest.CfgVersion, snap.Manifest.Resolution)
}

// validateDPI keeps the optional metadata inside the range the site and the
// snapshot docs accept; 0 means "not provided".
func validateDPI(dpi int) error {
	if dpi != 0 && (dpi < 1 || dpi > 32000) {
		return fmt.Errorf("--dpi must be 1-32000 (got %d)", dpi)
	}
	return nil
}

// checkSnapshotOutput refuses to replace an existing snapshot without --force.
func checkSnapshotOutput(path string, force bool) error {
	if force || path == "" {
		return nil
	}
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("%s is a directory", path)
	}
	return fmt.Errorf("%s already exists; pass --force to overwrite", path)
}

func cmdPlan(args []string) {
	fs := flag.NewFlagSet("plan", flag.ExitOnError)
	dir := fs.String("dir", "", "install root or Game/Config directory")
	includeHardware := fs.Bool("include-hardware", false, "also migrate resolution/window/quality keys")
	ordered, err := reorderArgs(args, map[string]bool{"dir": true})
	if err != nil {
		fatal(err)
	}
	fs.Parse(ordered)
	if fs.NArg() != 1 {
		usage()
		os.Exit(2)
	}
	snap, err := lolcfg.LoadSnapshot(fs.Arg(0))
	if err != nil {
		fatal(err)
	}
	cfg, _ := findInstall(*dir)
	target, err := lolcfg.ReadFileSet(cfg)
	if err != nil {
		fatal(err)
	}
	plan, err := lolcfg.BuildPlan(fileSetFromSnapshot(snap), target, lolcfg.Options{IncludeHardware: *includeHardware})
	if err != nil {
		fatal(err)
	}
	printPlan(plan)
}

func cmdRestore(args []string) {
	fs := flag.NewFlagSet("restore", flag.ExitOnError)
	dir := fs.String("dir", "", "install root or Game/Config directory")
	includeHardware := fs.Bool("include-hardware", false, "also migrate resolution/window/quality keys")
	backupDir := fs.String("backup", "", "backup directory (default: loadout-backups/<timestamp>)")
	yes := fs.Bool("yes", false, "actually write; without it this is a dry run")
	ordered, err := reorderArgs(args, map[string]bool{"dir": true, "backup": true})
	if err != nil {
		fatal(err)
	}
	fs.Parse(ordered)
	if fs.NArg() != 1 {
		usage()
		os.Exit(2)
	}
	cfg, _ := findInstall(*dir)
	release := lockInstance(cfg)
	defer release()
	snap, err := lolcfg.LoadSnapshot(fs.Arg(0))
	if err != nil {
		fatal(err)
	}
	target, err := lolcfg.ReadFileSet(cfg)
	if err != nil {
		fatal(err)
	}
	plan, err := lolcfg.BuildPlan(fileSetFromSnapshot(snap), target, lolcfg.Options{IncludeHardware: *includeHardware})
	if err != nil {
		fatal(err)
	}
	printPlan(plan)
	if !*yes {
		fmt.Println("\ndry run: pass --yes to write these changes")
		return
	}
	backup := *backupDir
	if backup == "" {
		backup = filepath.Join("loadout-backups", time.Now().Format("20060102-150405"))
	}
	result, err := lolcfg.ApplyPlan(plan, cfg, lolcfg.ApplyOptions{
		BackupDir:    backup,
		EnsureClosed: winproc.CheckClosed,
	})
	if err != nil {
		fatal(err)
	}
	fmt.Printf("\nwritten: %v\nbackup:  %s\n", result.Written, backup)
	if result.Warning != "" {
		fmt.Fprintln(os.Stderr, "warning:", result.Warning)
	}
}

// cmdSchema prints the structure of the installed settings files. It takes the
// same install lock as snapshot/restore so a restore cannot be read halfway
// through, but it writes no settings file.
func cmdSchema(args []string) {
	fs := flag.NewFlagSet("schema", flag.ExitOnError)
	dir := fs.String("dir", "", "install root or Game/Config directory")
	asJSON := fs.Bool("json", false, "print the schema as JSON")
	ordered, err := reorderArgs(args, map[string]bool{"dir": true})
	if err != nil {
		fatal(err)
	}
	fs.Parse(ordered)
	if fs.NArg() != 0 {
		usage()
		os.Exit(2)
	}

	cfg, _ := findInstall(*dir)
	release := lockInstance(cfg)
	defer release()

	files, err := lolcfg.ReadFileSet(cfg)
	if err != nil {
		fatal(err)
	}
	schema, err := lolcfg.BuildSchema(files)
	if err != nil {
		fatal(err)
	}
	if *asJSON {
		printJSON(schema)
		return
	}
	printSchema(os.Stdout, cfg, schema)
}

// cmdDiff compares a snapshot's structure (old) with the current install (new).
func cmdDiff(args []string) {
	fs := flag.NewFlagSet("diff", flag.ExitOnError)
	dir := fs.String("dir", "", "install root or Game/Config directory")
	asJSON := fs.Bool("json", false, "print the diff as JSON")
	ordered, err := reorderArgs(args, map[string]bool{"dir": true})
	if err != nil {
		fatal(err)
	}
	fs.Parse(ordered)
	if fs.NArg() != 1 {
		usage()
		os.Exit(2)
	}

	cfg, _ := findInstall(*dir)
	release := lockInstance(cfg)
	defer release()

	snap, err := lolcfg.LoadSnapshot(fs.Arg(0))
	if err != nil {
		fatal(err)
	}
	snapSchema, err := lolcfg.BuildSchema(snap.FileSet())
	if err != nil {
		fatal(err)
	}
	files, err := lolcfg.ReadFileSet(cfg)
	if err != nil {
		fatal(err)
	}
	current, err := lolcfg.BuildSchema(files)
	if err != nil {
		fatal(err)
	}
	diff := lolcfg.DiffSchema(snapSchema, current)
	if *asJSON {
		printJSON(diff)
		return
	}
	fmt.Printf("snapshot: %s\n", fs.Arg(0))
	printSchemaDiff(os.Stdout, diff)
}

// findInstall returns the config dir and region, or exits with a helpful list.
func findInstall(dir string) (string, string) {
	if dir != "" {
		cfg, err := resolveConfigDir(dir)
		if err != nil {
			fatal(err)
		}
		return cfg, lolcfg.RegionOf(cfg)
	}
	installs, err := lolcfg.DetectInstalls()
	if err != nil {
		fatal(err)
	}
	switch len(installs) {
	case 0:
		fatal(fmt.Errorf("no League client install found; pass --dir <install root>"))
	case 1:
		return installs[0].ConfigDir, installs[0].Region
	default:
		fmt.Fprintln(os.Stderr, "multiple installs found; pass --dir:")
		for _, inst := range installs {
			fmt.Fprintf(os.Stderr, "  %s\n", inst.ConfigDir)
		}
		os.Exit(2)
	}
	return "", ""
}

func resolveConfigDir(p string) (string, error) {
	cfg, ok := lolcfg.ResolveConfigDir(p)
	if !ok {
		return "", fmt.Errorf("not a League config directory: %s", p)
	}
	return cfg, nil
}

func fileSetFromSnapshot(s *lolcfg.Snapshot) lolcfg.FileSet {
	return lolcfg.FileSet{
		GameCFG:   s.Files[lolcfg.FileGameCFG],
		InputINI:  s.Files[lolcfg.FileInputINI],
		Persisted: s.Files[lolcfg.FilePersisted],
	}
}

func printPlan(plan *lolcfg.Plan) {
	counts := map[lolcfg.Action]int{}
	for _, c := range plan.Changes {
		counts[c.Action]++
		switch c.Action {
		case lolcfg.ActionUpdate:
			fmt.Printf("update  %-38s %s.%s: %s -> %s\n", c.File, c.Section, c.Key, c.Old, c.New)
		case lolcfg.ActionAdd:
			fmt.Printf("add     %-38s %s.%s = %s\n", c.File, c.Section, c.Key, c.New)
		case lolcfg.ActionKeepHardware:
			fmt.Printf("keep    %-38s %s.%s = %s (hardware-bound; snapshot has %s)\n", c.File, c.Section, c.Key, c.New, c.Source)
		case lolcfg.ActionKeepVersion:
			fmt.Printf("keep    %-38s %s.%s = %s (schema version)\n", c.File, c.Section, c.Key, c.New)
		case lolcfg.ActionSkipVersion:
			fmt.Printf("skip    %-38s %s.%s (snapshot %s; %s)\n", c.File, c.Section, c.Key, c.Source, c.Reason)
		case lolcfg.ActionSkipSection:
			fmt.Printf("skip    %-38s %s.%s (snapshot %s; %s)\n", c.File, c.Section, c.Key, c.Source, c.Reason)
		}
	}
	fmt.Printf("\nsummary: %d update, %d add, %d kept, %d skipped\n",
		counts[lolcfg.ActionUpdate], counts[lolcfg.ActionAdd],
		counts[lolcfg.ActionKeepHardware]+counts[lolcfg.ActionKeepVersion],
		counts[lolcfg.ActionSkipVersion]+counts[lolcfg.ActionSkipSection])
}

func printJSON(v any) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		fatal(err)
	}
	fmt.Println(string(data))
}

func printSchema(w io.Writer, configDir string, schema *lolcfg.Schema) {
	fmt.Fprintf(w, "config:   %s\n", configDir)
	fmt.Fprintf(w, "version:  %s\n", schemaVersionLabel(schema.Version))
	fmt.Fprintf(w, "hash:     %s\n", schema.Hash)
	fmt.Fprintf(w, "files:    %d\n", len(schema.Files))
	fmt.Fprintf(w, "sections: %d\n", schema.SectionCount())
	fmt.Fprintf(w, "keys:     %d\n", schema.KeyCount())
	for _, f := range schema.Files {
		fmt.Fprintf(w, "  %-24s %3d sections, %4d keys\n", f.Name, len(f.Sections), schemaFileKeyCount(f))
	}
}

// maxSchemaDiffChanges bounds the text diff; the JSON form is never truncated.
const maxSchemaDiffChanges = 200

func printSchemaDiff(w io.Writer, diff lolcfg.SchemaDiff) {
	fmt.Fprintf(w, "version:     %s -> %s\n", schemaVersionLabel(diff.OldVersion), schemaVersionLabel(diff.NewVersion))
	fmt.Fprintf(w, "added:       %d\n", len(diff.Added))
	fmt.Fprintf(w, "removed:     %d\n", len(diff.Removed))
	fmt.Fprintf(w, "typeChanged: %d\n", len(diff.TypeChanged))
	for _, name := range diff.AddedFiles {
		fmt.Fprintf(w, "file added:   %s\n", name)
	}
	for _, name := range diff.RemovedFiles {
		fmt.Fprintf(w, "file removed: %s\n", name)
	}

	total := len(diff.Added) + len(diff.Removed) + len(diff.TypeChanged)
	printed := 0
	print := func(prefix, line string) {
		if printed >= maxSchemaDiffChanges {
			return
		}
		fmt.Fprintf(w, "%s %s\n", prefix, line)
		printed++
	}
	for _, c := range diff.Added {
		print("+", schemaChangeLocation(c)+" ("+c.NewType+")")
	}
	for _, c := range diff.Removed {
		print("-", schemaChangeLocation(c)+" ("+c.OldType+")")
	}
	for _, c := range diff.TypeChanged {
		print("~", fmt.Sprintf("%s (%s -> %s)", schemaChangeLocation(c), c.OldType, c.NewType))
	}
	if remaining := total - printed; remaining > 0 {
		fmt.Fprintf(w, "\n%d more changes not shown (limit %d)\n", remaining, maxSchemaDiffChanges)
	}
}

// schemaChangeLocation renders file[:group] Section.Key.
func schemaChangeLocation(c lolcfg.SchemaChange) string {
	file := c.File
	if c.Group != "" {
		file += ":" + c.Group
	}
	return file + " " + c.Section + "." + c.Key
}

func schemaVersionLabel(version string) string {
	if strings.TrimSpace(version) == "" {
		return "(unknown)"
	}
	return version
}

func schemaFileKeyCount(f lolcfg.SchemaFile) int {
	n := 0
	for _, sec := range f.Sections {
		n += len(sec.Keys)
	}
	return n
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}

// lockInstance takes the cross-process lock shared with the GUI for one install.
// Snapshot and restore touch the same files the GUI does, so they must not
// overlap.
func lockInstance(configDir string) func() {
	lock, err := lockfile.Acquire(lockfile.PathForConfigDir(configDir))
	if err != nil {
		if errors.Is(err, lockfile.ErrBusy) {
			fatal(fmt.Errorf("another LoadoutVault process is using the settings; try again later"))
		}
		fatal(err)
	}
	return func() { _ = lock.Release() }
}

// numericValueFlags take a number as their value. The flag package itself
// accepts a negative literal, but reorderArgs has to let it through instead of
// mistaking "-1" for another flag.
var numericValueFlags = map[string]bool{"dpi": true}

// negativeNumber reports whether s is a negative integer literal such as "-1"
// or "-800".
func negativeNumber(s string) bool {
	if len(s) < 2 || s[0] != '-' {
		return false
	}
	_, err := strconv.Atoi(s)
	return err == nil
}

// reorderArgs moves flags (and their values) before positional arguments,
// because the standard flag package stops parsing at the first positional.
// A value flag followed by another flag is reported as a missing value: after
// reordering, flag.Parse would otherwise consume "--force" as --out's value.
func reorderArgs(args []string, valueFlags map[string]bool) ([]string, error) {
	var flags, positional []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") || a == "-" {
			positional = append(positional, a)
			continue
		}
		flags = append(flags, a)
		name := strings.TrimLeft(a, "-")
		if eq := strings.Index(name, "="); eq >= 0 {
			name = name[:eq]
		}
		if !strings.Contains(a, "=") && valueFlags[name] && i+1 < len(args) {
			next := args[i+1]
			if strings.HasPrefix(next, "-") && next != "-" && !(numericValueFlags[name] && negativeNumber(next)) {
				return nil, fmt.Errorf("%s requires a value, got the flag %q", a, next)
			}
			i++
			flags = append(flags, args[i])
		}
	}
	return append(flags, positional...), nil
}
