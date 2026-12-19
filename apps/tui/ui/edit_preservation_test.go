package ui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestArticleEditingDoesNotRewriteUnchangedServerFields(t *testing.T) {
	originalTitle := "  Title \x1b]52;c;c2VjcmV0\a  "
	originalContent := "First\r\nSecond \x1b]52;c;c2VjcmV0\a 世界"
	for _, tc := range []struct{ name, change string }{{"cancel", ""}, {"unchanged-save", "save"}, {"title-only", "title"}, {"body-only", "body"}} {
		t.Run(tc.name, func(t *testing.T) {
			posts := 0
			var posted map[string]string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet {
					_ = json.NewEncoder(w).Encode(ytcli.Article{IDReadable: "T-A-1", Updated: 91, Summary: originalTitle, Content: originalContent})
					return
				}
				posts++
				_ = json.NewDecoder(r.Body).Decode(&posted)
				_, _ = w.Write([]byte("{}"))
			}))
			defer server.Close()
			client := ytcli.NewClient()
			client.SetCredentials(server.URL, "test")
			m := newArticlesModel(client)
			m.article = &ytcli.Article{IDReadable: "T-A-1", Updated: 91, Summary: originalTitle, Content: originalContent}
			m.startEditor()
			if strings.Contains(m.View(true), "\x1b]52") {
				t.Fatal("unsafe article content reached renderer")
			}
			switch tc.change {
			case "":
				m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc}, true)
				if m.editing || m.discardPrompt {
					t.Fatal("unchanged edit should close without discard prompt")
				}
			case "title":
				m.draftTitle.SetValue("Updated title")
			case "body":
				m.draftContent.SetValue("Updated body")
			}
			if tc.change != "" {
				var cmd tea.Cmd
				m, cmd = m.Update(tea.KeyMsg{Type: tea.KeyCtrlS}, true)
				if cmd != nil {
					result, ok := cmd().(articleSavedMsg)
					if !ok || result.err != nil {
						t.Fatalf("save: %+v", result)
					}
				}
			}
			if tc.change == "" || tc.change == "save" {
				if posts != 0 {
					t.Fatalf("unchanged article produced %d writes", posts)
				}
			} else {
				if posts != 1 {
					t.Fatalf("edited article produced %d writes", posts)
				}
				if tc.change == "title" && posted["content"] != originalContent {
					t.Fatalf("title edit modified body: %q", posted["content"])
				}
				if tc.change == "body" && posted["summary"] != originalTitle {
					t.Fatalf("body edit modified title: %q", posted["summary"])
				}
			}
		})
	}
}

func TestCommentEditPreservesUnmodifiedRawContent(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	original := "Original \x1b]52;c;c2VjcmV0\a\u202e comment"
	posts := 0
	var posted map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posts++
		_ = json.NewDecoder(r.Body).Decode(&posted)
		_, _ = w.Write([]byte("{}"))
	}))
	defer server.Close()
	client := ytcli.NewClient()
	client.SetCredentials(server.URL, "test")
	m := newDetailModel(client, nil)
	m.loading = false
	m.issue = &ytcli.Issue{IDReadable: "T-1"}
	m.issueKey = "T-1"
	m.activeViewport = 1
	m.activities = []ytcli.ActivityItem{{Type: "CommentActivityItem", Added: map[string]any{"id": "comment-1", "text": original}}}
	m, _ = m.performNormalAction("detail.edit")
	if m.mode != modeCommentEdit {
		t.Fatal("comment editor did not open")
	}
	if strings.Contains(m.renderCommentActionView("Edit comment"), "\x1b]52") {
		t.Fatal("unsafe comment content reached renderer")
	}
	m, cmd := m.handleCommentInputKey(tea.KeyMsg{Type: tea.KeyCtrlS})
	if cmd != nil {
		msg, ok := cmd().(detailActionFinishedMsg)
		if !ok || msg.err != nil {
			t.Fatalf("save failed: %+v", msg)
		}
	}
	if posts != 0 {
		t.Fatalf("unchanged comment caused %d server writes (content: %q)", posts, posted["text"])
	}
	m, _ = m.performNormalAction("detail.edit")
	m.commentInput.SetValue("Updated comment")
	m, cmd = m.handleCommentInputKey(tea.KeyMsg{Type: tea.KeyCtrlS})
	if cmd == nil {
		t.Fatal("changed comment did not submit")
	}
	if result := cmd().(detailActionFinishedMsg); result.err != nil {
		t.Fatalf("changed comment failed: %v", result.err)
	}
	if posted["text"] != "Updated comment" {
		t.Fatalf("comment edit sent %q", posted["text"])
	}
}

func TestScalarFieldEditorRetainsSourceUntilExplicitChange(t *testing.T) {
	original := "  Text \x1b]52;c;c2VjcmV0\a  "
	field := ytcli.ChoiceField{Name: "Notes", ValueType: "text", IssueType: "TextIssueCustomField"}
	m := newFormModel(nil, nil)
	m.scalarSelected = map[string]string{"Notes": original}
	m.openScalarPicker(field)
	if strings.Contains(m.renderScalarPicker(field), "\x1b]52") {
		t.Fatal("unsafe scalar input reached renderer")
	}
	_ = m.updateScalarPicker(field, tea.KeyMsg{Type: tea.KeyEnter})
	if m.scalarSelected["Notes"] != original {
		t.Fatalf("unchanged scalar altered: %q", m.scalarSelected["Notes"])
	}
}

func TestTextFieldInspectorAndScalarParsingPreserveUnchangedSource(t *testing.T) {
	original := "  Text \x1b]52;c;c2VjcmV0\a  "
	field := ytcli.ChoiceField{Name: "Notes", ValueType: "text", IssueType: "TextIssueCustomField"}
	m := newDetailModel(nil, nil)
	m.issue = &ytcli.Issue{IDReadable: "T-1", CustomFields: []ytcli.CustomField{{Name: "Notes", Value: map[string]any{"text": original}}}}
	m.openFieldInspector()
	m.chooseProjectField(field)
	if strings.Contains(m.renderFieldInspector(), "\x1b]52") {
		t.Fatal("unsafe project text field reached renderer")
	}
	if m.fieldValueInitial != m.fieldValueFilter.Value() {
		t.Fatal("field initial value does not match visible input")
	}
	if cmd := m.updateFieldInspector(tea.KeyMsg{Type: tea.KeyEnter}); cmd != nil || m.mode != modeFieldList {
		t.Fatal("unchanged text field attempted a server write")
	}
	for _, kind := range []string{"text", "string"} {
		value, err := ytcli.ParseScalarValue(kind, "  Notes retained  ")
		if err != nil {
			t.Fatal(err)
		}
		switch v := value.(type) {
		case string:
			if v != "  Notes retained  " {
				t.Fatalf("%s trimmed edited text: %q", kind, v)
			}
		case map[string]string:
			if v["text"] != "  Notes retained  " {
				t.Fatalf("%s trimmed edited text: %q", kind, v["text"])
			}
		default:
			t.Fatalf("%s yielded unexpected type %T", kind, value)
		}
	}
}
