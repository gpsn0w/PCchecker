// Package sys съдържа малки помощни функции за пускане на команди и четене на файлове.
package sys

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Run пуска команда и връща изхода ѝ (stdout). Грешка при липсваща програма или таймаут.
func Run(timeout time.Duration, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	if err != nil && out.Len() == 0 {
		msg := strings.TrimSpace(errb.String())
		if msg != "" {
			return "", &CmdError{Err: err, Stderr: msg}
		}
		return "", err
	}
	return out.String(), nil
}

// RunQ е Run с таймаут 10 секунди.
func RunQ(name string, args ...string) (string, error) {
	return Run(10*time.Second, name, args...)
}

// CmdError пази stderr на неуспешна команда.
type CmdError struct {
	Err    error
	Stderr string
}

func (e *CmdError) Error() string { return e.Stderr }

// Has казва дали програмата съществува в PATH.
func Has(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

// Read чете файл и маха празните места в краищата. При грешка връща "".
func Read(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// ReadInt чете цяло число от файл. При грешка връща -1.
func ReadInt(path string) int64 {
	s := Read(path)
	if s == "" {
		return -1
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return -1
	}
	return n
}

// Exists казва дали пътят съществува.
func Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// IsRoot казва дали програмата върви като root.
func IsRoot() bool { return os.Geteuid() == 0 }

// HumanBytes прави 1234567 -> "1.2 GB" (десетични единици, както пише на дисковете).
func HumanBytes(n int64) string {
	if n < 0 {
		return "?"
	}
	units := []string{"B", "KB", "MB", "GB", "TB", "PB"}
	f := float64(n)
	i := 0
	for f >= 1000 && i < len(units)-1 {
		f /= 1000
		i++
	}
	if i == 0 {
		return strconv.FormatInt(n, 10) + " B"
	}
	return strconv.FormatFloat(f, 'f', 1, 64) + " " + units[i]
}

// HumanBytesBin прави байтове в двоични единици (GiB), както се мери RAM.
func HumanBytesBin(n int64) string {
	if n < 0 {
		return "?"
	}
	units := []string{"B", "KB", "MB", "GB", "TB"}
	f := float64(n)
	i := 0
	for f >= 1024 && i < len(units)-1 {
		f /= 1024
		i++
	}
	prec := 1
	if f == float64(int64(f)) {
		prec = 0
	}
	return strconv.FormatFloat(f, 'f', prec, 64) + " " + units[i]
}
