package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/trevor-vaughan/lola-go/internal/testenv"
)

var _ = Describe("release archives", func() {
	mtime := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	var files []file
	BeforeEach(func() {
		testenv.Isolate()
		files = []file{
			{name: "lola", mode: 0o755, data: []byte("binary")},
			{name: "README.md", mode: 0o644, data: []byte("readme")},
			{name: "LICENSE", mode: 0o644, data: []byte("license")},
			{name: "third_party/liquid/LICENSE", mode: 0o644, data: []byte("liquid")},
		}
	})

	It("writes a tar.gz whose entries are sorted, owned by 0:0 and stamped with the commit time", func() {
		var buf bytes.Buffer
		Expect(writeTarGz(&buf, files, mtime)).To(Succeed())
		Expect(files[0].name).To(Equal("lola"), "the caller's slice keeps its order")

		gz, err := gzip.NewReader(bytes.NewReader(buf.Bytes()))
		Expect(err).NotTo(HaveOccurred())
		Expect(gz.Name).To(BeEmpty())
		Expect(gz.ModTime).To(BeZero())
		tr := tar.NewReader(gz)
		var names []string
		contents := map[string]string{}
		for {
			hdr, err := tr.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			Expect(err).NotTo(HaveOccurred())
			names = append(names, hdr.Name)
			Expect(hdr.Typeflag).To(Equal(byte(tar.TypeReg)), hdr.Name)
			Expect(hdr.Uid).To(BeZero(), hdr.Name)
			Expect(hdr.Gid).To(BeZero(), hdr.Name)
			Expect(hdr.Uname).To(BeEmpty(), hdr.Name)
			Expect(hdr.Gname).To(BeEmpty(), hdr.Name)
			Expect(hdr.ModTime).To(BeTemporally("==", mtime), hdr.Name)
			Expect(hdr.PAXRecords).To(BeEmpty(), hdr.Name)
			data, err := io.ReadAll(tr)
			Expect(err).NotTo(HaveOccurred())
			contents[hdr.Name] = string(data)
			if hdr.Name == "lola" {
				Expect(hdr.Mode).To(Equal(int64(0o755)))
			} else {
				Expect(hdr.Mode).To(Equal(int64(0o644)), hdr.Name)
			}
		}
		Expect(names).To(Equal([]string{"LICENSE", "README.md", "lola", "third_party/liquid/LICENSE"}))
		Expect(contents).To(Equal(map[string]string{
			"LICENSE": "license", "README.md": "readme", "lola": "binary", "third_party/liquid/LICENSE": "liquid",
		}))
	})

	It("writes the same tar.gz bytes on every run, and other bytes for another commit time", func() {
		var a, b, c bytes.Buffer
		Expect(writeTarGz(&a, files, mtime)).To(Succeed())
		Expect(writeTarGz(&b, files, mtime)).To(Succeed())
		Expect(writeTarGz(&c, files, mtime.Add(time.Second))).To(Succeed())
		Expect(a.Bytes()).To(Equal(b.Bytes()))
		Expect(a.Bytes()).NotTo(Equal(c.Bytes()))
	})

	It("writes a zip whose entries are sorted, deflated, stamped with the commit time and keep their modes", func() {
		var buf bytes.Buffer
		Expect(writeZip(&buf, files, mtime)).To(Succeed())
		Expect(files[0].name).To(Equal("lola"), "the caller's slice keeps its order")

		zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
		Expect(err).NotTo(HaveOccurred())
		var names []string
		for _, f := range zr.File {
			names = append(names, f.Name)
			Expect(f.Method).To(Equal(zip.Deflate), f.Name)
			Expect(f.Modified).To(BeTemporally("==", mtime), f.Name)
		}
		Expect(names).To(Equal([]string{"LICENSE", "README.md", "lola", "third_party/liquid/LICENSE"}))
		Expect(zr.File[0].Mode().Perm()).To(Equal(fs.FileMode(0o644)))
		Expect(zr.File[2].Mode().Perm()).To(Equal(fs.FileMode(0o755)))
		Expect(zr.File[3].Mode().Perm()).To(Equal(fs.FileMode(0o644)))
		rc, err := zr.File[2].Open()
		Expect(err).NotTo(HaveOccurred())
		Expect(io.ReadAll(rc)).To(Equal([]byte("binary")))
		Expect(rc.Close()).To(Succeed())
	})

	It("writes the same zip bytes on every run", func() {
		var a, b bytes.Buffer
		Expect(writeZip(&a, files, mtime)).To(Succeed())
		Expect(writeZip(&b, files, mtime)).To(Succeed())
		Expect(a.Bytes()).To(Equal(b.Bytes()))
	})
})

var _ = Describe("SHA256SUMS", func() {
	var dir string
	BeforeEach(func() {
		dir = filepath.Join(testenv.Isolate(), "dist")
		Expect(os.MkdirAll(dir, 0o755)).To(Succeed())
	})

	It("lists every other file in the directory, sorted by name, replacing an old SHA256SUMS", func() {
		Expect(os.WriteFile(filepath.Join(dir, "b.tar.gz"), []byte("abc"), 0o644)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(dir, "a.zip"), nil, 0o644)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(dir, "SHA256SUMS"), []byte("stale\n"), 0o644)).To(Succeed())
		Expect(writeSums(dir)).To(Succeed())
		Expect(os.ReadFile(filepath.Join(dir, "SHA256SUMS"))).To(Equal([]byte(
			"e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855  a.zip\n" +
				"ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad  b.tar.gz\n")))
	})

	It("refuses an entry that is not a regular file rather than leaving it out", func() {
		Expect(os.Mkdir(filepath.Join(dir, "sub"), 0o755)).To(Succeed())
		Expect(writeSums(dir)).To(MatchError(ContainSubstring("sub is not a regular file")))
	})
})
