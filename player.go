package main

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"time"

	"github.com/egoist/mygo/audio"
	_ "github.com/egoist/mygo/audio/aac"
	_ "github.com/egoist/mygo/audio/mp4"
)

// playSong plays one song as a queue of its own.
func (a *app) playSong(s Song) {
	if s.VideoID == "" {
		return
	}
	a.playList([]Song{s}, 0)
}

// playFromContext plays a registered play list from index.
func (a *app) playFromContext(ctxID string, index int) {
	songs := a.context(ctxID)
	if len(songs) == 0 {
		return
	}
	a.playList(songs, index)
}

// YouTube Music's radio fills the queue after the songs the user chose:
// its first batch joins the queue when it arrives, and more as the queue
// runs low, the way the real app keeps playing recommendations.
const (
	radioMax      = 100 // songs kept from one radio
	radioBatch    = 25  // songs appended to the queue at a time
	radioMinAhead = 5   // append another batch when fewer songs remain
)

// playList replaces the queue with songs and starts playing songs[index].
func (a *app) playList(songs []Song, index int) {
	if len(songs) == 0 {
		return
	}
	if index < 0 || index >= len(songs) {
		index = 0
	}
	items := make([]QueueItem, len(songs))
	for i, s := range songs {
		items[i] = QueueItem{ID: int(a.nextQueueID.Add(1)), Song: s}
	}
	a.queue.Set(items)
	a.queueIndex.Set(index)
	a.current.Set(songs[index])
	a.startCurrent()
	// The radio follows the last song of the list, as on YouTube Music.
	a.loadRadio(songs[len(songs)-1].VideoID)
}

// loadRadio asks YouTube Music for the "Up next" radio of seed: the mix the
// real app plays after the song or the end of the list. A late answer for a
// queue the user already replaced is dropped.
func (a *app) loadRadio(seed string) {
	gen := a.queueGen.Add(1)
	a.radioMu.Lock()
	a.radioPending = nil
	a.radioMu.Unlock()
	if seed == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		songs, err := a.svc.UpNext(ctx, seed, radioMax)
		if err != nil || len(songs) == 0 {
			return
		}
		a.post(func() { a.radioArrived(gen, songs) })
	}()
}

// radioArrived keeps the fetched radio behind the queue, unless the queue
// was replaced while the radio was on its way. It stays pending until the
// songs the user queued run low, as YouTube Music keeps autoplay after them.
func (a *app) radioArrived(gen int64, songs []Song) {
	if a.queueGen.Load() != gen {
		return
	}
	a.radioMu.Lock()
	a.radioPending = songs
	a.radioMu.Unlock()
	a.ensureRadioAhead()
}

// appendRadioBatch moves the next songs of the radio into the queue,
// skipping the ones already there.
func (a *app) appendRadioBatch() {
	a.radioMu.Lock()
	pending := a.radioPending
	if len(pending) == 0 {
		a.radioMu.Unlock()
		return
	}
	n := min(radioBatch, len(pending))
	batch := append([]Song(nil), pending[:n]...)
	a.radioPending = pending[n:]
	a.radioMu.Unlock()
	a.queue.Update(func(list []QueueItem) []QueueItem {
		out := append([]QueueItem(nil), list...)
		seen := make(map[string]bool, len(out))
		started := false
		for _, q := range out {
			seen[q.Song.VideoID] = true
			if q.AutoStart {
				started = true
			}
		}
		for _, sc := range batch {
			if sc.VideoID == "" || seen[sc.VideoID] {
				continue
			}
			seen[sc.VideoID] = true
			sc.ContextID = ""
			sc.Index = 0
			sc.UID = sc.VideoID
			item := QueueItem{ID: int(a.nextQueueID.Add(1)), Song: sc, Auto: true}
			if !started {
				item.AutoStart = true
				started = true
			}
			out = append(out, item)
		}
		return out
	})
}

