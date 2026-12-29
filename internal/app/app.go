package app

import (
	"context"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"sweep/internal/disk"
	"sweep/internal/scan"
)

// homeDir is the directory a scan looks at when the user has not chosen one.
func homeDir() (string, error) { return os.UserHomeDir() }

// missingRoots returns the roots that are not directories, so a scan can
// report a folder that has been moved rather than showing an empty result.
func missingRoots(roots []string) []string {
	var missing []string
	for _, root := range roots {
		info, err := os.Stat(root)
		if err != nil || !info.IsDir() {
			missing = append(missing, root)
		}
	}
	return missing
}

// Page is which page of the window is showing. The sidebar owns the choice;
// each page is a different question about the same scan.
type Page int

const (
	// PageArtifacts is the list: what was found and what to remove.
	PageArtifacts Page = iota
	// PageMap is the treemap: where the space went.
	PageMap
	// PageCaches is the subset of artifacts that are caches rather than
	// build output.
	PageCaches
	// PageSettings is the rule table, the scan target and the appearance.
	PageSettings
)

// pageKeys are the pages in the order the sidebar lists them.
var pageKeys = []Page{PageMap, PageArtifacts, PageCaches, PageSettings}

// App is the window's state. The view builds the interface from it on the
// main thread; a background scan changes it through Window.Update.
type App struct {
	win *mygo.Window

	// found is every artifact of the last completed scan; shown is that
	// list after the query and the minimum size. During a scan, foundSoFar
	// and visited report its progress, so the window shows it working
	// instead of waiting silently.
	found      []scan.Artifact
	shown      []scan.Artifact
	foundSoFar int

	// selected is the set of artifact paths chosen for removal, keyed by
	// path so it survives a rescan that reorders the list.
	selected map[string]bool

	query string
	// minSize is the smallest artifact the list shows, in bytes. It is the
	// filter that matters most on a disk with hundreds of small caches:
	// nothing under a few hundred megabytes is worth a click.
	minSize int64
	// kindFilter narrows the list to one build system, or "" for all.
	kindFilter scan.Kind

	// page is the sidebar's current choice.
	page Page

	// roots is where to scan. Empty means the user's home, which the app
	// resolves at scan time rather than storing a machine-specific path.
	roots []string
	// volumes is the mounted filesystems, read once at startup and kept so
	// the picker does not hit the filesystem on every frame.
	volumes []disk.Volume
	// rootName is what the window calls the place being scanned, computed
	// when the roots change rather than per frame.
	rootName string

	// scanning is true while a walk is in flight, so the view can say so;
	// visited counts the directories read so far.
	scanning bool
	visited  int
	lastErr  error
	lastScan time.Time
	// status reports the last action's outcome, which is where the app
	// confirms a removal or explains why one failed.
	status string

	// removing is true while a removal is in flight, and removed/total
	// count the folders it has dealt with, so the window shows progress
	// instead of appearing hung while gigabytes are deleted.
	removing bool
	removed  int
	total    int

	// theme is the appearance the user asked for, which the button
	// switches directly. It starts from the desktop's appearance so the
	// first switch goes to the other one rather than to the same.
	theme bool
	// lastDark is what the desktop was showing when the app last resolved
	// the appearance, so a switch made before the first frame still starts
	// from the system's setting.
	lastDark bool
	// themeInit guards that first read, so it happens once.
	themeInit bool

	// mapPaintX and mapPaintY are the map's top-left in painted
	// coordinates, written by its draw callback. Hit testing needs them:
	// PointerPosition is relative to the element's box, while the tiles
	// are laid out in painted coordinates, and the two differ by exactly
	// this offset.
	mapPaintX float32
	mapPaintY float32

	// volume is the disk the scan is looking at, for the capacity meter.
	volume   disk.Volume
	haveDisk bool

	// confirm is true while the removal confirmation is open.
	confirm bool

	// cancel stops the scan in flight, so a new scan does not leave the
	// previous one walking the disk.
	cancel context.CancelFunc
	mu     sync.Mutex

	// mapBox is the treemap's element, kept so its committed geometry can
	// be read for hit testing after the draw pass.
	mapBox ui.Handle
	// mapZoom is how many projects the map shows, as an index into
	// mapZoomSteps; mapSelected is the project whose inspector is open.
	mapZoom     int
	mapSelected string
	// mapCache is the laid-out treemap, kept so the layout runs when the
	// data or the box changes rather than on every pointer move.
	mapCache mapCache
	// mapRoom is the height the partition box had last frame, which the next
	// frame's layout is built for. The card grows into whatever the page
	// leaves, so only the committed height says how tall the map really is.
	mapRoom float32
	// list is the artifact list's scroll and identity state, which MyGo
	// keeps between frames.
	list ui.ListState
	// search is the handle of the toolbar's search field, so Ctrl+F can put
	// the focus in it from anywhere in the window.
	search ui.Handle
	// order is the column layout and sort order of the artifact table.
	order tableState
	// tableRows are the rows the list is showing, rebuilt when the data or
	// the sort changes rather than on every frame.
	tableRows []artifactRow
	// tableKey is what tableRows was built from, so a rebuild is cheap to
	// detect.
	tableKey string
}

