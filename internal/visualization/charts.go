// Package visualization renders SVG charts from catalog data.
package visualization

import (
	"fmt"
	"html"
	"math"
	"sort"
	"strconv"
	"strings"

	"datadex/internal/models"
)

func escape(s string) string { return html.EscapeString(s) }

// ReleaseCurve builds an SVG line chart of games per release year (Bonus M6).
// En SVG, l'axe vertical va vers le bas : plus la valeur est grande, plus y est petit.
func ReleaseCurve(games []models.Game) (string, string) {
	yearCounts := map[int]int{}
	validCount := 0
	for _, g := range games {
		d := strings.TrimSpace(g.ReleaseDate)
		if len(d) >= 4 {
			// Extract 4 digits year
			var y int
			for i := 0; i+4 <= len(d); i++ {
				if n, err := strconv.Atoi(d[i : i+4]); err == nil && n >= 1990 && n <= 2030 {
					y = n
					break
				}
			}
			if y > 0 {
				yearCounts[y]++
				validCount++
			}
		}
	}

	var years []int
	for y := range yearCounts {
		years = append(years, y)
	}
	sort.Ints(years)

	// Keep up to last 10 available years
	if len(years) > 10 {
		years = years[len(years)-10:]
	}

	if len(years) < 2 {
		return `<svg width="420" height="220" role="img" aria-label="Pas assez de données"><text x="20" y="110" fill="currentColor">Pas assez de données de date</text></svg>`,
			"Données insuffisantes pour tracer la courbe."
	}

	maxVal := 1
	peakYear := years[0]
	for _, y := range years {
		c := yearCounts[y]
		if c > maxVal {
			maxVal = c
			peakYear = y
		}
	}

	const (
		svgW   = 460
		svgH   = 240
		left   = 45
		top    = 30
		plotW  = 380
		plotH  = 160
		bottom = top + plotH
	)

	stepX := float64(plotW) / float64(len(years)-1)
	var points []string
	var pointCircles strings.Builder
	var xLabels strings.Builder

	for i, y := range years {
		c := yearCounts[y]
		px := float64(left) + float64(i)*stepX
		py := float64(top) + float64(maxVal-c)*float64(plotH)/float64(maxVal)
		points = append(points, fmt.Sprintf("%.1f,%.1f", px, py))

		fmt.Fprintf(&pointCircles, `<circle cx="%.1f" cy="%.1f" r="4" fill="var(--accent, #3aa6a0)" />`, px, py)
		fmt.Fprintf(&pointCircles, `<text x="%.1f" y="%.1f" font-size="11" text-anchor="middle" fill="currentColor">%d</text>`, px, py-8, c)
		fmt.Fprintf(&xLabels, `<text x="%.1f" y="%d" font-size="11" text-anchor="middle" fill="var(--muted, #888)">%d</text>`, px, bottom+18, y)
	}

	pointsStr := strings.Join(points, " ")

	var b strings.Builder
	fmt.Fprintf(&b, `<svg width="%d" height="%d" viewBox="0 0 %d %d" role="img" aria-label="Nombre de jeux par an" class="chart">`, svgW, svgH, svgW, svgH)
	// Grid / baseline
	fmt.Fprintf(&b, `<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="var(--border, #444)" stroke-width="1" />`, left, bottom, left+plotW, bottom)
	// The curve polyline
	fmt.Fprintf(&b, `<polyline points="%s" fill="none" stroke="var(--accent, #3aa6a0)" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"></polyline>`, pointsStr)
	b.WriteString(pointCircles.String())
	b.WriteString(xLabels.String())
	b.WriteString(`</svg>`)

	summary := fmt.Sprintf("La courbe présente l'évolution des sorties de %d à %d. L'année pic est %d avec %d jeux sortis.",
		years[0], years[len(years)-1], peakYear, yearCounts[peakYear])

	return b.String(), summary
}

// PlatformBars builds a horizontal bar chart of games per platform.
func PlatformBars(games []models.Game, top int) string {
	svg, _ := PlatformBarsWithSummary(games, top)
	return svg
}

