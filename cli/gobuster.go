package cli

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/OJ/gobuster/v3/libgobuster"
)

const (
	ruler             = "==============================================================="
	cliProgressUpdate = 500 * time.Millisecond
)

// ErrInterrupted is returned if the run was stopped before it was finished
var ErrInterrupted = errors.New("interrupted")

// resultWorker outputs the results as they come in. This needs to be a range and should not handle
// the context so the channel always has a receiver and libgobuster will not block.
func resultWorker(g *libgobuster.Gobuster, filename string, wg *sync.WaitGroup) {
	defer wg.Done()

	var f *os.File
	var err error
	var firstResult = true

	if filename != "" {
		flags := os.O_WRONLY | os.O_CREATE | os.O_TRUNC
		if g.Opts.WordlistOffset > 0 {
			// keep the results of the previous run when resuming
			flags = os.O_WRONLY | os.O_CREATE | os.O_APPEND
		}
		f, err = os.OpenFile(filename, flags, 0o666) // nolint:gosec
		if err != nil {
			g.Logger.Fatalf("error on creating output file: %v", err)
		}
		defer f.Close()

		// Write opening bracket for JSON array if outputting JSON to file
		if g.Opts.OutputAsJSON {
			if _, err := f.WriteString("[\n"); err != nil {
				g.Logger.Fatalf("error writing to output file: %v", err)
			}
		}
	}

	for r := range g.Progress.ResultChan {
		var output string
		
		if g.Opts.OutputAsJSON {
			// JSON output
			jsonBytes, err := r.ResultToJSON()
			if err != nil {
				g.Logger.Fatal(err)
			}
			output = string(jsonBytes)
		} else {
			// String output
			s, err := r.ResultToString()
			if err != nil {
				g.Logger.Fatal(err)
			}
			output = strings.TrimSpace(s)
		}
		
		if output != "" {
			// Don't print to console if we're outputting JSON to a file
			if !g.Opts.OutputAsJSON {
				if g.Opts.NoProgress || g.Opts.Quiet {
					_, _ = fmt.Printf("%s\n", output) // nolint forbidigo
				} else {
					// only print the clear line when progress output is enabled
					_, _ = fmt.Printf("%s%s\n", TerminalClearLine, output) // nolint forbidigo
				}
			}
			if f != nil {
				// For JSON output to file, add commas between objects and indent
				if g.Opts.OutputAsJSON {
					if !firstResult {
						if _, err := f.WriteString(",\n"); err != nil {
							g.Logger.Fatalf("error writing to output file: %v", err)
						}
					}
					firstResult = false
					// Indent the JSON object
					if _, err := f.WriteString("  " + output); err != nil {
						g.Logger.Fatalf("error writing to output file: %v", err)
					}
				} else {
					err = writeToFile(f, output)
					if err != nil {
						g.Logger.Fatalf("error on writing output file: %v", err)
					}
				}
			}
		}
	}

	// Write closing bracket for JSON array if outputting JSON to file
	if f != nil && g.Opts.OutputAsJSON {
		if _, err := f.WriteString("\n]\n"); err != nil {
			g.Logger.Fatalf("error writing to output file: %v", err)
		}
	}
}

// errorWorker outputs the errors as they come in. This needs to be a range and should not handle
// the context so the channel always has a receiver and libgobuster will not block.
func errorWorker(g *libgobuster.Gobuster, wg *sync.WaitGroup) {
	defer wg.Done()

	for e := range g.Progress.ErrorChan {
		if !g.Opts.Quiet && !g.Opts.NoError {
			g.Logger.Error(e.Error())
			g.Logger.Debugf("%#v", e)
		}
	}
}

// messageWorker outputs messages as they come in. This needs to be a range and should not handle
// the context so the channel always has a receiver and libgobuster will not block.
func messageWorker(g *libgobuster.Gobuster, wg *sync.WaitGroup) {
	defer wg.Done()

	for msg := range g.Progress.MessageChan {
		if !g.Opts.Quiet {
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

func printProgress(g *libgobuster.Gobuster) {
	requestsIssued := g.Progress.RequestsIssued()
	requestsExpected := g.Progress.RequestsExpected()
	if requestsExpected == 0 {
		requestsExpected = 1 // avoid division by zero
	}
	percent := float32(requestsIssued) * 100.0 / float32(requestsExpected)
	if math.IsNaN(float64(percent)) {
		percent = 0.0
	}
	s := fmt.Sprintf("%sProgress: %d / %d (%3.2f%%)", TerminalClearLine, requestsIssued, requestsExpected, percent)
	_, _ = fmt.Fprint(os.Stderr, s)
}

// progressWorker outputs the progress every tick. It will stop once cancel() is called
// on the context
func progressWorker(ctx context.Context, g *libgobuster.Gobuster, wg *sync.WaitGroup) {
	defer wg.Done()

	tick := time.NewTicker(cliProgressUpdate)
	defer tick.Stop()

	for {
		select {
		case <-tick.C:
			printProgress(g)
		case <-ctx.Done():
			// print the final progress so we end at 100%
			printProgress(g)
			fmt.Println() // nolint:forbidigo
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

	// Registered here and not in main so the password prompt can still be aborted
	ctxSignal, stopSignal := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stopSignal()
	stopAfterFunc := context.AfterFunc(ctxSignal, func() {
		// restore the default behavior so a second signal exits immediately
		stopSignal()
		if !opts.Quiet {
			log.Warn("stopping, press Ctrl+C again to exit immediately")
		}
	})
	defer stopAfterFunc()

	ctxCancel, cancel := context.WithCancel(ctxSignal)
	defer cancel()

	gobuster, err := libgobuster.NewGobuster(opts, plugin, log)
	if err != nil {
		return err
	}

	if !opts.Quiet {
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

	fi, err := os.Stdout.Stat()
	if err != nil {
		return err
	}
	// check if we are not in a terminal. If so, disable output
	if (fi.Mode() & os.ModeCharDevice) != os.ModeCharDevice {
		opts.NoProgress = true
	}

	// our waitgroup for all goroutines
	// this ensures all goroutines are finished
	// when we call wg.Wait()
	var wg sync.WaitGroup

	wg.Add(1)
	go resultWorker(gobuster, opts.OutputFilename, &wg)

	wg.Add(1)
	go errorWorker(gobuster, &wg)

	wg.Add(1)
	go messageWorker(gobuster, &wg)

	if !opts.Quiet && !opts.NoProgress {
		// if not quiet add a new workgroup entry and start the goroutine
		wg.Add(1)
		go progressWorker(ctxCancel, gobuster, &wg)
	}

	err = gobuster.Run(ctxCancel)

	// call cancel func so progressWorker will exit (the only goroutine in this
	// file using the context) and to free resources
	cancel()
	// wait for all spun up goroutines to finish (all have to call wg.Done())
	wg.Wait()

	// Late error checking to finish all threads
	if err != nil {
		return err
	}

	if ctxSignal.Err() != nil {
		if offset := gobuster.ResumeOffset(); offset > 0 && opts.Wordlist != "-" && !opts.Quiet {
			log.Infof("to resume this run use --wordlist-offset %d", offset)
		}
		return ErrInterrupted
	}

	if !opts.Quiet {
		log.Println(ruler)
		gobuster.Logger.Println("Finished")
		log.Println(ruler)
	}
	return nil
}
