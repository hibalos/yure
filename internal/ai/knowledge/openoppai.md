# OpenOPPAI & Breast Biomechanics Local Knowledge Base (yure)

## NatuPy v0.1.0 Architecture (mino-minomushi/NatuPy, MIT License)
NatuPy distills Finite Element Method (FEM) simulations of soft-tissue breast motion into a lightweight reduced-order model.
- Input: Thorax 9-element drive vector in thorax-fixed frame (x=left, y=up, z=forward): specific force (gravity - linear acceleration, m/s^2), angular velocity (rad/s), angular acceleration (rad/s^2), plus optional arm swing (-1 to 1).
- Standing still drive AT_REST = (0, -9.80665, 0, 0, 0, 0, 0, 0, 0).
- Output: 3D displacements of 19 surface points per side arranged in 5 rows (2-5-5-5-2): T1-T2, U1-U5, M1-M5, N1-N5 (N3 is the tip), B2-B3.
- Volumes: 9 discrete adult breast volumes per side: 100, 200, 300, 400, 534.21, 635.07, 743.54, 859.93, 984.55 mL. Intermediate values are rejected.
- Support conditions: none, bra, bikini, sports. Note that `sports` is explicitly marked UNVERIFIED / doubtful in NatuPy v0.1.0 validation.

## Why One-Sided Straps Create Up/Down Asymmetry
NatuPy's core dynamics use 5 coupled oscillators plus 12 one-sided smooth-hinge straps (plus a small history regression term).
- When moving downward, specific straps pull taut (hinge activates), steeply increasing restoring force and damping.
- When moving upward, those straps go slack, allowing much larger upward travel.
- Empirical validation on 743.54 mL / none / run_fitted:
  - FEM reference: N3 y = +73 / -12 mm.
  - Full NatuPy: N3 y = +72 / -12 mm (19-pt RMSE = 1.23 mm).
  - Linear Twin (straps replaced by symmetric two-way springs matching rest slope): N3 y = +87 / -67 mm (19-pt RMSE = 18.33 mm).
- History correction has minor effect on unseen running (~0.1-0.2 mm RMSE change) and is documented as a non-physical regression term.
- Removing bra support increases amplitude and strongly increases nonlinearity/asymmetry; wearing a bra reduces amplitude and makes motion closer to linear.

## Nonlinear Resonance & Frequency Sweep Characteristics
Because of the 12 one-sided hardening straps, there is no single fixed linear resonance frequency:
- For 743.54 mL / none under vertical sinusoidal excitation:
  - 1 m/s^2 amplitude -> peak around 3.75 Hz (gain ~28.2 mm/(m/s^2))
  - 5 m/s^2 amplitude -> peak shifts up to ~4.25 Hz (gain ~14.3), with a secondary superharmonic bump near 2.0 Hz
  - 20 m/s^2 amplitude -> peak shifts up to ~4.75 Hz (gain ~6.6)
- The lowest natural mode (~2.74 Hz for 743.54 none) is predominantly lateral (x-axis), while the primary vertical mode is higher (~3.62 Hz). Therefore axis selection (x, y, z) and amplitude both matter.

## Spatial Modes & Inter-Point Stretch
- Across 19 points x 3 axes (57 coordinates), the top 3 spatial modes (PCA/SVD) capture ~96-97% of variance in FEM running data.
- Phase differences across the 19 points are small (~8 ms, under one 60 fps frame); spatial difference is primarily in amplitude distribution.
- Under pure vertical excitation, left and right sides behave identically (0 mm difference). Lateral acceleration and thorax twist (yaw/roll) produce L/R asymmetry.
- Distance changes between neighboring markers reach ~+38% / -41% in FEM running; these are chord-length changes between discrete points, not direct continuum skin strain.

## Evidence Levels & Scientific Honesty
- FEM: Directly compared against bundled FEM simulation data (e.g., 400 / 743.54 running and dance pairs).
- MODEL: Reduced-order model prediction outside bundled FEM comparisons (e.g., synthetic sine sweeps, softness/damping tuning, walking).
- DOUBTFUL: Cases flagged by NatuPy validation as having FEM artifacts (e.g., sports bra running or 743.54 none unseen run).
- NatuPy is validated against FEM simulations, not direct in-vivo human measurements.

## OpenOPPAI Ecosystem & Biomechanics Literature
- OpenOPPAI ("Sway is free, code is free"): Open-source movement sharing soft-tissue physics models, engines, and studies.
- Related OpenOPPAI community projects:
  - NatuPy Motion / Motion Studio: Three.js / UE5 3D viewers built on NatuPy.
  - Evolved Bra: Computational evolutionary search for bra support geometries that minimize sway without excessive compression.
  - Tawawa Engine: Real-time non-FEM soft-tissue simulation engine.
- Foundational biomechanics literature:
  - Scurr et al. (2009, J. Appl. Biomech.): Reported characteristic figure-of-eight 3D breast trajectories during treadmill running.
  - Zhou et al. (2012, Textile Res. J.): Reported butterfly-like trajectories and multi-axis motion components (vertical, mediolateral, anteroposterior).
