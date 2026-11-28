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
	"github.com/chromedp/cdproto/target"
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
	// StartScreencast streams the active tab. onTabChange runs after a popup opens or closes
	// and the active tab changed, so the session can report the new page.
	StartScreencast(onFrame func(protocol.BrowserFramePayload), onTabChange func()) error
	StopScreencast() error
	// Alive reports whether the underlying browser process is still usable.
	Alive() bool
	Close()
}

// DriverFactory starts a fresh browser for a session.
type DriverFactory func(ctx context.Context, sessionID string) (Driver, error)

var (
	errBrowserGone = errors.New("browser process exited")
	errTabClosed   = errors.New("the popup closed; tools are back on the previous page")
)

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

	// tabs is the stack of live pages, root first. The last one is active: agent tools,
	// takeover input and the live view follow it, like a normal browser follows a new tab.
	tabMu   sync.Mutex
	tabs    []*tab
	adopted map[target.ID]bool

	castMu      sync.Mutex
	castCancel  context.CancelFunc
	castTab     *tab
	onFrame     func(protocol.BrowserFramePayload)
	onTabChange func()
	seq         atomic.Int64
}

// tab is one page of the browser. Its context is a child of the root tab's context.
type tab struct {
	ctx      context.Context
	cancel   context.CancelFunc
	detached <-chan struct{} // nil for the root tab
}

