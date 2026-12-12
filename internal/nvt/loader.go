package nvt

import (
	"debug/elf"
	"os"
	"strings"
)

// elfInterpreter returns the PT_INTERP of a dynamically linked ELF file, or
// an empty string for static/non-ELF files.
func elfInterpreter(path string) (string, error) {
	f, err := elf.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	for _, prog := range f.Progs {
		if prog.Type != elf.PT_INTERP {
			continue
		}
		data := make([]byte, prog.Filesz)
		if _, err := prog.ReadAt(data, 0); err != nil {
			return "", err
		}
		return strings.TrimRight(string(data), "\x00"), nil
	}
	return "", nil
}

// missingLoaderHint returns a diagnostic when path is a dynamically linked
// ELF executable whose program interpreter is absent. This is the usual cause
// of "no such file or directory" when running official Linux Node.js builds
// inside Termux/Android (bionic has no /lib/ld-linux-*.so).
func missingLoaderHint(path string) string {
	interp, err := elfInterpreter(path)
	if err != nil || interp == "" {
		return ""
	}
	if _, err := os.Stat(interp); err == nil {
		return ""
	}
	return T(
		"提示: 这是 Linux/glibc 版 Node.js，需要动态加载器 %s，但当前系统没有该文件。\n"+
			"      Termux/Android 原生环境请使用 Termux 的 nodejs 包 (pkg install nodejs)，\n"+
			"      或重新执行: nvt install latest",
		"hint: this is a Linux/glibc Node.js build that needs the dynamic loader %s, but this system does not have it.\n"+
			"      On Termux/Android use the Termux nodejs package (pkg install nodejs),\n"+
			"      or run: nvt install latest",
		interp,
	)
}
