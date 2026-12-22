// Package collect reads system state from procfs and sysfs.
//
// Paths go through ProcRoot and SysRoot so tests can point them at fixtures.
package collect

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

var (
	ProcRoot = "/proc"
	SysRoot  = "/sys"
)

func proc(p ...string) string { return filepath.Join(append([]string{ProcRoot}, p...)...) }
func sys(p ...string) string  { return filepath.Join(append([]string{SysRoot}, p...)...) }

func readStr(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func readInt(p string) (int64, bool) {
	v, err := strconv.ParseInt(readStr(p), 10, 64)
	return v, err == nil
}

// hwmonByName returns the hwmon dir whose name file matches, or "".
func hwmonByName(name string) string {
	dirs, _ := filepath.Glob(sys("class/hwmon/hwmon*"))
	for _, d := range dirs {
		if readStr(d+"/name") == name {
			return d
		}
	}
	return ""
}