// closed reports whether a popup tab is gone. The root tab never counts: its death is the
// browser's death.
func (t *tab) closed() bool {
	if t.detached == nil {
		return false
	}
	select {
	case <-t.detached:
		return true
	case <-t.ctx.Done():
		return true
	default:
		return false
	}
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
	d := &chromeDriver{allocCancel: allocCancel, tabCtx: tabCtx, tabCancel: tabCancel, profileDir: profileDir,
		tabs: []*tab{{ctx: tabCtx, cancel: tabCancel}}, adopted: make(map[target.ID]bool)}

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
	if err := d.watchPopups(); err != nil {
		d.Close()
		return nil, fmt.Errorf("watch popups: %w", err)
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

// active returns the newest live tab. Read it once per operation.
func (d *chromeDriver) active() *tab {
	d.tabMu.Lock()
	defer d.tabMu.Unlock()
	return d.tabs[len(d.tabs)-1]
}

// opContext bounds one operation on the active tab by opTimeout and the caller's ctx.
func (d *chromeDriver) opContext(ctx context.Context) (context.Context, *tab, func()) {
	t := d.active()
	opCtx, cancel := context.WithTimeout(t.ctx, opTimeout)
	stop := context.AfterFunc(ctx, cancel)
	return opCtx, t, func() { stop(); cancel() }
}

// classify maps a failed operation on tab t to errBrowserGone when the browser died, to
// errTabClosed when only that popup went away, and to the caller's error when the caller
// gave up. Liveness is the root tab's alone: a popup closing must never look like a crash,
// or the browser would restart and lose the profile's cookies.
func (d *chromeDriver) classify(ctx context.Context, t *tab, err error) error {
	if err == nil {
		return nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) || d.tabCtx.Err() != nil {
		d.dead.Store(true)
		return errBrowserGone
	}
	if t != nil && t.closed() {
		return errTabClosed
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
	opCtx, t, done := d.opContext(ctx)
	defer done()
	v, err := chromedp.Run(opCtx, a)
	if err != nil {
		return zero, d.classify(ctx, t, err)
	}
	return v, nil
}

func (d *chromeDriver) do(ctx context.Context, steps ...chromedp.Action[chromedp.Void]) error {
	if !d.Alive() {
		return errBrowserGone
	}
	opCtx, t, done := d.opContext(ctx)
	defer done()
	err := d.classify(ctx, t, chromedp.Do(opCtx, steps...))
	if errors.Is(err, errTabClosed) {
		// An action that makes its popup close itself (Approve, then window.close()) worked.
		return nil
	}
	return err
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
	if !d.Alive() {
		return Page{}, errBrowserGone
	}
	// One tab for both reads, so the URL and title never come from different pages.
	opCtx, t, done := d.opContext(ctx)
	defer done()
	loc, err := chromedp.Run(opCtx, chromedp.Location())
	if err != nil {
		return Page{}, d.classify(ctx, t, err)
	}
	title, err := chromedp.Run(opCtx, chromedp.Title())
	return Page{URL: loc, Title: title}, d.classify(ctx, t, err)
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
	opCtx, t, done := d.opContext(ctx)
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
	return d.classify(ctx, t, err)
}

func (d *chromeDriver) StartScreencast(onFrame func(protocol.BrowserFramePayload), onTabChange func()) error {
	d.castMu.Lock()
	defer d.castMu.Unlock()
	if d.castCancel != nil {
		return nil
	}
	if !d.Alive() {
		return errBrowserGone
	}
	d.onFrame, d.onTabChange = onFrame, onTabChange
	return d.startCast(d.active())
}

// startCast streams tab t to d.onFrame. Call with castMu held.
func (d *chromeDriver) startCast(t *tab) error {
	castCtx, cancel := context.WithCancel(t.ctx)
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
		return d.classify(context.Background(), t, err)
	}
	d.castCancel, d.castTab = cancel, t
	onFrame := d.onFrame
	go func() {
		for ev, err := range frames {
			if err != nil {
				return
			}
			// Every frame must be acked or Chromium stops sending them.
			_, _ = chromedp.Call(castCtx, page.ScreencastFrameAck, page.ScreencastFrameAckParams{SessionID: ev.SessionID})
			if castCtx.Err() != nil {
				return // the live view moved to another tab; this frame is stale
			}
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

// stopCast ends the running cast. If its tab is still alive, Chromium is told to stop too.
// Call with castMu held.
func (d *chromeDriver) stopCast() error {
	cancel, t := d.castCancel, d.castTab
	d.castCancel, d.castTab = nil, nil
	if cancel == nil {
		return nil
	}
	defer cancel()
	if !d.Alive() || t.closed() {
		return nil
	}
	opCtx, cancelOp := context.WithTimeout(t.ctx, opTimeout)
	defer cancelOp()
	_, err := chromedp.Call(opCtx, page.StopScreencast, cdp.Empty{})
	return d.classify(context.Background(), t, err)
}

func (d *chromeDriver) StopScreencast() error {
	d.castMu.Lock()
	defer d.castMu.Unlock()
	err := d.stopCast()
	if errors.Is(err, errTabClosed) {
		return nil
	}
	return err
}

// recast moves a running live view to the active tab, then tells the session the page
// changed. It runs from the popup goroutines, never from a chromedp listener.
func (d *chromeDriver) recast() {
	d.castMu.Lock()
	if d.castCancel != nil && d.Alive() {
		_ = d.stopCast()
		if t := d.active(); d.startCast(t) != nil {
			d.castCancel = nil // the page still works without a live view
		}
	}
	onTabChange := d.onTabChange
	d.castMu.Unlock()
	if onTabChange != nil && d.Alive() {
		onTabChange()
	}
}

// watchPopups adopts every page the root tab opens (window.open, target=_blank) and makes
// it the active tab. One persistent listener on the root tab sees all of them, including
// popups opened by popups, and never misses one between re-arms.
func (d *chromeDriver) watchPopups() error {
	ids := make(chan target.ID, 16)
	err := chromedp.Listen(d.tabCtx, func(ev any) {
		var info *target.Info
		switch ev := ev.(type) {
		case *target.EventTargetCreated:
			info = ev.TargetInfo
		case *target.EventTargetInfoChanged:
			info = ev.TargetInfo
		default:
			return
		}
		if info.Type != "page" || info.OpenerID == "" || info.Attached {
			return
		}
		select {
		case ids <- info.TargetID:
		default: // a burst of popups; the next info change re-offers a missed one
		}
	})
	if err != nil {
		return err
	}
	go func() {
		for {
			select {
			case <-d.tabCtx.Done():
				return
			case id := <-ids:
				d.adopt(id)
			}
		}
	}()
	return nil
}

func (d *chromeDriver) adopt(id target.ID) {
	d.tabMu.Lock()
	seen := d.adopted[id]
	d.adopted[id] = true
	d.tabMu.Unlock()
	if seen {
		return
	}
	// The parent is the root context: cancelling a tab context closes its page, so a child
	// of a popup would die with that popup.
	ctx, cancel := chromedp.NewContext(d.tabCtx, chromedp.WithTargetID(id))
	// Bound the attach without a timeout context, which would bound the tab's lifetime.
	timer := time.AfterFunc(opTimeout, cancel)
	_, err := chromedp.Run(ctx, chromedp.Location())
	if !timer.Stop() || err != nil {
		cancel()
		return
	}
	detached, err := chromedp.Detached(ctx)
	if err != nil {
		cancel()
		return
	}
	t := &tab{ctx: ctx, cancel: cancel, detached: detached}
	d.tabMu.Lock()
	d.tabs = append(d.tabs, t)
	d.tabMu.Unlock()
	d.recast()
	go func() {
		select {
		case <-detached:
		case <-ctx.Done():
		case <-d.tabCtx.Done():
			return
		}
		d.removeTab(t)
	}()
}

// removeTab drops a closed popup, wherever it is in the stack. If it was the active tab the
// previous live tab takes over.
func (d *chromeDriver) removeTab(t *tab) {
	d.tabMu.Lock()
	wasActive := d.tabs[len(d.tabs)-1] == t
	for i, o := range d.tabs {
		if o == t {
			d.tabs = append(d.tabs[:i:i], d.tabs[i+1:]...)
			break
		}
	}
	d.tabMu.Unlock()
	t.cancel()
	if wasActive {
		d.recast()
	}
}
