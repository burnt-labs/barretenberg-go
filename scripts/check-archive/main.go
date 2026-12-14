// Command check-archive fails when a static archive carries a section or load
// command that cmd/go refuses to link.
//
// Since go1.26.11, cmd/go scans every archive found through a #cgo LDFLAGS -L
// directory and rejects objects with embedded linker options or LTO data
// (cmd/go/internal/work/security.go, checkLinkerObjectRegion). A barretenberg
// archive that trips that scan cannot be linked by any consumer on a patched
// toolchain, so CI runs this check on every archive it builds.
//
// Rejected, matching cmd/go:
//   - ELF sections of type SHT_LLVM_LINKER_OPTIONS (.linker-options),
//     SHT_LLVM_DEPENDENT_LIBRARIES (.deplibs) or SHT_LLVM_LTO, and sections
//     named .gnu.lto_*, .gnu.debuglto_* or .llvm.lto*;
//   - Mach-O LC_LINKER_OPTION commands other than a single -l<name> or a
//     -framework/-weak_framework pair, the __GNU_LTO segment, and LTO sections.
//
// Usage:
//
//	go run ./scripts/check-archive <archive.a>...
package main

import (
	"bytes"
	"debug/elf"
	"debug/macho"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

const (
	shtLLVMLinkerOptions      = elf.SectionType(0x6fff4c01)
	shtLLVMDependentLibraries = elf.SectionType(0x6fff4c04)
	shtLLVMLTO                = elf.SectionType(0x6fff4c0c)
	lcLinkerOption            = 0x2d
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: check-archive <archive.a>...")
		os.Exit(2)
	}
	failed := false
	for _, path := range os.Args[1:] {
		findings, members, err := checkArchive(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", path, err)
			os.Exit(2)
		}
		for _, f := range findings {
			fmt.Fprintf(os.Stderr, "%s(%s): %s\n", path, f.member, f.reason)
		}
		if len(findings) > 0 {
			failed = true
			fmt.Fprintf(os.Stderr, "%s: %d disallowed section(s) or load command(s) in %d object(s)\n", path, len(findings), members)
			continue
		}
		fmt.Printf("%s: %d objects, no embedded linker options or LTO sections\n", path, members)
	}
	if failed {
		os.Exit(1)
	}
}

type finding struct {
	member string
	reason string
}

// checkArchive walks a System V/GNU or BSD ar archive and checks every object
// member. It returns the findings and the number of objects examined.
func checkArchive(path string) ([]finding, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, 0, err
	}

	magic := make([]byte, 8)
	if _, err := io.ReadFull(f, magic); err != nil || string(magic) != "!<arch>\n" {
		return nil, 0, fmt.Errorf("not an ar archive (an LFS pointer?)")
	}

	var (
		findings  []finding
		objects   int
		longNames []byte
		off       int64 = 8
	)
	for off < st.Size() {
		hdr := make([]byte, 60)
		if _, err := f.ReadAt(hdr, off); err != nil {
			return nil, 0, fmt.Errorf("member header at %d: %v", off, err)
		}
		if string(hdr[58:60]) != "`\n" {
			return nil, 0, fmt.Errorf("bad member header at %d", off)
		}
		name := strings.TrimRight(string(hdr[0:16]), " ")
		size, err := strconv.ParseInt(strings.TrimSpace(string(hdr[48:58])), 10, 64)
		if err != nil {
			return nil, 0, fmt.Errorf("bad member size at %d: %v", off, err)
		}
		dataOff := off + 60
		dataSize := size

		switch {
		case strings.HasPrefix(name, "#1/"): // BSD: name stored ahead of the data
			n, err := strconv.ParseInt(name[3:], 10, 64)
			if err != nil || n > dataSize {
				return nil, 0, fmt.Errorf("bad BSD long name at %d", off)
			}
			buf := make([]byte, n)
			if _, err := f.ReadAt(buf, dataOff); err != nil {
				return nil, 0, err
			}
			name = strings.TrimRight(string(buf), "\x00")
			dataOff += n
			dataSize -= n
		case name == "//": // GNU long-name table
			longNames = make([]byte, size)
			if _, err := f.ReadAt(longNames, dataOff); err != nil {
				return nil, 0, err
			}
		case len(name) > 1 && name[0] == '/' && name[1] >= '0' && name[1] <= '9':
			i, err := strconv.Atoi(name[1:])
			if err != nil || i >= len(longNames) {
				return nil, 0, fmt.Errorf("bad GNU long name reference %q", name)
			}
			end := bytes.Index(longNames[i:], []byte("/\n"))
			if end < 0 {
				end = bytes.IndexByte(longNames[i:], '\n')
			}
			if end < 0 {
				end = len(longNames) - i
			}
			name = string(longNames[i : i+end])
		default:
			name = strings.TrimSuffix(name, "/")
		}

		if !isIndex(name) && name != "//" {
			r := io.NewSectionReader(f, dataOff, dataSize)
			fs, isObj, err := checkObject(r)
			if err != nil {
				return nil, 0, fmt.Errorf("%s: %v", name, err)
			}
			if isObj {
				objects++
			}
			for _, reason := range fs {
				findings = append(findings, finding{member: name, reason: reason})
			}
		}

		off = dataOff + dataSize
		if off%2 == 1 {
			off++
		}
	}
	if objects == 0 {
		return nil, 0, fmt.Errorf("no ELF or Mach-O objects found")
	}
	return findings, objects, nil
}

