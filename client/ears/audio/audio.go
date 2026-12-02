// Package audio is the audio input of the ears (if-audio-in): what the ears take from the local
// audio device of the participant, or from a WAV file in its place.
//
// A Source delivers 20 ms frames of 16 kHz mono audio (SampleRate), each with the time its last
// sample was captured. While paused, a source captures nothing: the microphone recorder is
// stopped, so the device is closed; a WAV file plays on in real time, but its frames are dropped.
//
// The microphone is read through a recorder program that runs as the user and writes raw 16-bit
// little-endian PCM, 16 kHz mono, to its standard output: parec, arecord, rec or (on macOS)
// ffmpeg, in this order, or the command in OFFICE_MIC_COMMAND (FindRecorder). They record the
// default input of the system, or the device of OFFICE_MIC_DEVICE. A WAV file must be
// 16-bit PCM; stereo is mixed down and other rates are resampled (ReadWAV).
package audio

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

const (
	// SampleRate is the rate that Whisper and the VAD expect: 16 kHz mono.
	SampleRate = 16000
	// FrameSize is the number of samples of a frame: 20 ms of audio.
	FrameSize = SampleRate / 50
	// FrameDur is the length of a frame.
	FrameDur = 20 * time.Millisecond
)

// Frame is 20 ms of mono audio and the time its last sample was captured.
type Frame struct {
	Samples []float32
	At      time.Time
}

// Source delivers audio frames. It stops capture while paused() is true: frames that a source
// would capture during a pause are never read.
type Source interface {
	// Run sends frames to out until ctx ends, the source ends or it fails.
	Run(ctx context.Context, out chan<- Frame, paused func() bool) error
}

// ReadWAV reads a 16-bit PCM WAV file and returns mono samples at 16 kHz. Stereo is mixed down;
// other rates are resampled linearly.
func ReadWAV(path string) ([]float32, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(data) < 12 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return nil, fmt.Errorf("%s is not a WAV file", path)
	}
	var channels, bits, rate int
	var pcm []byte
	for p := 12; p+8 <= len(data); {
		id, size := string(data[p:p+4]), int(binary.LittleEndian.Uint32(data[p+4:p+8]))
		body := data[p+8 : min(p+8+size, len(data))]
		switch id {
		case "fmt ":
			if len(body) < 16 || binary.LittleEndian.Uint16(body[0:2]) != 1 {
				return nil, fmt.Errorf("%s: only PCM WAV is supported", path)
			}
			channels = int(binary.LittleEndian.Uint16(body[2:4]))
			rate = int(binary.LittleEndian.Uint32(body[4:8]))
			bits = int(binary.LittleEndian.Uint16(body[14:16]))
		case "data":
			pcm = body
		}
		p += 8 + size + size%2
	}
	if bits != 16 || channels < 1 || rate == 0 {
		return nil, fmt.Errorf("%s: unsupported WAV (%d bit, %d channels, %d Hz); use 16-bit PCM", path, bits, channels, rate)
	}
	n := len(pcm) / (2 * channels)
	mono := make([]float32, n)
	for i := range mono {
		var sum float32
		for c := 0; c < channels; c++ {
			sum += float32(int16(binary.LittleEndian.Uint16(pcm[(i*channels+c)*2:]))) / 32768
		}
		mono[i] = sum / float32(channels)
	}
	if rate == SampleRate || n == 0 {
		return mono, nil
	}
	out := make([]float32, int(int64(n)*SampleRate/int64(rate)))
	step := float64(rate) / SampleRate
	for i := range out {
		x := float64(i) * step
		j := int(x)
		frac := float32(x - float64(j))
		a, b := mono[min(j, n-1)], mono[min(j+1, n-1)]
		out[i] = a + (b-a)*frac
	}
	return out, nil
}

// WAVSource plays a WAV file in real time, like a microphone. While paused, the file plays on
// but its frames are dropped: the speaker talks on, and nothing of it is captured.
type WAVSource struct{ Samples []float32 }