// dropRadio forgets the radio songs still to append and voids any fetch in
// flight, for when the queue they were meant for is gone.
func (a *app) dropRadio() {
	a.queueGen.Add(1)
	a.radioMu.Lock()
	a.radioPending = nil
	a.radioMu.Unlock()
}

// ensureRadioAhead tops the queue up from the radio when few songs remain
// after the one playing.
func (a *app) ensureRadioAhead() {
	a.radioMu.Lock()
	more := len(a.radioPending) > 0
	a.radioMu.Unlock()
	if !more {
		return
	}
	idx := a.queueIndex.Peek()
	if idx < 0 || len(a.queue.Peek())-idx-1 >= radioMinAhead {
		return
	}
	a.appendRadioBatch()
}

// playAt plays the queue entry at index.
func (a *app) playAt(index int) {
	q := a.queue.Peek()
	if index < 0 || index >= len(q) {
		return
	}
	a.queueIndex.Set(index)
	a.current.Set(q[index].Song)
	a.startCurrent()
	a.ensureRadioAhead()
}

// jumpToQueueItem plays the queue entry with id.
func (a *app) jumpToQueueItem(id int) {
	for i, q := range a.queue.Peek() {
		if q.ID == id {
			a.playAt(i)
			return
		}
	}
}

// enqueue appends a song to the end of the queue.
func (a *app) enqueue(s Song) {
	if s.VideoID == "" {
		return
	}
	added := s
	added.ContextID = ""
	added.Index = 0
	added.UID = s.VideoID
	wasEmpty := false
	a.queue.Update(func(list []QueueItem) []QueueItem {
		wasEmpty = len(list) == 0
		return append(append([]QueueItem(nil), list...), QueueItem{ID: int(a.nextQueueID.Add(1)), Song: added})
	})
	if wasEmpty {
		a.queueIndex.Set(0)
		a.current.Set(added)
		a.startCurrent()
		a.loadRadio(added.VideoID)
	}
}

func (a *app) removeQueueItem(id int) {
	idx := -1
	a.queue.Update(func(list []QueueItem) []QueueItem {
		out := make([]QueueItem, 0, len(list))
		for i, q := range list {
			if q.ID == id {
				idx = i
				continue
			}
			out = append(out, q)
		}
		return out
	})
	if idx < 0 {
		return
	}
	cur := a.queueIndex.Peek()
	q := a.queue.Peek()
	switch {
	case len(q) == 0:
		a.dropRadio()
		a.stopPlayback()
		a.queueIndex.Set(-1)
		a.current.Set(Song{})
	case idx < cur:
		a.queueIndex.Set(cur - 1)
	case idx == cur:
		// The playing entry was removed: switch to the one that took its place.
		if cur >= len(q) {
			a.playAt(len(q) - 1)
		} else {
			a.playAt(cur)
		}
	}
}

func (a *app) clearQueue() {
	a.dropRadio()
	a.stopPlayback()
	a.queue.Set(nil)
	a.queueIndex.Set(-1)
	a.current.Set(Song{})
}

// stopPlayback stops whatever is playing.
func (a *app) stopPlayback() {
	a.playGen.Add(1)
	a.stopPlayer()
	a.dropMedia("")
	a.playing.Set(false)
	a.buffering.Set(false)
	a.position.Set(0)
	a.seekFrac.Set(0)
	a.duration.Set(0)
	a.wave.Set(nil)
}

func (a *app) stopPlayer() {
	a.mu.Lock()
	pl := a.pl
	rr := a.reader
	cancel := a.playCancel
	a.pl = nil
	a.reader = nil
	a.playCancel = nil
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if pl != nil {
		pl.Stop()
		pl.Close()
	}
	if rr != nil {
		rr.Close()
	}
}

// startCurrent resolves and starts the current song from the beginning.
func (a *app) startCurrent() {
	a.startCurrentFrom(0)
}

