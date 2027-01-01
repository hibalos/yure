package render

import "fmt"

// ViewMode selects the geometric representation rendered in 3-column views.
type ViewMode string

const (
	// ViewProfile renders the side cross-section profile (Z-Y) anchored at the chest wall.
	ViewProfile ViewMode = "profile"
	// ViewMesh renders the front 19-point surface lattice (X-Y).
	ViewMesh ViewMode = "mesh"
	// ViewOrbit renders the single-point N3 trajectory or phase portrait.
	ViewOrbit ViewMode = "orbit"
)

// ViewPlane selects the 2D projection plane for orbit views (or implicit CLI presets).
type ViewPlane string

const (
	// PlaneSide projects anterior (Z) vs vertical (Y).
	PlaneSide ViewPlane = "side"
	// PlaneFront projects mediolateral (X) vs vertical (Y).
	PlaneFront ViewPlane = "front"
	// PlanePhase projects vertical displacement (Y) vs velocity (Vy).
	PlanePhase ViewPlane = "phase"
)

// ViewSpec pairs a ViewMode with its projection ViewPlane.
type ViewSpec struct {
	Mode  ViewMode
	Plane ViewPlane
}

// DefaultView returns the flagship side-profile view.
func DefaultView() ViewSpec {
	return ViewSpec{Mode: ViewProfile, Plane: PlaneSide}
}

// LabViews returns the ordered list of interactive views cycled by Tab in yure lab.
func LabViews() []ViewSpec {
	return []ViewSpec{
		{Mode: ViewProfile, Plane: PlaneSide},
		{Mode: ViewMesh, Plane: PlaneFront},
		{Mode: ViewOrbit, Plane: PlaneFront},
		{Mode: ViewOrbit, Plane: PlaneSide},
		{Mode: ViewOrbit, Plane: PlanePhase},
	}
}

// ShortLabel returns the concise display title for the view.
func (v ViewSpec) ShortLabel() string {
	switch v.Mode {
	case ViewProfile:
		return "SIDE PROFILE (Z-Y)"
	case ViewMesh:
		return "FRONT MESH (X-Y)"
	case ViewOrbit:
		switch v.Plane {
		case PlaneSide:
			return "ORBIT SIDE (Z-Y)"
		case PlanePhase:
			return "PHASE (Y-Vy)"
		case PlaneFront:
			return "ORBIT FRONT (X-Y)"
		default:
			return "ORBIT FRONT (X-Y)"
		}
	default:
		return "SIDE PROFILE (Z-Y)"
	}
}

// Subtitle describes the axes and visual legend for the view header.
func (v ViewSpec) Subtitle(strobe bool) string {
	switch v.Mode {
	case ViewProfile:
		if strobe {
			return "SIDE PROFILE (Z-Y projected, virtual chest wall)  | -> +Z anterior, +Y up  [dotted=Rest, solid=MAX/MIN, +=N3]"
		}
		return "SIDE PROFILE (Z-Y projected, virtual chest wall)  | -> +Z anterior, +Y up  [dotted=Rest, solid=Live, trail=N3]"
	case ViewMesh:
		if strobe {
			return "FRONT MESH (X-Y)  19-pt 2-5-5-5-2 lattice  [dotted=Rest, solid=MAX/MIN, +=N3]"
		}
		return "FRONT MESH (X-Y)  19-pt 2-5-5-5-2 lattice  [dotted=Rest, solid=Live, trail=N3]"
	case ViewOrbit:
		switch v.Plane {
		case PlaneSide:
			return "ORBIT SIDE (Z-Y)  anterior-up"
		case PlanePhase:
			return "PHASE (Y-Vy)  mm vs cm/s"
		case PlaneFront:
			return "ORBIT FRONT (X-Y)  left-up"
		default:
			return "ORBIT FRONT (X-Y)  left-up"
		}
	default:
		return "SIDE PROFILE (Z-Y)"
	}
}