func isIndex(name string) bool {
	switch name {
	case "", "/", "/SYM64", "__.SYMDEF", "__.SYMDEF SORTED", "__.SYMDEF_64", "__.SYMDEF_64 SORTED":
		return true
	}
	return false
}

func checkObject(r *io.SectionReader) ([]string, bool, error) {
	head := make([]byte, 4)
	if _, err := r.ReadAt(head, 0); err != nil {
		return nil, false, nil
	}
	switch {
	case bytes.Equal(head, []byte(elf.ELFMAG)):
		ef, err := elf.NewFile(r)
		if err != nil {
			return nil, false, fmt.Errorf("invalid ELF object: %v", err)
		}
		var out []string
		for _, s := range ef.Sections {
			switch {
			case s.Type == shtLLVMLinkerOptions:
				out = append(out, fmt.Sprintf("section %s (SHT_LLVM_LINKER_OPTIONS)", s.Name))
			case s.Type == shtLLVMDependentLibraries:
				out = append(out, fmt.Sprintf("section %s (SHT_LLVM_DEPENDENT_LIBRARIES)", s.Name))
			case s.Type == shtLLVMLTO:
				out = append(out, fmt.Sprintf("section %s (SHT_LLVM_LTO)", s.Name))
			case isLTOSection(s.Name):
				out = append(out, fmt.Sprintf("LTO section %s", s.Name))
			}
		}
		return out, true, nil
	case isMachO(head):
		mf, err := macho.NewFile(r)
		if err != nil {
			return nil, false, fmt.Errorf("invalid Mach-O object: %v", err)
		}
		var out []string
		for _, l := range mf.Loads {
			raw := l.Raw()
			if len(raw) >= 4 && mf.ByteOrder.Uint32(raw[:4]) == lcLinkerOption {
				if opts, ok := linkerOption(mf.ByteOrder, raw); !ok {
					out = append(out, fmt.Sprintf("LC_LINKER_OPTION %q", strings.Join(opts, " ")))
				}
			}
			if seg, ok := l.(*macho.Segment); ok && seg.Name == "__GNU_LTO" {
				out = append(out, "LTO segment __GNU_LTO")
			}
		}
		for _, s := range mf.Sections {
			if isLTOSection(s.Name) {
				out = append(out, fmt.Sprintf("LTO section %s,%s", s.Seg, s.Name))
			}
		}
		return out, true, nil
	}
	return nil, false, nil
}

func isMachO(head []byte) bool {
	le, be := binary.LittleEndian.Uint32(head), binary.BigEndian.Uint32(head)
	return le == macho.Magic32 || le == macho.Magic64 || be == macho.Magic32 || be == macho.Magic64
}

func isLTOSection(name string) bool {
	return strings.HasPrefix(name, ".gnu.lto_") ||
		strings.HasPrefix(name, ".gnu.debuglto_") ||
		strings.HasPrefix(name, ".llvm.lto")
}

// linkerOption decodes an LC_LINKER_OPTION command and reports whether cmd/go
// would accept it: one -l<name>, or -framework/-weak_framework and a name.
func linkerOption(bo binary.ByteOrder, raw []byte) ([]string, bool) {
	if len(raw) < 12 {
		return nil, false
	}
	count := bo.Uint32(raw[8:12])
	rest := raw[12:]
	var opts []string
	for i := uint32(0); i < count && i < 3; i++ {
		nul := bytes.IndexByte(rest, 0)
		if nul <= 0 {
			return opts, false
		}
		opts = append(opts, string(rest[:nul]))
		rest = rest[nul+1:]
	}
	safe := func(s string) bool {
		return s != "" && s[0] != '-' && !strings.ContainsAny(s, ":=/\\ \t\n'\"@")
	}
	switch {
	case count == 1 && len(opts) == 1:
		return opts, strings.HasPrefix(opts[0], "-l") && safe(opts[0][2:])
	case count == 2 && len(opts) == 2:
		return opts, (opts[0] == "-framework" || opts[0] == "-weak_framework") && safe(opts[1])
	}
	return opts, false
}