// startCurrentFrom resolves the current song and starts it at sec: from
// the top for a fresh track, or where it broke off when a stream URL died
// mid-song (a fresh URL is resolved then, not the old one reused).
func (a *app) startCurrentFrom(sec float64) {
	song := a.current.Peek()
	if song.VideoID == "" {
		return
	}
	resuming := sec > 0
	if !resuming {
		a.recordRecent(song)
		a.mu.Lock()
		a.prematureResumes = 0
		a.mu.Unlock()
	}
	gen := a.playGen.Add(1)
	a.stopPlayer()
	// Another song's download stops at once; the same song's bytes stay.
	a.dropMedia(song.VideoID)
	a.playing.Set(false)
	a.buffering.Set(true)
	a.errMsg.Set("")
	if !resuming {
		a.wave.Set(nil)
		// The lyrics splash wears the cover's colour.
		a.post(func() { go a.loadAccent(gen, coverURL(song)) })
	}
	a.position.Set(sec)
	durInit := float64(song.Duration)
	fracInit := 0.0
	if durInit > 0 {
		fracInit = math.Min(1, sec/durInit)
	}
	a.seekFrac.Set(fracInit)
	a.duration.Set(durInit)
	a.mu.Lock()
	a.durSec = durInit
	playCtx, playCancel := context.WithCancel(context.Background())
	a.playCancel = playCancel
	a.mu.Unlock()
	vol := a.volume.Peek()
	go func() {
		ctx, cancel := context.WithTimeout(playCtx, 45*time.Second)
		defer cancel()
		media, err := a.songMedia(ctx, gen, song)
		if a.playGen.Load() != gen {
			return
		}
		if err != nil {
			a.playFailed(gen, err)
			return
		}
		// Draw the real waveform from the audio while it loads.
		if !resuming {
			go a.computeWaveform(playCtx, gen, song.VideoID, media)
		}
		rr := media.newReader()
		pl, err := audio.OpenStream(rr)
		if err != nil {
			_ = rr.Close()
			a.playFailed(gen, err)
			return
		}
		pl.SetVolume(vol)
		if a.playGen.Load() != gen {
			pl.Close()
			_ = rr.Close()
			return
		}
		if resuming {
			pl.Seek(time.Duration(sec * float64(time.Second)))
		}
		dsec := pl.Duration().Seconds()
		if dsec <= 0 {
			dsec = float64(song.Duration)
		}
		a.mu.Lock()
		if a.playGen.Load() != gen {
			a.mu.Unlock()
			pl.Close()
			_ = rr.Close()
			return
		}
		a.pl = pl
		a.reader = rr
		a.durSec = dsec
		a.mu.Unlock()
		pl.OnEnd(func() {
			a.post(func() {
				if a.playGen.Load() != gen {
					return
				}
				// A stream that broke off mid-song (a refused or dropped
				// chunk, not the real end) resolves a fresh URL and picks
				// up where it stopped instead of jumping to the next song.
				if err := pl.Err(); err != nil {
					a.mu.Lock()
					dur := a.durSec
					resumes := a.prematureResumes
					a.mu.Unlock()
					pos := pl.Position().Seconds()
					if dur > 0 && pos < dur-1.5 && resumes < 8 {
						a.mu.Lock()
						a.prematureResumes++
						a.mu.Unlock()
						a.startCurrentFrom(pos)
						return
					}
				}
				a.onTrackEnded()
			})
		})
		a.post(func() {
			if a.playGen.Load() != gen {
				return
			}
			a.duration.Set(dsec)
			a.buffering.Set(false)
			a.playing.Set(true)
		})
		pl.Play()
	}()
}

// errStalePlay is a song start overtaken by another.
var errStalePlay = errors.New("pemutaran diganti")

// dropMedia releases the kept song bytes unless they are keep's.
func (a *app) dropMedia(keep string) {
	a.mu.Lock()
	m := a.media
	if m != nil && (keep == "" || m.videoID != keep) {
		a.media = nil
	} else {
		m = nil
	}
	a.mu.Unlock()
	if m != nil {
		m.release()
	}
}

