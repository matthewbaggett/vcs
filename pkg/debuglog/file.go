// Package debuglog keeps what vcs did, in one encrypted file that only grows. A person can
// study it later with vcs debug.
//
// The file is a header, then frames. The header holds a magic text, the id of the vault key,
// and a random id of the file. Each frame is one batch of JSON lines. It goes through gzip,
// then through encryption. This is one frame.
//
//	length u32 | number u64 | nonce 12 | sealed batch | length u32
//
// Each frame binds the file name, the id of the file, and its own number, so a moved frame
// fails. The second length lets a writer find the last frame without a read of the whole file.
// A crash can cut the last frame. A reader skips it, and the next writer removes it.
package debuglog

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"git.grey.ooo/packages/vcs/pkg/vault"
)

const (
	// FileName is the name of the log inside the config directory.
	FileName = "debug.vcslog"
	// KeyLabel is the label of the log key, under the key of the vault.
	KeyLabel = "vcs debug log v1"
	// DefaultMax is the size past which the oldest frames go.
	DefaultMax = int64(4) << 30

	magic      = "VCSLOG1\n"
	keyIDLen   = 32
	fileIDLen  = 16
	headerLen  = len(magic) + keyIDLen + fileIDLen
	headLen    = 4 + 8
	nonceLen   = 12
	overhead   = headLen + 4
	batchBytes = 1 << 20
	// maxBody keeps a damaged length from a huge read.
	maxBody = 64 << 20
)

var (
	// ErrOtherKey means that the log belongs to an older vault key, which no longer exists.
	ErrOtherKey = errors.New("the debug log belongs to an older vault key")
	errDamaged  = errors.New("the debug log is damaged")
)

// File is the log of one config directory, with its key.
type File struct {
	Path string
	// Key is the log key, and KeyID names the vault key that it comes from.
	Key   []byte
	KeyID string
	// Max is the size limit. Zero means DefaultMax.
	Max int64
}

type header struct {
	keyID  string
	fileID []byte
}

func (h header) bytes() []byte {
	return append(append([]byte(magic), h.keyID...), h.fileID...)
}

func (f *File) newHeader() (header, error) {
	h := header{keyID: f.KeyID, fileID: make([]byte, fileIDLen)}
	if len(h.keyID) != keyIDLen {
		return h, fmt.Errorf("the key id has %d characters", len(h.keyID))
	}
	_, err := rand.Read(h.fileID)
	return h, err
}

// readHeader reports an unexpected end for a file that a crash cut inside its header.
func readHeader(r io.Reader) (header, error) {
	raw := make([]byte, headerLen)
	if _, err := io.ReadFull(r, raw); err != nil {
		return header{}, io.ErrUnexpectedEOF
	}
	if string(raw[:len(magic)]) != magic {
		return header{}, errDamaged
	}
	return header{keyID: string(raw[len(magic) : len(magic)+keyIDLen]), fileID: raw[len(magic)+keyIDLen:]}, nil
}

