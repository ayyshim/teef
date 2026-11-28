package browser

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"

	"github.com/ayyshim/teef/backend/internal/protocol"
)

const (
	viewportW = 1280
	viewportH = 800
	opTimeout = 30 * time.Second
	maxText   = 200 << 10 // cap on text/DOM/eval output returned to the agent
)

// Page is the current location of a session's tab.
type Page struct {
	URL   string `json:"url"`
	Title string `json:"title"`
}

// Driver is the minimal browser surface the session layer needs; chromedp implements it
// and tests substitute a stub.
type Driver interface {
	Navigate(ctx context.Context, rawURL string) (Page, error)
	Page(ctx context.Context) (Page, error)
	Click(ctx context.Context, selector string) error
	Type(ctx context.Context, selector, text string, clear bool) error
	Text(ctx context.Context, selector string) (string, error)
	DOM(ctx context.Context, selector string) (string, error)
	Screenshot(ctx context.Context, fullPage bool) ([]byte, error)
	SetViewport(ctx context.Context, width, height int) error
	Eval(ctx context.Context, script string) (json.RawMessage, error)
	Input(ctx context.Context, ev protocol.BrowserInput) error
	StartScreencast(onFrame func(protocol.BrowserFramePayload)) error
	StopScreencast() error
	// Alive reports whether the underlying browser process is still usable.
	Alive() bool
	Close()
}

// DriverFactory starts a fresh browser for a session.
type DriverFactory func(ctx context.Context, sessionID string) (Driver, error)

var errBrowserGone = errors.New("browser process exited")

// validateURL only lets the agent open web pages (no file:, chrome:, javascript: ...).
func validateURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", fmt.Errorf("invalid url %q: only absolute http(s) urls are allowed", raw)
	}
	return u.String(), nil
}

func truncate(s string) string {
	if len(s) <= maxText {
		return s
	}
	return s[:maxText] + "\n…[truncated]"
}

type chromeDriver struct {
	allocCancel context.CancelFunc
	tabCtx      context.Context
	tabCancel   context.CancelFunc
	profileDir  string
	dead        atomic.Bool

	castMu     sync.Mutex
	castCancel context.CancelFunc
	seq        atomic.Int64
}

// NewChromeDriver launches headless-shell at execPath with an isolated profile dir.
func NewChromeDriver(ctx context.Context, execPath, profileDir string) (Driver, error) {
	if err := os.MkdirAll(profileDir, 0o700); err != nil {
		return nil, fmt.Errorf("create browser profile: %w", err)
	}
	opts := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
	opts = append(opts,
		chromedp.ExecPath(execPath),
		chromedp.UserDataDir(profileDir),
		chromedp.WindowSize(viewportW, viewportH),
	)
	if rootNeedsNoSandbox() {
		opts = append(opts, chromedp.NoSandbox)
	}
	allocCtx, allocCancel := chromedp.NewExecAllocator(context.Background(), opts...)
	tabCtx, tabCancel := chromedp.NewContext(allocCtx)
	d := &chromeDriver{allocCancel: allocCancel, tabCtx: tabCtx, tabCancel: tabCancel, profileDir: profileDir}

	// The first call launches the browser and must not carry a timeout (it would bound the
	// browser's lifetime), so bound the start separately and cancel the tab if it overruns.
	startCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	stop := context.AfterFunc(startCtx, func() {
		if errors.Is(startCtx.Err(), context.DeadlineExceeded) {
			tabCancel()
		}
	})
	defer stop()
	if _, err := chromedp.Run(tabCtx, chromedp.Location()); err != nil {
		d.Close()
		return nil, fmt.Errorf("start chromium: %w", err)
	}
	return d, nil
}

func (d *chromeDriver) Alive() bool { return !d.dead.Load() && d.tabCtx.Err() == nil }

