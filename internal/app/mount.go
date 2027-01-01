package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gpsn0w/pcchecker/internal/hw"
	"github.com/gpsn0w/pcchecker/internal/sys"
)

const mntRoot = "/mnt"

// mountPoint дава място за дяла: /mnt/sda2 (само четене) или /mnt/zapis-sdb1 (запис).
func mountPoint(p hw.Disk, rw bool) string {
	name := filepath.Base(p.Path)
	if rw {
		return filepath.Join(mntRoot, "zapis-"+name)
	}
	return filepath.Join(mntRoot, name)
}

// mountPart отваря дял. rw=false — само четене (безопасно).
func mountPart(p hw.Disk, rw bool) (string, error) {
	if p.Mountpoint != "" {
		return p.Mountpoint, nil
	}
	dir := mountPoint(p, rw)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	mode := "ro"
	if rw {
		mode = "rw"
	}
	try := func(args ...string) error {
		_, err := sys.Run(30*time.Second, "mount", args...)
		return err
	}
	var err error
	switch p.FSType {
	case "ntfs":
		// ntfs3 е по-бърз; ntfs-3g е резерва (и чете и хибернирани дялове).
		if err = try("-t", "ntfs3", "-o", mode+",iocharset=utf8", p.Path, dir); err != nil {
			err = try("-t", "ntfs-3g", "-o", mode, p.Path, dir)
		}
	case "vfat":
		err = try("-t", "vfat", "-o", mode+",utf8", p.Path, dir)
	case "ext4", "ext3", "ext2", "xfs", "btrfs":
		o := mode
		if !rw && (p.FSType == "ext4" || p.FSType == "ext3") {
			o += ",noload" // не пипа журнала
		}
		err = try("-o", o, p.Path, dir)
	default:
		err = try("-o", mode, p.Path, dir)
	}
	if err != nil {
		os.Remove(dir)
		return "", explainMountErr(p, err)
	}
	return dir, nil
}

func explainMountErr(p hw.Disk, err error) error {
	m := err.Error()
	switch {
	case strings.Contains(m, "hibernat") || strings.Contains(m, "unclean") || strings.Contains(m, "Windows is hibernated"):
		return fmt.Errorf("Windows не е изключен напълно (\"Бързо стартиране\" или хибернация). За четене ще стане, но за запис: "+
			"влез в Windows и изключи с Shift + Изключване, или ползвай \"Поправка > Поправи NTFS\". (%s)", m)
	case strings.Contains(m, "wrong fs type") || strings.Contains(m, "unknown filesystem"):
		return fmt.Errorf("файловата система \"%s\" не се разпознава или е повредена (%s)", p.FSType, m)
	}
	return err
}

// unmountAll затваря всичко под /mnt и BitLocker дяловете.
func unmountAll() (bool, string) {
	sys.RunQ("sync")
	var done, fail []string
	out, _ := sys.RunQ("findmnt", "-rn", "-o", "TARGET")
	var targets []string
	for _, t := range strings.Split(out, "\n") {
		if strings.HasPrefix(t, mntRoot+"/") {
			targets = append(targets, t)
		}
	}
	// най-дълбоките първи
	for i := len(targets) - 1; i >= 0; i-- {
		t := targets[i]
		if _, err := sys.Run(30*time.Second, "umount", t); err != nil {
			fail = append(fail, t+": "+err.Error())
		} else {
			done = append(done, t)
			os.Remove(t)
		}
	}
	maps, _ := filepath.Glob("/dev/mapper/bitlk-*")
	for _, m := range maps {
		if _, err := sys.RunQ("cryptsetup", "close", filepath.Base(m)); err == nil {
			done = append(done, m)
		}
	}
	msg := ""
	if len(done) > 0 {
		msg += "Затворени:\n  " + strings.Join(done, "\n  ") + "\n\n"
	}
	if len(fail) > 0 {
		msg += "Не успях да затворя (някоя програма ги ползва още):\n  " + strings.Join(fail, "\n  ") + "\n"
		return false, msg
	}
	if msg == "" {
		msg = "Нямаше отворени дялове."
	}
	return true, msg + "Сега спокойно можеш да извадиш външните дискове и флашки."
}

// unlockBitLocker отключва дял с ключ за възстановяване (48 цифри) или парола. Само за четене.
func unlockBitLocker(p hw.Disk, key string) (hw.Disk, error) {
	name := "bitlk-" + filepath.Base(p.Path)
	dev := "/dev/mapper/" + name
	if !sys.Exists(dev) {
		cmd := fmt.Sprintf("printf '%%s' %s | cryptsetup open --type bitlk --readonly --key-file=- %s %s",
			shq(key), shq(p.Path), shq(name))
		if _, err := sys.Run(60*time.Second, "bash", "-c", cmd); err != nil {
			return p, fmt.Errorf("ключът не става или дялът не се отключва: %v", err)
		}
	}
	fs, _ := sys.RunQ("blkid", "-o", "value", "-s", "TYPE", dev)
	return hw.Disk{Name: name, Path: dev, FSType: strings.TrimSpace(fs), Size: p.Size}, nil
}

func shq(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// normalizeRecoveryKey прави "123456 123456 ..." -> "123456-123456-...".
func normalizeRecoveryKey(s string) string {
	var digits strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
	}
	d := digits.String()
	if len(d) != 48 {
		return s // може да е парола, не ключ
	}
	var parts []string
	for i := 0; i < 48; i += 6 {
		parts = append(parts, d[i:i+6])
	}
	return strings.Join(parts, "-")
}
