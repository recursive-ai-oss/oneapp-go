package kit

import (
	"slices"
	"strconv"
	"strings"

	"recursiveai.org/go/oneui"
)

// QuestionnaireResult is what a finished Questionnaire reports.
type QuestionnaireResult struct {
	// Answers has each answered question, in order.
	Answers []QuestionAnswer
}

// QuestionAnswer is what was answered to one question.
type QuestionAnswer struct {
	// Name is the question's, and Values the choices picked or the text typed.
	Name   string
	Values []string
}

// QuestionChoice is one answer a Question offers.
type QuestionChoice struct {
	// Value is what is reported; Label is what is shown, Value when empty.
	Value, Label string
	// Description is shown after the label.
	Description string
}

// Question is one step of a Questionnaire.
type Question struct {
	// Name keys the answer; empty means the question's number from 1.
	Name string
	// text is the question.
	Text string
	// Options are choices whose value and label are the same.
	Options []string
	// Choices are choices with labels and descriptions, used instead of
	// Options when set.
	Choices []QuestionChoice
	// Multiple lets several choices be picked.
	Multiple bool
	// Required keeps the question from being left without an answer.
	Required bool
	// freeform asks for text, with Placeholder in the empty field.
	Freeform    bool
	Placeholder string
}

func (q Question) choices() []QuestionChoice {
	if len(q.Choices) > 0 {
		return q.Choices
	}
	out := make([]QuestionChoice, len(q.Options))
	for i, o := range q.Options {
		out[i] = QuestionChoice{Value: o}
	}
	return out
}

type questionRow struct {
	Value, Label, Description, Letter, Role string

	Ref oneui.ElementRef
	On  bool
}

// Pressed is the aria-checked attribute.
func (r *questionRow) Pressed() string { return boolString(r.On) }

// Questionnaire asks one question at a time. A letter picks the choice beside
// it.
type Questionnaire struct {
	oneui.Base
	// Label is the accessible name.
	Label string `oneui:"param"`
	// Questions are asked in order.
	Questions []Question `oneui:"param"`
	// SubmitLabel is the last button's text; empty means "Submit".
	SubmitLabel string `oneui:"param"`
	// OnSubmit receives the answered questions, in order.
	OnSubmit func(QuestionnaireResult) `oneui:"param"`

	// Typed is the freeform field's text.
	Typed string `oneui:"state"`

	at      int
	answers map[int][]string
	rows    []*questionRow
}

func (q *Questionnaire) current() Question {
	if q.at < len(q.Questions) {
		return q.Questions[q.at]
	}
	return Question{}
}

// shownRows are the current question's choices.
func (q *Questionnaire) shownRows() []*questionRow {
	cur := q.current()
	role := "radio"
	if cur.Multiple {
		role = "checkbox"
	}
	old := map[string]*questionRow{}
	for _, r := range q.rows {
		old[r.Value] = r
	}
	q.rows = q.rows[:0:0]
	for i, c := range cur.choices() {
		r := old[c.Value]
		if r == nil {
			r = &questionRow{}
		}
		r.Value, r.Label, r.Description, r.Role = c.Value, c.Label, c.Description, role
		if r.Label == "" {
			r.Label = c.Value
		}
		r.Letter = ""
		if i < 26 {
			r.Letter = string(rune('A' + i))
		}
		r.On = slices.Contains(q.answers[q.at], c.Value)
		q.rows = append(q.rows, r)
	}
	return q.rows
}

// text is the current question.
func (q *Questionnaire) text() string { return q.current().Text }

// step is the current question's number.
func (q *Questionnaire) step() int { return min(q.at+1, len(q.Questions)) }

// count is the number of questions.
func (q *Questionnaire) count() int { return len(q.Questions) }

// stepText is the progress in words.
func (q *Questionnaire) stepText() string {
	return "Question " + strconv.Itoa(q.step()) + " of " + strconv.Itoa(q.count())
}

// hasChoices reports whether the question offers choices.
func (q *Questionnaire) hasChoices() bool { return len(q.current().choices()) > 0 }

// groupRole is the role of the choices' box.
func (q *Questionnaire) groupRole() string {
	if q.current().Multiple {
		return "group"
	}
	return "radiogroup"
}

// freeform reports whether the question takes text.
func (q *Questionnaire) freeform() bool { return q.current().Freeform }

// placeholder is the freeform field's placeholder.
func (q *Questionnaire) placeholder() string { return q.current().Placeholder }

// first and Last report the ends.
func (q *Questionnaire) first() bool { return q.at == 0 }

// last reports whether this is the last question.
func (q *Questionnaire) last() bool { return q.at >= len(q.Questions)-1 }

// canSkip reports whether the question may be left unanswered by name.
func (q *Questionnaire) canSkip() bool { return !q.current().Required && !q.last() && !q.first() }

// submit is the last button's text.
func (q *Questionnaire) submit() string {
	if q.SubmitLabel == "" {
		return "Submit"
	}
	return q.SubmitLabel
}

func (q *Questionnaire) set(v []string) {
	if q.answers == nil {
		q.answers = map[int][]string{}
	}
	if len(v) == 0 {
		delete(q.answers, q.at)
	} else {
		q.answers[q.at] = v
	}
	q.InvalidateAll()
}

func (q *Questionnaire) choose(v string) {
	if !q.current().Multiple {
		q.set([]string{v})
		return
	}
	var out []string
	for _, c := range q.current().choices() {
		if (c.Value == v) != slices.Contains(q.answers[q.at], c.Value) {
			out = append(out, c.Value)
		}
	}
	q.set(out)
}

func (q *Questionnaire) typed(e *oneui.Event) {
	if e.Value == "" {
		q.set(nil)
		return
	}
	q.set([]string{e.Value})
}

func (q *Questionnaire) keys(e *oneui.Event) {
	if q.current().Freeform || len(e.Key) != 1 || e.Modifiers != 0 {
		return
	}
	i := int(strings.ToLower(e.Key)[0]) - 'a'
	if c := q.current().choices(); i >= 0 && i < len(c) && i < 26 {
		e.PreventDefault()
		q.choose(c[i].Value)
	}
}

func (q *Questionnaire) to(at int) {
	q.at = at
	q.SetTyped("")
	if a := q.answers[at]; q.current().Freeform && len(a) > 0 {
		q.SetTyped(a[0])
	}
	q.InvalidateAll()
}

func (q *Questionnaire) previous() { q.to(max(q.at-1, 0)) }

func (q *Questionnaire) skip() {
	q.set(nil)
	q.to(min(q.at+1, len(q.Questions)-1))
}

func (q *Questionnaire) next() {
	if q.current().Required && len(q.answers[q.at]) == 0 {
		return
	}
	if !q.last() {
		q.to(q.at + 1)
		return
	}
	var named []QuestionAnswer
	for i, x := range q.Questions {
		if a := q.answers[i]; len(a) > 0 {
			name := x.Name
			if name == "" {
				name = strconv.Itoa(i + 1)
			}
			named = append(named, QuestionAnswer{Name: name, Values: slices.Clone(a)})
		}
	}
	if q.OnSubmit != nil {
		q.OnSubmit(QuestionnaireResult{Answers: named})
	}
}
