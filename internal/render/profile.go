package render

import (
	"math"
	"slices"

	"github.com/hibalos/yure/internal/physics"
)

const (
	idxT1 = 0
	idxT2 = 1
	idxU2 = 3
	idxU3 = 4
	idxM2 = 8
	idxM3 = 9
	idxN2 = 13
	idxN3 = 14
	idxB2 = 17
	idxB3 = 18

	profileSamplesPerSeg = 10
)

var sagittalLandmarkIndices = [10]int{
	idxT2, idxU3, idxM3, idxN3, idxB3,
	idxT1, idxU2, idxM2, idxN2, idxB2,
}

func isCyclicMotion(m physics.MotionPreset) bool {
	return m != physics.MotionDance
}

// frontMeshEdges defines the 2-5-5-5-2 lattice connectivity across the 19 surface landmarks.
var frontMeshEdges = [][2]int{
	// Horizontal rows
	{0, 1},
	{2, 3},
	{3, 4},
	{4, 5},
	{5, 6},
	{7, 8},
	{8, 9},
	{9, 10},
	{10, 11},
	{12, 13},
	{13, 14},
	{14, 15},
	{15, 16},
	{17, 18},
	// Vertical columns
	{0, 2},
	{2, 7},
	{7, 12},
	{1, 3},
	{3, 8},
	{8, 13},
	{13, 17},
	{1, 4},
	{4, 9},
	{9, 14},
	{14, 18},
	{5, 10},
	{10, 15},
	{6, 11},
	{11, 16},
	// Lower rim closures
	{12, 17},
	{15, 18},
}

func dist2D(a, b [2]float64) float64 {
	return math.Hypot(b[0]-a[0], b[1]-a[1])
}

func lerp2D(a, b [2]float64, t float64) [2]float64 {
	return [2]float64{
		a[0]*(1-t) + b[0]*t,
		a[1]*(1-t) + b[1]*t,
	}
}

func catmullRomSegment(p0, p1, p2, p3 [2]float64, samples int) [][2]float64 {
	const alpha = 0.5 // centripetal parameterization avoids loops and cusps
	t0 := 0.0
	t1 := t0 + math.Pow(max(dist2D(p0, p1), 1e-6), alpha)
	t2 := t1 + math.Pow(max(dist2D(p1, p2), 1e-6), alpha)
	t3 := t2 + math.Pow(max(dist2D(p2, p3), 1e-6), alpha)

	out := make([][2]float64, 0, samples)
	for s := range samples {
		t := t1 + (t2-t1)*float64(s)/float64(samples)
		a1 := lerp2D(p0, p1, (t-t0)/(t1-t0))
		a2 := lerp2D(p1, p2, (t-t1)/(t2-t1))
		a3 := lerp2D(p2, p3, (t-t2)/(t3-t2))
		b1 := lerp2D(a1, a2, (t-t0)/(t2-t0))
		b2 := lerp2D(a2, a3, (t-t1)/(t3-t1))
		out = append(out, lerp2D(b1, b2, (t-t1)/(t2-t1)))
	}
	return out
}

func mirrorEndpoint(a, b [2]float64) [2]float64 {
	return [2]float64{2*a[0] - b[0], 2*a[1] - b[1]}
}

// CatmullRom evaluates a centripetal Catmull-Rom spline passing through every control point.
func CatmullRom(pts [][2]float64, samplesPerSeg int) [][2]float64 {
	if len(pts) < 2 {
		return slices.Clone(pts)
	}
	if samplesPerSeg <= 0 {
		samplesPerSeg = 8
	}
	last := len(pts) - 1
	padded := make([][2]float64, 0, len(pts)+2)
	padded = append(padded, mirrorEndpoint(pts[0], pts[1]))
	padded = append(padded, pts...)
	padded = append(padded, mirrorEndpoint(pts[last], pts[max(0, last-1)]))

	out := make([][2]float64, 0, last*samplesPerSeg+1)
	for i := range last {
		seg := catmullRomSegment(padded[i], padded[i+1], padded[i+2], padded[i+3], samplesPerSeg)
		out = append(out, seg...)
	}
	out = append(out, pts[last])
	return out
}

// ChestWallZ returns the reference chest-wall Z coordinate (mm) behind the upper-root landmarks.
func ChestWallZ(rest [physics.NumPoints]physics.Vec3) float64 {
	return min(rest[idxT1][2], rest[idxT2][2], rest[idxU3][2]) - 12.0
}