// PlatformBarsWithSummary builds the bar chart and returns a descriptive sentence with figures (Bonus M6).
func PlatformBarsWithSummary(games []models.Game, top int) (string, string) {
	counts := map[string]int{}
	for _, g := range games {
		p := g.Platform
		if p == "" {
			p = "Unknown"
		}
		counts[p]++
	}
	type row struct {
		name  string
		count int
	}
	var rows []row
	for n, c := range counts {
		rows = append(rows, row{n, c})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].count != rows[j].count {
			return rows[i].count > rows[j].count
		}
		return rows[i].name < rows[j].name
	})
	if top <= 0 {
		top = 8
	}
	var labels []row
	if len(rows) > top {
		other := 0
		for _, r := range rows[top:] {
			other += r.count
		}
		labels = append(rows[:top:top], row{"Other", other})
	} else {
		labels = rows
	}

	const (
		barH    = 26
		gap     = 10
		labelW  = 150
		valueW  = 46
		maxBar  = 420
		leftPad = 12
	)
	width := leftPad + labelW + maxBar + valueW + 12
	height := leftPad*2 + len(labels)*(barH+gap) - gap
	max := 1
	for _, r := range labels {
		if r.count > max {
			max = r.count
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" role="img" aria-label="Games by platform" class="chart">`, width, height)
	y := leftPad
	for _, r := range labels {
		w := maxBar * r.count / max
		fmt.Fprintf(&b, `<text x="%d" y="%d" class="chart-label">%s</text>`,
			leftPad, y+barH-8, escape(r.name))
		fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="%d" rx="4" class="chart-bar"/>`,
			leftPad+labelW, y, w, barH-6)
		fmt.Fprintf(&b, `<text x="%d" y="%d" class="chart-value">%d</text>`,
			leftPad+labelW+w+8, y+barH-8, r.count)
		y += barH + gap
	}
	b.WriteString(`</svg>`)

	topName := "N/A"
	topCount := 0
	if len(labels) > 0 {
		topName = labels[0].name
		topCount = labels[0].count
	}
	summary := fmt.Sprintf("Répartition des jeux par plateforme : %s arrive en tête avec %d titres sur un catalogue analysé de %d jeux.",
		topName, topCount, len(games))

	return b.String(), summary
}

// FreePaidPie builds a donut/pie chart of free vs paid games.
func FreePaidPie(games []models.Game) string {
	free, paid := 0, 0
	for _, g := range games {
		if g.IsFree {
			free++
		} else {
			paid++
		}
	}
	total := free + paid
	if total == 0 {
		return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 160" role="img" aria-label="No data" class="chart chart-pie"></svg>`
	}

	const (
		cx, cy = 90, 90
		r      = 70
	)
	// Donut: one full circle for paid, one arc for free.
	freeAngle := 360 * float64(free) / float64(total)
	arc := arcPath(cx, cy, r, r-22, freeAngle)

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 160" role="img" aria-label="Free versus paid games" class="chart chart-pie">`)
	fmt.Fprintf(&b, `<circle cx="%d" cy="%d" r="%d" class="pie-paid"/>`, cx, cy, r)
	if free > 0 {
		fmt.Fprintf(&b, `<path d="%s" class="pie-free"/>`, arc)
	}
	fmt.Fprintf(&b, `<circle cx="%d" cy="%d" r="%d" class="pie-hole"/>`, cx, cy, r-22)
	legendX := 185
	legendY := 72
	fmt.Fprintf(&b, `<rect x="%d" y="%d" width="12" height="12" rx="3" class="pie-free"/><text x="%d" y="%d" class="chart-label">%s %d (%.0f%%)</text>`,
		legendX, legendY-10, legendX+20, legendY, escape("Free"), free, 100*float64(free)/float64(total))
	legendY += 30
	fmt.Fprintf(&b, `<rect x="%d" y="%d" width="12" height="12" rx="3" class="pie-paid"/><text x="%d" y="%d" class="chart-label">%s %d (%.0f%%)</text>`,
		legendX, legendY-10, legendX+20, legendY, escape("Paid"), paid, 100*float64(paid)/float64(total))
	b.WriteString(`</svg>`)
	return b.String()
}

// arcPath returns a donut slice path starting at 12 o'clock, sweeping
// clockwise: outer arc, radial cut, inner arc back, radial cut, closed.
func arcPath(cx, cy, rOuter, rInner, angleDeg float64) string {
	start := polar(cx, cy, rOuter, 0)      // 12 o'clock
	end := polar(cx, cy, rOuter, angleDeg) // sweep clockwise
	iEnd := polar(cx, cy, rInner, angleDeg)
	iStart := polar(cx, cy, rInner, 0)
	large := 0
	if angleDeg > 180 {
		large = 1
	}
	return fmt.Sprintf("M %.2f %.2f A %.2f %.2f 0 %d 1 %.2f %.2f L %.2f %.2f A %.2f %.2f 0 %d 0 %.2f %.2f Z",
		start.x, start.y, rOuter, rOuter, large, end.x, end.y,
		iEnd.x, iEnd.y, rInner, rInner, large, iStart.x, iStart.y)
}

type pt struct{ x, y float64 }

func polar(cx, cy, r, angleDeg float64) pt {
	rad := (angleDeg - 90) * math.Pi / 180
	return pt{cx + r*math.Cos(rad), cy + r*math.Sin(rad)}
}
