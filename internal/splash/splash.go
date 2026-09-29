// Package splash renders the startup animation: a rotating figure, then the
// sheep wordmark, then the launcher prompt.
package splash

import (
	"embed"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"golang.org/x/term"
)

//go:embed assets/frames/*.txt assets/title.txt assets/subtitle.txt
var assets embed.FS

const (
	frameInterval = 70 * time.Millisecond
	holdDuration  = 450 * time.Millisecond
)

// Options controls playback. The zero value animates at the default speed.
type Options struct {
	// Writer receives the animation. Defaults to os.Stdout.
	Writer io.Writer
	// Width is the terminal width. Zero means detect it.
	Width int
	// Animate false renders the final frame only, for non-interactive use.
	Animate bool
}

// Play renders the splash. It is best-effort decoration: any failure to read
// assets, measure the terminal, or write output is silently skipped rather
// than blocking startup.
func Play(options Options) {
	writer := options.Writer
	if writer == nil {
		writer = os.Stdout
	}
	width := options.Width
	if width == 0 {
		width = detectWidth()
	}

	title := loadArt("assets/title.txt")
	subtitle := loadArt("assets/subtitle.txt")

	if options.Animate {
		frames := loadFrames()
		// The figure is only drawn when it fits: wrapping a 90-column frame
		// into an 80-column terminal turns the animation into noise.
		if len(frames) > 0 && width >= artWidth(frames[0]) {
			playFrames(writer, frames, width)
		}
	}

	render(writer, title, width)
	render(writer, subtitle, width)
	fmt.Fprintln(writer)
}

func playFrames(writer io.Writer, frames [][]string, width int) {
	height := 0
	for _, frame := range frames {
		if len(frame) > height {
			height = len(frame)
		}
	}
	for index, frame := range frames {
		if index > 0 {
			// Redraw in place so the animation does not scroll the scrollback.
			fmt.Fprintf(writer, "\033[%dA", height)
		}
		padded := append([]string(nil), frame...)
		for len(padded) < height {
			padded = append(padded, "")
		}
		render(writer, padded, width)
		time.Sleep(frameInterval)
	}
	time.Sleep(holdDuration)
	fmt.Fprintf(writer, "\033[%dA", height)
	for i := 0; i < height; i++ {
		fmt.Fprint(writer, "\033[2K\n")
	}
	fmt.Fprintf(writer, "\033[%dA", height)
}

// render centres art within the terminal, skipping lines that do not fit.
func render(writer io.Writer, lines []string, width int) {
	artW := artWidth(lines)
	indent := 0
	if width > artW {
		indent = (width - artW) / 2
	}
	pad := strings.Repeat(" ", indent)
	for _, line := range lines {
		if line == "" {
			fmt.Fprintln(writer)
			continue
		}
		fmt.Fprintln(writer, pad+line)
	}
}

func artWidth(lines []string) int {
	width := 0
	for _, line := range lines {
		if n := len([]rune(line)); n > width {
			width = n
		}
	}
	return width
}

func loadArt(name string) []string {
	data, err := assets.ReadFile(name)
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimRight(string(data), "\n"), "\n")
}

func loadFrames() [][]string {
	entries, err := assets.ReadDir("assets/frames")
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	// Frames are zero-padded, so lexical order is playback order.
	sort.Strings(names)

	frames := make([][]string, 0, len(names))
	for _, name := range names {
		if art := loadArt("assets/frames/" + name); len(art) > 0 {
			frames = append(frames, art)
		}
	}
	return frames
}

func detectWidth() int {
	width, _, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || width <= 0 {
		return 80
	}
	return width
}
