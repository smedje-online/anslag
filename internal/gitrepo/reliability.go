package gitrepo

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type gitSetting struct {
	key      string
	value    string
	hasValue bool
}

func (s gitSetting) argument() string {
	if s.hasValue {
		return s.key + "=" + s.value
	}
	return s.key
}

// configSettings returns all matches in Git's precedence order, with includes
// and worktree configuration resolved in the original discovery context.
func (g git) configSettings(pattern string, options ...string) ([]gitSetting, error) {
	args := append([]string{"config", "--null", "--includes"}, options...)
	out, err := g.run(append(args, "--get-regexp", pattern)...)
	if isGitExit(err, 1) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var settings []gitSetting
	for out != "" {
		record, rest, terminated := strings.Cut(out, "\x00")
		if !terminated {
			return nil, errors.New("incomplete Git config record")
		}
		key, value, hasValue := strings.Cut(record, "\n")
		settings = append(settings, gitSetting{key, value, hasValue})
		out = rest
	}
	return settings, nil
}

func readComparisonSettings(client git) (map[string]bool, error) {
	failure := &Problem{Inspection, "Could not read the Git checkout and filter settings. Check the Git configuration."}
	boolean, err := client.configSettings(`^(core\.sparsecheckout|filter\..*\.required)$`, "--type=bool")
	if err != nil {
		return nil, failure
	}
	active := make(map[string]bool)
	sparse := false
	for _, setting := range boolean {
		if setting.key == "core.sparsecheckout" {
			sparse = setting.value == "true"
		} else {
			active[filterName(setting.key, ".required")] = setting.value == "true"
		}
	}
	if sparse {
		return nil, &Problem{Inspection, "Cannot reliably inspect a sparse checkout. Use a full checkout to run anslag status."}
	}

	commands, err := client.configSettings(`^filter\..*\.(clean|process)$`)
	if err != nil {
		return nil, failure
	}
	clean := make(map[string]bool)
	process := make(map[string]bool)
	for _, setting := range commands {
		if !setting.hasValue {
			return nil, failure
		}
		needsFilter := setting.value != ""
		if strings.HasSuffix(setting.key, ".clean") {
			clean[filterName(setting.key, ".clean")] = needsFilter
		} else {
			process[filterName(setting.key, ".process")] = needsFilter
		}
	}
	for name, needed := range clean {
		if _, processDefined := process[name]; needed && !processDefined {
			active[name] = true
		}
	}
	for name, needed := range process {
		if needed {
			active[name] = true
		}
	}
	for name, needed := range active {
		if !needed {
			delete(active, name)
		}
	}
	return active, nil
}

func filterName(key, suffix string) string {
	return strings.TrimSuffix(strings.TrimPrefix(key, "filter."), suffix)
}

func validateComparison(client git, args []string, filters map[string]bool) error {
	fail := &Problem{Inspection, "Could not validate tracked paths for Git status. Check the index and file permissions."}
	files, err := client.run(append(args, "ls-files", "-v", "--cached", "--sparse", "-z")...)
	if err != nil {
		return fail
	}
	var paths strings.Builder
	for files != "" {
		record, rest, terminated := strings.Cut(files, "\x00")
		if !terminated || len(record) < 3 || record[1] != ' ' {
			return fail
		}
		switch tag := record[0]; {
		case tag == 'S' || tag == 's':
			return &Problem{Inspection, "Cannot reliably inspect a sparse checkout or skip-worktree paths. Use a full checkout without skip-worktree entries."}
		case tag >= 'a' && tag <= 'z':
			return &Problem{Inspection, "Cannot reliably inspect paths marked assume-unchanged. Clear those flags before running anslag status."}
		}
		if len(filters) != 0 {
			paths.WriteString(record[2:])
			paths.WriteByte(0)
		}
		files = rest
	}
	if paths.Len() == 0 {
		return nil
	}
	return checkFilters(client, args, paths.String(), filters)
}

func checkFilters(client git, args []string, paths string, filters map[string]bool) error {
	fail := &Problem{Inspection, "Could not resolve Git filter attributes. Check the attribute files and file permissions."}
	// --all omits unspecified attributes, unlike a query for just "filter",
	// which cannot distinguish an unspecified attribute from that literal name.
	out, err := client.runWithInput(paths, append(args, "check-attr", "--all", "--stdin", "-z")...)
	if err != nil {
		return fail
	}
	for out != "" {
		path, rest, havePath := strings.Cut(out, "\x00")
		attr, rest, haveAttr := strings.Cut(rest, "\x00")
		value, rest, haveValue := strings.Cut(rest, "\x00")
		if !havePath || !haveAttr || !haveValue {
			return fail
		}
		out = rest
		if attr != "filter" || !filters[value] {
			continue
		}
		local, err := filepath.Localize(path)
		if err != nil {
			return fail
		}
		info, err := os.Lstat(filepath.Join(client.dir, local))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			// A deleted file does not need a content comparison.
		case err != nil:
			return fail
		case info.Mode().IsRegular():
			message := "Cannot reliably inspect " + strconv.Quote(path) + " without a Git filter. Use a checkout that does not require the filter."
			return &Problem{Inspection, message}
		}
	}
	return nil
}