// New returns an app ready to be shown, with the remembered choices.
func New(s Settings) *App {
	a := &App{
		selected: map[string]bool{},
		page:     Page(s.Page),
		roots:    s.Roots,
		minSize:  defaultMinSize,
	}
	// A remembered threshold is the user's own choice; a first run starts at
	// the default, which hides the long tail of small caches.
	if s.MinSize != nil {
		a.minSize = *s.MinSize
	}
	if a.page < PageArtifacts || a.page > PageSettings {
		a.page = PageArtifacts
	}
	// A remembered appearance is the user's own choice, so it wins over the
	// desktop's from the first frame.
	if s.Dark != nil {
		a.theme = *s.Dark
		a.themeInit = true
	}
	return a
}

// SetWindow records the window the app draws into.
func (a *App) SetWindow(w *mygo.Window) { a.win = w }

// View builds the window's interface from the app's state. It is the
// window's content function, called on the main thread for every frame.
func (a *App) View(c *ui.Context) { a.viewFn(c) }

// Start scans once, and reports the volume the scan is looking at.
func (a *App) Start() {
	// The volumes are read once, so the picker can name them without a
	// filesystem call per frame.
	a.LoadVolumes()
	a.updateRoot()
	a.StartScan()
}

// StartScan validates the roots and starts a scan. It must be called on
// the main thread, which every caller is: the check is cheap, and doing it
// here rather than inside the walk means a folder that has been moved is
// reported before any goroutine exists to race the state.
func (a *App) StartScan() {
	a.status = ""
	roots := a.roots
	if len(roots) == 0 {
		if home, err := homeDir(); err == nil {
			roots = []string{home}
		}
	}
	if missing := missingRoots(roots); len(missing) > 0 {
		a.scanning = false
		a.foundSoFar = 0
		a.lastErr = fmt.Errorf("%s no longer exists", missing[0])
		a.status = ""
		return
	}
	a.lastErr = nil
	go a.Scan()
}

