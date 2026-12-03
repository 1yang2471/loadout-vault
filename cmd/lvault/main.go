package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"loadout-vault/internal/lolcfg"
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
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `LoadoutVault - settings snapshots for League of Legends (CN client)

Usage:
  lvault detect
  lvault snapshot [--dir <install|Game/Config>] [--out file.lvs] [--include-items] [--include-tft]
  lvault plan     <file.lvs> [--dir <install|Game/Config>] [--include-hardware]
  lvault restore  <file.lvs> [--dir <install|Game/Config>] [--include-hardware] [--backup dir] [--yes]`)
}

func cmdDetect(args []string) {
	fs := flag.NewFlagSet("detect", flag.ExitOnError)
	dir := fs.String("dir", "", "extra install root or Game/Config directory")
	fs.Parse(reorderArgs(args, map[string]bool{"dir": true}))

	var installs []lolcfg.Install
	var err error
	if *dir != "" {
		cfg, err := resolveConfigDir(*dir)
		if err != nil {
			fatal(err)
		}
		installs = []lolcfg.Install{{Root: filepath.Dir(filepath.Dir(cfg)), ConfigDir: cfg, Region: "TENCENT"}}
	} else {
		installs, err = lolcfg.DetectInstalls()
		if err != nil {
			fatal(err)
		}
	}
	if len(installs) == 0 {
		fmt.Println("no CN client install found; pass --dir <install root>")
		return
	}
	for _, inst := range installs {
		fmt.Printf("root:   %s\nconfig: %s\nregion: %s\n\n", inst.Root, inst.ConfigDir, inst.Region)
	}
}

func cmdSnapshot(args []string) {
	fs := flag.NewFlagSet("snapshot", flag.ExitOnError)
	dir := fs.String("dir", "", "install root or Game/Config directory")
	out := fs.String("out", "", "output snapshot (.lvs)")
	includeItems := fs.Bool("include-items", false, "also include ItemSets.json")
	includeTFT := fs.Bool("include-tft", false, "also include TFT team plans")
	fs.Parse(reorderArgs(args, map[string]bool{"dir": true, "out": true}))

	cfg, region := findInstall(*dir)
	snap, err := lolcfg.CreateSnapshot(cfg, region, lolcfg.SnapshotOptions{
		IncludeItemSets: *includeItems,
		IncludeTFT:      *includeTFT,
	})
	if err != nil {
		fatal(err)
	}
	name := *out
	if name == "" {
		name = "loadout-" + time.Now().Format("20060102-150405") + ".lvs"
	}
	if err := snap.Save(name); err != nil {
		fatal(err)
	}
	fmt.Printf("snapshot: %s\nfiles:    %d\nversion:  %s\nresolution: %s\n",
		name, len(snap.Files), snap.Manifest.CfgVersion, snap.Manifest.Resolution)
}

func cmdPlan(args []string) {
	fs := flag.NewFlagSet("plan", flag.ExitOnError)
	dir := fs.String("dir", "", "install root or Game/Config directory")
	includeHardware := fs.Bool("include-hardware", false, "also migrate resolution/window/quality keys")
	fs.Parse(reorderArgs(args, map[string]bool{"dir": true}))
	if fs.NArg() != 1 {
		usage()
		os.Exit(2)
	}
	snap, err := lolcfg.LoadSnapshot(fs.Arg(0))
	if err != nil {
		fatal(err)
	}
	cfg, _ := findInstall(*dir)
	target, err := readFileSet(cfg)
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
	fs.Parse(reorderArgs(args, map[string]bool{"dir": true, "backup": true}))
	if fs.NArg() != 1 {
		usage()
		os.Exit(2)
	}
	snap, err := lolcfg.LoadSnapshot(fs.Arg(0))
	if err != nil {
		fatal(err)
	}
	cfg, _ := findInstall(*dir)
	target, err := readFileSet(cfg)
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
		EnsureClosed: checkClientClosed,
	})
	if err != nil {
		fatal(err)
	}
	fmt.Printf("\nwritten: %v\nbackup:  %s\n", result.Written, backup)
}

// findInstall returns the config dir and region, or exits with a helpful list.
func findInstall(dir string) (string, string) {
	if dir != "" {
		cfg, err := resolveConfigDir(dir)
		if err != nil {
			fatal(err)
		}
		return cfg, "TENCENT"
	}
	installs, err := lolcfg.DetectInstalls()
	if err != nil {
		fatal(err)
	}
	switch len(installs) {
	case 0:
		fatal(fmt.Errorf("no CN client install found; pass --dir <install root>"))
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
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(filepath.Join(abs, "game.cfg")); err == nil {
		return abs, nil
	}
	cfg := filepath.Join(abs, "Game", "Config")
	if _, err := os.Stat(filepath.Join(cfg, "game.cfg")); err == nil {
		return cfg, nil
	}
	return "", fmt.Errorf("not a League config directory: %s", abs)
}

func readFileSet(dir string) (lolcfg.FileSet, error) {
	var out lolcfg.FileSet
	read := func(name string, required bool) ([]byte, error) {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			if os.IsNotExist(err) && !required {
				return nil, nil
			}
			return nil, err
		}
		return data, nil
	}
	var err error
	if out.GameCFG, err = read(lolcfg.FileGameCFG, true); err != nil {
		return out, err
	}
	if out.Persisted, err = read(lolcfg.FilePersisted, true); err != nil {
		return out, err
	}
	if out.InputINI, err = read(lolcfg.FileInputINI, false); err != nil {
		return out, err
	}
	return out, nil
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

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}

// reorderArgs moves flags (and their values) before positional arguments,
// because the standard flag package stops parsing at the first positional.
func reorderArgs(args []string, valueFlags map[string]bool) []string {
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
			i++
			flags = append(flags, args[i])
		}
	}
	return append(flags, positional...)
}