func (d *chromeDriver) Close() {
	d.dead.Store(true)
	d.tabCancel()
	d.allocCancel()
	_ = os.RemoveAll(d.profileDir)
}

// opContext bounds one operation by opTimeout and the caller's ctx.
func (d *chromeDriver) opContext(ctx context.Context) (context.Context, func()) {
	opCtx, cancel := context.WithTimeout(d.tabCtx, opTimeout)
	stop := context.AfterFunc(ctx, cancel)
	return opCtx, func() { stop(); cancel() }
}

// classify maps a failed operation to errBrowserGone when the browser died, and to the
// caller's error when the caller gave up.
func (d *chromeDriver) classify(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) || d.tabCtx.Err() != nil {
		d.dead.Store(true)
		return errBrowserGone
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func runValue[T any](d *chromeDriver, ctx context.Context, a chromedp.Action[T]) (T, error) {
	var zero T
	if !d.Alive() {
		return zero, errBrowserGone
	}
	opCtx, done := d.opContext(ctx)
	defer done()
	v, err := chromedp.Run(opCtx, a)
	if err != nil {
		return zero, d.classify(ctx, err)
	}
	return v, nil
}

func (d *chromeDriver) do(ctx context.Context, steps ...chromedp.Action[chromedp.Void]) error {
	if !d.Alive() {
		return errBrowserGone
	}
	opCtx, done := d.opContext(ctx)
	defer done()
	return d.classify(ctx, chromedp.Do(opCtx, steps...))
}

func (d *chromeDriver) Navigate(ctx context.Context, rawURL string) (Page, error) {
	u, err := validateURL(rawURL)
	if err != nil {
		return Page{}, err
	}
	if err := d.do(ctx, chromedp.Navigate(u)); err != nil {
		return Page{}, err
	}
	return d.Page(ctx)
}

func (d *chromeDriver) Page(ctx context.Context) (Page, error) {
	loc, err := runValue(d, ctx, chromedp.Location())
	if err != nil {
		return Page{}, err
	}
	title, err := runValue(d, ctx, chromedp.Title())
	return Page{URL: loc, Title: title}, err
}

func (d *chromeDriver) Click(ctx context.Context, selector string) error {
	return d.do(ctx, chromedp.Click(chromedp.CSS(selector), chromedp.NodeVisible))
}

func (d *chromeDriver) Type(ctx context.Context, selector, text string, clear bool) error {
	sel := chromedp.CSS(selector)
	steps := []chromedp.Action[chromedp.Void]{chromedp.Focus(sel, chromedp.NodeVisible)}
	if clear {
		steps = append(steps, chromedp.Clear(sel))
	}
	steps = append(steps, chromedp.SendKeys(sel, text))
	return d.do(ctx, steps...)
}

func (d *chromeDriver) Text(ctx context.Context, selector string) (string, error) {
	if selector == "" {
		selector = "body"
	}
	s, err := runValue(d, ctx, chromedp.Text(chromedp.CSS(selector)))
	return truncate(s), err
}

func (d *chromeDriver) DOM(ctx context.Context, selector string) (string, error) {
	if selector == "" {
		selector = "html"
	}
	s, err := runValue(d, ctx, chromedp.OuterHTML(chromedp.CSS(selector)))
	return truncate(s), err
}

func (d *chromeDriver) Screenshot(ctx context.Context, fullPage bool) ([]byte, error) {
	if fullPage {
		return runValue(d, ctx, chromedp.FullScreenshot(100)) // quality 100 keeps it PNG
	}
	return runValue(d, ctx, chromedp.CaptureScreenshot())
}

func (d *chromeDriver) SetViewport(ctx context.Context, width, height int) error {
	return d.do(ctx, chromedp.EmulateViewport(int64(width), int64(height)))
}

func (d *chromeDriver) Eval(ctx context.Context, script string) (json.RawMessage, error) {
	raw, err := runValue(d, ctx, chromedp.Evaluate[[]byte](script))
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		raw = []byte("null")
	}
	return json.RawMessage(truncate(string(raw))), nil
}

