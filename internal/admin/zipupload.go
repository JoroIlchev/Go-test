package admin

import (
	"archive/zip"
	"errors"
	"io"
	"net/http"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"marquee/internal/media"
	"marquee/internal/store"
)

// A ZIP upload is unpacked into the library: design tools (Canva among
// them) download a multi-page design as a ZIP of numbered pictures, so the
// pages arrive in their order without unpacking by hand.

const (
	maxZipEntries = 200
	// maxZipTotal caps what one archive may unpack to, against archives that
	// expand far beyond their size.
	maxZipTotal = 8 << 30
)

func isZip(filename string) bool { return strings.EqualFold(path.Ext(filename), ".zip") }

// unpackZip stores the archive in part and adds every picture, video and
// sound in it to node n, in natural name order ("2.png" before "10.png").
func (s *Server) unpackZip(r *http.Request, part io.Reader, filename string, n *store.Node, prep string, u *store.User) ([]uploadResult, error) {
	tmp, err := s.storage.TempFile("zip-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	size, err := io.Copy(tmp, io.LimitReader(part, s.maxUpload+1))
	if err != nil {
		return nil, err
	}
	if size > s.maxUpload {
		return []uploadResult{{Name: filename, Error: "file too large"}}, nil
	}
	zr, err := zip.NewReader(tmp, size)
	if err != nil {
		return []uploadResult{{Name: filename, Error: "not a valid ZIP archive"}}, nil
	}

	base := strings.TrimSuffix(filename, path.Ext(filename))
	var files []*zip.File
	var total uint64
	for _, f := range zr.File {
		name := f.Name
		if f.FileInfo().IsDir() || strings.HasPrefix(name, "__MACOSX/") || strings.HasPrefix(path.Base(name), ".") {
			continue
		}
		if _, _, ok := media.KindOf(name); !ok {
			continue
		}
		total += f.UncompressedSize64
		files = append(files, f)
	}
	switch {
	case len(files) == 0:
		return []uploadResult{{Name: filename, Error: "the ZIP archive has no pictures, videos or sound"}}, nil
	case len(files) > maxZipEntries:
		return []uploadResult{{Name: filename, Error: "the ZIP archive has too many files"}}, nil
	case total > maxZipTotal:
		return []uploadResult{{Name: filename, Error: "file too large"}}, nil
	}
	sortNatural(files)

	nodeOf := s.nodeLookup(r)
	var results []uploadResult
	for _, f := range files {
		res := uploadResult{Name: filename + " › " + f.Name}
		kind, ext, _ := media.KindOf(f.Name)
		rc, err := f.Open()
		if err != nil {
			res.Error = "not a valid ZIP archive"
			results = append(results, res)
			continue
		}
		sha, fsize, err := s.storage.Save(rc, ext, s.maxUpload)
		rc.Close()
		if errors.Is(err, media.ErrTooLarge) {
			res.Error = "file too large"
			results = append(results, res)
			continue
		}
		if err != nil {
			// A damaged entry spoils only itself.
			res.Error = "not a valid ZIP archive"
			results = append(results, res)
			continue
		}
		m, err := s.store.CreateMedia(r.Context(), store.NewMedia{
			Node: n, Name: zipEntryName(base, f.Name), Kind: kind, SHA256: sha, Ext: ext, Size: fsize, Prep: prep, UploadedBy: u.ID,
		})
		if err != nil {
			return nil, err
		}
		s.worker.Enqueue(m.ID)
		dto := s.toMediaDTO(u, m, nodeOf)
		res.Media = &dto
		results = append(results, res)
	}
	s.audit(r, "media.upload", n.ID, filename)
	return results, nil
}

// zipEntryName names a page after its archive when the page itself is just
// a number ("Menu.zip" › "2.png" is "Menu 2").
func zipEntryName(base, entry string) string {
	name := path.Base(entry)
	name = strings.TrimSuffix(name, path.Ext(name))
	if strings.IndexFunc(name, func(r rune) bool { return !unicode.IsDigit(r) }) < 0 {
		return base + " " + name
	}
	return name
}

// sortNatural orders by name with digit runs compared as numbers.
func sortNatural(files []*zip.File) {
	sort.SliceStable(files, func(i, j int) bool { return naturalLess(files[i].Name, files[j].Name) })
}

func naturalLess(a, b string) bool {
	for a != "" && b != "" {
		if da, db := leadingDigits(a), leadingDigits(b); da != "" && db != "" {
			na, _ := strconv.ParseUint(da, 10, 64)
			nb, _ := strconv.ParseUint(db, 10, 64)
			if na != nb {
				return na < nb
			}
			a, b = a[len(da):], b[len(db):]
			continue
		}
		if ca, cb := unicode.ToLower(rune(a[0])), unicode.ToLower(rune(b[0])); ca != cb {
			return ca < cb
		}
		a, b = a[1:], b[1:]
	}
	return len(a) < len(b)
}

func leadingDigits(s string) string {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return s[:i]
}
