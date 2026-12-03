package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/OJ/gobuster/v3/libgobuster"
)

const (
	ruler              = "==============================================================="
	cliProgressUpdate  = 500 * time.Millisecond
	jsonProgressUpdate = 250 * time.Millisecond
)

type jsonEvent struct {
	Type      string         `json:"type"`
	Mode      string         `json:"mode,omitempty"`
	Version   string         `json:"version,omitempty"`
	Config    string         `json:"config,omitempty"`
	Raw       string         `json:"raw,omitempty"`
	Data      map[string]any `json:"data,omitempty"`
	Level     string         `json:"level,omitempty"`
	Message   string         `json:"message,omitempty"`
	Error     string         `json:"error,omitempty"`
	Issued    int            `json:"issued,omitempty"`
	Expected  int            `json:"expected,omitempty"`
	Percent   float64        `json:"percent,omitempty"`
	ElapsedMs int64          `json:"elapsed_ms,omitempty"`
	Timestamp string         `json:"timestamp"`
}

type jsonEmitter struct {
	mu  sync.Mutex
	enc *json.Encoder
}

func newJSONEmitter() *jsonEmitter {
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	return &jsonEmitter{
		enc: enc,
	}
}

func (e *jsonEmitter) Emit(ev jsonEvent) {
	ev.Timestamp = time.Now().UTC().Format(time.RFC3339Nano)
	e.mu.Lock()
	defer e.mu.Unlock()
	_ = e.enc.Encode(ev)
}

// resultWorker outputs the results as they come in. This needs to be a range and should not handle
// the context so the channel always has a receiver and libgobuster will not block.
func resultWorker(g *libgobuster.Gobuster, modeName string, filename string, emitter *jsonEmitter, wg *sync.WaitGroup) {
	defer wg.Done()

	var f *os.File
	var err error
	if filename != "" {
		f, err = os.Create(filename)
		if err != nil {
			if emitter != nil {
				emitter.Emit(jsonEvent{Type: "error", Error: fmt.Sprintf("error on creating output file: %v", err)})
				return
			}
			g.Logger.Fatalf("error on creating output file: %v", err)
		}
		defer f.Close()
	}

	for r := range g.Progress.ResultChan {
		s, err := r.ResultToString()
		if err != nil {
			if emitter != nil {
				emitter.Emit(jsonEvent{Type: "error", Error: err.Error()})
				continue
			}
			g.Logger.Fatal(err)
		}
		s = strings.TrimSpace(s)

		if emitter != nil {
			var structured map[string]any
			if sr, ok := r.(libgobuster.StructuredResult); ok {
				structured = sr.ToStructured()
			}
			emitter.Emit(jsonEvent{
				Type: "result",
				Mode: modeName,
				Raw:  s,
				Data: structured,
			})
			if f != nil && s != "" {
				if err := writeToFile(f, s); err != nil {
					emitter.Emit(jsonEvent{Type: "error", Error: fmt.Sprintf("error on writing output file: %v", err)})
				}
			}
			continue
		}

		if s != "" {
			if g.Opts.NoProgress || g.Opts.Quiet {
				_, _ = fmt.Printf("%s\n", s) // nolint forbidigo
			} else {
				// only print the clear line when progress output is enabled
				_, _ = fmt.Printf("%s%s\n", TerminalClearLine, s) // nolint forbidigo
			}
			if f != nil {
				err = writeToFile(f, s)
				if err != nil {
					g.Logger.Fatalf("error on writing output file: %v", err)
				}
			}
		}
	}
}

// errorWorker outputs the errors as they come in. This needs to be a range and should not handle
// the context so the channel always has a receiver and libgobuster will not block.
func errorWorker(g *libgobuster.Gobuster, emitter *jsonEmitter, wg *sync.WaitGroup) {
	defer wg.Done()

	for e := range g.Progress.ErrorChan {
		if !g.Opts.Quiet && !g.Opts.NoError {
			if emitter != nil {
				emitter.Emit(jsonEvent{
					Type:  "error",
					Error: e.Error(),
				})
			} else {
				g.Logger.Error(e.Error())
				g.Logger.Debugf("%#v", e)
			}
		}
	}
}

// messageWorker outputs messages as they come in. This needs to be a range and should not handle
// the context so the channel always has a receiver and libgobuster will not block.
func messageWorker(g *libgobuster.Gobuster, emitter *jsonEmitter, wg *sync.WaitGroup) {
	defer wg.Done()

	for msg := range g.Progress.MessageChan {
		if !g.Opts.Quiet {
			if emitter != nil {
				level := "info"
				switch msg.Level {
				case libgobuster.LevelDebug:
					if !g.Opts.Debug {
						continue
					}
					level = "debug"
				case libgobuster.LevelError:
					level = "error"
				case libgobuster.LevelWarn:
					level = "warn"
				case libgobuster.LevelInfo:
					level = "info"
				}
				emitter.Emit(jsonEvent{
					Type:    "message",
					Level:   level,
					Message: msg.Message,
				})
				continue
			}

			switch msg.Level {
			case libgobuster.LevelDebug:
				g.Logger.Debug(msg.Message)
			case libgobuster.LevelError:
				g.Logger.Error(msg.Message)
			case libgobuster.LevelWarn:
				g.Logger.Warn(msg.Message)
			case libgobuster.LevelInfo:
				g.Logger.Info(msg.Message)
			default:
				panic(fmt.Sprintf("invalid level %d", msg.Level))
			}
		}
	}
}

