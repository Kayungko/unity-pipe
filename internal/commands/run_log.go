package commands

import (
	"io"
	"os"
	"time"
)

// followEditorLog streams bytes from the run's own log file. Stopping performs
// one last read after the caller has shut down the Editor, including any bytes
// that are not terminated by a newline.
func followEditorLog(path string, output io.Writer) func() {
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(100 * time.Millisecond)
		defer tick.Stop()
		var offset int64
		for {
			select {
			case <-stop:
				_ = copyEditorLog(path, output, &offset)
				return
			case <-tick.C:
				if err := copyEditorLog(path, output, &offset); err != nil {
					// The file is still recorded if its console output cannot be written.
					return
				}
			}
		}
	}()
	return func() {
		close(stop)
		<-done
	}
}

func copyEditorLog(path string, output io.Writer, offset *int64) error {
	// Avoid keeping a read handle open between polls: Unity can reopen the
	// reserved log when it starts, especially on Windows.
	log, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer log.Close()
	info, err := log.Stat()
	if err != nil {
		return nil
	}
	if info.Size() < *offset {
		*offset = 0
	}
	if info.Size() == *offset {
		return nil
	}
	n, err := io.Copy(output, io.NewSectionReader(log, *offset, info.Size()-*offset))
	*offset += n
	return err
}
