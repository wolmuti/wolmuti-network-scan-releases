// Package wolmuti talks to the wolmuti website: support reports, anonymous
// statistics and new versions. It uses the same service, and the same rules,
// as the other wolmuti programs.
package wolmuti

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// AppID identifies this program on the website, since its first version.
	AppID = "universal-network-scan"
	// SupportEmail receives the reports.
	SupportEmail = "support@wolmuti.com"

	logName  = "wolmuti-network-scan.log"
	logLimit = 1 << 20
	logTail  = 60 << 10
)

func endpoint(path string) string {
	base := os.Getenv("WOLMUTI_API")
	if base == "" {
		base = "https://wolmuti.com/wp-json/wolmuti/v1"
	}
	return strings.TrimRight(base, "/") + path
}

func osName() string {
	switch runtime.GOOS {
	case "darwin":
		return "macos"
	case "windows":
		return "windows"
	}
	return "linux"
}

var client = &http.Client{Timeout: 20 * time.Second}

func send(ctx context.Context, method, path, version string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint(path), body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "WolmutiNetworkScan/"+version)
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("HTTP %d", res.StatusCode)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(out)
}

// Locale is the language of the interface and the country set on the computer.
type Locale struct {
	Lang   string `json:"lang"`
	Region string `json:"region"`
}

// InstallEvent reports an installation, or an update when previous is set. It
// carries no identifier.
func InstallEvent(ctx context.Context, version, previous string, l Locale) error {
	event := "installazione"
	if previous != "" {
		event = "aggiornamento"
	}
	return send(ctx, "POST", "/installazione", version, map[string]string{"app": AppID, "evento": event, "versione": version,
		"versione_precedente": previous, "os": osName(), "arch": runtime.GOARCH, "lingua": l.Lang, "paese": l.Region}, nil)
}

// Ping sends the optional daily statistic with a random installation code.
func Ping(ctx context.Context, version, id string, l Locale) error {
	return send(ctx, "POST", "/ping", version, map[string]string{"app": AppID, "id": id, "versione": version, "os": osName(),
		"arch": runtime.GOARCH, "paese": l.Region, "modalita": ""}, nil)
}

// Forget asks the website to delete the daily statistics of id.
func Forget(ctx context.Context, version, id string) error {
	return send(ctx, "DELETE", "/ping?id="+url.QueryEscape(id), version, nil, nil)
}

// Update describes the latest published version.
type Update struct {
	Version string `json:"versione"`
	Page    string `json:"pagina"`
}

// Latest asks for the latest published version.
func Latest(ctx context.Context, version string) (u Update, err error) {
	err = send(ctx, "GET", "/versione?app="+AppID, version, nil, &u)
	return u, err
}

// Feedback is what the user writes on the support page.
type Feedback struct {
	Kind    string `json:"kind"` // problema, feedback, idea
	Message string `json:"message"`
	Name    string `json:"name"`
	Email   string `json:"email"`
	WithLog bool   `json:"withLog"`
	Lang    string `json:"lang"`
}

// Report is the complete text of a feedback, for sending, email or file.
type Report struct {
	Subject string `json:"subject"`
	Text    string `json:"text"`
}

// ErrShort rejects empty messages.
var ErrShort = errors.New("message too short")

// BuildReport validates f and composes the report.
func BuildReport(f Feedback, version string) (Report, error) {
	f.Message = strings.TrimSpace(f.Message)
	if utf8.RuneCountInString(f.Message) < 5 {
		return Report{}, ErrShort
	}
	switch f.Kind {
	case "problema", "feedback", "idea":
	default:
		return Report{}, errors.New("unknown feedback type")
	}
	r := Report{Subject: fmt.Sprintf("[Wolmuti Network Scan %s BETA] %s", version, f.Kind)}
	r.Text = fmt.Sprintf("Tipo: %s\nNome: %s\nEmail di risposta: %s\nVersione: %s (beta)\nSistema: %s %s\nLingua: %s\n\n%s\n",
		f.Kind, f.Name, f.Email, version, osName(), runtime.GOARCH, f.Lang, f.Message)
	if f.WithLog {
		if l := ReadLog(); l != "" {
			r.Text += "\n----- LOG -----\n" + l
		}
	}
	return r, nil
}

// SendFeedback delivers a report to the website, which forwards it to support.
func SendFeedback(ctx context.Context, f Feedback, version string) error {
	r, err := BuildReport(f, version)
	if err != nil {
		return err
	}
	return send(ctx, "POST", "/feedback", version, map[string]string{"app": AppID, "versione": version, "os": osName(), "arch": runtime.GOARCH,
		"lingua": f.Lang, "tipo": f.Kind, "nome": f.Name, "email": f.Email, "messaggio": strings.TrimSpace(f.Message), "oggetto": r.Subject, "testo": r.Text}, nil)
}

var logPath string

// OpenLog directs the standard logger to a file in dir. A log over 1 MB is
// set aside as .1 at start-up.
func OpenLog(dir string) error {
	logPath = filepath.Join(dir, logName)
	if _, err := os.Stat(logPath); err != nil { // its name up to 0.1.0-beta.6
		os.Rename(filepath.Join(dir, "universal-network-scan.log"), logPath)
	}
	if st, err := os.Stat(logPath); err == nil && st.Size() > logLimit {
		os.Rename(logPath, logPath+".1")
	}
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	log.SetFlags(log.LstdFlags | log.LUTC)
	log.SetOutput(f)
	return nil
}

// ReadLog returns the last part of the log.
func ReadLog() string {
	b, err := os.ReadFile(logPath)
	if err != nil {
		return ""
	}
	if len(b) > logTail {
		b = b[len(b)-logTail:]
		if i := bytes.IndexByte(b, '\n'); i >= 0 {
			b = b[i+1:]
		}
	}
	return strings.ToValidUTF8(string(b), "?")
}
