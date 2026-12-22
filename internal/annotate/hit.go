package annotate

import "math"

// HitTest returns the topmost annotation containing point (physical pixels),
// growing hit areas by tolerance.
func HitTest(annotations []Annotation, pt Point, tolerance float64) (Annotation, bool) {
	if tolerance < 0 {
		tolerance = 0
	}
	for i := len(annotations) - 1; i >= 0; i-- {
		a := annotations[i]
		b := a.Bounds()
		if pt.X < b.X-tolerance || pt.Y < b.Y-tolerance ||
			pt.X > b.X+b.W+tolerance || pt.Y > b.Y+b.H+tolerance {
			continue
		}
		if hitPrecise(a, pt, tolerance) {
			return cloneAnnotation(a), true
		}
	}
	return Annotation{}, false
}

func hitPrecise(a Annotation, pt Point, tol float64) bool {
	switch a.Kind {
	case KindStep:
		radius := a.StepRadius()
		if distance(pt, a.Start) <= radius+tol {
			return true
		}
		if a.StepStyle == StepArrow && (a.End.X != a.Start.X || a.End.Y != a.Start.Y) {
			return distanceToSegment(pt, a.Start, a.End) <= radius*0.5+tol
		}
		return false
	case KindLine, KindArrow:
		if a.CurvePoint != nil {
			pts := QuadBezierPoints(a.Start, *a.CurvePoint, a.End, 20)
			for i := 1; i < len(pts); i++ {
				if distanceToSegment(pt, pts[i-1], pts[i]) <= a.lineWidth()/2+tol {
					return true
				}
			}
			return false
		}
		return distanceToSegment(pt, a.Start, a.End) <= a.lineWidth()/2+tol
	case KindBrush, KindHighlighter, KindPolyline:
		return hitPoints(a.Points, pt, a.lineWidth()/2+tol)
	case KindMosaic:
		if len(a.Points) > 0 {
			return hitPoints(a.Points, pt, math.Max(a.lineWidth()/2, float64(max(a.BlockSize, 12))*0.75)+tol)
		}
		return true
	case KindMagnifier:
		src, loupe := MagnifierGeometry(a)
		inSrc := pt.X >= src.X-tol && pt.X <= src.X+src.W+tol && pt.Y >= src.Y-tol && pt.Y <= src.Y+src.H+tol
		if inSrc {
			return true
		}
		if a.MagnifierShape == MagnifierRect {
			return pt.X >= loupe.X-tol && pt.X <= loupe.X+loupe.W+tol && pt.Y >= loupe.Y-tol && pt.Y <= loupe.Y+loupe.H+tol
		}
		cx, cy := loupe.X+loupe.W/2, loupe.Y+loupe.H/2
		return distance(pt, Point{X: cx, Y: cy}) <= math.Min(loupe.W, loupe.H)/2+tol
	case KindRect, KindEllipse:
		r := normalizeRect(a.Start, a.End)
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		local := rotatePoint(pt, Point{X: cx, Y: cy}, -a.Rotation)
		return math.Abs(local.X-cx) <= r.W/2+tol && math.Abs(local.Y-cy) <= r.H/2+tol
	default:
		return true
	}
}

func hitPoints(pts []Point, pt Point, maxDist float64) bool {
	if len(pts) == 0 {
		return false
	}
	if len(pts) == 1 {
		return distance(pt, pts[0]) <= maxDist
	}
	for i := 1; i < len(pts); i++ {
		if distanceToSegment(pt, pts[i-1], pts[i]) <= maxDist {
			return true
		}
	}
	return false
}

func distance(a, b Point) float64 {
	return math.Hypot(a.X-b.X, a.Y-b.Y)
}

func distanceToSegment(p, a, b Point) float64 {
	dx, dy := b.X-a.X, b.Y-a.Y
	lengthSq := dx*dx + dy*dy
	if lengthSq == 0 {
		return distance(p, a)
	}
	t := ((p.X-a.X)*dx + (p.Y-a.Y)*dy) / lengthSq
	t = math.Max(0, math.Min(1, t))
	proj := Point{X: a.X + dx*t, Y: a.Y + dy*t}
	return distance(p, proj)
}