// songMedia returns the bytes of song: the kept ones when they are this
// song's (all in already, or with a fresh URL to finish them), else a new
// source that downloads the whole song in the background.
func (a *app) songMedia(ctx context.Context, gen int64, song Song) (*mediaSource, error) {
	a.mu.Lock()
	kept := a.media
	a.mu.Unlock()
	if kept != nil && kept.videoID == song.VideoID && kept.complete() {
		return kept, nil
	}
	info, err := a.svc.Stream(ctx, song.VideoID)
	if err != nil {
		return nil, err
	}
	if a.playGen.Load() != gen {
		return nil, errStalePlay
	}
	if kept != nil && kept.videoID == song.VideoID && kept.usable(info) {
		kept.refresh(info)
		kept.startDownload()
		return kept, nil
	}
	m, err := openMediaSource(ctx, song.VideoID, info)
	if err != nil {
		return nil, err
	}
	vid := song.VideoID
	m.renew = func(ctx context.Context) (StreamInfo, error) { return a.svc.Stream(ctx, vid) }
	m.hold() // the app's, until the song changes
	a.mu.Lock()
	if a.playGen.Load() != gen {
		a.mu.Unlock()
		m.release()
		return nil, errStalePlay
	}
	old := a.media
	a.media = m
	a.mu.Unlock()
	if old != nil {
		old.release()
	}
	m.startDownload()
	return m, nil
}

func (a *app) playFailed(gen int64, err error) {
	a.post(func() {
		if a.playGen.Load() != gen {
			return
		}
		a.buffering.Set(false)
		a.playing.Set(false)
		a.errMsg.Set(err.Error())
	})
}

// onTrackEnded advances the queue when a song finishes on its own.
func (a *app) onTrackEnded() {
	rep := a.repeat.Peek()
	if rep == "one" {
		a.restartCurrent()
		return
	}
	q := a.queue.Peek()
	if len(q) == 0 {
		return
	}
	idx := a.queueIndex.Peek()
	if a.shuffle.Peek() {
		if n, ok := a.shufflePick(q, idx); ok {
			a.playAt(n)
			return
		}
	}
	if idx+1 < len(q) {
		a.playAt(idx + 1)
		return
	}
	if rep == "all" {
		a.playAt(0)
		return
	}
	a.playing.Set(false)
}

// shufflePick chooses the next song at random among the songs the user
// queued, never the radio the app added after them: YouTube Music shuffles
// the album or playlist, then plays autoplay in its own order.
func (a *app) shufflePick(q []QueueItem, cur int) (int, bool) {
	if cur < 0 || cur >= len(q) || q[cur].Auto {
		return 0, false
	}
	var picks []int
	for i := range q {
		if i == cur || q[i].Auto {
			continue
		}
		picks = append(picks, i)
	}
	if len(picks) == 0 {
		return 0, false
	}
	return picks[rand.IntN(len(picks))], true
}

func (a *app) restartCurrent() {
	a.mu.Lock()
	pl := a.pl
	a.mu.Unlock()
	if pl != nil {
		pl.Seek(0)
		pl.Play()
		a.position.Set(0)
		a.seekFrac.Set(0)
		a.playing.Set(true)
		return
	}
	a.startCurrent()
}

// togglePlay pauses or resumes, or starts the current song when stopped.
func (a *app) togglePlay() {
	if a.current.Peek().VideoID == "" {
		return
	}
	a.mu.Lock()
	pl := a.pl
	dur := a.durSec
	a.mu.Unlock()
	if pl == nil {
		a.startCurrent()
		return
	}
	if pl.Playing() {
		pl.Pause()
		a.playing.Set(false)
		return
	}
	if a.errMsg.Peek() != "" {
		a.startCurrent()
		return
	}
	if dur > 0 && pl.Position().Seconds() >= dur-0.5 {
		pl.Seek(0)
		a.position.Set(0)
		a.seekFrac.Set(0)
	}
	pl.Play()
	a.playing.Set(true)
}

