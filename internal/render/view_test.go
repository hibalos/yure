package render

import "testing"

func TestLabViewsOrder(t *testing.T) {
	t.Parallel()
	views := LabViews()
	want := []string{
		"SIDE PROFILE (Z-Y)",
		"FRONT MESH (X-Y)",
		"ORBIT FRONT (X-Y)",
		"ORBIT SIDE (Z-Y)",
		"PHASE (Y-Vy)",
	}
	if len(views) != len(want) {
		t.Fatalf("len(LabViews()) = %d, want %d", len(views), len(want))
	}
	for i, w := range want {
		if got := views[i].ShortLabel(); got != w {
			t.Fatalf("views[%d].ShortLabel() = %q, want %q", i, got, w)
		}
	}
	if views[0] != DefaultView() {
		t.Fatalf("LabViews()[0] = %v, want DefaultView() = %v", views[0], DefaultView())
	}
}

func TestResolveView(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		viewFlag  string
		planeFlag string
		viewSet   bool
		planeSet  bool
		want      ViewSpec
		wantErr   bool
	}{
		{name: "defaults", want: DefaultView()},
		{name: "plane_side_only", planeFlag: "side", planeSet: true, want: ViewSpec{Mode: ViewProfile, Plane: PlaneSide}},
		{name: "plane_front_only", planeFlag: "front", planeSet: true, want: ViewSpec{Mode: ViewOrbit, Plane: PlaneFront}},
		{name: "plane_phase_only", planeFlag: "phase", planeSet: true, want: ViewSpec{Mode: ViewOrbit, Plane: PlanePhase}},
		{name: "view_profile", viewFlag: "profile", viewSet: true, want: ViewSpec{Mode: ViewProfile, Plane: PlaneSide}},
		{name: "view_mesh", viewFlag: "mesh", viewSet: true, want: ViewSpec{Mode: ViewMesh, Plane: PlaneFront}},
		{name: "view_orbit_default_plane", viewFlag: "orbit", viewSet: true, want: ViewSpec{Mode: ViewOrbit, Plane: PlaneFront}},
		{name: "view_orbit_side", viewFlag: "orbit", planeFlag: "side", viewSet: true, planeSet: true, want: ViewSpec{Mode: ViewOrbit, Plane: PlaneSide}},
		{name: "view_profile_wrong_plane", viewFlag: "profile", planeFlag: "phase", viewSet: true, planeSet: true, wantErr: true},
		{name: "view_mesh_wrong_plane", viewFlag: "mesh", planeFlag: "side", viewSet: true, planeSet: true, wantErr: true},
		{name: "invalid_view", viewFlag: "cube", viewSet: true, wantErr: true},
		{name: "invalid_plane", planeFlag: "top", planeSet: true, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := ResolveView(tt.viewFlag, tt.planeFlag, tt.viewSet, tt.planeSet)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ResolveView err = %v, wantErr = %v", err, tt.wantErr)
			}
			if !tt.wantErr && got != tt.want {
				t.Fatalf("ResolveView = %v, want %v", got, tt.want)
			}
		})
	}
}
