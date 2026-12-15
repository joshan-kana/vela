package ui

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestProjectCacheSeparatesQueriesAndSprintIdentity(t *testing.T) {
	model := newIssuesModel(nil, nil)
	model.projectCode = "FLEX"
	model.query = "State: Review"
	review := model.cacheKey()
	model.query = "State: Planned"
	if review == model.cacheKey() {
		t.Fatal("server filters share cached pages")
	}
	model.query = ""
	if review == model.cacheKey() {
		t.Fatal("unfiltered project shares filtered cache")
	}
	model.agileID = "agile-one"
	model.sprintID = "same-sprint"
	one := model.cacheKey()
	model.agileID = "agile-two"
	if one == model.cacheKey() {
		t.Fatal("different agile boards share sprint pages")
	}
}

func TestPaletteReopeningRejectsPreviousResponseWithMatchingQuery(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var mu sync.Mutex
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		number := calls
		mu.Unlock()
		if number == 1 {
			close(started)
			<-release
		}
		w.Header().Set("Content-Type", "application/json")
		id := "NEW-2"
		if number == 1 {
			id = "OLD-1"
		}
		if err := json.NewEncoder(w).Encode([]ytcli.Issue{{IDReadable: id, Summary: "same query"}}); err != nil {
			t.Error(err)
		}
	}))
	defer srv.Close()
	client := ytcli.NewClient()
	client.SetCredentials(srv.URL, "fixture")
	model := AppModel{state: stateDashboard, client: client, savedLoaded: true}
	_ = model.openPalette(paletteJump)
	model.paletteInput.SetValue("same")
	old := model.paletteSearchCmd("same")
	oldResult := make(chan paletteSearchMsg, 1)
	go func() { oldResult <- old().(paletteSearchMsg) }()
	<-started

	model.paletteShow = false
	_ = model.openPalette(paletteJump)
	model.paletteInput.SetValue("same")
	newResult := model.paletteSearchCmd("same")().(paletteSearchMsg)
	next, _ := model.Update(newResult)
	model = next.(AppModel)
	if len(model.paletteRemote) != 1 || model.paletteRemote[0].IDReadable != "NEW-2" {
		t.Fatalf("new results not accepted: %+v", model.paletteRemote)
	}
	close(release)
	next, _ = model.Update(<-oldResult)
	model = next.(AppModel)
	if len(model.paletteRemote) != 1 || model.paletteRemote[0].IDReadable != "NEW-2" {
		t.Fatalf("stale response overwrote current palette: %+v", model.paletteRemote)
	}
}

func TestUncertainCreateCannotSilentlySubmitAgain(t *testing.T) {
	model := newFormModel(ytcli.NewClient(), nil)
	model.width, model.height = 80, 24
	model.generation = 17
	model.summaryInput.SetValue("original unsent issue")
	model, _ = model.Update(formSubmittedMsg{generation: 17, err: errors.New("connection reset after write")})
	if !model.uncertainSubmission || !model.errPopupShow {
		t.Fatal("unknown outcome not surfaced")
	}
	model, _ = model.Update(tea.KeyMsg{Type: tea.KeyEsc})
	model, cmd := model.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	if cmd != nil || !model.confirmRetry {
		t.Fatal("second submit did not require explicit confirmation")
	}
	screen := AppModel{state: stateForm, width: model.width + 4, height: model.height + 3, form: model}
	if !strings.Contains(ansi.Strip(screen.View()), "may already exist") {
		t.Fatal("retry prompt hides duplicate risk")
	}
	model, _ = model.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if !model.uncertainSubmission {
		t.Fatal("cancel lost the uncertain outcome")
	}
	model, _ = model.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	model, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
	if model.uncertainSubmission {
		t.Fatal("explicit retry did not clear uncertain state")
	}
}

func TestCompactCommentComposerShowsTextWithinTerminal(t *testing.T) {
	for _, dims := range [][2]int{{41, 13}, {76, 21}, {116, 32}} {
		detail := newDetailModel(nil, nil)
		detail.width, detail.height = dims[0], dims[1]
		detail.issue = &ytcli.Issue{IDReadable: "DEMO-1", Summary: "Test issue", Description: "example"}
		detail.loading = false
		detail.mode = modeCommentInput
		detail.commentInput.SetValue("unsent comment remains visible")
		detail.updateViewportSizes()
		detail.updateViewportContents()
		rendered := detail.View()
		if len(strings.Split(rendered, "\n")) > dims[1] {
			t.Errorf("%dx%d: editor exceeds terminal height", dims[0], dims[1])
		}
		for index, line := range strings.Split(rendered, "\n") {
			if width := ansi.StringWidth(line); width >= dims[0] {
				t.Errorf("%dx%d: line %d fills or wraps terminal (%d cells)", dims[0], dims[1], index, width)
			}
		}
		if !strings.Contains(ansi.Strip(rendered), "unsent comment") {
			t.Errorf("%dx%d: typed comment is invisible", dims[0], dims[1])
		}
	}
}

func TestDefinitiveValidationFailureDoesNotDemandDuplicateConfirmation(t *testing.T) {
	model := newFormModel(ytcli.NewClient(), nil)
	model.width, model.height = 80, 24
	model.generation = 4
	model.summaryInput.SetValue("Invalid field value")
	serverRefusal := &ytcli.APIStatusError{StatusCode: http.StatusUnprocessableEntity, Message: "field is not valid"}
	next, _ := model.Update(formSubmittedMsg{generation: 4, err: serverRefusal})
	if next.uncertainSubmission || !next.errPopupShow {
		t.Fatal("definite server refusal must be visible without claiming an unknown write")
	}
}

func TestCommentRefusedByServerIsNotMarkedAsPosted(t *testing.T) {
	model := newDetailModel(nil, nil)
	model.issueKey = "DEMO-9"
	model.issue = &ytcli.Issue{IDReadable: "DEMO-9"}
	model.mode = modeCommentInput
	model.requestVersion = 2
	msg := detailActionFinishedMsg{
		requestKey: "DEMO-9", requestVersion: model.requestVersion, err: &ytcli.APIStatusError{
			StatusCode: http.StatusBadRequest, Message: "invalid comment"},
		comment: true, commentAttempted: true,
	}
	next, _ := model.Update(msg)
	if next.commentUncertain || !next.errPopupShow {
		t.Fatal("definite comment rejection incorrectly reported an ambiguous write")
	}
}
