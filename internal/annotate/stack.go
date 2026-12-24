package annotate

import "fmt"

type commandKind uint8

const (
	commandAdd commandKind = iota + 1
	commandClear
	commandUpdate
	commandDelete
	commandBatch
	commandBatchUpdate
)

type stackCommand struct {
	kind        commandKind
	annotation  Annotation
	before      Annotation
	after       Annotation
	index       int
	items       []Annotation
	beforeItems []Annotation
	afterItems  []Annotation
}

// CommandStack stores applied annotations with undo/redo history.
type CommandStack struct {
	applied   []Annotation
	undoStack []stackCommand
	redoStack []stackCommand
	nextID    uint64
}

// NewCommandStack creates an empty annotation command stack.
func NewCommandStack() *CommandStack {
	return &CommandStack{}
}

// Rebase keeps annotations on the same pixels when a crop's origin changes.
// History uses the same local coordinates, including items restored by undo.
func (s *CommandStack) Rebase(dx, dy float64) {
	if dx == 0 && dy == 0 {
		return
	}
	move := func(a *Annotation) {
		*a = Translate(*a, dx, dy)
	}
	shift := func(items []Annotation) {
		for i := range items {
			move(&items[i])
		}
	}
	shift(s.applied)
	for _, history := range [][]stackCommand{s.undoStack, s.redoStack} {
		for i := range history {
			cmd := &history[i]
			switch cmd.kind {
			case commandAdd, commandDelete:
				move(&cmd.annotation)
			case commandUpdate:
				move(&cmd.before)
				move(&cmd.after)
			case commandClear, commandBatch:
				shift(cmd.items)
			case commandBatchUpdate:
				shift(cmd.beforeItems)
				shift(cmd.afterItems)
			}
		}
	}
}

func (s *CommandStack) ensureID(a *Annotation) {
	if a.ID != "" {
		for _, existing := range s.applied {
			if existing.ID == a.ID {
				a.ID = ""
				break
			}
		}
	}
	if a.ID == "" {
		for {
			s.nextID++
			candidate := fmt.Sprintf("ann-%d", s.nextID)
			taken := false
			for _, existing := range s.applied {
				if existing.ID == candidate {
					taken = true
					break
				}
			}
			if !taken {
				a.ID = candidate
				break
			}
		}
	}
}

// Add appends an annotation and pushes an undoable command. Adding clears the
// redo history. It returns the assigned annotation ID.
func (s *CommandStack) Add(a Annotation) string {
	if s == nil {
		return ""
	}
	s.ensureID(&a)
	s.applied = append(s.applied, cloneAnnotation(a))
	s.undoStack = append(s.undoStack, stackCommand{kind: commandAdd, annotation: cloneAnnotation(a)})
	s.redoStack = s.redoStack[:0]
	return a.ID
}

// AddBatch keeps individual handles but groups the scan into one undo step.
func (s *CommandStack) AddBatch(items []Annotation) {
	if s == nil || len(items) == 0 {
		return
	}
	batch := make([]Annotation, 0, len(items))
	for _, item := range items {
		s.ensureID(&item)
		s.applied = append(s.applied, cloneAnnotation(item))
		batch = append(batch, cloneAnnotation(item))
	}
	s.undoStack = append(s.undoStack, stackCommand{kind: commandBatch, items: batch})
	s.redoStack = s.redoStack[:0]
}

// Update replaces an existing annotation's geometry/style as one undoable command.
func (s *CommandStack) Update(id string, next Annotation) bool {
	if s == nil {
		return false
	}
	for i := range s.applied {
		if s.applied[i].ID != id {
			continue
		}
		before := cloneAnnotation(s.applied[i])
		next.ID = id
		after := cloneAnnotation(next)
		s.applied[i] = after
		s.undoStack = append(s.undoStack, stackCommand{kind: commandUpdate, before: before, after: after})
		s.redoStack = s.redoStack[:0]
		return true
	}
	return false
}

// UpdateBatch updates multiple existing annotations as a single undoable step.
func (s *CommandStack) UpdateBatch(nexts []Annotation) bool {
	if s == nil || len(nexts) == 0 {
		return false
	}
	var beforeItems, afterItems []Annotation
	for _, next := range nexts {
		for i := range s.applied {
			if s.applied[i].ID != next.ID {
				continue
			}
			beforeItems = append(beforeItems, cloneAnnotation(s.applied[i]))
			after := cloneAnnotation(next)
			s.applied[i] = after
			afterItems = append(afterItems, cloneAnnotation(after))
			break
		}
	}
	if len(afterItems) == 0 {
		return false
	}
	s.undoStack = append(s.undoStack, stackCommand{
		kind:        commandBatchUpdate,
		beforeItems: beforeItems,
		afterItems:  afterItems,
	})
	s.redoStack = s.redoStack[:0]
	return true
}

// Delete removes an annotation by ID as one undoable command.
func (s *CommandStack) Delete(id string) bool {
	if s == nil {
		return false
	}
	for i := range s.applied {
		if s.applied[i].ID != id {
			continue
		}
		removed := cloneAnnotation(s.applied[i])
		s.applied = append(s.applied[:i], s.applied[i+1:]...)
		s.undoStack = append(s.undoStack, stackCommand{kind: commandDelete, annotation: removed, index: i})
		s.redoStack = s.redoStack[:0]
		return true
	}
	return false
}

