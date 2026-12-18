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
		return distance(pt, a.Start) <= radius+tol
	case KindLine, KindArrow:
		return distanceToSegment(pt, a.Start, a.End) <= a.lineWidth()/2+tol
	case KindBrush, KindHighlighter:
		if len(a.Points) == 0 {
			return false
		}
		if len(a.Points) == 1 {
			return distance(pt, a.Points[0]) <= a.lineWidth()/2+tol
		}
		for i := 1; i < len(a.Points); i++ {
			if distanceToSegment(pt, a.Points[i-1], a.Points[i]) <= a.lineWidth()/2+tol {
				return true
			}
		}
		return false
	case KindRect, KindEllipse:
		r := normalizeRect(a.Start, a.End)
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		local := rotatePoint(pt, Point{X: cx, Y: cy}, -a.Rotation)
		return math.Abs(local.X-cx) <= r.W/2+tol && math.Abs(local.Y-cy) <= r.H/2+tol
	default:
		return true
	}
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