// SideProfileControlPoints builds the sagittal Z-Y primary cross-section contour (wall -> T2 -> U3 -> M3 -> N3 -> B3 -> wall).
func SideProfileControlPoints(rest, surf [physics.NumPoints]physics.Vec3) [][2]float64 {
	wallZ := ChestWallZ(rest)
	topY := max(rest[idxT2][1]+16.0, surf[idxT2][1]+8.0)
	imfY := rest[idxB3][1] - 10.0
	return [][2]float64{
		{wallZ, topY},
		{surf[idxT2][2], surf[idxT2][1]},
		{surf[idxU3][2], surf[idxU3][1]},
		{surf[idxM3][2], surf[idxM3][1]},
		{surf[idxN3][2], surf[idxN3][1]},
		{surf[idxB3][2], surf[idxB3][1]},
		{wallZ, imfY},
	}
}

// SecondaryRibControlPoints returns the medial sagittal rib contour (T1 -> U2 -> M2 -> N2 -> B2) in (z, y).
func SecondaryRibControlPoints(surf [physics.NumPoints]physics.Vec3) [][2]float64 {
	return [][2]float64{
		{surf[idxT1][2], surf[idxT1][1]},
		{surf[idxU2][2], surf[idxU2][1]},
		{surf[idxM2][2], surf[idxM2][1]},
		{surf[idxN2][2], surf[idxN2][1]},
		{surf[idxB2][2], surf[idxB2][1]},
	}
}

func projectDots(vp Viewport, pts [][2]float64) [][2]int {
	out := make([][2]int, len(pts))
	for i, p := range pts {
		x, y := vp.ToDot(p[0], p[1])
		out[i] = [2]int{x, y}
	}
	return out
}

func traceTip2D(tr *physics.Trace, useFEM bool, hAxis int) [][2]float64 {
	if useFEM {
		out := make([][2]float64, len(tr.FEMMM))
		for i := range tr.FEMMM {
			s, _ := tr.FEMSurfaceMM(i)
			out[i] = [2]float64{s[idxN3][hAxis], s[idxN3][1]}
		}
		return out
	}
	out := make([][2]float64, len(tr.Frames))
	for i := range tr.Frames {
		s, _ := tr.SurfaceMM(i)
		out[i] = [2]float64{s[idxN3][hAxis], s[idxN3][1]}
	}
	return out
}

func profileCurveForFrame(rest [physics.NumPoints]physics.Vec3, tr *physics.Trace, useFEM bool, idx int) ([physics.NumPoints]physics.Vec3, [][2]float64, bool) {
	var surf [physics.NumPoints]physics.Vec3
	var ok bool
	if useFEM {
		surf, ok = tr.FEMSurfaceMM(idx)
	} else {
		surf, ok = tr.SurfaceMM(idx)
	}
	if !ok {
		return surf, nil, false
	}
	return surf, CatmullRom(SideProfileControlPoints(rest, surf), profileSamplesPerSeg), true
}

func profileBoundsSeries(cols []TraceColumn) [][][2]float64 {
	var series [][][2]float64
	appendTrace := func(tr *physics.Trace, useFEM bool) {
		if tr == nil {
			return
		}
		rest := tr.RestMM
		series = append(series, CatmullRom(SideProfileControlPoints(rest, rest), profileSamplesPerSeg))
		maxIdx, minIdx, ok := traceExtremes(tr, useFEM)
		if !ok {
			return
		}
		for _, idx := range []int{maxIdx, minIdx} {
			surf, curve, ok := profileCurveForFrame(rest, tr, useFEM, idx)
			if ok {
				series = append(series, curve, SecondaryRibControlPoints(surf))
			}
		}
		series = append(series, traceTip2D(tr, useFEM, 2))
	}
	for _, col := range cols {
		appendTrace(col.Trace, col.UseFEM)
	}
	return series
}

func drawProfileGuides(cv *BrailleCanvas, vp Viewport, rest [physics.NumPoints]physics.Vec3) {
	wallX, _ := vp.ToDot(ChestWallZ(rest), 0)
	for y := 0; y < cv.HeightDots(); y += 2 {
		cv.SetDot(wallX, y, ColorGrid, 1)
	}
	_, restTipY := vp.ToDot(0, rest[idxN3][1])
	for x := wallX; x < cv.WidthDots(); x += 4 {
		cv.SetDot(x, restTipY, ColorGrid, 1)
	}
}

func drawProfileColumn(cv *BrailleCanvas, vp Viewport, tr *physics.Trace, useFEM bool, liveCol ColorCode, cursor int) {
	rest := tr.RestMM
	drawProfileGuides(cv, vp, rest)

	restDots := projectDots(vp, CatmullRom(SideProfileControlPoints(rest, rest), profileSamplesPerSeg))
	cv.DrawDashedPolyline(restDots, 3, ColorDim, 2)

	if cursor < 0 {
		drawProfileStrobe(cv, vp, tr, useFEM)
		return
	}
	drawProfileLive(cv, vp, tr, useFEM, liveCol, cursor)
}

