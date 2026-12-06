package files

import (
	"bufio"
	"os"
	"sort"
	"sync"
)

type Result struct {
	Path  string
	Lines int
	Err   error
}

func CountLines(paths []string, workers int) []Result {
	if len(paths) == 0 {
		return []Result{}
	}
	if workers < 1 {
		workers = 1
	}
	if workers > len(paths) {
		workers = len(paths)
	}

	jobs := make(chan string)
	results := make(chan Result)
	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for path := range jobs {
				results <- countFile(path)
			}
		}()
	}

	go func() {
		for _, path := range paths {
			jobs <- path
		}
		close(jobs)
		wg.Wait()
		close(results)
	}()

	out := make([]Result, 0, len(paths))
	for item := range results {
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Path < out[j].Path
	})

	return out
}

func countFile(path string) Result {
	file, err := os.Open(path)
	if err != nil {
		return Result{Path: path, Err: err}
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	lines := 0
	for scanner.Scan() {
		lines++
	}
	if err := scanner.Err(); err != nil {
		return Result{Path: path, Err: err}
	}

	return Result{Path: path, Lines: lines}
}