func calcProgress(g *libgobuster.Gobuster) (int, int, float64) {
	requestsIssued := g.Progress.RequestsIssued()
	requestsExpected := g.Progress.RequestsExpected()
	if requestsExpected == 0 {
		return requestsIssued, 0, 0.0
	}
	percent := float64(requestsIssued) * 100.0 / float64(requestsExpected)
	if math.IsNaN(percent) || math.IsInf(percent, 0) {
		percent = 0.0
	}
	return requestsIssued, requestsExpected, percent
}

func printProgress(g *libgobuster.Gobuster, emitter *jsonEmitter) {
	requestsIssued, requestsExpected, percent := calcProgress(g)
	if emitter != nil {
		emitter.Emit(jsonEvent{
			Type:     "progress",
			Issued:   requestsIssued,
			Expected: requestsExpected,
			Percent:  math.Round(percent*100) / 100,
		})
		return
	}
	if requestsExpected == 0 {
		requestsExpected = 1 // avoid division by zero
	}
	s := fmt.Sprintf("%sProgress: %d / %d (%3.2f%%)", TerminalClearLine, requestsIssued, requestsExpected, float32(percent))
	_, _ = fmt.Fprint(os.Stderr, s)
}

// progressWorker outputs the progress every tick. It will stop once cancel() is called
// on the context
func progressWorker(ctx context.Context, g *libgobuster.Gobuster, emitter *jsonEmitter, wg *sync.WaitGroup) {
	defer wg.Done()

	interval := cliProgressUpdate
	if emitter != nil {
		interval = jsonProgressUpdate
	}
	tick := time.NewTicker(interval)
	defer tick.Stop()

	for {
		select {
		case <-tick.C:
			printProgress(g, emitter)
		case <-ctx.Done():
			// print the final progress so we end at 100%
			printProgress(g, emitter)
			if emitter == nil {
				fmt.Println() // nolint:forbidigo
			}
			return
		}
	}
}

func writeToFile(f *os.File, output string) error {
	_, err := fmt.Fprintf(f, "%s\n", output)
	if err != nil {
		return fmt.Errorf("[!] Unable to write to file %w", err)
	}
	return nil
}

// Gobuster is the main entry point for the CLI
func Gobuster(ctx context.Context, opts *libgobuster.Options, plugin libgobuster.GobusterPlugin, log *libgobuster.Logger) error {
	// Sanity checks
	if opts == nil {
		return errors.New("please provide valid options")
	}

	if plugin == nil {
		return errors.New("please provide a valid plugin")
	}

	startTime := time.Now()
	ctxCancel, cancel := context.WithCancel(ctx)
	defer cancel()

	gobuster, err := libgobuster.NewGobuster(opts, plugin, log)
	if err != nil {
		return err
	}

	var emitter *jsonEmitter
	if opts.JSONOutput {
		emitter = newJSONEmitter()
		c, err := gobuster.GetConfigString()
		if err != nil {
			return fmt.Errorf("error on creating config string: %w", err)
		}
		emitter.Emit(jsonEvent{
			Type:    "start",
			Mode:    plugin.Name(),
			Version: libgobuster.VERSION,
			Config:  c,
		})
	} else if !opts.Quiet {
		log.Println(ruler)
		log.Printf("Gobuster v%s\n", libgobuster.VERSION)
		log.Println("by OJ Reeves (@TheColonial) & Christian Mehlmauer (@firefart)")
		log.Println(ruler)
		c, err := gobuster.GetConfigString()
		if err != nil {
			return fmt.Errorf("error on creating config string: %w", err)
		}
		log.Println(c)
		log.Println(ruler)
		gobuster.Logger.Printf("Starting gobuster in %s mode", plugin.Name())
		if opts.WordlistOffset > 0 {
			gobuster.Logger.Printf("Skipping the first %d elements...", opts.WordlistOffset)
		}
		log.Println(ruler)
	}

	if !opts.JSONOutput {
		fi, err := os.Stdout.Stat()
		if err != nil {
			return err
		}
		// check if we are not in a terminal. If so, disable output
		if (fi.Mode() & os.ModeCharDevice) != os.ModeCharDevice {
			opts.NoProgress = true
		}
	}

	// our waitgroup for all goroutines
	// this ensures all goroutines are finished
	// when we call wg.Wait()
	var wg sync.WaitGroup

	wg.Add(1)
	go resultWorker(gobuster, plugin.Name(), opts.OutputFilename, emitter, &wg)

	wg.Add(1)
	go errorWorker(gobuster, emitter, &wg)

	wg.Add(1)
	go messageWorker(gobuster, emitter, &wg)

	if !opts.Quiet && !opts.NoProgress {
		// if not quiet add a new workgroup entry and start the goroutine
		wg.Add(1)
		go progressWorker(ctxCancel, gobuster, emitter, &wg)
	}

	err = gobuster.Run(ctxCancel)

	// call cancel func so progressWorker will exit (the only goroutine in this
	// file using the context) and to free resources
	cancel()
	// wait for all spun up goroutines to finish (all have to call wg.Done())
	wg.Wait()

	if emitter != nil {
		issued, expected, percent := calcProgress(gobuster)
		errStr := ""
		if err != nil {
			errStr = err.Error()
		}
		emitter.Emit(jsonEvent{
			Type:      "done",
			Mode:      plugin.Name(),
			Issued:    issued,
			Expected:  expected,
			Percent:   math.Round(percent*100) / 100,
			ElapsedMs: time.Since(startTime).Milliseconds(),
			Error:     errStr,
		})
	}

	// Late error checking to finish all threads
	if err != nil {
		return err
	}

	if !opts.Quiet && emitter == nil {
		log.Println(ruler)
		gobuster.Logger.Println("Finished")
		log.Println(ruler)
	}
	return nil
}
