// Package splash provides the startup animation frames rendered by the
// launcher. Playback belongs to the launcher so the prompt stays usable while
// the animation runs; this package only loads and measures the artwork.
package splash

import (
	"embed"
	"sort"
	"strings"
	"time"
)

//go:embed assets/frames/*.txt
var assets embed.FS

// FrameInterval is the delay between animation frames.
const FrameInterval = 70 * time.Millisecond

// Frames returns the animation in playback order. The result is empty when the
// artwork cannot be read, which callers treat as "no animation".
func Frames() [][]string {
	entries, err := assets.ReadDir("assets/frames")
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	// Frame files are zero-padded, so lexical order is playback order.
	sort.Strings(names)

	frames := make([][]string, 0, len(names))
	for _, name := range names {
		if art := loadArt("assets/frames/" + name); len(art) > 0 {
			frames = append(frames, art)
		}
	}
	return frames
}

// Width reports the widest line across all frames, so the caller can decide
// whether the animation fits the terminal before starting it.
func Width(frames [][]string) int {
	width := 0
	for _, frame := range frames {
		for _, line := range frame {
			if n := len([]rune(line)); n > width {
				width = n
			}
		}
	}
	return width
}

// Height reports the tallest frame. Every frame is padded to this height so
// the animation occupies a fixed block and the prompt below it never shifts.
func Height(frames [][]string) int {
	height := 0
	for _, frame := range frames {
		if len(frame) > height {
			height = len(frame)
		}
	}
	return height
}

// Scale shrinks a frame to fit maxRows and maxCols, preserving its aspect by
// sampling rows and columns. The artwork is 50x90, which is taller than many
// full-screen terminals, so scaling is what lets the animation appear at all
// rather than being skipped. A frame already within bounds is returned as-is.
func Scale(frame []string, maxRows, maxCols int) []string {
	rows := len(frame)
	cols := 0
	for _, line := range frame {
		if n := len([]rune(line)); n > cols {
			cols = n
		}
	}
	if rows == 0 || cols == 0 {
		return frame
	}
	if rows <= maxRows && cols <= maxCols {
		return frame
	}

	targetRows := rows
	if maxRows > 0 && targetRows > maxRows {
		targetRows = maxRows
	}
	// Terminal cells are roughly twice as tall as wide, so the column budget
	// is scaled against the row ratio to keep the figure from being squashed.
	targetCols := cols
	if targetRows < rows {
		targetCols = cols * targetRows / rows
	}
	if maxCols > 0 && targetCols > maxCols {
		targetCols = maxCols
	}
	if targetRows < 1 || targetCols < 1 {
		return frame
	}

	scaled := make([]string, 0, targetRows)
	for r := 0; r < targetRows; r++ {
		line := []rune(frame[r*rows/targetRows])
		out := make([]rune, 0, targetCols)
		for c := 0; c < targetCols; c++ {
			idx := c * cols / targetCols
			if idx < len(line) {
				out = append(out, line[idx])
				continue
			}
			out = append(out, ' ')
		}
		scaled = append(scaled, strings.TrimRight(string(out), " "))
	}
	return scaled
}

// Pad returns the frame centred within width and extended to height lines.
func Pad(frame []string, width, height int) []string {
	artWidth := 0
	for _, line := range frame {
		if n := len([]rune(line)); n > artWidth {
			artWidth = n
		}
	}
	indent := ""
	if width > artWidth {
		indent = strings.Repeat(" ", (width-artWidth)/2)
	}

	padded := make([]string, 0, height)
	for _, line := range frame {
		if line == "" {
			padded = append(padded, "")
			continue
		}
		padded = append(padded, indent+line)
	}
	for len(padded) < height {
		padded = append(padded, "")
	}
	if len(padded) > height {
		padded = padded[:height]
	}
	return padded
}

func loadArt(name string) []string {
	data, err := assets.ReadFile(name)
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimRight(string(data), "\n"), "\n")
}
