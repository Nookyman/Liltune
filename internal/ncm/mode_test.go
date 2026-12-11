package ncm

import (
	"net/url"
	"testing"
	"time"

	"liltune/internal/audio"
	"liltune/internal/model"
)

type modeSink struct {
	audio.Player
	starts chan string
}

func (p *modeSink) Play(src string, _ float64) error { p.starts <- src; return nil }
func (p *modeSink) Status() (audio.Status, error)    { return audio.Status{Finished: true}, nil }

func TestQueueModes(t *testing.T) {
	c := newTestController(func(_ string, q url.Values) ([]byte, error) {
		return []byte(`{"data":[{"url":"` + q.Get("id") + `"}]}`), nil
	})
	out := &modeSink{starts: make(chan string, 2)}
	c.ConfigureAudio(out, nil, false)
	songs := []model.Song{{ID: "1"}, {ID: "2"}, {ID: "3"}}
	c.queue.SetSongs(songs)
	c.queue.SetCurrent(3)
	c.SetMode(model.ModeSequential)
	if c.Next() == nil || c.queue.CurrentIndex() != 2 {
		t.Fatal("sequential wrapped")
	}
	c.SetMode(model.ModeLoop)
	if err := c.Next(); err != nil || <-out.starts != "1" {
		t.Fatal("loop did not wrap", err)
	}
	c.SetMode(model.ModeShuffle)
	for range 20 {
		before := c.queue.CurrentIndex()
		if err := c.Next(); err != nil || before == c.queue.CurrentIndex() {
			t.Fatal("shuffle repeated", err)
		}
		<-out.starts
	}
	c.SetMode(model.ModeLoopOne)
	current, _ := c.queue.Current()
	if _, err := c.Status(); err != nil {
		t.Fatal(err)
	}
	select {
	case id := <-out.starts:
		if id != current.ID {
			t.Fatal("wrong repeat", id)
		}
	case <-time.After(time.Second):
		t.Fatal("repeat did not start")
	}
	if err := c.Next(); err != nil || <-out.starts == current.ID {
		t.Fatal("manual skip ignored", err)
	}
}
