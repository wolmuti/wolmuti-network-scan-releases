package tools

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path"
	"sort"
	"sync"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// SFTPPool holds the open file transfer sessions.
type SFTPPool struct {
	mu sync.Mutex
	m  map[string]*sftpSession
}

type sftpSession struct {
	ssh  *ssh.Client
	c    *sftp.Client
	used time.Time
	busy int
}

// FileInfo is one entry of a remote directory.
type FileInfo struct {
	Name  string    `json:"name"`
	Dir   bool      `json:"dir"`
	Link  bool      `json:"link,omitempty"`
	Size  int64     `json:"size"`
	Mode  string    `json:"mode"`
	MTime time.Time `json:"mtime"`
}

// NewSFTPPool creates a pool that closes sessions idle for half an hour.
func NewSFTPPool() *SFTPPool {
	p := &SFTPPool{m: map[string]*sftpSession{}}
	go func() {
		for range time.Tick(time.Minute) {
			p.mu.Lock()
			for id, s := range p.m {
				if s.busy == 0 && time.Since(s.used) > 30*time.Minute {
					s.ssh.Close()
					delete(p.m, id)
				}
			}
			p.mu.Unlock()
		}
	}()
	return p
}

// Open connects, checking the server against keys, and returns the session id and the start directory.
func (p *SFTPPool) Open(keys *HostKeys, t SSHTarget) (id, dir string, err error) {
	c, err := keys.Dial(t)
	if err != nil {
		return "", "", err
	}
	f, err := sftp.NewClient(c)
	if err != nil {
		c.Close()
		return "", "", err
	}
	if dir, err = f.Getwd(); err != nil {
		dir = "/"
	}
	b := make([]byte, 12)
	rand.Read(b)
	id = hex.EncodeToString(b)
	p.mu.Lock()
	p.m[id] = &sftpSession{ssh: c, c: f, used: time.Now()}
	p.mu.Unlock()
	return id, dir, nil
}

// use runs fn on a session and keeps it from expiring meanwhile.
func (p *SFTPPool) use(id string, fn func(*sftp.Client) error) error {
	p.mu.Lock()
	s := p.m[id]
	if s != nil {
		s.busy++
	}
	p.mu.Unlock()
	if s == nil {
		return errors.New("session closed")
	}
	defer func() { p.mu.Lock(); s.busy--; s.used = time.Now(); p.mu.Unlock() }()
	return fn(s.c)
}

// Close ends one session.
func (p *SFTPPool) Close(id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if s := p.m[id]; s != nil {
		s.ssh.Close()
		delete(p.m, id)
	}
}

// CloseAll ends every session.
func (p *SFTPPool) CloseAll() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for id, s := range p.m {
		s.ssh.Close()
		delete(p.m, id)
	}
}

// List reads a directory, folders first.
func (p *SFTPPool) List(id, dir string) (out []FileInfo, err error) {
	out = []FileInfo{}
	err = p.use(id, func(c *sftp.Client) error {
		l, err := c.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, f := range l {
			i := FileInfo{Name: f.Name(), Dir: f.IsDir(), Size: f.Size(), Mode: f.Mode().String(), MTime: f.ModTime()}
			if f.Mode()&os.ModeSymlink != 0 {
				i.Link = true
				if t, err := c.Stat(path.Join(dir, f.Name())); err == nil {
					i.Dir, i.Size = t.IsDir(), t.Size()
				}
			}
			out = append(out, i)
		}
		return nil
	})
	sort.Slice(out, func(a, b int) bool {
		if out[a].Dir != out[b].Dir {
			return out[a].Dir
		}
		return out[a].Name < out[b].Name
	})
	return out, err
}

// Download copies a remote file to w; start receives its size first.
func (p *SFTPPool) Download(id, file string, start func(int64), w io.Writer) error {
	return p.use(id, func(c *sftp.Client) error {
		f, err := c.Open(file)
		if err != nil {
			return err
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil {
			return err
		}
		if st.IsDir() {
			return errors.New("is a directory")
		}
		start(st.Size())
		_, err = f.WriteTo(w)
		return err
	})
}

// ErrExists reports that an upload would replace a file.
var ErrExists = errors.New("file already exists")

// Upload writes r to a remote file. The data goes to a temporary name first,
// so an interrupted transfer never damages the existing file.
func (p *SFTPPool) Upload(id, file string, overwrite bool, r io.Reader) error {
	return p.use(id, func(c *sftp.Client) error {
		old, err := c.Stat(file)
		if err == nil && old.IsDir() {
			return errors.New("is a directory")
		}
		if err == nil && !overwrite {
			return ErrExists
		}
		tmp := file + ".uns-part"
		f, cerr := c.Create(tmp)
		if cerr != nil {
			return cerr
		}
		_, werr := f.ReadFrom(r)
		if e := f.Close(); werr == nil {
			werr = e
		}
		if werr == nil && err == nil {
			c.Chmod(tmp, old.Mode().Perm())
		}
		if werr == nil {
			if werr = c.PosixRename(tmp, file); werr != nil && err != nil {
				werr = c.Rename(tmp, file) // servers without the extension
			}
		}
		if werr != nil {
			c.Remove(tmp)
		}
		return werr
	})
}

// Mkdir creates a directory.
func (p *SFTPPool) Mkdir(id, dir string) error {
	return p.use(id, func(c *sftp.Client) error { return c.Mkdir(dir) })
}

// Rename moves a file or directory; it does not replace existing ones.
func (p *SFTPPool) Rename(id, from, to string) error {
	return p.use(id, func(c *sftp.Client) error {
		if _, err := c.Lstat(to); err == nil {
			return ErrExists
		}
		return c.Rename(from, to)
	})
}

// Remove deletes a file or an empty directory. Folders with content are
// refused on purpose.
func (p *SFTPPool) Remove(id, file string) error {
	return p.use(id, func(c *sftp.Client) error {
		st, err := c.Lstat(file)
		if err != nil {
			return err
		}
		if st.IsDir() {
			return c.RemoveDirectory(file)
		}
		return c.Remove(file)
	})
}