// next plays the next queue entry, wrapping at the end.
func (a *app) next() {
	q := a.queue.Peek()
	if len(q) == 0 {
		return
	}
	idx := a.queueIndex.Peek()
	if a.shuffle.Peek() {
		if n, ok := a.shufflePick(q, idx); ok {
			a.playAt(n)
			return
		}
	}
	if idx+1 < len(q) {
		a.playAt(idx + 1)
		return
	}
	a.playAt(0)
}

// prev restarts the song when past 3 seconds, otherwise goes back one.
func (a *app) prev() {
	if a.position.Peek() > 3 {
		a.seekTo(0)
		return
	}
	q := a.queue.Peek()
	if len(q) == 0 {
		return
	}
	idx := a.queueIndex.Peek()
	if idx > 0 {
		a.playAt(idx - 1)
		return
	}
	a.playAt(len(q) - 1)
}

// seekTo moves playback to seconds.
func (a *app) seekTo(sec float64) {
	a.mu.Lock()
	pl := a.pl
	dur := a.durSec
	a.mu.Unlock()
	if sec < 0 {
		sec = 0
	}
	if dur > 0 && sec > dur {
		sec = dur
	}
	if pl != nil {
		pl.Seek(time.Duration(sec * float64(time.Second)))
	}
	a.position.Set(sec)
	if dur > 0 {
		a.seekFrac.Set(sec / dur)
	}
}

// seekFraction seeks to a fraction of the song, for the progress slider.
func (a *app) seekFraction(frac float64) {
	frac = math.Min(1, math.Max(0, frac))
	a.mu.Lock()
	dur := a.durSec
	a.mu.Unlock()
	if dur <= 0 {
		return
	}
	a.seekTo(frac * dur)
}

func (a *app) setSeeking(on bool) {
	a.seeking.Store(on)
}

func (a *app) isSeeking() bool {
	return a.seeking.Load()
}

// applyVolume sets the volume on the live player.
func (a *app) applyVolume(v float64) {
	v = math.Min(1, math.Max(0, v))
	a.mu.Lock()
	pl := a.pl
	a.mu.Unlock()
	if pl != nil {
		pl.SetVolume(v)
	}
}

func (a *app) toggleShuffle() {
	a.shuffle.Update(func(b bool) bool { return !b })
	a.persist()
}

// cycleRepeat switches repeat off → all → one → off.
func (a *app) cycleRepeat() {
	a.repeat.Update(func(r string) string {
		switch r {
		case "all":
			return "one"
		case "one":
			return "off"
		default:
			return "all"
		}
	})
	a.persist()
}

// startTicker keeps the position, duration and playing signals in step
// with the audio player.
func (a *app) startTicker() {
	go func() {
		t := time.NewTicker(200 * time.Millisecond)
		defer t.Stop()
		for range t.C {
			a.tick()
		}
	}()
}

func (a *app) tick() {
	a.mu.Lock()
	pl := a.pl
	dur := a.durSec
	a.mu.Unlock()
	if pl == nil {
		return
	}
	pos := pl.Position().Seconds()
	playing := pl.Playing()
	frac := 0.0
	if dur > 0 {
		frac = math.Min(1, math.Max(0, pos/dur))
	}
	seeking := a.isSeeking()
	a.post(func() {
		a.position.Set(pos)
		if !seeking {
			a.seekFrac.Set(frac)
		}
		if !a.buffering.Peek() && a.playing.Peek() != playing {
			a.playing.Set(playing)
		}
	})
}

// shufflePlay plays the favorites, or the recently played songs when there
// are no favorites, starting at a random song with shuffle on.
func (a *app) shufflePlay() {
	songs := a.favorites.Peek()
	if len(songs) == 0 {
		songs = a.recent.Peek()
	}
	if len(songs) == 0 {
		return
	}
	if !a.shuffle.Peek() {
		a.shuffle.Set(true)
		a.persist()
	}
	a.playList(songs, rand.IntN(len(songs)))
}
