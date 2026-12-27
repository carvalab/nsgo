//go:build darwin && !ios

package apple

import (
	"fmt"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/mp3tag/mp3tagtest"
)

// Diagnostic only, never for upstream: the silence the tap sees before a sound, play by play.
func TestDiagMP3Silence(t *testing.T) {
	ta := newTestAudio(t)
	if !loadAudio() {
		t.Skip("AVFoundation is not available")
	}
	id := uint32(0)
	measure := func(label string, src driver.ImageSource) {
		id++
		openPlayer(ta, id, src, false)
		ta.send(id, driver.AudioRequest{Command: driver.AudioPreload})
		ta.wait(id, driver.AudioOpened, 10*time.Second, nil)
		tapPlayer(ta, id)
		ta.send(id, driver.AudioRequest{Command: driver.AudioResume})
		ta.wait(id, driver.AudioEnded, 5*time.Second, nil)
		_, silence, length := tappedSound()
		tapped.Lock()
		start, rate, n := tapped.start, tapped.rate, len(tapped.samples)
		tapped.Unlock()
		t.Logf("DIAG %-28s silence %v (%.1f frames) length %v start %v rate %d tapped %d", label, silence, silence.Seconds()*float64(rate), length, start, rate, n)
		ta.send(id, driver.AudioRequest{Command: driver.AudioClose})
	}
	for _, f := range mp3tagtest.Files[:2] {
		for i := range 4 {
			measure(fmt.Sprintf("%s local %d", f.Name, i+1), driver.ImageSource{Data: f.Data})
		}
		for i := range 2 {
			measure(fmt.Sprintf("%s stream %d", f.Name, i+1), driver.ImageSource{URI: mp3tagtest.Serve(t, f.Data, mp3tagtest.Ranges)})
		}
		measure(f.Name+" local after stream", driver.ImageSource{Data: f.Data})
	}
}