func drawProfileStrobe(cv *BrailleCanvas, vp Viewport, tr *physics.Trace, useFEM bool) {
	var maxIdx, minIdx int
	var ok bool
	if useFEM {
		maxIdx, minIdx, ok = tr.FEMTipExtremes()
	} else {
		maxIdx, minIdx, ok = tr.TipExtremes()
	}
	if !ok {
		return
	}
	if minSurf, minCurve, ok := profileCurveForFrame(tr.RestMM, tr, useFEM, minIdx); ok {
		cv.DrawPolyline(projectDots(vp, minCurve), ColorAmber, 4)
		nx, ny := vp.ToDot(minSurf[idxN3][2], minSurf[idxN3][1])
		cv.DrawMarker(nx, ny, ColorAmber, 7)
	}
	if maxSurf, maxCurve, ok := profileCurveForFrame(tr.RestMM, tr, useFEM, maxIdx); ok {
		cv.DrawPolyline(projectDots(vp, maxCurve), ColorCyan, 5)
		nx, ny := vp.ToDot(maxSurf[idxN3][2], maxSurf[idxN3][1])
		cv.DrawMarker(nx, ny, ColorCyan, 8)
	}
}

func drawProfileLive(cv *BrailleCanvas, vp Viewport, tr *physics.Trace, useFEM bool, liveCol ColorCode, cursor int) {
	n := len(tr.Frames)
	if useFEM {
		n = len(tr.FEMMM)
	}
	if n == 0 {
		return
	}
	idx := cursor % n
	trail := traceTip2D(tr, useFEM, 2)
	drawDimTrail(cv, vp, trail, idx, isCyclicMotion(tr.Motion))

	surf, curve, ok := profileCurveForFrame(tr.RestMM, tr, useFEM, idx)
	if !ok {
		return
	}
	for _, p := range sagittalLandmarkIndices {
		px, py := vp.ToDot(surf[p][2], surf[p][1])
		cv.SetDot(px, py, ColorDim, 3)
	}
	rib := CatmullRom(SecondaryRibControlPoints(surf), 6)
	cv.DrawDashedPolyline(projectDots(vp, rib), 3, ColorDim, 3)
	cv.DrawPolyline(projectDots(vp, curve), liveCol, 6)
	nx, ny := vp.ToDot(surf[idxN3][2], surf[idxN3][1])
	cv.DrawCross(nx, ny, ColorWhite, 10)
}

func drawDimTrail(cv *BrailleCanvas, vp Viewport, trail [][2]float64, cursor int, isCyclic bool) {
	if len(trail) < 2 {
		return
	}
	for i := 1; i < len(trail); i++ {
		if isCyclic {
			age := (cursor - i + len(trail)) % len(trail)
			if age > len(trail)/2 {
				continue
			}
		} else if i > cursor || cursor-i > len(trail)/2 {
			continue
		}
		x0, y0 := vp.ToDot(trail[i-1][0], trail[i-1][1])
		x1, y1 := vp.ToDot(trail[i][0], trail[i][1])
		cv.DrawLine(x0, y0, x1, y1, ColorDim, 2)
	}
}

func profileCanvases(cols []TraceColumn, primary *physics.Trace, colW, colH, cursor int) (cvs []*BrailleCanvas, vp Viewport) {
	vp = FitBoundsViewport(colW, colH, false, profileBoundsSeries(cols)...)
	cvs = make([]*BrailleCanvas, len(cols))
	for i, col := range cols {
		cv := NewBrailleCanvas(colW, colH)
		if col.Trace != nil {
			if col.UseFEM && len(col.Trace.FEMMM) == 0 {
				drawProfileGuides(cv, vp, col.Trace.RestMM)
			} else {
				cur := cursorForColumn(col, primary, cursor)
				drawProfileColumn(cv, vp, col.Trace, col.UseFEM, col.Color, cur)
			}
		}
		cvs[i] = cv
	}
	return cvs, vp
}

func profileCanvases3(cols [3]TraceColumn, opts FigureOptions) (cvs [3]*BrailleCanvas, vp Viewport) {
	list, vp := profileCanvases(cols[:], cols[opts.PrimaryIndex].Trace, opts.ColW, opts.ColH, opts.Cursor)
	copy(cvs[:], list)
	return cvs, vp
}

func meshBoundsSeries(cols []TraceColumn) [][][2]float64 {
	var series [][][2]float64
	appendTrace := func(tr *physics.Trace, useFEM bool) {
		if tr == nil {
			return
		}
		restPts := make([][2]float64, physics.NumPoints)
		for p := range physics.NumPoints {
			restPts[p] = [2]float64{tr.RestMM[p][0], tr.RestMM[p][1]}
		}
		series = append(series, restPts)
		n := len(tr.Frames)
		if useFEM {
			n = len(tr.FEMMM)
		}
		if n == 0 {
			return
		}
		pts := make([][2]float64, 0, n*physics.NumPoints)
		for i := range n {
			surf, _ := traceSurface(tr, useFEM, i)
			for p := range physics.NumPoints {
				pts = append(pts, [2]float64{surf[p][0], surf[p][1]})
			}
		}
		series = append(series, pts)
	}
	for _, col := range cols {
		appendTrace(col.Trace, col.UseFEM)
	}
	return series
}