func (d *chromeDriver) Input(ctx context.Context, ev protocol.BrowserInput) error {
	if !d.Alive() {
		return errBrowserGone
	}
	opCtx, done := d.opContext(ctx)
	defer done()
	var err error
	switch ev.Type {
	case "mouseMoved", "mousePressed", "mouseReleased", "mouseWheel":
		p := input.DispatchMouseEventParams{
			Type:       input.DispatchMouseEventType(ev.Type),
			X:          ev.X,
			Y:          ev.Y,
			Modifiers:  int64(ev.Modifiers),
			ClickCount: int64(ev.ClickCount),
		}
		if ev.Button != "" {
			p.Button = input.MouseButton(ev.Button)
		}
		if ev.Type == "mouseWheel" {
			p.DeltaX, p.DeltaY = ev.DeltaX, ev.DeltaY
		}
		_, err = chromedp.Call(opCtx, input.DispatchMouseEvent, p)
	case "keyDown", "keyUp", "char":
		_, err = chromedp.Call(opCtx, input.DispatchKeyEvent, input.DispatchKeyEventParams{
			Type:                  input.DispatchKeyEventType(ev.Type),
			Key:                   ev.Key,
			Code:                  ev.Code,
			Text:                  ev.Text,
			Modifiers:             int64(ev.Modifiers),
			WindowsVirtualKeyCode: int64(ev.KeyCode),
			NativeVirtualKeyCode:  int64(ev.KeyCode),
		})
	case "insertText":
		_, err = chromedp.Call(opCtx, input.InsertText, input.InsertTextParams{Text: ev.Text})
	default:
		return fmt.Errorf("unsupported input type %q", ev.Type)
	}
	return d.classify(ctx, err)
}

func (d *chromeDriver) StartScreencast(onFrame func(protocol.BrowserFramePayload)) error {
	d.castMu.Lock()
	defer d.castMu.Unlock()
	if d.castCancel != nil {
		return nil
	}
	if !d.Alive() {
		return errBrowserGone
	}
	castCtx, cancel := context.WithCancel(d.tabCtx)
	// Subscribe before starting so no frame is missed.
	frames := chromedp.Events(castCtx, page.ScreencastFrame)
	quality := int64(60)
	if _, err := chromedp.Call(castCtx, page.StartScreencast, page.StartScreencastParams{
		Format:    page.StartScreencastFormatJpeg,
		Quality:   &quality,
		MaxWidth:  viewportW,
		MaxHeight: viewportH,
	}); err != nil {
		cancel()
		return d.classify(context.Background(), err)
	}
	d.castCancel = cancel
	go func() {
		for ev, err := range frames {
			if err != nil {
				return
			}
			// Every frame must be acked or Chromium stops sending them.
			_, _ = chromedp.Call(castCtx, page.ScreencastFrameAck, page.ScreencastFrameAckParams{SessionID: ev.SessionID})
			f := protocol.BrowserFramePayload{
				Data: base64.StdEncoding.EncodeToString(ev.Data),
				Seq:  d.seq.Add(1),
			}
			if ev.Metadata != nil {
				f.Width, f.Height = int(ev.Metadata.DeviceWidth), int(ev.Metadata.DeviceHeight)
			}
			onFrame(f)
		}
	}()
	return nil
}

func (d *chromeDriver) StopScreencast() error {
	d.castMu.Lock()
	cancel := d.castCancel
	d.castCancel = nil
	d.castMu.Unlock()
	if cancel == nil {
		return nil
	}
	defer cancel()
	if !d.Alive() {
		return nil
	}
	opCtx, done := d.opContext(context.Background())
	defer done()
	_, err := chromedp.Call(opCtx, page.StopScreencast, cdp.Empty{})
	return d.classify(context.Background(), err)
}