func (f *File) aead() (cipher.AEAD, error) {
	block, err := aes.NewCipher(f.Key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// additional names the log, not the path of one copy of it, so a temporary copy seals the same.
func additional(h header, seq uint64) []byte {
	return fmt.Appendf(nil, "vcs-debuglog|1|%s|%x|%d", FileName, h.fileID, seq)
}

// seal makes one whole frame from a batch of lines.
func (f *File) seal(h header, seq uint64, lines []byte) ([]byte, error) {
	var packed bytes.Buffer
	z := gzip.NewWriter(&packed)
	if _, err := z.Write(lines); err != nil {
		return nil, err
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	aead, err := f.aead()
	if err != nil {
		return nil, err
	}
	body := make([]byte, nonceLen, nonceLen+packed.Len()+aead.Overhead())
	if _, err := rand.Read(body); err != nil {
		return nil, err
	}
	body = aead.Seal(body, body[:nonceLen], packed.Bytes(), additional(h, seq))
	n := uint32(len(body))
	out := binary.BigEndian.AppendUint32(nil, n)
	out = binary.BigEndian.AppendUint64(out, seq)
	out = append(out, body...)
	return binary.BigEndian.AppendUint32(out, n), nil
}

func (f *File) unseal(h header, seq uint64, body []byte) ([]byte, error) {
	aead, err := f.aead()
	if err != nil {
		return nil, err
	}
	if len(body) < nonceLen {
		return nil, errDamaged
	}
	packed, err := aead.Open(nil, body[:nonceLen], body[nonceLen:], additional(h, seq))
	if err != nil {
		return nil, fmt.Errorf("%w: frame %d does not open", errDamaged, seq)
	}
	z, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(z)
}

// frameAt reads the frame that starts at off. ok is false when no whole frame is there.
func frameAt(r io.ReaderAt, off, size int64) (seq uint64, body []byte, next int64, ok bool) {
	var head [headLen]byte
	if off+int64(overhead) > size {
		return 0, nil, 0, false
	}
	if _, err := r.ReadAt(head[:], off); err != nil {
		return 0, nil, 0, false
	}
	n := int64(binary.BigEndian.Uint32(head[:4]))
	next = off + int64(overhead) + n
	if n > maxBody || next > size {
		return 0, nil, 0, false
	}
	raw := make([]byte, n+4)
	if _, err := r.ReadAt(raw, off+headLen); err != nil {
		return 0, nil, 0, false
	}
	if int64(binary.BigEndian.Uint32(raw[n:])) != n {
		return 0, nil, 0, false
	}
	return binary.BigEndian.Uint64(head[4:]), raw[:n], next, true
}

// tail finds where the next frame goes, and its number. It reads the last frame only, and
// walks the whole file when a crash cut the last frame.
func (f *File) tail(r io.ReaderAt, h header, size int64) (end int64, seq uint64) {
	if size == int64(headerLen) {
		return size, 0
	}
	var last [4]byte
	if _, err := r.ReadAt(last[:], size-4); err == nil {
		start := size - int64(overhead) - int64(binary.BigEndian.Uint32(last[:]))
		if start >= int64(headerLen) {
			if n, body, next, ok := frameAt(r, start, size); ok && next == size {
				if _, err := f.unseal(h, n, body); err == nil {
					return size, n + 1
				}
			}
		}
	}
	end = int64(headerLen)
	for {
		n, _, next, ok := frameAt(r, end, size)
		if !ok {
			return end, seq
		}
		end, seq = next, n+1
	}
}

func (f *File) locked(do func() error) error {
	if err := os.MkdirAll(filepath.Dir(f.Path), 0o700); err != nil {
		return err
	}
	lf, err := os.OpenFile(f.Path+".lock", os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = lf.Close() }()
	if err := vault.Lock(lf); err != nil {
		return err
	}
	return do()
}

// Append writes the lines, each a whole JSON value with its newline, at the end of the log.
func (f *File) Append(lines [][]byte) error {
	if len(lines) == 0 {
		return nil
	}
	return f.locked(func() error {
		if err := f.append(lines); err != nil {
			return err
		}
		return f.trim()
	})
}

// open opens the log for a write, with its header. A log of an older key moves aside, because
// no key opens it any more.
func (f *File) open() (*os.File, header, int64, error) {
	for {
		w, err := os.OpenFile(f.Path, os.O_RDWR|os.O_CREATE, 0o600)
		if err != nil {
			return nil, header{}, 0, err
		}
		h, err := readHeader(w)
		st, serr := w.Stat()
		switch {
		case serr != nil:
			err = serr
		case errors.Is(err, io.ErrUnexpectedEOF):
			// The file is new, or a crash cut its header.
			if h, err = f.newHeader(); err == nil {
				if err = w.Truncate(0); err == nil {
					_, err = w.WriteAt(h.bytes(), 0)
				}
			}
			if err == nil {
				return w, h, int64(headerLen), nil
			}
		case err == nil && h.keyID != f.KeyID:
			_ = w.Close()
			if err := os.Rename(f.Path, f.Path+".old"); err != nil {
				return nil, header{}, 0, err
			}
			continue
		case err == nil:
			return w, h, st.Size(), nil
		}
		_ = w.Close()
		return nil, header{}, 0, err
	}
}

func (f *File) append(lines [][]byte) (err error) {
	w, h, size, err := f.open()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, w.Close()) }()
	end, seq := f.tail(w, h, size)
	if end < size {
		if err := w.Truncate(end); err != nil {
			return err
		}
	}
	var batch []byte
	put := func() error {
		frame, err := f.seal(h, seq, batch)
		if err != nil {
			return err
		}
		if _, err := w.WriteAt(frame, end); err != nil {
			return err
		}
		end, seq, batch = end+int64(len(frame)), seq+1, batch[:0]
		return nil
	}
	for i, line := range lines {
		batch = append(batch, line...)
		if len(batch) >= batchBytes || i == len(lines)-1 {
			if err := put(); err != nil {
				return err
			}
		}
	}
	return nil
}

// trim drops the oldest frames of a log past its limit, down to three quarters of it. The
// newer frames move to a new file as they are, with no decrypt.
func (f *File) trim() error {
	limit := f.Max
	if limit <= 0 {
		limit = DefaultMax
	}
	r, err := os.Open(f.Path)
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	st, err := r.Stat()
	if err != nil || st.Size() <= limit {
		return err
	}
	h, err := readHeader(r)
	if err != nil {
		return err
	}
	off := int64(headerLen)
	for st.Size()-off > limit*3/4 {
		_, _, next, ok := frameAt(r, off, st.Size())
		if !ok {
			break
		}
		off = next
	}
	return f.replace(func(w io.Writer) error {
		if _, err := w.Write(h.bytes()); err != nil {
			return err
		}
		_, err := io.Copy(w, io.NewSectionReader(r, off, st.Size()-off))
		return err
	})
}

// replace puts a new content in place of the log in one step.
func (f *File) replace(fill func(io.Writer) error) error {
	// CreateTemp makes a file that only the owner can read.
	t, err := os.CreateTemp(filepath.Dir(f.Path), FileName+".*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(t.Name()) }()
	b := bufio.NewWriter(t)
	err = fill(b)
	if err := errors.Join(err, b.Flush(), t.Sync(), t.Close()); err != nil {
		return err
	}
	return os.Rename(t.Name(), f.Path)
}

// Info says what a read met.
type Info struct {
	Size   int64
	Frames int
	// Cut is true when the last frame is not whole.
	Cut bool
}

// each calls do with the lines of each frame, oldest first.
func (f *File) each(do func(lines []byte) error) (Info, error) {
	var info Info
	r, err := os.Open(f.Path)
	if errors.Is(err, os.ErrNotExist) {
		return info, nil
	}
	if err != nil {
		return info, err
	}
	defer func() { _ = r.Close() }()
	st, err := r.Stat()
	if err != nil {
		return info, err
	}
	info.Size = st.Size()
	h, err := readHeader(r)
	if errors.Is(err, io.ErrUnexpectedEOF) {
		info.Cut = info.Size > 0
		return info, nil
	}
	if err != nil {
		return info, err
	}
	if h.keyID != f.KeyID {
		return info, ErrOtherKey
	}
	off, want := int64(headerLen), uint64(0)
	for off < info.Size {
		seq, body, next, ok := frameAt(r, off, info.Size)
		if !ok {
			info.Cut = true
			return info, nil
		}
		// A trim drops frames at the front, so only the first number is free.
		if info.Frames > 0 && seq != want {
			return info, fmt.Errorf("%w: frame %d stands where frame %d belongs", errDamaged, seq, want)
		}
		lines, err := f.unseal(h, seq, body)
		if err != nil {
			return info, err
		}
		if err := do(lines); err != nil {
			return info, err
		}
		info.Frames++
		off, want = next, seq+1
	}
	return info, nil
}

// Read calls do with each line of the log, oldest first, without its newline.
func (f *File) Read(do func(line []byte) error) (Info, error) {
	return f.each(func(lines []byte) error {
		for line := range bytes.Lines(lines) {
			if line = bytes.TrimSuffix(line, []byte("\n")); len(line) > 0 {
				if err := do(line); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// Keep rewrites the log with the lines that keep accepts.
func (f *File) Keep(keep func(line []byte) bool) (removed int, err error) {
	err = f.locked(func() error {
		if _, err := os.Stat(f.Path); errors.Is(err, os.ErrNotExist) {
			return nil
		}
		h, err := f.newHeader()
		if err != nil {
			return err
		}
		return f.replace(func(w io.Writer) error {
			if _, err := w.Write(h.bytes()); err != nil {
				return err
			}
			seq := uint64(0)
			_, err := f.each(func(lines []byte) error {
				var batch []byte
				for line := range bytes.Lines(lines) {
					if keep(bytes.TrimSuffix(line, []byte("\n"))) {
						batch = append(batch, line...)
					} else {
						removed++
					}
				}
				if len(batch) == 0 {
					return nil
				}
				frame, err := f.seal(h, seq, batch)
				if err != nil {
					return err
				}
				seq++
				_, err = w.Write(frame)
				return err
			})
			return err
		})
	})
	return removed, err
}

// Remove deletes the log, and a log that an older key left. It needs no key.
func (f *File) Remove() error {
	return f.locked(func() error {
		var errs []error
		for _, p := range []string{f.Path, f.Path + ".old"} {
			if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
				errs = append(errs, err)
			}
		}
		return errors.Join(errs...)
	})
}