func parseViewMode(s string) (ViewMode, error) {
	switch ViewMode(s) {
	case ViewProfile, ViewMesh, ViewOrbit:
		return ViewMode(s), nil
	default:
		return "", fmt.Errorf("invalid --view %q (expected profile|mesh|orbit)", s)
	}
}

func parseViewPlane(s string) (ViewPlane, error) {
	switch ViewPlane(s) {
	case PlaneSide, PlaneFront, PlanePhase:
		return ViewPlane(s), nil
	default:
		return "", fmt.Errorf("invalid --plane %q (expected side|front|phase)", s)
	}
}

// ResolveView combines CLI --view and --plane flags into a validated ViewSpec.
func ResolveView(viewFlag, planeFlag string, viewSet, planeSet bool) (ViewSpec, error) {
	if !viewSet && !planeSet {
		return DefaultView(), nil
	}

	var mode ViewMode
	var err error
	if viewSet {
		mode, err = parseViewMode(viewFlag)
		if err != nil {
			return ViewSpec{}, err
		}
	}

	var plane ViewPlane
	if planeSet {
		plane, err = parseViewPlane(planeFlag)
		if err != nil {
			return ViewSpec{}, err
		}
	}

	if !viewSet {
		return implicitViewForPlane(plane), nil
	}
	return resolveExplicitView(mode, plane, planeSet)
}

func implicitViewForPlane(plane ViewPlane) ViewSpec {
	if plane == PlaneSide {
		return ViewSpec{Mode: ViewProfile, Plane: PlaneSide}
	}
	return ViewSpec{Mode: ViewOrbit, Plane: plane}
}

func resolveExplicitView(mode ViewMode, plane ViewPlane, planeSet bool) (ViewSpec, error) {
	switch mode {
	case ViewProfile:
		if planeSet && plane != PlaneSide {
			return ViewSpec{}, fmt.Errorf("--view profile only supports --plane side (got %q)", plane)
		}
		return ViewSpec{Mode: ViewProfile, Plane: PlaneSide}, nil
	case ViewMesh:
		if planeSet && plane != PlaneFront {
			return ViewSpec{}, fmt.Errorf("--view mesh only supports --plane front (got %q)", plane)
		}
		return ViewSpec{Mode: ViewMesh, Plane: PlaneFront}, nil
	case ViewOrbit:
		if !planeSet {
			plane = PlaneFront
		}
		return ViewSpec{Mode: ViewOrbit, Plane: plane}, nil
	default:
		return DefaultView(), nil
	}
}

// LensMode selects the 3-column comparison lens rendered by Compare3 and yure lab.
type LensMode string

const (
	// LensAblation compares FEM reference, active NatuPy, and linear twin.
	LensAblation LensMode = "ablation"
	// LensGarment compares NONE, BRA, and SPORTS at the same volume and motion.
	LensGarment LensMode = "garment"
	// LensFPS compares native rate, 60 fps, and 30 fps drive resampling.
	LensFPS LensMode = "fps"
	// LensPhysBone compares one-sided NatuPy against amplitude- and phase-matched linear springs.
	LensPhysBone LensMode = "physbone"
)

// LabLenses returns the ordered list of comparison lenses cycled by [l] in yure lab.
func LabLenses() []LensMode {
	return []LensMode{
		LensAblation,
		LensGarment,
		LensFPS,
		LensPhysBone,
	}
}

// Label returns the human-readable title of the comparison lens.
func (l LensMode) Label() string {
	switch l {
	case LensGarment:
		return "GARMENT (NONE|BRA|SPORTS)"
	case LensFPS:
		return "FPS (NATIVE|60|30)"
	case LensPhysBone:
		return "PHYSBONE (AMP vs PHASE)"
	case LensAblation:
		return "ABLATION"
	default:
		return "ABLATION"
	}
}

// ParseLens validates a lens name flag value.
func ParseLens(s string) (LensMode, error) {
	switch LensMode(s) {
	case LensAblation, LensGarment, LensFPS, LensPhysBone:
		return LensMode(s), nil
	default:
		return "", fmt.Errorf("invalid --lens %q (expected ablation|garment|fps|physbone)", s)
	}
}
