package answerpdf

import (
	"archive/zip"
	"bytes"
	"embed"
	"io/fs"
	"sync"
	"time"
)

// The reference document pandoc takes its styles, its page and its footer
// from (pandoc's --reference-doc). It is kept as its XML parts (reference/)
// so a change to how answers look is a readable diff, and zipped into a
// .docx once per process. Only the parts that differ from pandoc's own are
// here: the styles, the page (A4 with its margins) and the page-number
// footer; pandoc takes everything else from its built-in reference. "all:"
// because the relationship folders start with an underscore, which a plain
// embed of a directory leaves out.
//
//go:embed all:reference
var referenceParts embed.FS

// spacingFilter is the pandoc filter that puts space after lists and
// tables, which no style can (spacing.lua says why). pandoc runs Lua itself, so nothing
// is added to the sandbox for it.
//
//go:embed spacing.lua
var spacingFilter []byte

// referenceDocx is the zipped reference document, built on first use.
var referenceDocx = sync.OnceValues(func() ([]byte, error) {
	var out bytes.Buffer
	archive := zip.NewWriter(&out)
	err := fs.WalkDir(referenceParts, "reference", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := referenceParts.ReadFile(name)
		if err != nil {
			return err
		}
		// A fixed time, so the document is the same bytes in every build.
		writer, err := archive.CreateHeader(&zip.FileHeader{
			Name: name[len("reference/"):], Method: zip.Deflate, Modified: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		})
		if err != nil {
			return err
		}
		_, err = writer.Write(data)
		return err
	})
	if err != nil {
		return nil, err
	}
	if err := archive.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
})