func drawMesh(cv *BrailleCanvas, vp Viewport, surf [physics.NumPoints]physics.Vec3, col ColorCode, prio uint8, dashed bool) {
	for _, e := range frontMeshEdges {
		p0 := [2]float64{surf[e[0]][0], surf[e[0]][1]}
		p1 := [2]float64{surf[e[1]][0], surf[e[1]][1]}
		seg := projectDots(vp, [][2]float64{p0, p1})
		if dashed {
			cv.DrawDashedPolyline(seg, 3, col, prio)
			continue
		}
		cv.DrawPolyline(seg, col, prio)
	}
}

// DrawFrontMesh draws the 19-point front surface lattice on cv using the given viewport and style.
func DrawFrontMesh(cv *BrailleCanvas, vp Viewport, surf [physics.NumPoints]physics.Vec3, col ColorCode, prio uint8, dashed bool) {
	drawMesh(cv, vp, surf, col, prio, dashed)
}

func traceExtremes(tr *physics.Trace, useFEM bool) (maxIdx, minIdx int, ok bool) {
	if useFEM {
		return tr.FEMTipExtremes()
	}
	return tr.TipExtremes()
}

func traceSurface(tr *physics.Trace, useFEM bool, idx int) ([physics.NumPoints]physics.Vec3, bool) {
	if useFEM {
		return tr.FEMSurfaceMM(idx)
	}
	return tr.SurfaceMM(idx)
}

func drawMeshStrobe(cv *BrailleCanvas, vp Viewport, tr *physics.Trace, useFEM bool) {
	maxIdx, minIdx, ok := traceExtremes(tr, useFEM)
	if !ok {
		return
	}
	if minSurf, ok := traceSurface(tr, useFEM, minIdx); ok {
		drawMesh(cv, vp, minSurf, ColorAmber, 4, false)
		mx, my := vp.ToDot(minSurf[idxN3][0], minSurf[idxN3][1])
		cv.DrawMarker(mx, my, ColorAmber, 7)
	}
	if maxSurf, ok := traceSurface(tr, useFEM, maxIdx); ok {
		drawMesh(cv, vp, maxSurf, ColorCyan, 5, false)
		xx, xy := vp.ToDot(maxSurf[idxN3][0], maxSurf[idxN3][1])
		cv.DrawMarker(xx, xy, ColorCyan, 8)
	}
}

func drawMeshColumn(cv *BrailleCanvas, vp Viewport, tr *physics.Trace, useFEM bool, liveCol ColorCode, cursor int) {
	drawMesh(cv, vp, tr.RestMM, ColorDim, 2, true)
	if cursor < 0 {
		drawMeshStrobe(cv, vp, tr, useFEM)
		return
	}
	n := len(tr.Frames)
	if useFEM {
		n = len(tr.FEMMM)
	}
	if n == 0 {
		return
	}
	idx := cursor % n
	drawDimTrail(cv, vp, traceTip2D(tr, useFEM, 0), idx, isCyclicMotion(tr.Motion))
	surf, ok := traceSurface(tr, useFEM, idx)
	if !ok {
		return
	}
	drawMesh(cv, vp, surf, liveCol, 5, false)
	nx, ny := vp.ToDot(surf[idxN3][0], surf[idxN3][1])
	cv.DrawCross(nx, ny, ColorWhite, 10)
}

func meshCanvases(cols []TraceColumn, primary *physics.Trace, colW, colH, cursor int) (cvs []*BrailleCanvas, vp Viewport) {
	vp = FitBoundsViewport(colW, colH, false, meshBoundsSeries(cols)...)
	cvs = make([]*BrailleCanvas, len(cols))
	for i, col := range cols {
		cv := NewBrailleCanvas(colW, colH)
		if col.Trace != nil {
			if col.UseFEM && len(col.Trace.FEMMM) == 0 {
				drawMesh(cv, vp, col.Trace.RestMM, ColorDim, 2, true)
			} else {
				cur := cursorForColumn(col, primary, cursor)
				drawMeshColumn(cv, vp, col.Trace, col.UseFEM, col.Color, cur)
			}
		}
		cvs[i] = cv
	}
	return cvs, vp
}

func meshCanvases3(cols [3]TraceColumn, opts FigureOptions) (cvs [3]*BrailleCanvas, vp Viewport) {
	list, vp := meshCanvases(cols[:], cols[opts.PrimaryIndex].Trace, opts.ColW, opts.ColH, opts.Cursor)
	copy(cvs[:], list)
	return cvs, vp
}