// Scan walks the disk on a background goroutine and publishes what it
// finds as it goes. Starting a scan cancels any scan already running.
func (a *App) Scan() {
	a.mu.Lock()
	if a.cancel != nil {
		a.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	a.mu.Unlock()

	roots := a.roots
	if len(roots) == 0 {
		if home, err := homeDir(); err == nil {
			roots = []string{home}
		}
	}

	a.win.Update(func() {
		a.scanning = true
		a.visited = 0
		a.foundSoFar = 0
		a.lastErr = nil
	})

	// Progress is published at most five times a second. A per-directory
	// update would ask for thousands of frames a second and spend the
	// whole scan redrawing; the counters live on the scan's own goroutine
	// and only the published copies reach the window's state.
	var mu sync.Mutex
	visited, foundSoFar := 0, 0
	lastPush := time.Now()
	publish := func() {
		mu.Lock()
		due := time.Since(lastPush) > 200*time.Millisecond
		if due {
			lastPush = time.Now()
		}
		v, f := visited, foundSoFar
		mu.Unlock()
		if !due {
			return
		}
		a.win.Update(func() {
			a.visited, a.foundSoFar = v, f
		})
	}
	onFound := func(scan.Artifact) {
		mu.Lock()
		foundSoFar++
		mu.Unlock()
		publish()
	}
	onProgress := func() {
		mu.Lock()
		visited++
		mu.Unlock()
		publish()
	}

	found := scan.Walk(ctx, scan.Options{
		Roots:      roots,
		OnFound:    onFound,
		OnProgress: onProgress,
	})

	a.win.Update(func() {
		a.scanning = false
		a.lastScan = time.Now()
		a.found = found
		a.foundSoFar = 0
		a.pruneSelection()
		a.refresh()
		a.updateRoot()
		if len(found) == 0 && a.lastErr == nil {
			a.status = "Nothing to clean in " + a.rootLabel()
		}
	})
}

// pruneSelection drops selected paths that the new scan no longer found,
// so a removal can never act on a stale path.
func (a *App) pruneSelection() {
	live := make(map[string]bool, len(a.found))
	for _, art := range a.found {
		live[art.Path] = true
	}
	for path := range a.selected {
		if !live[path] {
			delete(a.selected, path)
		}
	}
}

// refresh applies the query, the kind filter and the minimum size to the last
// scan. Everything the pages show comes from shown, so the filters hold
// across all of them.
func (a *App) refresh() {
	shown := scan.Filter(a.found, a.query)
	if a.kindFilter != "" {
		byKind := shown[:0:0]
		for _, art := range shown {
			if art.Kind == a.kindFilter {
				byKind = append(byKind, art)
			}
		}
		shown = byKind
	}
	if a.minSize > 0 {
		large := shown[:0:0]
		for _, art := range shown {
			if art.Bytes >= a.minSize {
				large = append(large, art)
			}
		}
		shown = large
	}
	a.shown = shown
	// The rows are derived from shown, so they cannot outlive it.
	a.tableKey = ""
}

// rootPath is the path a scan actually reads, resolving the default to the
// home directory.
func (a *App) rootPath() string {
	if len(a.roots) > 0 {
		return a.roots[0]
	}
	if home, err := homeDir(); err == nil {
		return home
	}
	return ""
}

// updateRoot works out what the window calls the place being scanned, and
// the capacity of the volume it is on. It runs when the roots change and
// when a scan finishes, never per frame: naming a volume is a syscall.
func (a *App) updateRoot() {
	path := a.rootPath()
	a.rootName = a.nameFor(path)

	vol, ok := disk.VolumeFor(path)
	if !ok {
		a.haveDisk = false
		return
	}
	// The capacity card names the volume the way the header does. The
	// label comes from the cached list: VolumeFor reports capacity only,
	// so its Label is the bare root.
	if cached, ok := a.cachedVolume(vol.Root); ok {
		vol.Label = cached.Friendly()
	}
	a.volume = vol
	a.haveDisk = true
}

// cachedVolume finds a volume in the list read at startup, which is the
// only place the volume's own label is available.
func (a *App) cachedVolume(root string) (disk.Volume, bool) {
	for _, v := range a.volumes {
		if v.Root == root {
			return v, true
		}
	}
	return disk.Volume{}, false
}

// nameFor names a scan target. A whole volume is named the way the system
// names it, "Windows (C:)" rather than "C:\"; anything else keeps its
// full path, because the path is what identifies a folder.
func (a *App) nameFor(path string) string {
	switch {
	case len(a.roots) > 1:
		return fmt.Sprintf("%d folders", len(a.roots))
	case path == "":
		return "this computer"
	}
	if v, ok := a.cachedVolume(path); ok {
		return v.Friendly()
	}
	if v, ok := disk.VolumeFor(path); ok && v.Root == path {
		return v.Friendly()
	}
	if len(a.roots) == 0 {
		return "Home · " + path
	}
	return path
}

// rootLabel is what the window calls the place being scanned. It is read
// on every frame, so it only reads the name computed by updateRoot.
func (a *App) rootLabel() string {
	if a.rootName != "" {
		return a.rootName
	}
	if home, err := homeDir(); err == nil {
		return "Home · " + home
	}
	return "this computer"
}