func (w *WAVSource) Run(ctx context.Context, out chan<- Frame, paused func() bool) error {
	start := time.Now()
	for i, k := 0, 0; i+FrameSize <= len(w.Samples); i, k = i+FrameSize, k+1 {
		due := start.Add(time.Duration(k+1) * FrameDur)
		select {
		case <-time.After(time.Until(due)):
		case <-ctx.Done():
			return nil
		}
		if paused() {
			continue
		}
		select {
		case out <- Frame{Samples: w.Samples[i : i+FrameSize], At: time.Now()}:
		case <-ctx.Done():
			return nil
		}
	}
	return nil
}

// Recorder is a recorder program and what the ears tell the user about the device it records.
type Recorder struct {
	// Command is the program and its arguments.
	Command []string
	// Env is added to the environment of the program.
	Env []string
	// Label says which device is recorded, for the user: "the microphone (MacBook Pro-Mikrofon)".
	Label string
}

// MicSource records the microphone with a recorder program that writes raw 16-bit
// little-endian PCM, 16 kHz mono, to stdout. The ears need no special rights: the recorder runs
// as the user, like any audio application. While paused, the recorder is stopped, so the
// device is closed and the system shows that the microphone is not in use.
type MicSource struct{ Recorder }

// recorderSpec builds the command of one recorder program for a device. An empty device is the
// default input of the system.
type recorderSpec struct {
	program string
	build   func(device string) (args, env []string)
}

// recorders are tried in this order when OFFICE_MIC_COMMAND is not set.
var recorders = []recorderSpec{
	{"parec", func(d string) ([]string, []string) { // PulseAudio or PipeWire
		a := []string{"parec", "--raw", "--rate=16000", "--channels=1", "--format=s16le"}
		if d != "" {
			a = append(a, "--device="+d)
		}
		return a, nil
	}},
	{"arecord", func(d string) ([]string, []string) { // ALSA
		a := []string{"arecord", "-q", "-f", "S16_LE", "-r", "16000", "-c", "1", "-t", "raw"}
		if d != "" {
			a = append(a, "-D", d)
		}
		return a, nil
	}},
	{"rec", func(d string) ([]string, []string) { // SoX (Linux, macOS): the device is in AUDIODEV
		a := []string{"rec", "-q", "-t", "raw", "-r", "16000", "-c", "1", "-b", "16", "-e", "signed-integer", "-"}
		if d != "" {
			return a, []string{"AUDIODEV=" + d}
		}
		return a, nil
	}},
}

func init() {
	if runtime.GOOS == "darwin" {
		recorders = append(recorders, recorderSpec{"ffmpeg", func(d string) ([]string, []string) { // AVFoundation
			if d == "" {
				d = "default" // follows the input that is chosen in the system settings
			}
			return []string{"ffmpeg", "-loglevel", "error", "-f", "avfoundation", "-i", ":" + d,
				"-ac", "1", "-ar", "16000", "-f", "s16le", "-"}, nil
		}})
	}
}

// FindRecorder returns the recorder: OFFICE_MIC_COMMAND (run with sh -c) or the first recorder
// that is installed. The first recorder records device, a name or, on macOS, an index of the list
// of ffmpeg; an empty device means OFFICE_MIC_DEVICE, and if that is empty too, the default input
// of the system. OFFICE_MIC_COMMAND wins over the device.
func FindRecorder(device string) (Recorder, error) {
	if c := strings.TrimSpace(os.Getenv("OFFICE_MIC_COMMAND")); c != "" {
		return Recorder{Command: []string{"sh", "-c", c}, Label: "the microphone (OFFICE_MIC_COMMAND)"}, nil
	}
	device = strings.TrimSpace(device)
	if device == "" {
		device = strings.TrimSpace(os.Getenv("OFFICE_MIC_DEVICE"))
	}
	var names []string
	for _, r := range recorders {
		if _, err := exec.LookPath(r.program); err != nil {
			names = append(names, r.program)
			continue
		}
		args, env := r.build(device)
		return Recorder{Command: args, Env: env, Label: label(r.program, device)}, nil
	}
	return Recorder{}, fmt.Errorf("no audio recorder found (tried %s); install one, or set OFFICE_MIC_COMMAND "+
		"to a command that writes 16 kHz mono s16le PCM to stdout", strings.Join(names, ", "))
}