// Get returns a copy of the annotation with id.
func (s *CommandStack) Get(id string) (Annotation, bool) {
	if s == nil {
		return Annotation{}, false
	}
	for _, a := range s.applied {
		if a.ID == id {
			return cloneAnnotation(a), true
		}
	}
	return Annotation{}, false
}

// NextStepNumber returns the next auto-increment step bubble number.
func (s *CommandStack) NextStepNumber() int {
	if s == nil {
		return 1
	}
	maxNumber := 0
	for _, a := range s.applied {
		if a.Kind == KindStep && a.StepNumber > maxNumber {
			maxNumber = a.StepNumber
		}
	}
	return maxNumber + 1
}

// Clear removes every applied annotation as one undoable command.
func (s *CommandStack) Clear() {
	if s == nil || len(s.applied) == 0 {
		return
	}
	cleared := make([]Annotation, len(s.applied))
	for i, a := range s.applied {
		cleared[i] = cloneAnnotation(a)
	}
	s.applied = nil
	s.undoStack = append(s.undoStack, stackCommand{kind: commandClear, items: cleared})
	s.redoStack = s.redoStack[:0]
}

func (s *CommandStack) replaceID(id string, a Annotation) {
	a.ID = id
	for i := range s.applied {
		if s.applied[i].ID == id {
			s.applied[i] = cloneAnnotation(a)
			return
		}
	}
}

func (s *CommandStack) removeID(id string) {
	for i := range s.applied {
		if s.applied[i].ID == id {
			s.applied = append(s.applied[:i], s.applied[i+1:]...)
			return
		}
	}
}

func (s *CommandStack) insertAt(index int, a Annotation) {
	if index < 0 {
		index = 0
	}
	if index > len(s.applied) {
		index = len(s.applied)
	}
	s.applied = append(s.applied, Annotation{})
	copy(s.applied[index+1:], s.applied[index:])
	s.applied[index] = cloneAnnotation(a)
}

// Undo reverts the latest command and reports whether anything changed.
func (s *CommandStack) Undo() bool {
	if s == nil || len(s.undoStack) == 0 {
		return false
	}
	cmd := s.undoStack[len(s.undoStack)-1]
	s.undoStack = s.undoStack[:len(s.undoStack)-1]
	switch cmd.kind {
	case commandAdd:
		s.removeID(cmd.annotation.ID)
	case commandBatch:
		for _, item := range cmd.items {
			s.removeID(item.ID)
		}
	case commandClear:
		s.applied = make([]Annotation, len(cmd.items))
		for i, a := range cmd.items {
			s.applied[i] = cloneAnnotation(a)
		}
	case commandUpdate:
		s.replaceID(cmd.before.ID, cmd.before)
	case commandBatchUpdate:
		for _, item := range cmd.beforeItems {
			s.replaceID(item.ID, item)
		}
	case commandDelete:
		s.insertAt(cmd.index, cmd.annotation)
	}
	s.redoStack = append(s.redoStack, cmd)
	return true
}

// Redo reapplies the latest undone command and reports whether anything changed.
func (s *CommandStack) Redo() bool {
	if s == nil || len(s.redoStack) == 0 {
		return false
	}
	cmd := s.redoStack[len(s.redoStack)-1]
	s.redoStack = s.redoStack[:len(s.redoStack)-1]
	switch cmd.kind {
	case commandAdd:
		s.applied = append(s.applied, cloneAnnotation(cmd.annotation))
	case commandBatch:
		for _, item := range cmd.items {
			s.applied = append(s.applied, cloneAnnotation(item))
		}
	case commandClear:
		s.applied = nil
	case commandUpdate:
		s.replaceID(cmd.after.ID, cmd.after)
	case commandBatchUpdate:
		for _, item := range cmd.afterItems {
			s.replaceID(item.ID, item)
		}
	case commandDelete:
		s.removeID(cmd.annotation.ID)
	}
	s.undoStack = append(s.undoStack, cmd)
	return true
}

// Items returns a copy of the applied annotations in draw order.
func (s *CommandStack) Items() []Annotation {
	if s == nil {
		return nil
	}
	out := make([]Annotation, len(s.applied))
	for i, a := range s.applied {
		out[i] = cloneAnnotation(a)
	}
	return out
}

// Len returns the number of applied annotations.
func (s *CommandStack) Len() int {
	if s == nil {
		return 0
	}
	return len(s.applied)
}

// CanUndo reports whether Undo has work to do.
func (s *CommandStack) CanUndo() bool {
	return s != nil && len(s.undoStack) > 0
}

// CanRedo reports whether Redo has work to do.
func (s *CommandStack) CanRedo() bool {
	return s != nil && len(s.redoStack) > 0
}

func cloneAnnotation(a Annotation) Annotation {
	if len(a.Points) > 0 {
		a.Points = append([]Point(nil), a.Points...)
	}
	if a.CurvePoint != nil {
		cp := *a.CurvePoint
		a.CurvePoint = &cp
	}
	return a
}
