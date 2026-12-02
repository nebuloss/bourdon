package theme

import "testing"

func TestTonesAreOrdered(t *testing.T) {
	for _, sd := range Seeds {
		s := New(sd.Name)
		lum := func(c [3]uint8) int { return int(c[0])*299 + int(c[1])*587 + int(c[2])*114 }
		dark := lum([3]uint8{s.Surface.R, s.Surface.G, s.Surface.B})
		mid := lum([3]uint8{s.SurfaceContainerHigh.R, s.SurfaceContainerHigh.G, s.SurfaceContainerHigh.B})
		light := lum([3]uint8{s.OnSurface.R, s.OnSurface.G, s.OnSurface.B})
		if !(dark < mid && mid < light) {
			t.Errorf("%s: surface %v, container %v, on surface %v", sd.Name, s.Surface, s.SurfaceContainerHigh, s.OnSurface)
		}
	}
}