// label names the device for the user. On macOS it asks the system for the name behind the
// default input or an index; it falls back to the plain facts if that fails.
func label(program, device string) string {
	if runtime.GOOS == "darwin" && program == "ffmpeg" {
		if n := macInputName(device); n != "" {
			return "the microphone (" + n + ")"
		}
	}
	if device == "" {
		return "the microphone (system default)"
	}
	return "the microphone (" + device + ")"
}

// macInputName returns the name of the input that ffmpeg records for device: the default input of
// the system when device is empty, the entry of ffmpeg's list for an index, else device itself.
// It returns "" when the name cannot be found.
func macInputName(device string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	switch {
	case device == "":
		out, err := exec.CommandContext(ctx, "system_profiler", "SPAudioDataType", "-json").Output()
		if err != nil {
			return ""
		}
		var doc struct {
			Groups []struct {
				Items []struct {
					Name    string `json:"_name"`
					Default string `json:"coreaudio_default_audio_input_device"`
				} `json:"_items"`
			} `json:"SPAudioDataType"`
		}
		if json.Unmarshal(out, &doc) != nil {
			return ""
		}
		for _, g := range doc.Groups {
			for _, it := range g.Items {
				if it.Default == "spaudio_yes" {
					return it.Name
				}
			}
		}
		return ""
	case strings.Trim(device, "0123456789") == "":
		// ffmpeg prints its list on stderr and then fails, because there is no input.
		out, _ := exec.CommandContext(ctx, "ffmpeg", "-hide_banner", "-f", "avfoundation", "-list_devices", "true", "-i", "").CombinedOutput()
		inAudio := false
		for _, line := range strings.Split(string(out), "\n") {
			switch {
			case strings.Contains(line, "AVFoundation audio devices"):
				inAudio = true
			case inAudio && strings.Contains(line, "] ["+device+"] "):
				return line[strings.Index(line, "] ["+device+"] ")+len("] ["+device+"] "):]
			}
		}
		return ""
	}
	return device
}

func (m *MicSource) Run(ctx context.Context, out chan<- Frame, paused func() bool) error {
	for ctx.Err() == nil {
		for paused() {
			select {
			case <-time.After(50 * time.Millisecond):
			case <-ctx.Done():
				return nil
			}
		}
		if err := m.record(ctx, out, paused); err != nil {
			return err
		}
	}
	return nil
}

// record runs the recorder until ctx ends or the participant pauses.
func (m *MicSource) record(ctx context.Context, out chan<- Frame, paused func() bool) error {
	rctx, stop := context.WithCancel(ctx)
	defer stop()
	cmd := exec.CommandContext(rctx, m.Command[0], m.Command[1:]...)
	if len(m.Env) > 0 {
		cmd.Env = append(os.Environ(), m.Env...)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start recorder %s: %w", m.Command[0], err)
	}
	r := bufio.NewReaderSize(stdout, 8*FrameSize*2)
	buf := make([]byte, FrameSize*2)
	var readErr error
	for {
		if paused() {
			break
		}
		if _, err := io.ReadFull(r, buf); err != nil {
			readErr = err
			break
		}
		s := make([]float32, FrameSize)
		for i := range s {
			s[i] = float32(int16(binary.LittleEndian.Uint16(buf[i*2:]))) / 32768
		}
		select {
		case out <- Frame{Samples: s, At: time.Now()}:
		case <-ctx.Done():
		}
		if ctx.Err() != nil {
			break
		}
	}
	stop()
	_ = cmd.Wait()
	if readErr != nil && ctx.Err() == nil && !paused() {
		if errors.Is(readErr, io.EOF) || errors.Is(readErr, io.ErrUnexpectedEOF) {
			return fmt.Errorf("recorder %s stopped: %s", m.Command[0], strings.TrimSpace(stderr.String()))
		}
		return readErr
	}
	return nil
}
