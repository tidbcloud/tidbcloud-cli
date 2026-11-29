// Copyright 2026 PingCAP, Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package export

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"

	"github.com/dustin/go-humanize"
	"github.com/fatih/color"

	"github.com/tidbcloud/tidbcloud-cli/internal"
	"github.com/tidbcloud/tidbcloud-cli/internal/config"
	"github.com/tidbcloud/tidbcloud-cli/internal/redact"
	"github.com/tidbcloud/tidbcloud-cli/internal/util"
)

var wg = sync.WaitGroup{}

// downloadPool download export files concurrently
type downloadPool struct {
	path        string
	concurrency int
	h           *internal.Helper

	fileNames []string
	jobs      chan *downloadJob
	results   chan *downloadResult

	generateFunc func(context.Context, []string) (map[string]*string, error)
}

func NewDownloadPool(h *internal.Helper, path string, concurrency int, fileNames []string,
	generateFunc func(context.Context, []string) (map[string]*string, error)) (*downloadPool, error) {
	count := len(fileNames)
	if concurrency <= 0 {
		concurrency = DefaultConcurrency
	}

	jobBufferSize := concurrency
	if jobBufferSize > count {
		jobBufferSize = count
	}
	jobs := make(chan *downloadJob, jobBufferSize)
	results := make(chan *downloadResult, count)

	return &downloadPool{
		h:            h,
		path:         path,
		concurrency:  concurrency,
		jobs:         jobs,
		results:      results,
		fileNames:    fileNames,
		generateFunc: generateFunc,
	}, nil
}

type downloadJob struct {
	fileName    string
	downloadUrl *string
	size        int
	err         error
}

type downloadResult struct {
	name   string
	err    error
	status JobStatus
}

func (r *downloadResult) GetResult() string {
	return formatDownloadResult(r.name, r.status, r.err)
}

func formatDownloadResult(name string, status JobStatus, err error) string {
	if status == Succeeded {
		return util.SanitizeTerminalText(name) + " success"
	}
	return formatDownloadStatus(name, status, err)
}

func formatDownloadStatus(name string, status JobStatus, err error) string {
	result := util.SanitizeTerminalText(name) + " " + string(status)
	if err != nil {
		result += ": " + util.SanitizeTerminalText(redact.Text(err.Error()))
	}
	return result
}

func (d *downloadPool) Start() error {
	// create the path if not exist
	err := util.CreateFolder(d.path)
	if err != nil {
		return err
	}
	pathName := d.path
	if pathName == "" {
		pathName = "current folder"
	}
	fmt.Fprintf(d.h.IOStreams.Out, "%s\n", color.GreenString("start to download files to "+util.SanitizeTerminalText(pathName)))
	// start produce
	go d.produce()
	// start consumers:
	for i := 0; i < d.concurrency; i++ {
		wg.Add(1)
		go d.consume()
	}
	// wait for all consumers to finish
	wg.Wait()
	close(d.results)
	// summarize the download results
	succeededCount := 0
	failedCount := 0
	skippedCount := 0
	downloadResults := make([]*downloadResult, 0)
	for result := range d.results {
		switch result.status {
		case Succeeded:
			succeededCount++
		case Failed:
			failedCount++
		case Skipped:
			skippedCount++
		}
		downloadResults = append(downloadResults, result)
	}
	fmt.Fprintf(d.h.IOStreams.Out, "%s\n", GenerateDownloadSummary(succeededCount, skippedCount, failedCount))
	index := 0
	for _, f := range downloadResults {
		if f.status != Succeeded {
			index++
			fmt.Fprintf(d.h.IOStreams.Out, "%d.%s\n", index, f.GetResult())
		}
	}
	if failedCount > 0 {
		return fmt.Errorf("%d file(s) failed to download", failedCount)
	}
	return nil
}

func (d *downloadPool) produce() {
	batchSize := getBatchSize(d.concurrency)
	ctx := context.Background()
	for len(d.fileNames) > 0 {
		// request the next batch
		if batchSize > len(d.fileNames) {
			batchSize = len(d.fileNames)
		}
		downloadFileNames := d.fileNames[:batchSize]
		d.fileNames = d.fileNames[batchSize:]
		urlMap, err := d.generateFunc(ctx, downloadFileNames)
		if err != nil {
			for _, name := range downloadFileNames {
				job := &downloadJob{fileName: name, err: err}
				d.jobs <- job
			}
			continue
		}
		for name, url := range urlMap {
			job := &downloadJob{
				fileName:    name,
				downloadUrl: url,
			}
			d.jobs <- job
		}
	}
	close(d.jobs)
}

func (d *downloadPool) consume() {
	defer wg.Done()
	for job := range d.jobs {
		func() {
			var err error
			defer func() {
				// set result to channel
				if err != nil {
					if strings.Contains(err.Error(), "file already exists") {
						fmt.Fprintf(d.h.IOStreams.Out, "download %s\n", formatDownloadStatus(job.fileName, Skipped, err))
						d.results <- &downloadResult{name: job.fileName, err: err, status: Skipped}
					} else {
						fmt.Fprintf(d.h.IOStreams.Out, "download %s\n", formatDownloadStatus(job.fileName, Failed, err))
						d.results <- &downloadResult{name: job.fileName, err: err, status: Failed}
					}
				} else {
					fmt.Fprintf(d.h.IOStreams.Out, "download %s | %s\n", formatDownloadStatus(job.fileName, Succeeded, nil), humanize.IBytes(uint64(job.size)))
					d.results <- &downloadResult{name: job.fileName, err: nil, status: Succeeded}
				}
			}()

			// request the url
			if job.err != nil {
				err = job.err
				return
			}
			if job.downloadUrl == nil {
				err = errors.New("empty download url")
				return
			}
			resp, err := util.GetResponse(*job.downloadUrl, os.Getenv(config.DebugEnv) != "")
			if err != nil {
				return
			}
			job.size = int(resp.ContentLength)
			defer resp.Body.Close()

			file, err := util.CreateFile(d.path, job.fileName)
			if err != nil {
				return
			}
			defer file.Close()
			_, err = io.Copy(file, resp.Body)
		}()
	}
}

func GenerateDownloadSummary(succeededCount, skippedCount, failedCount int) string {
	summaryMessage := fmt.Sprintf("%s %s %s", color.BlueString("download summary:"), color.GreenString("succeeded: %d", succeededCount), color.GreenString("skipped: %d", skippedCount))
	if failedCount > 0 {
		summaryMessage += color.RedString(" failed: %d", failedCount)
	} else {
		summaryMessage += fmt.Sprintf(" failed: %d", failedCount)
	}
	return summaryMessage + "\n"
}
