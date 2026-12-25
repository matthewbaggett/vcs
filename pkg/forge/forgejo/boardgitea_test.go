package forgejo

import (
	"context"
	"net/http"
	"testing"
)

// Gitea writes the board link and the column title in another way. These lines come from the
// pages of a Gitea 1.27 server.
func TestGiteaBoardPages(t *testing.T) {
	const list = `<a class="muted" href="/o/r/projects/1">Seeded board</a>`
	const view = `<div class="project-column"  data-id="1" data-sorting="0">
	<div class="project-column-title-text flex-text-inline gt-ellipsis" data-tooltip-content="New issues">
		<svg viewBox="0 0 16 16" class="svg octicon-star"><path d="M8"/></svg> Todo
	</div>
	<div class="issue-card tw-break-anywhere " data-issue="7">
	<a class="issue-card-title muted issue-title tw-break-anywhere" href="/o/r/issues/3">Seeded card</a>
<div class="project-column"  data-id="2" data-sorting="1">
	<div class="project-column-title-text flex-text-inline gt-ellipsis" >
		Done
	</div>
	<div class="issue-card tw-break-anywhere " data-issue="8">
	<a class="issue-card-title muted issue-title tw-break-anywhere" href="/o/r/issues/4">Old card</a>
`
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/o/r/projects" {
			_, _ = w.Write([]byte(list))
			return
		}
		_, _ = w.Write([]byte(view))
	})
	boards, err := c.BoardList(context.Background(), false)
	if err != nil || len(boards) != 1 || boards[0].Title != "Seeded board" {
		t.Errorf("list: %+v %v", boards, err)
	}
	cards, err := c.BoardView(context.Background(), "1")
	if err != nil || len(cards) != 2 || cards[0].Column != "Todo" || cards[1].Column != "Done" || cards[0].Number != 3 {
		t.Errorf("view: %+v %v", cards, err)
	}
}

// A column with no cards gives no row, so a move to it reads the columns of the page.
func TestGiteaBoardMoveToAnEmptyColumn(t *testing.T) {
	const view = `<div class="project-column"  data-id="1">
	<div class="project-column-title-text" >
		Todo
	</div>
<div class="project-column"  data-id="2">
	<div class="project-column-title-text" >
		Done
	</div>
`
	var moved string
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/o/r/projects/1":
			_, _ = w.Write([]byte(view))
		case "/api/v1/repos/o/r/issues/3":
			_, _ = w.Write([]byte(`{"id":7}`))
		default:
			moved = r.URL.Path
			_, _ = w.Write([]byte(`{"ok":true}`))
		}
	})
	c.cfg.Cookie = "test"
	if err := c.BoardMove(context.Background(), "1", "done", []int{3}); err != nil || moved != "/o/r/projects/1/2/move" {
		t.Errorf("move: %q %v", moved, err)
	}
}
